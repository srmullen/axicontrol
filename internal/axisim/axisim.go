// Package axisim simulates an AxiDraw behind an axicli-compatible command
// line, so axicontrol can run end to end without hardware (see Axisim in
// CONTEXT.md). Run is the whole program: cmd/axisim only wires the process
// into it.
//
// Every invocation is one of two kinds:
//   - a device call: axicli-style argv (e.g. --mode sysinfo), parsed by
//     parseCall, dispatched by deviceCall to a handler in modes, and
//     recorded in the state's call log;
//   - a simulator command: argv starting with "sim", handled by
//     runSimCommand and never logged as a device call.
//
// Device state persists between invocations in a JSON state file (see
// store), as it would on a powered device.
package axisim

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Exit codes. Only zero versus non-zero matters to axicontrol.
const (
	exitOK          = 0
	exitFailed      = 1
	exitUnsupported = 2
)

// banner starts every device call's output, so it's always clear the
// result came from the simulator rather than real hardware.
const banner = "axisim: simulated AxiDraw (no hardware attached)"

// Run executes one axisim invocation and returns its exit code. getenv
// reads the environment (AXISIM_STATE, AXISIM_UNIT_MS); ctx is cancelled
// on SIGINT.
func Run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	env := envFrom(getenv)
	st := &store{path: env.statePath}
	if len(args) > 0 && args[0] == "sim" {
		return runSimCommand(st, args[1:], stdout, stderr)
	}
	return deviceCall(ctx, st, env, args, stdout, stderr)
}

// env is axisim's environment-derived configuration.
type env struct {
	statePath string
}

func envFrom(getenv func(string) string) env {
	path := getenv("AXISIM_STATE")
	if path == "" {
		path = filepath.Join(os.TempDir(), "axisim", "state.json")
	}
	return env{statePath: path}
}

// fail reports err on stderr and returns code.
func fail(stderr io.Writer, code int, format string, a ...any) int {
	_, _ = fmt.Fprintf(stderr, "axisim: "+format+"\n", a...)
	return code
}
