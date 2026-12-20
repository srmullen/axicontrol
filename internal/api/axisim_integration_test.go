package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// These tests drive axicontrol's real subprocess path (runAxicliCmd, with
// no fake runAxicli) against a built axisim binary: argument building, a
// real SIGINT on pause and cancel, and exit codes as axicontrol reads
// them. Each checks axicontrol's side through its HTTP API and the
// simulated device's side through `axisim sim state`.

// axisimUnitMS is how long each plotted unit takes, small enough that a
// Pass of manyUnitsSVG takes well under a second but long enough to pause,
// cancel or call into the device while it runs.
const axisimUnitMS = "15"

// manyUnitsSVG has 40 drawables, so a Pass of it is 40 axisim units.
var manyUnitsSVG = func() string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">`)
	for i := range 40 {
		fmt.Fprintf(&b, `<line x1="%d" y1="0" x2="%d" y2="100"/>`, i, i)
	}
	b.WriteString(`</svg>`)
	return b.String()
}()

// axisimDevice is one simulated AxiDraw: the built binary and the state
// file every call (axicontrol's and the test's) shares via AXISIM_STATE.
type axisimDevice struct {
	t   *testing.T
	bin string
}

// buildAxisim builds cmd/axisim into a temp dir, skipping the test if the
// build fails for environmental reasons (no go toolchain on PATH, etc.).
func buildAxisim(t *testing.T) string {
	t.Helper()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("axisim integration: no go toolchain on PATH: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "axisim")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command(goBin, "build", "-o", bin, "github.com/srmullen/axicontrol/cmd/axisim")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("axisim integration: building axisim failed: %v\n%s", err, out)
	}
	return bin
}

// newAxisimServer returns an axicontrol Server whose every device call runs
// the real axisim binary, and the simulated device behind it, starting
// from power-on with its own state file.
func newAxisimServer(t *testing.T, bin string) (*Server, *axisimDevice) {
	t.Helper()
	t.Setenv("AXISIM_STATE", filepath.Join(t.TempDir(), "axisim-state.json"))
	t.Setenv("AXISIM_UNIT_MS", axisimUnitMS)
	s := newTestServer(t)
	s.runAxicli = axicliRunner(bin)
	return s, &axisimDevice{t: t, bin: bin}
}

// run invokes axisim directly with args, returning its combined output and
// exit code.
func (d *axisimDevice) run(args ...string) (string, int) {
	d.t.Helper()
	var out bytes.Buffer
	cmd := exec.Command(d.bin, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			d.t.Fatalf("run axisim %v: %v", args, err)
		}
	}
	return out.String(), cmd.ProcessState.ExitCode()
}

// sim runs a simulator command, which must succeed.
func (d *axisimDevice) sim(args ...string) {
	d.t.Helper()
	out, code := d.run(append([]string{"sim"}, args...)...)
	require.Equal(d.t, 0, code, "axisim sim %v: %s", args, out)
}

type axisimPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// axisimState is the part of `axisim sim state` these tests read.
type axisimState struct {
	MotorsOn     bool        `json:"motors_on"`
	Pen          string      `json:"pen"`
	TruePosition axisimPoint `json:"true_position"`
	Origin       axisimPoint `json:"origin"`
	Connected    bool        `json:"connected"`
	Plot         *struct {
		UnitsDone  int `json:"units_done"`
		UnitsTotal int `json:"units_total"`
	} `json:"plot"`
}

// state reads the device's state through `axisim sim state`.
func (d *axisimDevice) state() axisimState {
	d.t.Helper()
	out, code := d.run("sim", "state")
	require.Equal(d.t, 0, code, "axisim sim state: %s", out)
	var st axisimState
	require.NoError(d.t, json.Unmarshal([]byte(out), &st), "axisim sim state: %s", out)
	return st
}

// waitForUnitsDone waits until the running plot has drawn at least n
// units, so the carriage is somewhere away from its Origin.
func (d *axisimDevice) waitForUnitsDone(n int) {
	d.t.Helper()
	require.Eventually(d.t, func() bool {
		p := d.state().Plot
		return p != nil && p.UnitsDone >= n
	}, 5*time.Second, 5*time.Millisecond, "axisim plot never reached %d units", n)
}

// waitForJob waits until the Job's row shows status.
func waitForJob(t *testing.T, s *Server, jobID int64, status string) {
	t.Helper()
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), status)
	}, 5*time.Second, 10*time.Millisecond, "job %d never became %q: %s", jobID, status, jobRow(t, s, jobID))
}

// onlyPassStatus returns the status of a whole-mode Job's single Pass.
func onlyPassStatus(t *testing.T, s *Server, jobID int64) string {
	t.Helper()
	var status string
	require.NoError(t, s.db.QueryRowContext(context.Background(),
		"SELECT status FROM passes WHERE job_id = ?", jobID).Scan(&status))
	return status
}

func trackedPosition(t *testing.T, s *Server, fileID int64) string {
	t.Helper()
	body := printPage(t, s, fileID).Body.String()
	i := strings.Index(body, "Tracked carriage position: ")
	require.GreaterOrEqual(t, i, 0, "print page has no tracked position: %s", body)
	rest := body[i+len("Tracked carriage position: "):]
	return rest[:strings.Index(rest, "<")]
}

// startPlottingPass submits a whole-mode Job of manyUnitsSVG and waits
// until axisim has drawn a few units of it.
func startPlottingPass(t *testing.T, s *Server, d *axisimDevice, fileID int64) int64 {
	t.Helper()
	rr := submitJob(t, s, fileID, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	jobID := firstPrintJobID(t, rr.Body.String())
	d.waitForUnitsDone(3)
	return jobID
}

func requireAwayFromOriginPenUp(t *testing.T, st axisimState) {
	t.Helper()
	require.NotEqual(t, st.Origin, st.TruePosition, "carriage should have stopped away from its Origin")
	require.Equal(t, "up", st.Pen)
	require.Nil(t, st.Plot, "no plot should still be running")
}

func TestAxisimIntegration(t *testing.T) {
	bin := buildAxisim(t)

	t.Run("enable, move, pause with SIGINT, resume, complete", func(t *testing.T) {
		s, d := newAxisimServer(t, bin)
		fileID, _ := seedFileContentAndPreset(t, s, manyUnitsSVG)

		enableMotors(t, s)
		st := d.state()
		require.True(t, st.MotorsOn)
		require.Equal(t, axisimPoint{}, st.Origin)

		rr := postSetup(t, s, "/setup/move", url.Values{"x": {"2"}, "y": {"1"}})
		require.Equal(t, http.StatusOK, rr.Code)
		require.Contains(t, rr.Body.String(), "Tracked carriage position: (2, 1)")
		require.Equal(t, axisimPoint{X: 2, Y: 1}, d.state().TruePosition, "Move should walk the simulated carriage")

		rr = postSetup(t, s, "/setup/walk-home", nil)
		require.Equal(t, http.StatusOK, rr.Code)
		require.Contains(t, rr.Body.String(), "Tracked carriage position: (0, 0)")
		require.Equal(t, axisimPoint{}, d.state().TruePosition, "Home should walk the simulated carriage back to its Origin")

		jobID := startPlottingPass(t, s, d, fileID)
		require.Equal(t, "running", onlyPassStatus(t, s, jobID))
		require.Equal(t, "down", d.state().Pen, "the pen is down mid-plot")

		require.Equal(t, http.StatusOK, postJob(t, s, jobID, "pause").Code)
		waitForJob(t, s, jobID, "paused")
		require.Equal(t, "paused", onlyPassStatus(t, s, jobID))
		paused := d.state()
		requireAwayFromOriginPenUp(t, paused)
		// axicontrol keeps the Tracked Position on pause (the device stays
		// claimed by the Job, and resume carries on from the checkpoint).
		require.Equal(t, "(0, 0) in", trackedPosition(t, s, fileID))

		require.Equal(t, http.StatusOK, postJob(t, s, jobID, "resume").Code)
		waitForJob(t, s, jobID, "complete")
		require.Equal(t, "complete", onlyPassStatus(t, s, jobID))
		require.Equal(t, "(0, 0) in", trackedPosition(t, s, fileID))
		done := d.state()
		require.Equal(t, done.Origin, done.TruePosition, "a completed Pass ends back at the Origin")
		require.Equal(t, "up", done.Pen)
		require.Nil(t, done.Plot)
	})
	t.Run("a device call during a running plot is refused as port busy", func(t *testing.T) {
		s, d := newAxisimServer(t, bin)
		fileID, _ := seedFileContentAndPreset(t, s, manyUnitsSVG)
		enableMotors(t, s)

		jobID := startPlottingPass(t, s, d, fileID)
		out, code := d.run("--mode", "toggle")
		require.NotEqual(t, 0, code, "a second device call must fail while a plot holds the port")
		require.Contains(t, out, "port busy")

		waitForJob(t, s, jobID, "complete")
		require.Equal(t, "complete", onlyPassStatus(t, s, jobID))
		require.Equal(t, "(0, 0) in", trackedPosition(t, s, fileID))
		done := d.state()
		require.Equal(t, done.Origin, done.TruePosition)
		require.Equal(t, "up", done.Pen)
	})
	t.Run("a Pass failing partway leaves it failed and the position unknown", func(t *testing.T) {
		s, d := newAxisimServer(t, bin)
		fileID, _ := seedFileContentAndPreset(t, s, manyUnitsSVG)
		enableMotors(t, s)
		d.sim("fail-next", "--after", "5", "--message", "simulated motor stall")

		rr := submitJob(t, s, fileID, nil)
		require.Equal(t, http.StatusOK, rr.Code)
		jobID := firstPrintJobID(t, rr.Body.String())
		waitForJob(t, s, jobID, "failed")
		require.Equal(t, "failed", onlyPassStatus(t, s, jobID))
		require.Contains(t, jobRow(t, s, jobID), "exit status 1")
		require.Equal(t, "unknown", trackedPosition(t, s, fileID))
		requireAwayFromOriginPenUp(t, d.state())

		rr = postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
		require.Contains(t, rr.Body.String(), "carriage position is unknown")
	})

	t.Run("cancelling a running Pass leaves the position unknown", func(t *testing.T) {
		s, d := newAxisimServer(t, bin)
		fileID, _ := seedFileContentAndPreset(t, s, manyUnitsSVG)
		enableMotors(t, s)

		jobID := startPlottingPass(t, s, d, fileID)
		require.Equal(t, http.StatusOK, postJob(t, s, jobID, "cancel").Code)
		waitForJob(t, s, jobID, "cancelled")
		require.Equal(t, "cancelled", onlyPassStatus(t, s, jobID))
		require.Equal(t, "unknown", trackedPosition(t, s, fileID))
		requireAwayFromOriginPenUp(t, d.state())
	})

	t.Run("a disconnected device fails Setup actions and Passes", func(t *testing.T) {
		s, d := newAxisimServer(t, bin)
		fileID, _ := seedFileContentAndPreset(t, s, manyUnitsSVG)
		enableMotors(t, s)
		d.sim("disconnect")

		rr := postSetup(t, s, "/setup/sysinfo", nil)
		require.Equal(t, http.StatusOK, rr.Code)
		require.Contains(t, rr.Body.String(), "exit status 1")
		require.Contains(t, rr.Body.String(), "AxiDraw not found")

		rr = postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
		require.Contains(t, rr.Body.String(), "AxiDraw not found")
		require.Equal(t, axisimPoint{}, d.state().TruePosition, "nothing moves while disconnected")

		rr = submitJob(t, s, fileID, nil)
		require.Equal(t, http.StatusOK, rr.Code)
		jobID := firstPrintJobID(t, rr.Body.String())
		waitForJob(t, s, jobID, "failed")
		require.Equal(t, "failed", onlyPassStatus(t, s, jobID))

		d.sim("reconnect")
		rr = postSetup(t, s, "/setup/sysinfo", nil)
		require.Equal(t, http.StatusOK, rr.Code)
		require.NotContains(t, rr.Body.String(), "AxiDraw not found")
		require.Contains(t, rr.Body.String(), "axisim: simulated AxiDraw")
	})
}
