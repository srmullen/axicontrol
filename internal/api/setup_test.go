package api

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/srmullen/axicontrol/internal/store"
)

// wantMotorsDisabledMessage is motorsDisabledMessage as it appears in
// rendered HTML: html/template escapes the message's quote marks.
var wantMotorsDisabledMessage = html.EscapeString(motorsDisabledMessage)

func TestPrintPageShowsSetupSectionBetweenPlotSettingsAndPrint(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)

	rr := printPage(t, s, fileID)
	require.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()

	require.Contains(t, body, "Tracked carriage position: (0, 0)")
	require.Contains(t, body, "Motors disabled")
	for _, path := range []string{"/setup/sysinfo", "/setup/cycle", "/setup/toggle", "/setup/align", "/setup/enable-xy", "/setup/walk-home", "/setup/move"} {
		require.Contains(t, body, `hx-post="`+path+`"`, path)
	}

	plotSettings := strings.Index(body, `id="plot-settings"`)
	setup := strings.Index(body, `id="setup-section"`)
	print := strings.Index(body, `id="print-section"`)
	require.True(t, plotSettings >= 0 && setup > plotSettings && print > setup,
		"want Plot Settings, then Setup, then Print; got offsets %d, %d, %d", plotSettings, setup, print)
}

func TestSetupActionRendersOnlySetupSection(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("toggled"), nil
	}

	rr := postSetup(t, s, "/setup/toggle", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()
	require.Contains(t, body, `id="setup-section"`)
	require.Contains(t, body, "toggled")
	require.NotContains(t, body, `id="plot-settings"`, "a Setup action must never reset the Plot Settings inputs")
	require.NotContains(t, body, `id="print-section"`)
	require.NotContains(t, body, "<nav")
}

func TestSetupActionRejectsInvalidPlotSettingsWithoutRunningAxicli(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		t.Error("axicli must not run with invalid Plot Settings")
		return nil, nil
	}

	form := plotSettingsValues()
	form.Set("pen_pos_down", "low")
	rr := doForm(t, s, http.MethodPost, "/setup/toggle", form)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "Pen down position must be a whole number")
	require.Contains(t, rr.Body.String(), `id="setup-section"`)
}

func TestTestingPageIsGoneAndNavHasNoTestingLink(t *testing.T) {
	s := newTestServer(t)

	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/testing", nil))
	require.Equal(t, http.StatusNotFound, rr.Code)

	rr = doForm(t, s, http.MethodPost, "/testing/toggle", withPlotSettings(nil))
	require.Equal(t, http.StatusNotFound, rr.Code)

	body := jobsPage(t, s)
	require.Contains(t, body, "<nav")
	require.NotContains(t, body, `href="/testing"`)
	require.NotContains(t, body, ">Testing<")
}

// enableMotors is a test helper: Move/Home are guarded behind an explicit
// Enable (motors default to disabled at server start, matching the
// hardware's own power-up-off state), so most jog-panel tests need this
// before they can exercise Move/Home.
func enableMotors(t *testing.T, s *Server) {
	t.Helper()
	rr := postSetup(t, s, "/setup/enable-xy", nil)
	require.Equal(t, http.StatusOK, rr.Code)
}

// postSetup posts a Setup action the way the print page does: with the
// Plot Settings inputs included: the defaults, except for any field form
// itself carries.
func postSetup(t *testing.T, s *Server, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	return doForm(t, s, http.MethodPost, path, withPlotSettings(form))
}

// requireSetupArgs asserts args starts with the given axicli command and
// carries the submitted (default) Plot Settings and Device Config.
func requireSetupArgs(t *testing.T, args []string, command ...string) {
	t.Helper()
	require.GreaterOrEqual(t, len(args), len(command), "args: %v", args)
	require.Equal(t, command, args[:len(command)], "args: %v", args)
	require.True(t, argPair(args, "--pen_pos_down", "40"), "Plot Settings missing from args: %v", args)
	require.True(t, argPair(args, "--speed_pendown", "25"), "Plot Settings missing from args: %v", args)
	require.Contains(t, args, "--model", "Device Config missing from args: %v", args)
}

func TestSetupSysinfoInvokesAxicliAndShowsOutput(t *testing.T) {
	s := newTestServer(t)
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("model: AxiDraw V3"), nil
	}

	rr := postSetup(t, s, "/setup/sysinfo", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "model: AxiDraw V3")
	requireSetupArgs(t, gotArgs, "--mode", "sysinfo")
}

func TestSetupCycleUsesCycleMode(t *testing.T) {
	s := newTestServer(t)
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/cycle", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	requireSetupArgs(t, gotArgs, "--mode", "cycle")
}

func TestSetupToggleUsesToggleMode(t *testing.T) {
	s := newTestServer(t)
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/toggle", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	requireSetupArgs(t, gotArgs, "--mode", "toggle")
}

func TestSetupAlignUsesAlignMode(t *testing.T) {
	s := newTestServer(t)
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/align", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	requireSetupArgs(t, gotArgs, "--mode", "align")
}

// TestTestAlignDisablesMotors covers align mode's real hardware behavior: it
// raises the pen and de-energizes the XY motors, same as disable_xy. A
// successful align must therefore leave Move/Home guarded exactly like an
// explicit Disable would.
func TestSetupAlignDisablesMotors(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	rr := postSetup(t, s, "/setup/align", nil)
	require.Equal(t, http.StatusOK, rr.Code)

	var called bool
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		called = true
		return []byte("ok"), nil
	}
	rr = postSetup(t, s, "/setup/walk-home", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), wantMotorsDisabledMessage)
	require.False(t, called, "walk_home must not reach axicli while motors are disabled")
}

func TestSetupDisableXYUsesManualDisableXY(t *testing.T) {
	s := newTestServer(t)
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/disable-xy", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	requireSetupArgs(t, gotArgs, "--mode", "manual", "--manual_cmd", "disable_xy")
}

// TestTestDisableXYLeavesTrackedPositionUnchanged: unlike enable_xy/walk_home,
// disable_xy isn't a new reference point — it just powers the motors off, so
// tracked position must be left exactly as it was.
func TestSetupDisableXYLeavesTrackedPositionUnchanged(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"3"}, "y": {"4"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "(3, 4)")

	rr = postSetup(t, s, "/setup/disable-xy", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "(3, 4)")
}

func TestSetupEnableXYUsesManualEnableXYAndResetsTrackedPosition(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"3"}, "y": {"4"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "(3, 4)")

	rr = postSetup(t, s, "/setup/disable-xy", nil)
	require.Equal(t, http.StatusOK, rr.Code)

	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}
	rr = postSetup(t, s, "/setup/enable-xy", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	requireSetupArgs(t, gotArgs, "--mode", "manual", "--manual_cmd", "enable_xy")
	require.Contains(t, rr.Body.String(), "(0, 0)", "enable_xy is a new reference point, same as walk_home (ADR-0004)")
}

// TestTestMoveAndWalkHomeRejectedWhileMotorsDisabledByDefault covers the
// fresh-server-start case: motors default to disabled (matching the
// hardware's own power-up-off state), so Move/Home must be rejected before
// an explicit Enable, without ever reaching axicli.
func TestSetupMoveAndWalkHomeRejectedWhileMotorsDisabledByDefault(t *testing.T) {
	s := newTestServer(t)
	var called bool
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		called = true
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), wantMotorsDisabledMessage)
	require.False(t, called, "move must not reach axicli while motors are disabled")

	rr = postSetup(t, s, "/setup/walk-home", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), wantMotorsDisabledMessage)
	require.False(t, called, "walk_home must not reach axicli while motors are disabled")
}

// TestTestCycleAndToggleIgnoreMotorsDisabled covers that cycle/toggle only
// operate the pen-lift servo, unaffected by XY motor state, so they must
// stay usable even on a fresh server (motors default disabled).
func TestSetupCycleAndToggleIgnoreMotorsDisabled(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/cycle", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.NotContains(t, rr.Body.String(), wantMotorsDisabledMessage)

	rr = postSetup(t, s, "/setup/toggle", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.NotContains(t, rr.Body.String(), wantMotorsDisabledMessage)
}

func TestSetupActionsPassDevicePath(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "axicontrol.sqlite")
	db, err := store.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	s := NewServer(db, newTestFileStore(t), "/dev/axidraw", "axicli", testLogger())

	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/align", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	requireSetupArgs(t, gotArgs, "--mode", "align")
	require.Equal(t, []string{"--port", "/dev/axidraw"}, gotArgs[len(gotArgs)-2:])
}

func TestSetupWalkHomeResetsTrackedPosition(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	// Move away from (0, 0) first, then home, and confirm the tracked
	// position display goes back to (0, 0).
	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"3"}, "y": {"4"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "(3, 4)")

	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("homed"), nil
	}
	rr = postSetup(t, s, "/setup/walk-home", nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "(0, 0)")
	requireSetupArgs(t, gotArgs, "--mode", "manual", "--manual_cmd", "walk_home")
}

func TestSetupMoveIssuesRelativeWalkDeltasFromTrackedPosition(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	var allArgs [][]string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		allArgs = append(allArgs, args)
		return []byte("ok"), nil
	}

	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"2"}, "y": {"-1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, allArgs, 2, "first move from (0,0) issues both a walk_x and a walk_y")
	requireSetupArgs(t, allArgs[0], "--mode", "manual", "--manual_cmd", "walk_x", "--dist", "2")
	requireSetupArgs(t, allArgs[1], "--mode", "manual", "--manual_cmd", "walk_y", "--dist", "-1")

	allArgs = nil
	rr = postSetup(t, s, "/setup/move", url.Values{"x": {"5"}, "y": {"-1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, allArgs, 1, "unchanged y must not issue a second walk_y")
	// The delta must be computed from the previously tracked position, not
	// from zero.
	requireSetupArgs(t, allArgs[0], "--mode", "manual", "--manual_cmd", "walk_x", "--dist", "3")
}

func TestSetupMoveRejectsNonNumericCoordinates(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"nope"}, "y": {"1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "x must be a number")
}

func TestSetupMoveStopsBeforeYOnXFailureAndLeavesPositionUnchanged(t *testing.T) {
	s := newTestServer(t)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	var calls int
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		calls++
		return []byte("motor fault"), errors.New("exit status 1")
	}

	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"2"}, "y": {"3"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "move failed")
	require.Equal(t, 1, calls, "a failed walk_x must not be followed by walk_y")
	require.Contains(t, rr.Body.String(), "(0, 0)", "a failed move must not update tracked position")
}

func TestSetupActionsRejectedWhileJobPrinting(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedFileAndPreset(t, s)

	// Enable motors before the print starts so walk-home's own
	// motors-disabled guard doesn't preempt the device-busy check this test
	// is actually about.
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	started := make(chan struct{})
	release := make(chan struct{})
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		close(started)
		<-release
		return []byte("ok"), nil
	}

	rr := submitJob(t, s, fileID, url.Values{
		"preset_id": {strconv.FormatInt(presetID, 10)},
	})
	require.Equal(t, http.StatusOK, rr.Code)
	<-started
	defer close(release)

	for _, path := range []string{"/setup/sysinfo", "/setup/cycle", "/setup/toggle", "/setup/align", "/setup/walk-home", "/setup/disable-xy", "/setup/enable-xy"} {
		rr := postSetup(t, s, path, nil)
		require.Equal(t, http.StatusOK, rr.Code, path)
		require.Contains(t, rr.Body.String(), "already printing", path)
	}

	rr = postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "already printing")
}

func TestSetupActionClaimsDeviceSoAJobCannotStartConcurrently(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedFileAndPreset(t, s)

	started := make(chan struct{})
	release := make(chan struct{})
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		close(started)
		<-release
		return []byte("ok"), nil
	}

	// The HTTP handler blocks until the jog action's axicli call returns, so
	// it has to run in the background; synchronize on `started` instead of
	// on the (not-yet-available) response. postTest/doForm make no `t`
	// assertions themselves, so calling them off the test goroutine is safe.
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- postSetup(t, s, "/setup/cycle", nil)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("cycle never invoked axicli")
	}

	// A real Job submission must be rejected while the jog command's own
	// axicli call is still in flight — this is the race runTestAction's
	// tryClaimDevice/releaseDevice pairing (rather than a bare deviceClaimed
	// peek) exists to close.
	jobRR := submitJob(t, s, fileID, url.Values{
		"preset_id": {strconv.FormatInt(presetID, 10)},
	})
	require.Equal(t, http.StatusOK, jobRR.Code)
	require.Contains(t, jobRR.Body.String(), "already printing")

	close(release)
	<-done
}

func TestSetupPositionResetsAcrossServerRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "axicontrol.sqlite")
	db, err := store.Open(dbPath)
	require.NoError(t, err)
	s := NewServer(db, newTestFileStore(t), "", "axicli", testLogger())
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"7"}, "y": {"8"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "(7, 8)")
	require.NoError(t, db.Close())

	// A pod restart never persists tracked position (ADR-0004) — a fresh
	// Server against the same db starts back at (0, 0), and motors are back
	// to disabled (matching the hardware's own power-up-off state), so a
	// bare Move is rejected until an explicit Enable.
	db2, err := store.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db2.Close()) })
	s2 := NewServer(db2, newTestFileStore(t), "", "axicli", testLogger())

	fileID, _ := seedFileAndPreset(t, s2)
	require.Contains(t, printPage(t, s2, fileID).Body.String(), "Tracked carriage position: (0, 0)")

	var called bool
	s2.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		called = true
		return []byte("ok"), nil
	}
	rr = postSetup(t, s2, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), wantMotorsDisabledMessage)
	require.False(t, called, "move must not reach axicli on a fresh server before an explicit Enable")
}

func TestSetupTogglePassesSubmittedPlotSettings(t *testing.T) {
	s := newTestServer(t)
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	form := plotSettingsValues()
	form.Set("pen_pos_down", "35")
	rr := postSetup(t, s, "/setup/toggle", form)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, []string{"--mode", "toggle"}, gotArgs[:2])
	require.True(t, argPair(gotArgs, "--pen_pos_down", "35"), "args: %v", gotArgs)
}

// setupPaths is every one-command Setup action (Move, which needs x/y, is
// exercised separately).
var setupPaths = []string{"/setup/sysinfo", "/setup/cycle", "/setup/toggle", "/setup/align", "/setup/disable-xy", "/setup/enable-xy", "/setup/walk-home"}

func TestSetupActionsRejectedWhilePassPaused(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedFileAndPreset(t, s)

	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	fakeRun, argsCh := interruptibleAxicli()
	s.runAxicli = fakeRun
	rr := submitJob(t, s, fileID, url.Values{"preset_id": {strconv.FormatInt(presetID, 10)}})
	require.Equal(t, http.StatusOK, rr.Code)
	jobID := firstPrintJobID(t, rr.Body.String())
	<-argsCh

	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "pause").Code)
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "paused")
	}, 2*time.Second, 10*time.Millisecond)

	// Resuming continues from the checkpoint, which assumes the carriage
	// hasn't moved since the pause, so nothing may touch the device now.
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		t.Errorf("Setup action reached axicli while a Pass was paused: %v", args)
		return []byte("ok"), nil
	}
	for _, path := range setupPaths {
		rr := postSetup(t, s, path, nil)
		require.Equal(t, http.StatusOK, rr.Code, path)
		require.Contains(t, rr.Body.String(), "already printing", path)
	}
	rr = postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Contains(t, rr.Body.String(), "already printing")

	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "cancel").Code)
}

func TestSetupActionsAllowedWhileLayersJobAwaitsNextPass(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedLayeredFileAndPreset(t, s)
	jobID := submitLayersJobAwaitingNextPass(t, s, fileID, presetID)

	var calls [][]string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, args)
		return []byte("setup ok"), nil
	}

	// Enable first so Home/Move aren't blocked by the motors-disabled guard;
	// disable/align come last for the same reason.
	for _, path := range []string{"/setup/enable-xy", "/setup/sysinfo", "/setup/cycle", "/setup/toggle", "/setup/walk-home"} {
		rr := postSetup(t, s, path, nil)
		require.Equal(t, http.StatusOK, rr.Code, path)
		require.NotContains(t, rr.Body.String(), "already printing", path)
		require.Contains(t, rr.Body.String(), "setup ok", path)
	}
	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"3"}, "y": {"4"}})
	require.NotContains(t, rr.Body.String(), "already printing")
	require.Contains(t, rr.Body.String(), "(3, 4)")
	for _, path := range []string{"/setup/align", "/setup/disable-xy"} {
		rr := postSetup(t, s, path, nil)
		require.NotContains(t, rr.Body.String(), "already printing", path)
		require.Contains(t, rr.Body.String(), "setup ok", path)
	}
	require.Len(t, calls, 9, "every Setup action must reach axicli")

	// Running Setup actions must not drop the waiting Job's claim: an
	// unrelated Job still can't start between layers.
	wholeFileID, _ := seedFileAndPreset(t, s)
	rr = submitJob(t, s, wholeFileID, url.Values{"preset_id": {strconv.FormatInt(presetID, 10)}})
	require.Contains(t, rr.Body.String(), "already printing")

	// ...and the waiting Job can still be advanced and finished, once the
	// motors disabled above are enabled again.
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("layer plotted"), nil
	}
	enableMotors(t, s)
	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "advance").Code)
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)
}

func TestAdvanceRejectedWhileSetupActionRunning(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedLayeredFileAndPreset(t, s)
	jobID := submitLayersJobAwaitingNextPass(t, s, fileID, presetID)

	started := make(chan struct{})
	release := make(chan struct{})
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] != "--mode" {
			t.Errorf("a Pass started while a Setup action was running: %v", args)
			return []byte("layer plotted"), nil
		}
		close(started)
		<-release
		return []byte("ok"), nil
	}

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- postSetup(t, s, "/setup/cycle", nil) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("cycle never invoked axicli")
	}

	rr := postJob(t, s, jobID, "advance")
	require.Equal(t, http.StatusConflict, rr.Code)
	require.Contains(t, rr.Body.String(), setupRunningMessage)

	close(release)
	require.Contains(t, (<-done).Body.String(), "ok")
	require.Contains(t, jobRow(t, s, jobID), "awaiting-next-pass")

	// Once the Setup action finishes, Advance goes ahead.
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("layer plotted"), nil
	}
	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "advance").Code)
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)
}

func TestSetupActionsRejectedOnceAdvanceStartsPass(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedLayeredFileAndPreset(t, s)
	jobID := submitLayersJobAwaitingNextPass(t, s, fileID, presetID)

	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)

	started := make(chan struct{})
	release := make(chan struct{})
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "--mode" {
			t.Errorf("a Setup action ran while a Pass was printing: %v", args)
			return []byte("ok"), nil
		}
		close(started)
		<-release
		return []byte("layer plotted"), nil
	}
	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "advance").Code)
	<-started

	for _, path := range setupPaths {
		rr := postSetup(t, s, path, nil)
		require.Contains(t, rr.Body.String(), "already printing", path)
	}
	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Contains(t, rr.Body.String(), "already printing")

	close(release)
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)
}
