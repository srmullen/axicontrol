//go:build unix

package axisim

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
)

// simCommand handles one "axisim sim <name>" command; args follow the name.
type simCommand func(st *store, args []string, stdout io.Writer) error

// simCommands maps each simulator command name to its handler.
var simCommands = map[string]simCommand{
	"state":      simState,
	"reset":      simReset,
	"hand-move":  simHandMove,
	"disconnect": simDisconnect,
	"reconnect":  simReconnect,
	"fail-next":  simFailNext,
}

// runSimCommand runs a simulator command (argv after "sim"). These control
// and inspect the simulator itself, so they aren't logged as device calls.
func runSimCommand(st *store, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return fail(stderr, exitUnsupported, "sim: missing command")
	}
	cmd, ok := simCommands[args[0]]
	if !ok {
		return fail(stderr, exitUnsupported, "sim %s: unknown simulator command", args[0])
	}
	if err := cmd(st, args[1:], stdout); err != nil {
		return fail(stderr, exitFailed, "sim %s: %v", args[0], err)
	}
	return exitOK
}

func noArgs(args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("unexpected arguments %q", args)
	}
	return nil
}

// simState prints the full state as JSON.
func simState(st *store, args []string, stdout io.Writer) error {
	if err := noArgs(args); err != nil {
		return err
	}
	s, err := st.load()
	if err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}

// simReset returns the device to its power-on state, clearing the call log.
func simReset(st *store, args []string, stdout io.Writer) error {
	if err := noArgs(args); err != nil {
		return err
	}
	if err := st.update(func(s *State) error {
		*s = powerOnState()
		return nil
	}); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, "axisim: device reset to power-on state")
	return err
}

// simHandMove pushes the carriage by hand: --dx and --dy (mm) are added to
// the True Position and the Origin is left alone, so Tracked Position and
// True Position diverge. The motors hold the carriage, so it's refused
// while they're on.
func simHandMove(st *store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("hand-move", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dx := fs.Float64("dx", 0, "mm to add to the True Position's x")
	dy := fs.Float64("dy", 0, "mm to add to the True Position's y")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := noArgs(fs.Args()); err != nil {
		return err
	}
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if !seen["dx"] || !seen["dy"] {
		return errors.New("usage: sim hand-move --dx MM --dy MM")
	}
	var pos Point
	if err := st.update(func(s *State) error {
		if s.MotorsOn {
			return errors.New("refused: the motors are on and hold the carriage; disable them first")
		}
		s.TruePosition.X += *dx
		s.TruePosition.Y += *dy
		pos = s.TruePosition
		return nil
	}); err != nil {
		return err
	}
	_, err := fmt.Fprintf(stdout, "axisim: carriage pushed by hand to (%g, %g) mm\n", pos.X, pos.Y)
	return err
}
