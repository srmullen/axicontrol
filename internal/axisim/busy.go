package axisim

import (
	"errors"
	"fmt"
	"syscall"
)

// claimDevice is the busy guard every device call passes before its
// handler (previews never reach it; see call.touchesDevice). A running plot whose process is alive
// holds the port, so the call is refused as busy with no state change.
// A running plot whose process is dead (SIGKILL, reboot) is stale: it's
// resolved as interrupted (pen up, True Position left as last written,
// running plot cleared) and the call carries on.
func claimDevice(st *store) error {
	return st.update(func(s *State) error {
		if s.Plot == nil {
			return errSkipWrite
		}
		if processAlive(s.Plot.PID) {
			return fmt.Errorf("port busy: the AxiDraw is in use by a running plot of %s (pid %d)", s.Plot.File, s.Plot.PID)
		}
		s.Pen = PenUp
		s.Plot = nil
		return nil
	})
}

// processAlive reports whether a process with this PID exists.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
