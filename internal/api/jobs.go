package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/srmullen/axicontrol/internal/svg"
)

// jobRowView is a Job's list of Passes flattened into one row, reporting on
// whichever Pass is currently "active" (see activePass): Job status is
// derived from its Passes' statuses (ADR-0002), not tracked independently.
type jobRowView struct {
	ID         int64
	FileID     int64
	Filename   string
	Status     string
	Output     string
	CreatedAt  string
	PassNumber int // 1-indexed position of the active Pass
	PassCount  int

	// LayerNumber is the active Pass's own layer number (nil for whole-mode
	// Jobs, whose lone Pass has none). PrevLayerNumber is the immediately
	// preceding Pass's layer number, nil when the active Pass is the first
	// (or itself has none) — meaningful only when Status is
	// "awaiting-next-pass" (axicontrol-layers-pause-ui), the one state where
	// there both is a previous Pass and the active one hasn't started yet.
	LayerNumber     *int
	PrevLayerNumber *int

	// Settings is the active Pass's recorded Plot Settings snapshot, and
	// Source where they came from (ADR-0018) — both read from the Pass
	// itself, so editing or deleting a Preset never changes them.
	Settings plotSettings
	Source   plotSettingsSource

	// OOB marks this row for an out-of-band swap (see writeJobUpdateEvent):
	// set only when rendering a row to push over SSE, never for a row
	// rendered as an HTTP response's own primary content.
	OOB bool
}

// Polling reports whether this row should keep htmx-polling itself for
// updates. Named for template use (html/template calls niladic methods).
func (v jobRowView) Polling() bool {
	return v.Status == "queued" || v.Status == "printing"
}

// InProgress reports whether this Job is still active — the set of
// statuses a per-upload print page shows inline (ADR-0017), as opposed to a
// terminal Job (complete/failed/cancelled) that's just history.
func (v jobRowView) InProgress() bool {
	switch v.Status {
	case "queued", "printing", "paused", "awaiting-next-pass":
		return true
	}
	return false
}

// passSummary is one Pass's state as needed to derive its Job's overall
// status and to report on whichever Pass is currently active.
type passSummary struct {
	ID            int64
	SequenceIndex int
	Status        string
	Output        string
	LayerNumber   *int
	Settings      plotSettings
	Source        plotSettingsSource
}

// passSummaryColumns are the passes columns scanPassSummary reads, in order.
const passSummaryColumns = `p.id, p.sequence_index, p.status, p.output, p.layer_number,
	p.speed_pendown, p.speed_penup, p.accel, p.pen_pos_down, p.pen_pos_up,
	p.pen_rate_lower, p.pen_rate_raise, p.pen_delay_down, p.pen_delay_up, p.const_speed,
	p.preset_name, p.plot_settings_modified`

const passSummaryQuery = `SELECT ` + passSummaryColumns + `
	FROM passes p WHERE p.job_id = ? ORDER BY p.sequence_index`

// scanPassSummary scans passSummaryColumns, preceded by any extra
// destinations the caller's query selects first.
func scanPassSummary(row interface{ Scan(...any) error }, extra ...any) (passSummary, error) {
	var p passSummary
	var layerNumber sql.NullInt64
	var presetName sql.NullString
	ps := &p.Settings
	dest := append(extra, &p.ID, &p.SequenceIndex, &p.Status, &p.Output, &layerNumber,
		&ps.SpeedPendown, &ps.SpeedPenup, &ps.Accel, &ps.PenPosDown, &ps.PenPosUp,
		&ps.PenRateLower, &ps.PenRateRaise, &ps.PenDelayDown, &ps.PenDelayUp, &ps.ConstSpeed,
		&presetName, &p.Source.Modified)
	if err := row.Scan(dest...); err != nil {
		return passSummary{}, err
	}
	if layerNumber.Valid {
		n := int(layerNumber.Int64)
		p.LayerNumber = &n
	}
	if presetName.Valid {
		p.Source.PresetName = &presetName.String
	}
	return p, nil
}

func (s *Server) loadPassSummariesForJob(ctx context.Context, jobID int64) ([]passSummary, error) {
	rows, err := s.db.QueryContext(ctx, passSummaryQuery, jobID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var passes []passSummary
	for rows.Next() {
		p, err := scanPassSummary(rows)
		if err != nil {
			return nil, err
		}
		passes = append(passes, p)
	}
	return passes, rows.Err()
}

// loadAllPassSummariesByJob loads every Pass across every Job in one query,
// grouped by job_id (each group ordered by sequence_index) — the bulk
// counterpart to loadPassSummariesForJob, used by loadJobs to avoid a
// per-Job round trip.
func (s *Server) loadAllPassSummariesByJob(ctx context.Context) (map[int64][]passSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.job_id, `+passSummaryColumns+`
		FROM passes p ORDER BY p.job_id, p.sequence_index`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	byJob := map[int64][]passSummary{}
	for rows.Next() {
		var jobID int64
		p, err := scanPassSummary(rows, &jobID)
		if err != nil {
			return nil, err
		}
		byJob[jobID] = append(byJob[jobID], p)
	}
	return byJob, rows.Err()
}

// deriveJobStatus derives a Job's overall status from its Passes (ordered by
// sequence_index), per ADR-0002: the first not-yet-complete Pass determines
// it — pending means "queued" if it's the very first Pass, or
// "awaiting-next-pass" if an earlier Pass already completed; running means
// "printing"; anything else (failed/cancelled/paused) surfaces as-is. All
// Passes complete means the Job is complete.
func deriveJobStatus(passes []passSummary) string {
	for i, p := range passes {
		switch p.Status {
		case "complete":
			continue
		case "pending":
			if i == 0 {
				return "queued"
			}
			return "awaiting-next-pass"
		case "running":
			return "printing"
		default:
			return p.Status
		}
	}
	return "complete"
}

// activePass returns the Pass a Job's status/output/retry/advance actions
// pertain to: the first not-yet-complete Pass, or the last Pass if every
// Pass is complete. Panics if passes is empty; callers only call this after
// confirming a Job has at least one Pass.
func activePass(passes []passSummary) passSummary {
	for _, p := range passes {
		if p.Status != "complete" {
			return p
		}
	}
	return passes[len(passes)-1]
}

type jobsSectionView struct {
	Jobs []jobRowView
}

// loadJobs loads every Job's row view in exactly two queries total (job
// cores, then all Passes grouped by job_id — see loadAllPassSummariesByJob),
// rather than one round trip per Job.
func (s *Server) loadJobs(ctx context.Context) ([]jobRowView, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.file_id, f.filename, j.created_at
		FROM jobs j JOIN files f ON f.id = j.file_id
		ORDER BY j.created_at DESC, j.id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	type jobCore struct {
		id        int64
		fileID    int64
		filename  string
		createdAt string
	}
	var cores []jobCore
	for rows.Next() {
		var c jobCore
		if err := rows.Scan(&c.id, &c.fileID, &c.filename, &c.createdAt); err != nil {
			return nil, err
		}
		cores = append(cores, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	passesByJob, err := s.loadAllPassSummariesByJob(ctx)
	if err != nil {
		return nil, err
	}

	jobs := []jobRowView{}
	for _, c := range cores {
		passes := passesByJob[c.id]
		if len(passes) == 0 {
			continue // shouldn't happen: every Job has at least one Pass
		}
		jobs = append(jobs, buildJobRowView(c.id, c.fileID, c.filename, c.createdAt, passes))
	}
	return jobs, nil
}

// buildJobRowView assembles a Job's row view from its file info and its
// Passes' derived status, output, and progress (see deriveJobStatus,
// activePass). passes must be non-empty and ordered by sequence_index.
func buildJobRowView(id, fileID int64, filename, createdAt string, passes []passSummary) jobRowView {
	active := activePass(passes)
	var prevLayerNumber *int
	if active.SequenceIndex > 0 {
		prevLayerNumber = passes[active.SequenceIndex-1].LayerNumber
	}
	return jobRowView{
		ID:              id,
		FileID:          fileID,
		Filename:        filename,
		CreatedAt:       createdAt,
		Status:          deriveJobStatus(passes),
		Output:          active.Output,
		PassNumber:      active.SequenceIndex + 1,
		PassCount:       len(passes),
		LayerNumber:     active.LayerNumber,
		PrevLayerNumber: prevLayerNumber,
		Settings:        active.Settings,
		Source:          active.Source,
	}
}

// loadJobRow assembles a single Job's row view. Returns sql.ErrNoRows if id
// doesn't exist or (should never happen) has no Passes.
func (s *Server) loadJobRow(ctx context.Context, id int64) (jobRowView, error) {
	var fileID int64
	var filename, createdAt string
	row := s.db.QueryRowContext(ctx,
		"SELECT j.file_id, f.filename, j.created_at FROM jobs j JOIN files f ON f.id = j.file_id WHERE j.id = ?", id)
	if err := row.Scan(&fileID, &filename, &createdAt); err != nil {
		return jobRowView{}, err
	}

	passes, err := s.loadPassSummariesForJob(ctx, id)
	if err != nil {
		return jobRowView{}, err
	}
	if len(passes) == 0 {
		return jobRowView{}, sql.ErrNoRows
	}

	return buildJobRowView(id, fileID, filename, createdAt, passes), nil
}

// loadJobRowByQuery loads a single Job row view via query, which must select
// (job id, file_id, filename, created_at), in that order, and takes args
// positionally — the row-assembly shared by loadLatestJobForFile and
// loadLatestJob, which differ only in which Job that query picks out.
// Returns ok=false, no error, if query matches no row or that Job
// (shouldn't happen) has no Passes.
func (s *Server) loadJobRowByQuery(ctx context.Context, query string, args ...any) (jobRowView, bool, error) {
	var id, fileID int64
	var filename, createdAt string
	row := s.db.QueryRowContext(ctx, query, args...)
	if err := row.Scan(&id, &fileID, &filename, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return jobRowView{}, false, nil
		}
		return jobRowView{}, false, err
	}

	passes, err := s.loadPassSummariesForJob(ctx, id)
	if err != nil {
		return jobRowView{}, false, err
	}
	if len(passes) == 0 {
		return jobRowView{}, false, nil
	}

	return buildJobRowView(id, fileID, filename, createdAt, passes), true, nil
}

// loadLatestJobForFile loads fileID's most recently created Job, if any.
// It's the only Job that can possibly still be in progress: the
// device-busy guard (tryClaimDevice) never lets a second Job start against
// the same file while an earlier one is still active, so an older Job for
// the same file is always terminal by the time a newer one exists. Returns
// ok=false if fileID has no Jobs at all.
func (s *Server) loadLatestJobForFile(ctx context.Context, fileID int64) (jobRowView, bool, error) {
	return s.loadJobRowByQuery(ctx, `SELECT j.id, j.file_id, f.filename, j.created_at
		FROM jobs j JOIN files f ON f.id = j.file_id
		WHERE j.file_id = ? ORDER BY j.created_at DESC, j.id DESC LIMIT 1`, fileID)
}

// loadInProgressJobForFile loads fileID's currently in-progress Job (see
// jobRowView.InProgress), for a per-upload print page to show inline
// (ADR-0017). Returns a nil pointer, not an error, when fileID has no Job
// or its latest Job has already reached a terminal state.
func (s *Server) loadInProgressJobForFile(ctx context.Context, fileID int64) (*jobRowView, error) {
	row, ok, err := s.loadLatestJobForFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if !ok || !row.InProgress() {
		return nil, nil
	}
	return &row, nil
}

// loadLatestJob loads the most recently created Job across every Upload, if
// any — loadLatestJobForFile without the file_id filter.
func (s *Server) loadLatestJob(ctx context.Context) (jobRowView, bool, error) {
	return s.loadJobRowByQuery(ctx, `SELECT j.id, j.file_id, f.filename, j.created_at
		FROM jobs j JOIN files f ON f.id = j.file_id
		ORDER BY j.created_at DESC, j.id DESC LIMIT 1`)
}

// loadBusyJobExcluding reports the Job currently claiming the device
// (deviceClaimed — see jobs_run.go), if any, unless it belongs to
// excludeFileID — a print page never needs to be told the device is busy
// with its own Upload's Job; that's already covered by its own in-progress
// Job section. Since tryClaimDevice never lets a second Job start while one
// is already in progress, at most one Job system-wide is ever in progress
// at a time, and it's always the most recently created one — so the busy
// Job, if any, is exactly loadLatestJob's result when it's still in
// progress.
func (s *Server) loadBusyJobExcluding(ctx context.Context, excludeFileID int64) (*jobRowView, error) {
	row, ok, err := s.loadLatestJob(ctx)
	if err != nil {
		return nil, err
	}
	if !ok || !row.InProgress() || row.FileID == excludeFileID {
		return nil, nil
	}
	return &row, nil
}

// loadJobRowOrNotFound loads a job row by id, writing the appropriate error
// response itself (404 or 500) and returning ok=false when there's nothing
// for the caller to render.
func (s *Server) loadJobRowOrNotFound(w http.ResponseWriter, r *http.Request, id int64) (jobRowView, bool) {
	v, err := s.loadJobRow(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "job not found")
		return jobRowView{}, false
	}
	if err != nil {
		s.logger.Error("load job failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return jobRowView{}, false
	}
	return v, true
}

func (s *Server) loadFileRecord(ctx context.Context, id int64) (filename, storageKey string, err error) {
	row := s.db.QueryRowContext(ctx, "SELECT filename, storage_key FROM files WHERE id = ?", id)
	err = row.Scan(&filename, &storageKey)
	return filename, storageKey, err
}

func (s *Server) setPassStatus(ctx context.Context, id int64, status, output string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE passes SET status = ?, output = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') WHERE id = ?`,
		status, output, id)
	return err
}

// setPassPlotSettings overwrites a Pass's Plot Settings snapshot and its
// source (ADR-0018). A retried Pass takes a fresh snapshot of the print
// page's current Plot Settings just before it runs, so a bad value can be
// fixed before retrying.
func (s *Server) setPassPlotSettings(ctx context.Context, id int64, settings plotSettings, source plotSettingsSource) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE passes SET
			speed_pendown = ?, speed_penup = ?, accel = ?, pen_pos_down = ?, pen_pos_up = ?,
			pen_rate_lower = ?, pen_rate_raise = ?, pen_delay_down = ?, pen_delay_up = ?, const_speed = ?,
			preset_name = ?, plot_settings_modified = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?`,
		settings.SpeedPendown, settings.SpeedPenup, settings.Accel, settings.PenPosDown, settings.PenPosUp,
		settings.PenRateLower, settings.PenRateRaise, settings.PenDelayDown, settings.PenDelayUp, settings.ConstSpeed,
		source.PresetName, source.Modified, id)
	return err
}

// loadActivePassForJobOrNotFound loads a job's active Pass (see activePass)
// along with the job's own derived status, writing the appropriate error
// response itself (404 or 500) and returning ok=false when there's nothing
// for the caller to act on.
func (s *Server) loadActivePassForJobOrNotFound(w http.ResponseWriter, r *http.Request, jobID int64) (pass passSummary, jobStatus string, ok bool) {
	passes, err := s.loadPassSummariesForJob(r.Context(), jobID)
	if err != nil {
		s.logger.Error("load passes for job failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return passSummary{}, "", false
	}
	if len(passes) == 0 {
		writeError(w, http.StatusNotFound, "job not found")
		return passSummary{}, "", false
	}
	return activePass(passes), deriveJobStatus(passes), true
}

func (s *Server) loadJobsSectionView(r *http.Request) (jobsSectionView, error) {
	jobs, err := s.loadJobs(r.Context())
	if err != nil {
		return jobsSectionView{}, err
	}
	return jobsSectionView{Jobs: jobs}, nil
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	view, err := s.loadJobsSectionView(r)
	if err != nil {
		s.logger.Error("list jobs failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.renderPage(w, "jobs_content", view)
}

// createJobForFile validates and creates a Job for fileID (an Upload's
// file id) whose Passes all record settings (and their source), starting its first Pass in the
// background on success. Shared by the print page's job-creation endpoint
// (ADR-0017); exactly one of its three return values is meaningful: a
// successfully started firstPassID, a user-facing validation message (e.g.
// "no numbered layers found") the caller should show inline instead of
// creating anything, or a genuine error the caller should treat as a 500.
// singleLayer is only consulted when mode is "single_layer" — the one Layer
// number the resulting Job's lone Pass plots, distinct from "layers" mode's
// one-Pass-per-discovered-Layer sequencing (CONTEXT.md's Plot Mode entry).
func (s *Server) createJobForFile(ctx context.Context, fileID int64, mode string, singleLayer *int, settings plotSettings, source plotSettingsSource) (firstPassID int64, userErr string, err error) {
	if mode == "" {
		mode = "whole"
	}
	if mode != "whole" && mode != "layers" && mode != "single_layer" {
		return 0, "invalid mode", nil
	}

	_, storageKey, err := s.loadFileRecord(ctx, fileID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "selected file not found", nil
	} else if err != nil {
		return 0, "", err
	}

	var layerNumbers []int
	switch mode {
	case "layers":
		layers, err := s.discoverLayersForFile(ctx, storageKey)
		if err != nil {
			return 0, "", err
		}
		if len(layers) == 0 {
			return 0, "no numbered layers found in this SVG", nil
		}
		layerNumbers = svg.Numbers(layers)
	case "single_layer":
		if singleLayer == nil {
			return 0, "select a layer", nil
		}
		layers, err := s.discoverLayersForFile(ctx, storageKey)
		if err != nil {
			return 0, "", err
		}
		if !slices.Contains(svg.Numbers(layers), *singleLayer) {
			return 0, "layer not found", nil
		}
		layerNumbers = []int{*singleLayer}
	}

	if !s.tryClaimDevice() {
		return 0, deviceBusyMessage, nil
	}

	firstPassID, err = s.insertJobAndPasses(ctx, fileID, mode, layerNumbers, settings, source)
	if err != nil {
		s.releaseDevice(true)
		return 0, "", err
	}

	go s.executePass(firstPassID)
	return firstPassID, "", nil
}

// discoverLayersForFile reads storageKey's sanitized SVG content and returns
// its auto-discovered Layers (see svg.DiscoverLayers) — each layer number
// together with its raw label text(s) — for a layers-mode Job submission
// and for the print page's read-only layer list (axicontrol-layer-labels).
func (s *Server) discoverLayersForFile(ctx context.Context, storageKey string) ([]svg.Layer, error) {
	rc, err := s.files.Get(storageKey)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	defer func() { _ = rc.Close() }()

	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	return svg.DiscoverLayers(data)
}

// passLayerNumbersFor returns one *int per Pass to insert, in order: nil for
// whole mode's single unnumbered Pass (layerNumbers empty), or one pointer
// per entry in layerNumbers otherwise — one per discovered layer for layers
// mode, or the single chosen layer for single_layer mode.
func passLayerNumbersFor(layerNumbers []int) []*int {
	if len(layerNumbers) == 0 {
		return []*int{nil}
	}
	numbers := make([]*int, len(layerNumbers))
	for i := range layerNumbers {
		numbers[i] = &layerNumbers[i]
	}
	return numbers
}

// insertJobAndPasses creates a Job of the given mode and one Pass per entry
// in layerNumbers, in order (layerNumbers is ignored for whole mode, which
// always gets exactly one Pass with no layer number). Every Pass starts with
// the same Plot Settings snapshot and source (ADR-0018). Returns the id of the first Pass, the one that starts immediately
// on submission.
func (s *Server) insertJobAndPasses(ctx context.Context, fileID int64, mode string, layerNumbers []int, settings plotSettings, source plotSettingsSource) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, "INSERT INTO jobs (file_id, mode) VALUES (?, ?)", fileID, mode)
	if err != nil {
		return 0, err
	}
	jobID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}

	var firstPassID int64
	for i, layerNumber := range passLayerNumbersFor(layerNumbers) {
		res, err = tx.ExecContext(ctx, `INSERT INTO passes (job_id, sequence_index, status, layer_number,
			speed_pendown, speed_penup, accel, pen_pos_down, pen_pos_up,
			pen_rate_lower, pen_rate_raise, pen_delay_down, pen_delay_up, const_speed,
			preset_name, plot_settings_modified)
			VALUES (?, ?, 'pending', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			jobID, i, layerNumber,
			settings.SpeedPendown, settings.SpeedPenup, settings.Accel, settings.PenPosDown, settings.PenPosUp,
			settings.PenRateLower, settings.PenRateRaise, settings.PenDelayDown, settings.PenDelayUp, settings.ConstSpeed,
			source.PresetName, source.Modified)
		if err != nil {
			return 0, err
		}
		passID, err := res.LastInsertId()
		if err != nil {
			return 0, err
		}
		if i == 0 {
			firstPassID = passID
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return firstPassID, nil
}

func jobIDFromPath(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

func (s *Server) handleShowJobRow(w http.ResponseWriter, r *http.Request) {
	id, err := jobIDFromPath(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid job id")
		return
	}

	s.renderCurrentJobRow(w, r, id)
}

// loadJobActionTarget is the shared preamble for every Job action handler
// (retry/advance/pause/resume/cancel): parse the path's job id, then load
// its active Pass and derived Job status. Writes the appropriate error
// response itself and returns ok=false when there's nothing for the caller
// to act on.
func (s *Server) loadJobActionTarget(w http.ResponseWriter, r *http.Request) (jobID int64, pass passSummary, jobStatus string, ok bool) {
	jobID, err := jobIDFromPath(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid job id")
		return 0, passSummary{}, "", false
	}

	pass, jobStatus, ok = s.loadActivePassForJobOrNotFound(w, r, jobID)
	if !ok {
		return 0, passSummary{}, "", false
	}
	return jobID, pass, jobStatus, true
}

func (s *Server) handleRetryJob(w http.ResponseWriter, r *http.Request) {
	id, pass, jobStatus, ok := s.loadJobActionTarget(w, r)
	if !ok {
		return
	}

	if jobStatus != "failed" {
		s.rejectJobAction(w, r, id, http.StatusConflict, "only a failed job can be retried")
		return
	}

	// The retry runs with the print page's current Plot Settings, not the
	// failed attempt's snapshot (ADR-0018).
	settings, source, userErr, err := s.submittedPlotSettings(r)
	if err != nil {
		s.logger.Error("load preset for retry failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if userErr != "" {
		s.rejectJobAction(w, r, id, http.StatusBadRequest, userErr)
		return
	}

	if !s.tryClaimDevice() {
		s.rejectJobAction(w, r, id, http.StatusConflict, deviceBusyMessage)
		return
	}

	if err := s.setPassPlotSettings(r.Context(), pass.ID, settings, source); err != nil {
		s.releaseDevice(true)
		s.logger.Error("snapshot plot settings for retry failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := s.setPassStatus(r.Context(), pass.ID, "pending", ""); err != nil {
		s.releaseDevice(true)
		s.logger.Error("reset pass for retry failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.startPassAndRenderRow(w, r, id, pass.ID)
}

// handleAdvanceJob starts a layers-mode Job's next Pass. Valid only from
// awaiting-next-pass — a Pass completing never auto-starts the next one
// (ADR-0002): this is the explicit user trigger that does. Unlike Job
// creation/handleRetryJob, this doesn't reclaim the device: it stays
// claimed by this Job across the awaiting-next-pass gap (see
// Server.releaseDevice) precisely so an unrelated Job can't interleave a
// Pass on the same still-mounted artwork between layers.
//
// The request carries the print page's current Plot Settings, which become
// the next Pass's snapshot just before it starts (ADR-0018) — so the
// operator can, say, change the pen-down height for a new pen.
//
// The guards here exist to keep the next layer lined up with the ones
// already plotted. axicli treats wherever the carriage is when a run starts
// as its origin, and re-enabling motors sets a new zero wherever the
// carriage happens to be (ADR-0004). So:
//   - Advance is rejected while motors are disabled: the carriage may have
//     been pushed around by hand, and the operator must put it back in the
//     home corner and re-enable motors deliberately first.
//   - Advance never homes the carriage itself. walk_home returns to the
//     zero set at the last enable, which is only the right corner if the
//     operator put it there; a tracked position other than (0, 0) is shown
//     as a warning next to the button instead (see advanceWarningsView).
//
// The motors check runs after tryStartNextPass, so it can't race a Setup
// Disable; a rejection there hands the claim back to awaiting-next-pass,
// so a rejected Advance never leaves the Job marked as starting its Pass.
func (s *Server) handleAdvanceJob(w http.ResponseWriter, r *http.Request) {
	id, pass, jobStatus, ok := s.loadJobActionTarget(w, r)
	if !ok {
		return
	}

	if jobStatus != "awaiting-next-pass" {
		s.rejectJobAction(w, r, id, http.StatusConflict, "job is not awaiting its next pass")
		return
	}

	settings, source, userErr, err := s.submittedPlotSettings(r)
	if err != nil {
		s.logger.Error("load preset for advance failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if userErr != "" {
		s.rejectJobAction(w, r, id, http.StatusBadRequest, userErr)
		return
	}

	if reason := s.tryStartNextPass(); reason != "" {
		s.rejectJobAction(w, r, id, http.StatusConflict, reason)
		return
	}

	// Checked only once the Pass is claimed: from here no Setup action can
	// start (tryStartSetup refuses while a Pass runs), so a Disable can't
	// slip in between this check and the Pass starting.
	if s.trackedCarriage().MotorsDisabled {
		s.releaseDeviceAwaitingNextPass()
		s.rejectJobAction(w, r, id, http.StatusConflict, advanceMotorsDisabledMessage)
		return
	}

	if err := s.setPassPlotSettings(r.Context(), pass.ID, settings, source); err != nil {
		s.releaseDeviceAwaitingNextPass()
		s.logger.Error("snapshot plot settings for advance failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.startPassAndRenderRow(w, r, id, pass.ID)
}

// advanceMotorsDisabledMessage explains why Advance was rejected: with the
// motors off the carriage may have been moved by hand, and re-enabling them
// sets a new zero wherever it sits (ADR-0004), so the next layer would not
// line up with the previous ones unless it's back in the home corner.
const advanceMotorsDisabledMessage = `motors are disabled — push the carriage back to the home corner by hand, click "Enable motors", then Advance`

// rejectJobAction reports why a Job action was refused. When the action
// came from the print page's own status card it re-renders that card with
// the message (with 200, since htmx only swaps a 2xx response); otherwise
// it's a plain error with status.
func (s *Server) rejectJobAction(w http.ResponseWriter, r *http.Request, jobID int64, status int, msg string) {
	if r.Header.Get("HX-Target") != printJobTargetID(jobID) {
		writeError(w, status, msg)
		return
	}
	row, ok := s.loadJobRowOrNotFound(w, r, jobID)
	if !ok {
		return
	}
	view, err := s.buildPrintJobStatusView(r.Context(), row)
	if err != nil {
		s.logger.Error("build print job status failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	view.Error = msg
	s.renderFragment(w, http.StatusOK, "print_job_status", view)
}

// startPassAndRenderRow launches passID's execution in the background and
// renders jobID's current state for the htmx response that triggered it
// (see renderJobActionResult) — the common tail shared by retry, advance,
// and resume.
func (s *Server) startPassAndRenderRow(w http.ResponseWriter, r *http.Request, jobID, passID int64) {
	go s.executePass(passID)
	s.renderJobActionResult(w, r, jobID)
}

// renderCurrentJobRow re-loads and renders jobID's current state (see
// renderJobActionResult) without starting anything — the common tail for
// pause and the synchronous branch of cancel, which only change state a
// running Pass's own goroutine (or, for cancel, this handler itself)
// already wrote.
func (s *Server) renderCurrentJobRow(w http.ResponseWriter, r *http.Request, jobID int64) {
	s.renderJobActionResult(w, r, jobID)
}

// renderJobActionResult re-loads jobID's row and renders it for the request
// that acted on it. The print page's Current job card is the only page that
// offers Job actions (/jobs is read-only history), and its buttons target
// that card, which htmx's HX-Target request header names — so such a
// request gets print_job_status back. Any other caller (a script, say) gets
// the plain job_row fragment.
func (s *Server) renderJobActionResult(w http.ResponseWriter, r *http.Request, jobID int64) {
	v, ok := s.loadJobRowOrNotFound(w, r, jobID)
	if !ok {
		return
	}

	if r.Header.Get("HX-Target") == printJobTargetID(jobID) {
		s.renderPrintJobStatus(w, r, v)
		return
	}

	s.renderFragment(w, http.StatusOK, "job_row", v)
}

// handlePauseJob asks the active Pass's running axicli subprocess to stop
// (SIGINT via requestInterrupt): it finishes its current line segment,
// writes its checkpoint, and exits (ADR-0002). That happens on the Pass's
// own goroutine, not synchronously here, so the row rendered back still
// reads "printing" until a subsequent poll picks up "paused".
func (s *Server) handlePauseJob(w http.ResponseWriter, r *http.Request) {
	id, pass, jobStatus, ok := s.loadJobActionTarget(w, r)
	if !ok {
		return
	}

	if jobStatus != "printing" {
		s.rejectJobAction(w, r, id, http.StatusConflict, "job is not currently printing")
		return
	}

	if !s.requestInterrupt(pass.ID, "paused") {
		s.rejectJobAction(w, r, id, http.StatusConflict, "pass is no longer running")
		return
	}

	s.renderCurrentJobRow(w, r, id)
}

// handleResumeJob resumes a paused Pass from its checkpoint (res_plot,
// per ADR-0002). The device is still claimed by this Job from when it
// paused (see Server.releaseDevice), so this only needs tryStartNextPass's
// finer-grained passRunning guard — the same one advance uses — to prevent
// double-starting it.
func (s *Server) handleResumeJob(w http.ResponseWriter, r *http.Request) {
	id, pass, jobStatus, ok := s.loadJobActionTarget(w, r)
	if !ok {
		return
	}

	if jobStatus != "paused" {
		s.rejectJobAction(w, r, id, http.StatusConflict, "job is not paused")
		return
	}

	if reason := s.tryStartNextPass(); reason != "" {
		s.rejectJobAction(w, r, id, http.StatusConflict, reason)
		return
	}

	s.startPassAndRenderRow(w, r, id, pass.ID)
}

// handleCancelJob cancels a Job from pending, paused, or running (ADR-0002)
// — cancelled is terminal either way. A running Pass has no synchronous
// state to change here: it's interrupted the same way pause is, landing on
// "cancelled" instead of "paused" once axicli actually exits (see
// executePass). A pending or paused Pass has no subprocess to stop, so it's
// cancelled directly, including its checkpoint's deletion (a paused Pass
// has one; a pending one may not, but Delete is delete-if-exists).
func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	id, pass, jobStatus, ok := s.loadJobActionTarget(w, r)
	if !ok {
		return
	}

	switch jobStatus {
	case "printing":
		if !s.requestInterrupt(pass.ID, "cancelled") {
			s.rejectJobAction(w, r, id, http.StatusConflict, "pass is no longer running")
			return
		}
	case "queued", "awaiting-next-pass", "paused":
		cancelled, err := s.tryCancelIfNotRunning(r.Context(), pass.ID)
		if err != nil {
			s.logger.Error("cancel pass failed", "error", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !cancelled {
			// Lost a race: the Pass started running (e.g. via resume)
			// between loadActivePassForJobOrNotFound above and this
			// attempt — interrupt it instead, same as the "printing" case.
			if !s.requestInterrupt(pass.ID, "cancelled") {
				s.rejectJobAction(w, r, id, http.StatusConflict, "pass is no longer running")
				return
			}
			break
		}
		s.deleteCheckpoint(pass.ID)
		if jobStatus == "paused" {
			// A paused Pass stopped mid-plot, away from its origin
			// (ADR-0004); cancelling it means the carriage never walks
			// back, so Move must wait for a Home. A queued or
			// awaiting-next-pass Pass never moved the carriage, so the
			// tracked position still holds.
			s.markPositionUnknown()
		}
		s.releaseDevice(true)
	default:
		s.rejectJobAction(w, r, id, http.StatusConflict, "job cannot be cancelled from its current state")
		return
	}

	s.renderCurrentJobRow(w, r, id)
}
