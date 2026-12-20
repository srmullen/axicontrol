//go:build unix

package axisim

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// Failure injection: `sim disconnect`/`reconnect` and `sim fail-next`
// make the simulated device misbehave. guardDevice applies them to each
// device call before its handler runs.

// errNotFound is how a call fails while the device is disconnected.
var errNotFound = errors.New("failed to connect to AxiDraw: AxiDraw not found (axisim: device disconnected)")

// defaultFailMessage is a fail-next's message when none was given.
const defaultFailMessage = "simulated device failure (axisim sim fail-next)"

// pendingFailure is a fail-next waiting for the next device call.
type pendingFailure struct {
	Message string `json:"message"`
	// After, when set, lets a plot draw this many units before failing.
	After *int `json:"after,omitempty"`
}

// guardDevice is checked by dispatch before a call that touches the
// device. It fails the call while disconnected, and otherwise consumes a
// pending fail-next: a plot (plot, layers or res_plot) given --after N
// gets it as req.failAfter, any other call fails at once. Previews never reach it (see
// call.touchesDevice).
func guardDevice(req *deviceRequest) error {
	var connected bool
	var pending *pendingFailure
	if err := req.st.update(func(s *State) error {
		connected = s.Connected
		if !connected || s.FailNext == nil {
			return errSkipWrite
		}
		pending, s.FailNext = s.FailNext, nil
		return nil
	}); err != nil {
		return err
	}
	switch {
	case !connected:
		if req.call.mode == "sysinfo" {
			_, _ = fmt.Fprintln(req.out, "AxiDraw: not connected")
		}
		return errNotFound
	case pending == nil:
		return nil
	case pending.After != nil && req.call.plots():
		req.failAfter = pending
		return nil
	default:
		return errors.New(pending.Message)
	}
}

// simFailNext arms a failure for the next device call.
func simFailNext(st *store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("fail-next", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	msg := fs.String("message", defaultFailMessage, "the failure's message")
	after := fs.Int("after", 0, "units a plot draws before failing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := noArgs(fs.Args()); err != nil {
		return err
	}
	f := &pendingFailure{Message: *msg}
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "after" {
			f.After = after
		}
	})
	// At least one unit, so the plot leaves True Position away from the
	// Origin.
	if f.After != nil && *f.After < 1 {
		return errors.New("--after must be at least 1")
	}
	if err := st.update(func(s *State) error {
		s.FailNext = f
		return nil
	}); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, "axisim: the next device call will fail")
	return err
}

func simDisconnect(st *store, args []string, stdout io.Writer) error {
	return setConnected(st, args, stdout, false, "axisim: device disconnected")
}

func simReconnect(st *store, args []string, stdout io.Writer) error {
	return setConnected(st, args, stdout, true, "axisim: device reconnected")
}

func setConnected(st *store, args []string, stdout io.Writer, connected bool, msg string) error {
	if err := noArgs(args); err != nil {
		return err
	}
	if err := st.update(func(s *State) error {
		s.Connected = connected
		return nil
	}); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, msg)
	return err
}
