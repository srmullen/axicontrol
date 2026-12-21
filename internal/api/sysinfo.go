package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
)

type sysinfoResponse struct {
	Output string `json:"output"`
}

// sysinfoArgs builds the axicli invocation for a sysinfo query, shared with
// the print page's Setup "Check status" button (see setupSysinfo) so
// both query the device the same way; Setup also passes its Plot Settings
// option arguments as opts.
func sysinfoArgs(devicePath string, opts ...string) []string {
	args := append([]string{"--mode", "sysinfo"}, opts...)
	if devicePath != "" {
		args = append(args, "--port", devicePath)
	}
	return args
}

func (s *Server) handleSysinfo(w http.ResponseWriter, r *http.Request) {
	out, err := s.runAxicli(r.Context(), sysinfoArgs(s.devicePath)...)
	if err != nil {
		s.logger.Error("axicli sysinfo failed", "error", err, "output", string(out))
		writeError(w, http.StatusBadGateway, fmt.Sprintf("axicli sysinfo: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, sysinfoResponse{Output: string(out)})
}

// axicliRunner returns the production implementation of Server.runAxicli,
// running bin (axicli, or a stand-in such as axisim) via runAxicliCmd;
// tests substitute a fake.
func axicliRunner(bin string) func(ctx context.Context, args ...string) ([]byte, error) {
	return func(ctx context.Context, args ...string) ([]byte, error) {
		return runAxicliCmd(ctx, bin, args...)
	}
}

// runAxicliCmd shells out to bin, the configured axicli program. ctx
// cancellation sends SIGINT rather than the exec package's default
// SIGKILL, and (WaitDelay left unset) waits indefinitely for axicli to
// exit on its own rather than forcing it — pausing a plot means finishing
// the current line segment and writing a checkpoint before exiting, not an
// instant kill.
func runAxicliCmd(ctx context.Context, bin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Cancel = func() error {
		return cmd.Process.Signal(os.Interrupt)
	}
	return cmd.CombinedOutput()
}
