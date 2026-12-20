//go:build unix

package axisim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// errNotSimulated marks argv that's valid axicli but that axisim doesn't
// simulate; such calls exit non-zero with exitUnsupported.
var errNotSimulated = errors.New("not simulated by axisim")

// notSimulated wraps errNotSimulated with what wasn't simulated.
func notSimulated(format string, a ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, a...), errNotSimulated)
}

// deviceRequest is everything a mode handler gets: the parsed call, the
// state store (handlers lock it via st.update for each change, so a long
// plot can write progress as it goes), and where to write output.
type deviceRequest struct {
	ctx  context.Context
	call call
	st   *store
	env  env
	out  io.Writer
	// failAfter is a fail-next --after N consumed by this plot call, or nil.
	failAfter *pendingFailure
}

// modeHandler simulates one --mode. A returned error fails the call
// (exitFailed, or exitUnsupported for errNotSimulated).
type modeHandler func(req deviceRequest) error

// modes maps each simulated --mode to its handler. A mode missing here is
// rejected as not simulated.
var modes = map[string]modeHandler{
	"sysinfo":   sysinfo,
	"toggle":    toggle,
	"cycle":     cycle,
	"align":     align,
	"manual":    manual,
	modePlot:    plot,
	modeLayers:  plot,
	modeResPlot: resPlot,
}

// deviceCall runs one axicli-style call: parse, dispatch to the mode's
// handler, and log the call in the state. This is the single place every
// device call passes through.
func deviceCall(ctx context.Context, st *store, env env, args []string, stdout, stderr io.Writer) int {
	start := time.Now()
	code, outcome := dispatch(ctx, st, env, args, stdout, stderr)
	if err := st.update(func(s *State) error {
		s.logCall(callRecord{Argv: args, Start: start, End: time.Now(), ExitCode: code, Outcome: outcome})
		return nil
	}); err != nil {
		return fail(stderr, exitFailed, "record call: %v", err)
	}
	return code
}

// dispatch parses args and runs the mode's handler, returning the exit
// code and a short outcome for the call log.
func dispatch(ctx context.Context, st *store, env env, args []string, stdout, stderr io.Writer) (int, string) {
	_, _ = fmt.Fprintln(stdout, banner)
	c, err := parseCall(args)
	if err == nil {
		req := deviceRequest{ctx: ctx, call: c, st: st, env: env, out: stdout}
		// A call that doesn't touch the device (a preview) never reads or
		// changes device state, so it skips every device check below too.
		if !c.touchesDevice() {
			err = preview(req)
		} else if handler, ok := modes[c.mode]; !ok {
			err = notSimulated("--mode %s", c.mode)
		} else if err = claimDevice(st); err == nil {
			if err = guardDevice(&req); err == nil {
				err = handler(req)
			}
		}
	}
	switch {
	case err == nil:
		return exitOK, "ok"
	case errors.Is(err, errNotSimulated):
		return fail(stderr, exitUnsupported, "%v", err), err.Error()
	default:
		return fail(stderr, exitFailed, "%v", err), err.Error()
	}
}

func sysinfo(req deviceRequest) error {
	s, err := req.st.load()
	if err != nil {
		return err
	}
	port := req.call.port
	if port == "" {
		port = "(auto-detected)"
	}
	lines := []string{
		"This is AxiDraw Control (simulated by axisim).",
		"Your AxiDraw has firmware version 3.0.2 (simulated).",
		"Port: " + port,
		"Motors: " + onOff(s.MotorsOn),
		"Pen: " + string(s.Pen),
	}
	_, err = fmt.Fprintln(req.out, strings.Join(lines, "\n"))
	return err
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
