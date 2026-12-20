package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// moveCarriageTo enables the motors and jogs the tracked position to (x, y)
// through the Setup section, so a later Pass outcome has something to
// change.
func moveCarriageTo(t *testing.T, s *Server, x, y string) {
	t.Helper()
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}
	enableMotors(t, s)
	rr := postSetup(t, s, "/setup/move", url.Values{"x": {x}, "y": {y}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "("+x+", "+y+")")
}

func TestCompletedPassResetsTrackedPositionToHome(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	moveCarriageTo(t, s, "3", "4")

	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("plot complete"), nil
	}
	rr := submitJob(t, s, fileID, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	jobID := firstPrintJobID(t, rr.Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)

	require.Contains(t, printPage(t, s, fileID).Body.String(), "Tracked carriage position: (0, 0)")
}

func TestFailedPassMarksPositionUnknownAndBlocksMove(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	moveCarriageTo(t, s, "3", "4")

	var walked atomic.Bool
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		for _, a := range args {
			if a == "walk_x" || a == "walk_y" {
				walked.Store(true)
			}
		}
		return []byte("motor fault"), errors.New("exit status 1")
	}
	rr := submitJob(t, s, fileID, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	jobID := firstPrintJobID(t, rr.Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)

	body := printPage(t, s, fileID).Body.String()
	require.Contains(t, body, "Tracked carriage position: unknown")
	require.NotContains(t, body, "Tracked carriage position: (")

	rr = postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "carriage position is unknown")
	require.Contains(t, rr.Body.String(), "Home")
	require.False(t, walked.Load(), "Move must not reach axicli while the position is unknown")
}

// startInterruptiblePass submits a whole-mode Job whose Pass blocks in axicli
// until it is interrupted, and waits for axicli to start.
func startInterruptiblePass(t *testing.T, s *Server, fileID int64) (jobID int64) {
	t.Helper()
	fakeRun, argsCh := interruptibleAxicli()
	s.runAxicli = fakeRun
	rr := submitJob(t, s, fileID, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	jobID = firstPrintJobID(t, rr.Body.String())
	select {
	case <-argsCh:
	case <-time.After(2 * time.Second):
		t.Fatal("axicli was not invoked")
	}
	return jobID
}

func TestCancelledRunningPassMarksPositionUnknown(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	moveCarriageTo(t, s, "3", "4")

	jobID := startInterruptiblePass(t, s, fileID)
	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "cancel").Code)
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "cancelled")
	}, 2*time.Second, 10*time.Millisecond)

	require.Contains(t, printPage(t, s, fileID).Body.String(), "Tracked carriage position: unknown")
	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Contains(t, rr.Body.String(), "carriage position is unknown")
}

func TestCancelledPausedPassMarksPositionUnknown(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	moveCarriageTo(t, s, "3", "4")

	jobID := startInterruptiblePass(t, s, fileID)
	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "pause").Code)
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "paused")
	}, 2*time.Second, 10*time.Millisecond)
	require.Equal(t, http.StatusOK, postJob(t, s, jobID, "cancel").Code)

	require.Contains(t, printPage(t, s, fileID).Body.String(), "Tracked carriage position: unknown")
	rr := postSetup(t, s, "/setup/move", url.Values{"x": {"1"}, "y": {"1"}})
	require.Contains(t, rr.Body.String(), "carriage position is unknown")
}

// failPass submits a Job whose Pass fails, leaving the tracked position
// unknown.
func failPass(t *testing.T, s *Server, fileID int64) {
	t.Helper()
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("motor fault"), errors.New("exit status 1")
	}
	rr := submitJob(t, s, fileID, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	jobID := firstPrintJobID(t, rr.Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)
}

func TestHomeAfterFailedPassLetsMoveWorkFromHome(t *testing.T) {
	for _, reset := range []string{"/setup/walk-home", "/setup/enable-xy"} {
		t.Run(reset, func(t *testing.T) {
			s := newTestServer(t)
			fileID, _ := seedFileAndPreset(t, s)
			moveCarriageTo(t, s, "3", "4")
			failPass(t, s, fileID)

			var allArgs [][]string
			s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
				allArgs = append(allArgs, args)
				return []byte("ok"), nil
			}
			rr := postSetup(t, s, reset, nil)
			require.Equal(t, http.StatusOK, rr.Code)
			require.Contains(t, rr.Body.String(), "Tracked carriage position: (0, 0)")

			allArgs = nil
			rr = postSetup(t, s, "/setup/move", url.Values{"x": {"2"}, "y": {"1"}})
			require.Equal(t, http.StatusOK, rr.Code)
			require.Contains(t, rr.Body.String(), "Tracked carriage position: (2, 1)")
			require.Len(t, allArgs, 2)
			// Deltas are measured from (0, 0), not the stale (3, 4).
			requireSetupArgs(t, allArgs[0], "--mode", "manual", "--manual_cmd", "walk_x", "--dist", "2")
			requireSetupArgs(t, allArgs[1], "--mode", "manual", "--manual_cmd", "walk_y", "--dist", "1")
		})
	}
}

func TestRetriedPassThatCompletesMakesPositionKnownAtHome(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	moveCarriageTo(t, s, "3", "4")

	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("motor fault"), errors.New("exit status 1")
	}
	rr := submitJob(t, s, fileID, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	jobID := firstPrintJobID(t, rr.Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)
	require.Contains(t, printPage(t, s, fileID).Body.String(), "Tracked carriage position: unknown")

	calls := recordAxicli(s)
	require.Equal(t, http.StatusOK, retryFromPrintPage(t, s, jobID, plotSettingsValues()).Code)
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)

	body := printPage(t, s, fileID).Body.String()
	require.Contains(t, body, "Tracked carriage position: (0, 0)")
	require.NotContains(t, body, "carriage could be anywhere")

	rr = postSetup(t, s, "/setup/move", url.Values{"x": {"2"}, "y": {"1"}})
	require.Equal(t, http.StatusOK, rr.Code)
	require.NotContains(t, rr.Body.String(), "carriage position is unknown")
	require.Contains(t, rr.Body.String(), "Tracked carriage position: (2, 1)")
	moves := calls()[1:] // calls()[0] is the retried Pass
	require.Len(t, moves, 2)
	// Deltas are measured from the completed Pass's (0, 0).
	requireSetupArgs(t, moves[0], "--mode", "manual", "--manual_cmd", "walk_x", "--dist", "2")
	requireSetupArgs(t, moves[1], "--mode", "manual", "--manual_cmd", "walk_y", "--dist", "1")
}
