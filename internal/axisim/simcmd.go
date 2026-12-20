package axisim

import (
	"encoding/json"
	"fmt"
	"io"
)

// simCommand handles one "axisim sim <name>" command; args follow the name.
type simCommand func(st *store, args []string, stdout io.Writer) error

// simCommands maps each simulator command name to its handler.
var simCommands = map[string]simCommand{
	"state": simState,
	"reset": simReset,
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
