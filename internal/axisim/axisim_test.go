//go:build unix

package axisim_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/srmullen/axicontrol/internal/axisim"
)

// sim is one simulated AxiDraw: a temp state file every call shares.
type sim struct {
	t   *testing.T
	env map[string]string
}

func newSim(t *testing.T) *sim {
	t.Helper()
	return &sim{t: t, env: map[string]string{
		"AXISIM_STATE":   filepath.Join(t.TempDir(), "state.json"),
		"AXISIM_UNIT_MS": "0",
	}}
}

type result struct {
	code int
	out  string // stdout and stderr combined, as axicontrol sees it
}

func (s *sim) run(args ...string) result {
	s.t.Helper()
	var out bytes.Buffer
	code := axisim.Run(context.Background(), args, func(k string) string { return s.env[k] }, &out, &out)
	return result{code: code, out: out.String()}
}

func TestSysinfoReportsSimulatedDevice(t *testing.T) {
	s := newSim(t)

	r := s.run("--mode", "sysinfo")

	assert.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "axisim")
	assert.Contains(t, r.out, "AxiDraw")
}

// simState is the subset of `axisim sim state` the tests read.
type simState struct {
	MotorsOn     bool   `json:"motors_on"`
	Pen          string `json:"pen"`
	TruePosition point  `json:"true_position"`
	Origin       point  `json:"origin"`
	Connected    bool   `json:"connected"`
	Plot         *struct {
		PID        int    `json:"pid"`
		File       string `json:"file"`
		UnitsDone  int    `json:"units_done"`
		UnitsTotal int    `json:"units_total"`
	} `json:"plot"`
	Calls []struct {
		Argv     []string `json:"argv"`
		Start    string   `json:"start"`
		End      string   `json:"end"`
		ExitCode int      `json:"exit_code"`
		Outcome  string   `json:"outcome"`
	} `json:"calls"`
}

type point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (s *sim) state() simState {
	s.t.Helper()
	r := s.run("sim", "state")
	require.Equal(s.t, 0, r.code, r.out)
	var st simState
	require.NoError(s.t, json.Unmarshal([]byte(r.out), &st), r.out)
	return st
}

func TestFreshDeviceState(t *testing.T) {
	s := newSim(t)

	st := s.state()

	assert.False(t, st.MotorsOn)
	assert.Equal(t, "up", st.Pen)
	assert.Equal(t, point{0, 0}, st.TruePosition)
	assert.Equal(t, point{0, 0}, st.Origin)
	assert.True(t, st.Connected)
	assert.Empty(t, st.Calls)
}

func TestMissingStateFileIsCreatedAsFreshDevice(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_STATE"] = filepath.Join(t.TempDir(), "nested", "dir", "state.json")

	require.Equal(t, 0, s.run("--mode", "sysinfo").code)

	data, err := os.ReadFile(s.env["AXISIM_STATE"])
	require.NoError(t, err)
	var st simState
	require.NoError(t, json.Unmarshal(data, &st))
	assert.Equal(t, "up", st.Pen)
	assert.True(t, st.Connected)
	assert.Len(t, st.Calls, 1)
}

func TestDeviceCallsAreLoggedButSimCommandsAreNot(t *testing.T) {
	s := newSim(t)

	s.run("sim", "state")
	s.run("--mode", "sysinfo", "--port", "/dev/axidraw")
	s.run("--mode", "bogus")

	calls := s.state().Calls
	require.Len(t, calls, 2)
	assert.Equal(t, []string{"--mode", "sysinfo", "--port", "/dev/axidraw"}, calls[0].Argv)
	assert.Equal(t, 0, calls[0].ExitCode)
	assert.NotEmpty(t, calls[0].Start)
	assert.NotEmpty(t, calls[0].End)
	assert.Equal(t, []string{"--mode", "bogus"}, calls[1].Argv)
	assert.NotEqual(t, 0, calls[1].ExitCode)
	assert.Contains(t, calls[1].Outcome, "not simulated by axisim")
}

func TestCallLogIsBounded(t *testing.T) {
	s := newSim(t)

	for range 60 {
		s.run("--mode", "sysinfo")
	}
	s.run("--mode", "sysinfo", "--port", "last")

	calls := s.state().Calls
	assert.Len(t, calls, 50)
	assert.Equal(t, []string{"--mode", "sysinfo", "--port", "last"}, calls[len(calls)-1].Argv)
}

func TestSimResetRestoresPowerOnState(t *testing.T) {
	s := newSim(t)
	s.run("--mode", "sysinfo")
	require.NotEmpty(t, s.state().Calls)

	r := s.run("sim", "reset")

	require.Equal(t, 0, r.code, r.out)
	st := s.state()
	assert.Empty(t, st.Calls)
	assert.Equal(t, "up", st.Pen)
	assert.True(t, st.Connected)
}

func TestSysinfoAcceptsTheFlagsAxicontrolEmits(t *testing.T) {
	s := newSim(t)

	// As built by the print page's Check status: sysinfoArgs with
	// axicliOptionArgs (Plot Settings, Device Config) and a --port.
	r := s.run("--mode", "sysinfo",
		"--speed_pendown", "25", "--speed_penup", "75", "--accel", "75",
		"--pen_pos_down", "40", "--pen_pos_up", "60",
		"--pen_rate_lower", "50", "--pen_rate_raise", "75",
		"--pen_delay_down", "0", "--pen_delay_up", "0",
		"--model", "2", "--penlift", "1", "--const_speed",
		"--port", "/dev/axidraw")

	assert.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "/dev/axidraw")
}

func TestDeviceCallOutputStartsWithAxisimLine(t *testing.T) {
	s := newSim(t)

	for _, args := range [][]string{{"--mode", "sysinfo"}, {"--mode", "bogus"}} {
		r := s.run(args...)
		assert.True(t, strings.HasPrefix(r.out, "axisim:"), "output %q", r.out)
	}
}

func TestRejectsWhatIsNotSimulated(t *testing.T) {
	tests := map[string][]string{
		"unknown mode":       {"--mode", "bogus"},
		"unknown flag":       {"--mode", "sysinfo", "--webhook"},
		"unknown short flag": {"--mode", "sysinfo", "-v"},
		"no mode":            {"--port", "/dev/axidraw"},
		"stray positional":   {"--mode", "sysinfo", "extra.svg"},
		"utility mode":       {"--mode", "utility"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			r := newSim(t).run(args...)
			assert.NotEqual(t, 0, r.code)
			assert.Contains(t, r.out, "not simulated by axisim")
		})
	}
}

func TestRejectsBadlyTypedOptionValues(t *testing.T) {
	tests := map[string][]string{
		"non-integer model":   {"--mode", "sysinfo", "--model", "two"},
		"non-integer setting": {"--mode", "sysinfo", "--speed_pendown", "1.5"},
		"missing value":       {"--mode", "sysinfo", "--port"},
		"value on bool flag":  {"--mode", "sysinfo", "--const_speed=yes"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			r := newSim(t).run(args...)
			assert.NotEqual(t, 0, r.code, r.out)
		})
	}
}

func TestUnknownSimCommandFails(t *testing.T) {
	s := newSim(t)

	assert.NotEqual(t, 0, s.run("sim").code)
	assert.NotEqual(t, 0, s.run("sim", "explode").code)
	assert.Empty(t, s.state().Calls)
}

// Concurrent calls each read-modify-write under the lock, so no call's log
// entry is lost.
func TestConcurrentCallsDoNotLoseUpdates(t *testing.T) {
	s := newSim(t)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			var out bytes.Buffer
			axisim.Run(context.Background(), []string{"--mode", "sysinfo"}, func(k string) string { return s.env[k] }, &out, &out)
		})
	}
	wg.Wait()

	assert.Len(t, s.state().Calls, 20)
}
