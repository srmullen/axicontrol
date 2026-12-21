// Package api implements axicontrol's HTTP surface.
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"sync"

	"github.com/srmullen/axicontrol/internal/filestore"
)

// deviceBusyMessage is shown whenever an action needing exclusive access to
// the physical AxiDraw (a new Job, a retry, or a print-page Setup action)
// finds the device already claimed by another one (ADR-0001).
const deviceBusyMessage = "a job is already printing; wait for it to finish"

// setupRunningMessage is shown when Advance is clicked while a Setup action
// (allowed between layers) is still using the device.
const setupRunningMessage = "a Setup action is running; wait for it to finish"

// Server is axicontrol's HTTP handler, wired to the device (via axicli), the
// embedded SQLite datastore, and the uploaded-file store.
type Server struct {
	mux        *http.ServeMux
	db         *sql.DB
	files      filestore.FileStore
	devicePath string
	logger     *slog.Logger
	runAxicli  func(ctx context.Context, args ...string) ([]byte, error)
	templates  *template.Template

	// printMu guards the device-claim flags: axicli talks to one physical,
	// node-pinned AxiDraw (ADR-0001). deviceClaimed spans a whole Job, start
	// to terminal — held through a layers-mode Job's awaiting-next-pass gaps
	// too, so an unrelated Job can't interleave a Pass on the same
	// still-mounted artwork between layers. passRunning is the finer-grained
	// "a Pass's axicli subprocess is executing right now" flag, used to
	// guard against double-starting a Pass (e.g. a double-clicked advance).
	// awaitingNextPass marks the claimed Job as waiting between layers (as
	// opposed to paused mid-Pass), the one claimed state Setup actions may
	// run in. setupRunning marks a Setup action's axicli call in flight, so
	// neither a Pass nor another Setup action starts alongside it.
	printMu          sync.Mutex
	deviceClaimed    bool
	passRunning      bool
	awaitingNextPass bool
	setupRunning     bool

	// runMu guards currentRun: the in-flight axicli subprocess invocation
	// (if any), so a pause/cancel HTTP handler can reach into whichever
	// Pass execution is currently running from outside its goroutine.
	// printMu's passRunning already guarantees at most one is ever live.
	runMu      sync.Mutex
	currentRun *runRegistration

	// subMu guards subscribers: the set of currently-connected SSE clients
	// (ADR-0006), each identified by the channel notify publishes to and
	// handleEvents reads from.
	subMu       sync.Mutex
	subscribers map[chan jobEvent]struct{}

	// httpClient delivers outbound webhook POSTs (ADR-0006, ADR-0011).
	httpClient *http.Client

	// posMu guards carriageX/carriageY/motorsDisabled/positionUnknown: axicontrol's own
	// best-effort, in-memory tracking of the AxiDraw carriage's position and
	// XY motor power state (ADR-0004), shown and used by the print page's Setup section.
	// carriageX/Y are zeroed at process start and whenever walk_home or
	// enable_xy succeeds (both are reference points the hardware gives);
	// never persisted, so a pod restart loses tracking until the next home.
	// motorsDisabled starts true (the hardware itself powers up with XY
	// motors off) and is set by disable_xy/align, cleared by enable_xy.
	// positionUnknown is set when a Pass fails or is cancelled mid-plot
	// (the carriage stopped wherever axicli was interrupted, so carriageX/Y
	// no longer describe it) and cleared by walk_home or enable_xy, the
	// reference points that give a known zero again. A completed Pass is
	// one too: axicli ends every Pass back at its origin, so it zeroes
	// carriageX/Y and clears positionUnknown (see setCarriageAtHome).
	posMu                sync.Mutex
	carriageX, carriageY float64
	motorsDisabled       bool
	positionUnknown      bool
}

// NewServer constructs a Server with routes registered and ready to serve.
// axicliBin is the program every device call runs (see axicliRunner).
func NewServer(db *sql.DB, files filestore.FileStore, devicePath, axicliBin string, logger *slog.Logger) *Server {
	s := &Server{
		mux:            http.NewServeMux(),
		db:             db,
		files:          files,
		devicePath:     devicePath,
		logger:         logger,
		runAxicli:      axicliRunner(axicliBin),
		templates:      parseTemplates(),
		subscribers:    map[chan jobEvent]struct{}{},
		httpClient:     &http.Client{Timeout: webhookTimeout},
		motorsDisabled: true,
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /sysinfo", s.handleSysinfo)
	s.mux.HandleFunc("POST /heartbeat", s.handleCreateHeartbeat)
	s.mux.HandleFunc("GET /heartbeat", s.handleListHeartbeats)

	s.mux.HandleFunc("GET /device-config", s.handleGetDeviceConfig)
	s.mux.HandleFunc("PUT /device-config", s.handleUpdateDeviceConfig)

	s.mux.HandleFunc("GET /presets", s.handleListPresets)
	s.mux.HandleFunc("POST /presets", s.handleCreatePreset)
	s.mux.HandleFunc("GET /presets/{id}", s.handleGetPreset)
	s.mux.HandleFunc("GET /presets/{id}/edit", s.handleEditPreset)
	s.mux.HandleFunc("PUT /presets/{id}", s.handleUpdatePreset)
	s.mux.HandleFunc("DELETE /presets/{id}", s.handleDeletePreset)

	s.mux.HandleFunc("GET /uploads", s.handleListUploads)
	s.mux.HandleFunc("POST /uploads", s.handleCreateUpload)
	s.mux.HandleFunc("GET /uploads/{id}/print", s.handleUploadPrintPage)
	s.mux.HandleFunc("GET /uploads/{id}/preview", s.handleUploadPreview)
	s.mux.HandleFunc("GET /uploads/{id}/busy-status", s.handleUploadBusyStatus)
	s.mux.HandleFunc("POST /uploads/{id}/jobs", s.handleCreateJobForUpload)
	s.mux.HandleFunc("GET /uploads/{id}/content", s.handleUploadContent)
	s.mux.HandleFunc("GET /uploads/{id}/layers/{number}/content", s.handleUploadLayerContent)
	s.mux.HandleFunc("DELETE /uploads/{id}", s.handleDeleteUpload)

	s.mux.HandleFunc("GET /plot-settings", s.handlePlotSettingsSection)
	s.mux.HandleFunc("GET /plot-settings/preset-selector", s.handlePresetSelector)

	s.mux.HandleFunc("GET /jobs", s.handleListJobs)
	s.mux.HandleFunc("POST /jobs/dry-run", s.handleDryRun)
	s.mux.HandleFunc("GET /jobs/{id}/row", s.handleShowJobRow)
	s.mux.HandleFunc("GET /jobs/{id}/print-status", s.handleShowJobPrintStatus)
	s.mux.HandleFunc("POST /jobs/{id}/retry", s.handleRetryJob)
	s.mux.HandleFunc("POST /jobs/{id}/advance", s.handleAdvanceJob)
	s.mux.HandleFunc("POST /jobs/{id}/pause", s.handlePauseJob)
	s.mux.HandleFunc("POST /jobs/{id}/resume", s.handleResumeJob)
	s.mux.HandleFunc("POST /jobs/{id}/cancel", s.handleCancelJob)

	s.mux.HandleFunc("GET /webhooks", s.handleListWebhooks)
	s.mux.HandleFunc("POST /webhooks", s.handleCreateWebhook)
	s.mux.HandleFunc("DELETE /webhooks/{id}", s.handleDeleteWebhook)

	s.mux.HandleFunc("GET /events", s.handleEvents)

	s.mux.HandleFunc("POST /setup/sysinfo", s.setupHandler(s.setupSysinfo()))
	s.mux.HandleFunc("POST /setup/cycle", s.setupHandler(s.setupCycle()))
	s.mux.HandleFunc("POST /setup/toggle", s.setupHandler(s.setupToggle()))
	s.mux.HandleFunc("POST /setup/align", s.setupHandler(s.setupAlign()))
	s.mux.HandleFunc("POST /setup/disable-xy", s.setupHandler(s.setupDisableXY()))
	s.mux.HandleFunc("POST /setup/enable-xy", s.setupHandler(s.setupEnableXY()))
	s.mux.HandleFunc("POST /setup/walk-home", s.setupHandler(s.setupWalkHome()))
	s.mux.HandleFunc("POST /setup/move", s.handleSetupMove)

	s.mux.Handle("GET /static/", http.StripPrefix("/static/", staticHandler()))
	s.mux.HandleFunc("GET /{$}", s.handleIndex)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/uploads", http.StatusFound)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
