//go:build unix

package axisim_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// startSlowPlot starts a plot that takes a while, waits until it's
// recorded as running, and returns a channel with its result.
func startSlowPlot(t *testing.T, s *sim) <-chan result {
	t.Helper()
	s.env["AXISIM_UNIT_MS"] = "100"
	src := writeSVG(t, layeredSVG)
	done := make(chan result, 1)
	go func() { done <- s.run(src, "--mode", "plot", "-o", filepath.Join(t.TempDir(), "ckpt.svg")) }()
	require.Eventually(t, func() bool {
		st := s.state()
		return st.Plot != nil && st.Plot.UnitsDone >= 1
	}, 5*time.Second, 5*time.Millisecond)
	return done
}

func TestDeviceCallsAreRefusedAsBusyDuringARunningPlot(t *testing.T) {
	calls := map[string][]string{
		"sysinfo": {"--mode", "sysinfo"},
		"toggle":  {"--mode", "toggle"},
		"walk":    manual("walk_x", "--dist", "5"),
		"disable": manual("disable_xy"),
		"plot":    {writeSVG(t, layeredSVG), "--mode", "plot"},
	}
	for name, args := range calls {
		t.Run(name, func(t *testing.T) {
			s := newSim(t)
			done := startSlowPlot(t, s)
			before := s.state()

			r := s.run(args...)

			assert.NotEqual(t, 0, r.code, r.out)
			assert.Contains(t, r.out, "busy")
			after := s.state()
			assert.Equal(t, before.MotorsOn, after.MotorsOn)
			assert.Equal(t, before.Origin, after.Origin)
			assert.NotNil(t, after.Plot, "the running plot carries on")
			require.Equal(t, 0, (<-done).code)
		})
	}
}

func TestSimStateWorksDuringARunningPlot(t *testing.T) {
	s := newSim(t)
	done := startSlowPlot(t, s)

	r := s.run("sim", "state")

	assert.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, `"plot": {`)
	require.Equal(t, 0, (<-done).code)
}

// deadPID returns the PID of a process that has exited.
func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	require.NoError(t, cmd.Run())
	return cmd.Process.Pid
}

func TestStalePlotIsResolvedAsInterruptedByTheNextDeviceCall(t *testing.T) {
	s := newSim(t)
	stale := map[string]any{
		"motors_on":     true,
		"pen":           "down",
		"true_position": point{57, 31},
		"origin":        point{10, 0},
		"connected":     true,
		"plot":          map[string]any{"pid": deadPID(t), "file": "gone.svg", "units_done": 2, "units_total": 5},
		"calls":         []any{},
	}
	data, err := json.Marshal(stale)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(s.env["AXISIM_STATE"], data, 0o644))

	r := s.run("--mode", "sysinfo")

	assert.Equal(t, 0, r.code, r.out)
	st := s.state()
	assert.Nil(t, st.Plot)
	assert.Equal(t, "up", st.Pen)
	assert.Equal(t, point{57, 31}, st.TruePosition, "True Position stays where the dead plot left it")
	assert.Equal(t, point{10, 0}, st.Origin)
	assert.True(t, st.MotorsOn)
}

func TestSimResetDuringARunningPlotAbortsThePlot(t *testing.T) {
	s := newSim(t)
	done := startSlowPlot(t, s)

	s.ok("sim", "reset")

	r := <-done
	assert.NotEqual(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "aborted")
	st := s.state()
	assert.Nil(t, st.Plot)
	assert.False(t, st.MotorsOn, "the reset state is left alone")
	assert.Equal(t, "up", st.Pen)
	assert.Equal(t, point{}, st.TruePosition)
}
