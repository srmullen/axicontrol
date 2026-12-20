package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// plotSettings is the complete set of plot-affecting values a Pass runs with
// (CONTEXT.md's Plot Settings). It is always fully filled in: there is no
// notion of a partial set, and Device Config (model, penlift) is not part
// of it. A Preset is a named, saved plotSettings; a Pass records a snapshot
// of the plotSettings it actually ran with (ADR-0018).
type plotSettings struct {
	SpeedPendown int
	SpeedPenup   int
	Accel        int
	PenPosDown   int
	PenPosUp     int
	PenRateLower int
	PenRateRaise int
	PenDelayDown int
	PenDelayUp   int
	ConstSpeed   bool
}

// defaultPlotSettings is the single source of the built-in default values:
// what the print page starts from and what a new Preset's form starts from.
func defaultPlotSettings() plotSettings {
	return plotSettings{
		SpeedPendown: 25,
		SpeedPenup:   75,
		Accel:        75,
		PenPosDown:   40,
		PenPosUp:     60,
		PenRateLower: 50,
		PenRateRaise: 50,
	}
}

// plotSettingsIntField describes one integer Plot Settings field: its form
// field name (which is also its axicli option name, without the leading
// "--"), its human label, and where it lives in a plotSettings.
type plotSettingsIntField struct {
	Name  string
	Label string
	ptr   func(*plotSettings) *int
}

// plotSettingsIntFields lists the integer fields in the order they're shown
// on the page and passed to axicli.
var plotSettingsIntFields = []plotSettingsIntField{
	{"speed_pendown", "Pen-down speed", func(p *plotSettings) *int { return &p.SpeedPendown }},
	{"speed_penup", "Pen-up speed", func(p *plotSettings) *int { return &p.SpeedPenup }},
	{"accel", "Acceleration", func(p *plotSettings) *int { return &p.Accel }},
	{"pen_pos_down", "Pen down position", func(p *plotSettings) *int { return &p.PenPosDown }},
	{"pen_pos_up", "Pen up position", func(p *plotSettings) *int { return &p.PenPosUp }},
	{"pen_rate_lower", "Pen lower rate", func(p *plotSettings) *int { return &p.PenRateLower }},
	{"pen_rate_raise", "Pen raise rate", func(p *plotSettings) *int { return &p.PenRateRaise }},
	{"pen_delay_down", "Pen down delay", func(p *plotSettings) *int { return &p.PenDelayDown }},
	{"pen_delay_up", "Pen up delay", func(p *plotSettings) *int { return &p.PenDelayUp }},
}

const constSpeedLabel = "Constant speed"

// plotSettingsColumns lists the database columns that hold a Plot Settings
// snapshot, in plotSettingsIntFields order then const_speed — each integer
// field's column shares its form name. prefix qualifies every column (e.g.
// "p." for an aliased table).
func plotSettingsColumns(prefix string) []string {
	cols := make([]string, 0, len(plotSettingsIntFields)+1)
	for _, f := range plotSettingsIntFields {
		cols = append(cols, prefix+f.Name)
	}
	return append(cols, prefix+"const_speed")
}

// columnValues returns p's values in plotSettingsColumns order, for an
// INSERT or UPDATE.
func (p plotSettings) columnValues() []any {
	vals := make([]any, 0, len(plotSettingsIntFields)+1)
	for _, f := range plotSettingsIntFields {
		vals = append(vals, *f.ptr(&p))
	}
	return append(vals, p.ConstSpeed)
}

// scanDest returns Scan destinations into p, in plotSettingsColumns order.
func (p *plotSettings) scanDest() []any {
	dest := make([]any, 0, len(plotSettingsIntFields)+1)
	for _, f := range plotSettingsIntFields {
		dest = append(dest, f.ptr(p))
	}
	return append(dest, &p.ConstSpeed)
}

// plotSettingsFieldView is one integer field's rendering data.
type plotSettingsFieldView struct {
	Name  string
	Label string
	Value int
}

// Fields lists p's integer fields with their labels and values, for
// templates that render Plot Settings as inputs or as a recorded summary.
func (p plotSettings) Fields() []plotSettingsFieldView {
	views := make([]plotSettingsFieldView, len(plotSettingsIntFields))
	for i, f := range plotSettingsIntFields {
		views[i] = plotSettingsFieldView{Name: f.Name, Label: f.Label, Value: *f.ptr(&p)}
	}
	return views
}

// parsePlotSettingsForm reads a complete plotSettings out of an
// already-parsed request form. Every field is required: an integer field
// must be a whole number, and const_speed must be "true" or "false". Every
// invalid field is reported, joined into one error.
func parsePlotSettingsForm(r *http.Request) (plotSettings, error) {
	p, errs := parsePlotSettingsInts(r)
	switch r.FormValue("const_speed") {
	case "true":
		p.ConstSpeed = true
	case "false":
		p.ConstSpeed = false
	case "":
		errs = append(errs, constSpeedLabel+" is required")
	default:
		errs = append(errs, constSpeedLabel+" must be on or off")
	}
	if len(errs) > 0 {
		return p, errors.New(strings.Join(errs, "; "))
	}
	return p, nil
}

// parsePlotSettingsInts parses every integer Plot Settings field, returning
// as much as parsed plus one message per missing or invalid field. Shared
// by parsePlotSettingsForm and the Preset form (whose const_speed is a
// checkbox rather than a required on/off choice).
func parsePlotSettingsInts(r *http.Request) (plotSettings, []string) {
	var p plotSettings
	var errs []string
	for _, f := range plotSettingsIntFields {
		raw := strings.TrimSpace(r.FormValue(f.Name))
		if raw == "" {
			errs = append(errs, f.Label+" is required")
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			errs = append(errs, f.Label+" must be a whole number")
			continue
		}
		*f.ptr(&p) = n
	}
	return p, errs
}

// axicliOptionArgs combines Device Config and Plot Settings into axicli
// option arguments. Every axicli call that touches the device builds its
// options with this, so all of them run with the same values.
func axicliOptionArgs(device deviceConfigView, p plotSettings) []string {
	args := make([]string, 0, 2*len(plotSettingsIntFields)+5)
	for _, f := range plotSettingsIntFields {
		args = append(args, "--"+f.Name, strconv.Itoa(*f.ptr(&p)))
	}
	args = append(args,
		"--model", strconv.Itoa(device.Model),
		"--penlift", strconv.Itoa(device.Penlift),
	)
	if p.ConstSpeed {
		args = append(args, "--const_speed")
	}
	return args
}

// plotSettingsSource records where a Pass's Plot Settings came from: the
// name of the Preset they were based on (nil when none was chosen), and
// whether they were changed from that Preset's values.
type plotSettingsSource struct {
	PresetName *string
	Modified   bool
}

// Label describes the source for display: "based on <Preset>", with
// " (modified)" when it applies, or "custom settings" without a Preset.
func (s plotSettingsSource) Label() string {
	if s.PresetName == nil {
		return "custom settings"
	}
	label := "based on " + *s.PresetName
	if s.Modified {
		label += " (modified)"
	}
	return label
}

// plotSettingsSourceFromForm works out where submitted Plot Settings came
// from: the Preset named by the form's optional preset_id (blank means none
// was chosen), and whether settings differ from that Preset's saved values.
// Returns a user-facing message, not an error, for an unknown Preset.
func (s *Server) plotSettingsSourceFromForm(ctx context.Context, r *http.Request, settings plotSettings) (source plotSettingsSource, userErr string, err error) {
	raw := r.FormValue("preset_id")
	if raw == "" {
		return plotSettingsSource{}, "", nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return plotSettingsSource{}, "selected preset not found", nil
	}
	preset, err := s.loadPreset(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return plotSettingsSource{}, "selected preset not found", nil
	}
	if err != nil {
		return plotSettingsSource{}, "", err
	}
	return plotSettingsSource{PresetName: &preset.Name, Modified: preset.plotSettings != settings}, "", nil
}

// submittedPlotSettings reads the Plot Settings a Job action (create,
// retry, advance) submitted, plus where they came from — the snapshot the
// Pass will record (ADR-0018). userErr is a user-facing message (an
// invalid Plot Setting or an unknown Preset); err is an internal failure.
func (s *Server) submittedPlotSettings(r *http.Request) (settings plotSettings, source plotSettingsSource, userErr string, err error) {
	settings, parseErr := parsePlotSettingsForm(r)
	if parseErr != nil {
		return plotSettings{}, plotSettingsSource{}, parseErr.Error(), nil
	}
	source, userErr, err = s.plotSettingsSourceFromForm(r.Context(), r, settings)
	if err != nil || userErr != "" {
		return plotSettings{}, plotSettingsSource{}, userErr, err
	}
	return settings, source, "", nil
}

// plotSettingsSectionView is what the print page's Plot Settings section
// (print_plot_settings) renders: the Presets to choose from, the chosen
// Preset (zero when none), whether the inputs differ from it, and the
// values the inputs hold. printPageView embeds it so the full page and the
// section's own re-render share one shape.
type plotSettingsSectionView struct {
	Presets        []presetView
	PresetID       int64
	PresetModified bool
	PlotSettings   plotSettings
}

// handlePlotSettingsSection re-renders the print page's Plot Settings
// section after the Preset selector changes. The request carries every
// value on the page. Choosing a Preset fills every input with that Preset's
// saved values (they are only ever read from the server, never stored
// client-side); choosing "none" keeps the submitted values as they are.
// When the submitted values can't be parsed there is nothing sensible to
// re-render them from, so it answers 204 and htmx leaves the section alone.
func (s *Server) handlePlotSettingsSection(w http.ResponseWriter, r *http.Request) {
	view, ok := s.loadPlotSettingsSectionView(w, r)
	if !ok {
		return
	}
	if view.PresetID != 0 {
		preset, err := s.loadPreset(r.Context(), view.PresetID)
		if err != nil {
			s.logger.Error("load preset failed", "error", err)
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		view.PlotSettings = preset.plotSettings
		view.PresetModified = false
	} else {
		settings, err := parsePlotSettingsForm(r)
		if err != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		view.PlotSettings = settings
	}
	s.renderFragment(w, http.StatusOK, "print_plot_settings", printPageView{plotSettingsSectionView: view})
}

// handlePresetSelector re-renders only the Preset selector after a Plot
// Settings input changes, so it can show the chosen Preset as "(modified)"
// once the inputs no longer match its saved values. Only the selector is
// swapped, so the inputs (and the operator's focus) are never reset.
func (s *Server) handlePresetSelector(w http.ResponseWriter, r *http.Request) {
	view, ok := s.loadPlotSettingsSectionView(w, r)
	if !ok {
		return
	}
	s.renderFragment(w, http.StatusOK, "print_preset_selector", printPageView{plotSettingsSectionView: view})
}

// loadPlotSettingsSectionView reads the Plot Settings section's state out
// of the request: the Presets, the chosen Preset (an unknown or blank
// preset_id means none), and whether the submitted values differ from the
// chosen Preset's (values that don't parse count as differing). On failure
// it has already written the error response.
func (s *Server) loadPlotSettingsSectionView(w http.ResponseWriter, r *http.Request) (plotSettingsSectionView, bool) {
	if err := r.ParseForm(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return plotSettingsSectionView{}, false
	}
	presets, err := s.loadPresets(r)
	if err != nil {
		s.logger.Error("load presets failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return plotSettingsSectionView{}, false
	}
	view := plotSettingsSectionView{Presets: presets}
	id, _ := strconv.ParseInt(r.FormValue("preset_id"), 10, 64)
	for _, p := range presets {
		if p.ID == id {
			view.PresetID = id
			settings, err := parsePlotSettingsForm(r)
			view.PresetModified = err != nil || settings != p.plotSettings
		}
	}
	return view, true
}
