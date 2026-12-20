package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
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
