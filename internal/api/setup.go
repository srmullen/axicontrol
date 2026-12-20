package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// setupView is the print page's Setup section (the former Testing page): the
// carriage position axicontrol has tracked in memory since the last home or
// process start (ADR-0004), whether the XY motors are currently known to be
// de-energized, whether the last Pass left the position unknown, plus the
// outcome of whichever Setup action was last triggered.
type setupView struct {
	CarriageX       float64
	CarriageY       float64
	MotorsDisabled  bool
	PositionUnknown bool
	Output          string
	Error           string

	// AdvanceWarnings, set only on a Setup action's response while a
	// layers-mode Job waits for its next layer, refreshes the warnings next
	// to that Job's Advance button out of band: motors and position are
	// exactly what Setup actions change.
	AdvanceWarnings *advanceWarningsView
}

// advanceWarningsView holds the warnings shown next to Advance while a
// layers-mode Job waits between layers. They exist to keep the next layer
// lined up with the ones already plotted: axicli treats wherever the
// carriage is when a run starts as its origin, and re-enabling motors sets a
// new zero wherever the carriage happens to be (ADR-0004). Neither warning
// homes anything — Advance never homes the carriage by itself.
type advanceWarningsView struct {
	// MotorsDisabled: the carriage may be pushed around by hand now, so it
	// has to go back to the home corner by hand before the motors are
	// re-enabled, or the new zero (and the next layer) will be off.
	MotorsDisabled bool
	// PositionUnknown/CarriageX/CarriageY: where the next layer will start
	// from. An unknown position counts as "not at home".
	PositionUnknown bool
	CarriageX       float64
	CarriageY       float64
	OOB             bool
}

// NotAtHome reports whether the next layer would start somewhere other than
// the tracked (0, 0) — including when the position is unknown.
func (v advanceWarningsView) NotAtHome() bool {
	return v.PositionUnknown || v.CarriageX != 0 || v.CarriageY != 0
}

// currentAdvanceWarnings reads the tracked motor/position state into the
// warnings shown next to Advance.
func (s *Server) currentAdvanceWarnings() advanceWarningsView {
	v := s.currentSetupView("", "")
	return advanceWarningsView{
		MotorsDisabled:  v.MotorsDisabled,
		PositionUnknown: v.PositionUnknown,
		CarriageX:       v.CarriageX,
		CarriageY:       v.CarriageY,
	}
}

// motorsDisabledMessage explains why Move/Home were rejected: both assume
// the XY motors are enabled and that the carriage hasn't been moved by hand
// since the last home/enable (ADR-0004) — an assumption disable_xy/align
// break.
const motorsDisabledMessage = `motors are disabled — click "Enable motors" first`

// positionUnknownMessage explains why Move was rejected after a Pass failed
// or was cancelled: Move turns "go to (x, y)" into a relative walk from the
// tracked position (ADR-0004), and that position stopped describing the
// carriage the moment axicli was interrupted mid-plot.
const positionUnknownMessage = `carriage position is unknown after the last Pass failed or was cancelled — click "Home" (or "Enable motors") first`

// modeArgs builds a bare-mode axicli invocation (cycle/toggle/align — the
// "utility" modes that take no file and no manual_cmd), run with opts (see
// axicliOptionArgs).
func modeArgs(mode, devicePath string, opts []string) []string {
	args := append([]string{"--mode", mode}, opts...)
	if devicePath != "" {
		args = append(args, "--port", devicePath)
	}
	return args
}

// manualCmdArgs builds a `--mode manual --manual_cmd <cmd>` invocation, with
// extra (e.g. walk_x/walk_y's --dist value) and then opts (see
// axicliOptionArgs) appended before --port.
func manualCmdArgs(cmd, devicePath string, opts []string, extra ...string) []string {
	args := []string{"--mode", "manual", "--manual_cmd", cmd}
	args = append(args, extra...)
	args = append(args, opts...)
	if devicePath != "" {
		args = append(args, "--port", devicePath)
	}
	return args
}

func (s *Server) currentSetupView(output, errMsg string) setupView {
	s.posMu.Lock()
	x, y := s.carriageX, s.carriageY
	disabled, unknown := s.motorsDisabled, s.positionUnknown
	s.posMu.Unlock()
	return setupView{CarriageX: x, CarriageY: y, MotorsDisabled: disabled, PositionUnknown: unknown, Output: output, Error: errMsg}
}

// renderSetupSection re-renders only the #setup-section fragment with the
// given action outcome layered onto the current tracked position. The Plot
// Settings inputs live in their own block, so a Setup action never resets
// them.
func (s *Server) renderSetupSection(w http.ResponseWriter, output, errMsg string) {
	view := s.currentSetupView(output, errMsg)
	s.printMu.Lock()
	awaiting := s.awaitingNextPass
	s.printMu.Unlock()
	if awaiting {
		warnings := s.currentAdvanceWarnings()
		warnings.OOB = true
		view.AdvanceWarnings = &warnings
	}
	s.renderFragment(w, http.StatusOK, "print_setup", view)
}

// requireMotorsEnabled reports whether Move/Home may proceed. It's checked
// before the device is claimed so a stale-position action never reaches the
// hardware at all while the XY motors are known to be de-energized.
func (s *Server) requireMotorsEnabled(w http.ResponseWriter) bool {
	s.posMu.Lock()
	disabled := s.motorsDisabled
	s.posMu.Unlock()
	if disabled {
		s.renderSetupSection(w, "", motorsDisabledMessage)
		return false
	}
	return true
}

// requirePositionKnown reports whether Move may proceed: its relative walk
// deltas are only meaningful from a tracked position that still describes
// the carriage. Like requireMotorsEnabled it's checked before the device is
// claimed, so a Move from a wrong position never reaches the hardware.
func (s *Server) requirePositionKnown(w http.ResponseWriter) bool {
	s.posMu.Lock()
	unknown := s.positionUnknown
	s.posMu.Unlock()
	if unknown {
		s.renderSetupSection(w, "", positionUnknownMessage)
		return false
	}
	return true
}

// markPositionUnknown records that a Pass failed or was cancelled after
// axicli had started moving the carriage. axicli treats wherever the
// carriage is when a run starts as its origin and only walks back there on
// a clean finish (ADR-0004), so an interrupted run leaves the carriage at
// some point axicontrol can't know. Move stays blocked until walk_home or
// enable_xy gives a known zero again.
func (s *Server) markPositionUnknown() {
	s.posMu.Lock()
	s.positionUnknown = true
	s.posMu.Unlock()
}

// setMotorsDisabled records axicontrol's best-effort view of XY motor power
// state (ADR-0004), shared by align/disable_xy — both de-energize the
// motors the same way.
func (s *Server) setMotorsDisabled(disabled bool) {
	s.posMu.Lock()
	s.motorsDisabled = disabled
	s.posMu.Unlock()
}

// setupOptions reads the Plot Settings the print page submitted with a
// Setup action (including unsaved edits) and combines them with Device
// Config into axicli option arguments, so every Setup action runs with the
// same values a print would. ok is false when it has already written the
// response (an invalid Plot Setting, or a failure loading Device Config).
func (s *Server) setupOptions(w http.ResponseWriter, r *http.Request) (opts []string, ok bool) {
	if err := r.ParseForm(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	settings, err := parsePlotSettingsForm(r)
	if err != nil {
		s.renderSetupSection(w, "", err.Error())
		return nil, false
	}
	device, err := s.loadDeviceConfig(r.Context())
	if err != nil {
		s.logger.Error("load device config failed", "error", err)
		writeError(w, http.StatusInternalServerError, err.Error())
		return nil, false
	}
	return axicliOptionArgs(device, settings), true
}

// runSetupAction claims the device for the duration of a single Setup
// command and shells args through axicli. It holds a Setup claim
// (tryStartSetup/finishSetup) for the whole command rather than merely
// peeking at the device state — exactly one physical AxiDraw exists
// (ADR-0001), so a Setup command and a Pass's own axicli subprocess must
// never run concurrently, not just never be allowed to *start*
// concurrently. A Job waiting for its next layer keeps its claim
// throughout. ok reports whether the caller should go on to do anything
// else (e.g. update tracked position); when false, this has already
// written the HTTP response.
func (s *Server) runSetupAction(w http.ResponseWriter, r *http.Request, args []string) (output string, ok bool) {
	if !s.tryStartSetup() {
		s.renderSetupSection(w, "", deviceBusyMessage)
		return "", false
	}
	defer s.finishSetup()

	out, err := s.runAxicli(r.Context(), args...)
	if err != nil {
		s.logger.Error("axicli setup action failed", "args", args, "error", err, "output", string(out))
		s.renderSetupSection(w, string(out), err.Error())
		return string(out), false
	}
	return string(out), true
}

// handleSetupSimple serves the Setup actions that need nothing beyond
// running one axicli command with the submitted Plot Settings: build makes
// the command from the option arguments, and after (if non-nil) records
// the action's effect on tracked state once axicli succeeds.
func (s *Server) handleSetupSimple(build func(opts []string) []string, after func()) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		opts, ok := s.setupOptions(w, r)
		if !ok {
			return
		}
		out, ok := s.runSetupAction(w, r, build(opts))
		if !ok {
			return
		}
		if after != nil {
			after()
		}
		s.renderSetupSection(w, out, "")
	}
}

func (s *Server) handleSetupSysinfo(w http.ResponseWriter, r *http.Request) {
	s.handleSetupSimple(func(opts []string) []string { return sysinfoArgs(s.devicePath, opts...) }, nil)(w, r)
}

func (s *Server) handleSetupCycle(w http.ResponseWriter, r *http.Request) {
	s.handleSetupSimple(func(opts []string) []string { return modeArgs("cycle", s.devicePath, opts) }, nil)(w, r)
}

func (s *Server) handleSetupToggle(w http.ResponseWriter, r *http.Request) {
	s.handleSetupSimple(func(opts []string) []string { return modeArgs("toggle", s.devicePath, opts) }, nil)(w, r)
}

// handleSetupAlign raises the pen and de-energizes the XY motors (the same
// motors-off state disable_xy produces), so a successful align must leave
// Move/Home guarded exactly like an explicit Disable would.
func (s *Server) handleSetupAlign(w http.ResponseWriter, r *http.Request) {
	s.handleSetupSimple(
		func(opts []string) []string { return modeArgs("align", s.devicePath, opts) },
		func() { s.setMotorsDisabled(true) },
	)(w, r)
}

// handleSetupDisableXY de-energizes the XY motors so the carriage can be
// moved by hand (e.g. prior to loading a pen). It doesn't change tracked
// position itself, but everything tracked position assumed becomes stale
// the moment the carriage is moved by hand — see requireMotorsEnabled.
func (s *Server) handleSetupDisableXY(w http.ResponseWriter, r *http.Request) {
	s.handleSetupSimple(
		func(opts []string) []string { return manualCmdArgs("disable_xy", s.devicePath, opts) },
		func() { s.setMotorsDisabled(true) },
	)(w, r)
}

// handleSetupEnableXY re-energizes the XY motors. Per ADR-0004, "motors
// enabled" is a reference point the hardware gives just like walk_home, so a
// successful enable zeroes tracked position the same way.
func (s *Server) handleSetupEnableXY(w http.ResponseWriter, r *http.Request) {
	s.handleSetupSimple(
		func(opts []string) []string { return manualCmdArgs("enable_xy", s.devicePath, opts) },
		func() { s.setCarriageAtHome(true) },
	)(w, r)
}

// handleSetupWalkHome walks the carriage back to wherever the motors were
// last enabled and, on success, zeros axicontrol's own tracked position to
// match — the one reliable reference point the hardware gives (ADR-0004).
func (s *Server) handleSetupWalkHome(w http.ResponseWriter, r *http.Request) {
	if !s.requireMotorsEnabled(w) {
		return
	}
	s.handleSetupSimple(
		func(opts []string) []string { return manualCmdArgs("walk_home", s.devicePath, opts) },
		func() { s.setCarriageAtHome(false) },
	)(w, r)
}

// formatDist formats a --dist value the way axicli expects: a plain decimal,
// not Go's default %v float formatting (which can emit scientific notation
// for some magnitudes).
func formatDist(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// handleSetupMove translates a "go to (x, y)" request into the relative
// walk_x/walk_y deltas needed from axicontrol's own tracked position
// (ADR-0004) — the AxiDraw itself has no absolute-position concept. Each
// axis only moves (and only updates tracked position) if its delta is
// nonzero, and a failure on either axis stops before touching the other so
// tracked position never claims a move that didn't actually happen. The
// device is claimed for the whole two-axis sequence (see runSetupAction),
// not per axis, so a Job can't interleave a Pass between the walk_x and
// walk_y calls.
func (s *Server) handleSetupMove(w http.ResponseWriter, r *http.Request) {
	if !s.requireMotorsEnabled(w) || !s.requirePositionKnown(w) {
		return
	}

	opts, ok := s.setupOptions(w, r)
	if !ok {
		return
	}

	x, err := strconv.ParseFloat(r.FormValue("x"), 64)
	if err != nil {
		s.renderSetupSection(w, "", "x must be a number")
		return
	}
	y, err := strconv.ParseFloat(r.FormValue("y"), 64)
	if err != nil {
		s.renderSetupSection(w, "", "y must be a number")
		return
	}

	if !s.tryStartSetup() {
		s.renderSetupSection(w, "", deviceBusyMessage)
		return
	}
	defer s.finishSetup()

	s.posMu.Lock()
	deltaX := x - s.carriageX
	deltaY := y - s.carriageY
	s.posMu.Unlock()

	var output strings.Builder

	if deltaX != 0 {
		out, err := s.runAxicli(r.Context(), manualCmdArgs("walk_x", s.devicePath, opts, "--dist", formatDist(deltaX))...)
		output.Write(out)
		if err != nil {
			s.logger.Error("axicli walk_x failed", "error", err, "output", string(out))
			s.renderSetupSection(w, output.String(), fmt.Sprintf("move failed: %v", err))
			return
		}
		s.posMu.Lock()
		s.carriageX = x
		s.posMu.Unlock()
	}

	if deltaY != 0 {
		out, err := s.runAxicli(r.Context(), manualCmdArgs("walk_y", s.devicePath, opts, "--dist", formatDist(deltaY))...)
		output.Write(out)
		if err != nil {
			s.logger.Error("axicli walk_y failed", "error", err, "output", string(out))
			s.renderSetupSection(w, output.String(), fmt.Sprintf("move failed: %v", err))
			return
		}
		s.posMu.Lock()
		s.carriageY = y
		s.posMu.Unlock()
	}

	s.renderSetupSection(w, output.String(), "")
}

// setCarriageAtHome records that the carriage is at a known zero again —
// one of the reference points the hardware gives (ADR-0004): walk_home,
// enable_xy, or a completed Pass. The tracked position becomes (0, 0) and
// is no longer unknown. motorsEnabled additionally records that the XY
// motors are known to be energized (enable_xy, a completed Pass); walk_home
// leaves the recorded motor state alone.
func (s *Server) setCarriageAtHome(motorsEnabled bool) {
	s.posMu.Lock()
	s.carriageX, s.carriageY = 0, 0
	s.positionUnknown = false
	if motorsEnabled {
		s.motorsDisabled = false
	}
	s.posMu.Unlock()
}

// markCarriageHome records that a Pass completed. axicli finishes every
// Pass by walking the carriage back to the origin it started from (ADR-0004:
// where the motors were last enabled/homed), so the tracked position is
// (0, 0) again regardless of where the operator jogged it beforehand — and
// known again even if an earlier Pass had left it unknown (a retried Pass
// that completes ends at that same origin). Plotting also energizes the XY
// motors and leaves them on, so the motors are known to be enabled
// afterwards — which is what lets a layers-mode Job Advance without an
// extra "Enable motors" click (see handleAdvanceJob).
func (s *Server) markCarriageHome() {
	s.setCarriageAtHome(true)
}
