package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// advanceFromPrintPage posts Advance the way the print page's button does:
// targeting the print page's status card, with the Plot Settings inputs.
func advanceFromPrintPage(t *testing.T, s *Server, jobID int64, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/jobs/"+itoa(jobID)+"/advance", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Target", "print-job-"+itoa(jobID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr
}

// recordAxicli makes every axicli call succeed and records its arguments.
func recordAxicli(s *Server) (calls func() [][]string) {
	var mu sync.Mutex
	var recorded [][]string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		mu.Lock()
		recorded = append(recorded, args)
		mu.Unlock()
		return []byte("ok"), nil
	}
	return func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		return append([][]string(nil), recorded...)
	}
}

// passCalls filters out Setup actions (whose args start with "--mode").
func passCalls(calls [][]string) [][]string {
	var passes [][]string
	for _, args := range calls {
		if args[0] != "--mode" {
			passes = append(passes, args)
		}
	}
	return passes
}

func requireNoHomeCommand(t *testing.T, calls [][]string) {
	t.Helper()
	for _, args := range calls {
		require.NotContains(t, args, "walk_home", "Advance must never home the carriage by itself: %v", args)
	}
}

func TestAdvanceRunsNextPassWithAndRecordsSubmittedPlotSettings(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedLayeredFileAndPreset(t, s) // preset "fine-detail" holds the defaults
	jobID := submitLayersJobAwaitingNextPass(t, s, fileID, presetID)
	calls := recordAxicli(s)

	form := plotSettingsValues()
	form.Set("preset_id", itoa(presetID))
	form.Set("pen_pos_down", "35")
	rr := advanceFromPrintPage(t, s, jobID, form)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), `id="print-job-`+itoa(jobID)+`"`)

	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)
	passes := passCalls(calls())
	require.Len(t, passes, 1)
	require.True(t, argPair(passes[0], "--pen_pos_down", "35"), "the next Pass runs with the submitted Plot Settings: %v", passes[0])
	requireNoHomeCommand(t, calls())

	status := printStatus(t, s, jobID)
	require.Contains(t, status, "based on fine-detail (modified)")
	require.Contains(t, status, "Pen down position 35")
}

func TestAdvanceButtonSendsPlotSettings(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedLayeredFileAndPreset(t, s)
	jobID := submitLayersJobAwaitingNextPass(t, s, fileID, presetID)

	status := printStatus(t, s, jobID)
	require.Regexp(t, `hx-post="/jobs/`+itoa(jobID)+`/advance"[^>]*hx-include="#plot-settings"`, status)
}

func TestAdvanceRejectsInvalidPlotSettingOnPrintPage(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedLayeredFileAndPreset(t, s)
	jobID := submitLayersJobAwaitingNextPass(t, s, fileID, presetID)
	calls := recordAxicli(s)

	form := plotSettingsValues()
	form.Del("pen_pos_down")
	rr := advanceFromPrintPage(t, s, jobID, form)
	require.Equal(t, http.StatusOK, rr.Code, "htmx only swaps a 2xx, so the rejection renders inside the status card")
	require.Contains(t, rr.Body.String(), "Pen down position is required")
	require.Contains(t, rr.Body.String(), "awaiting-next-pass")
	require.Empty(t, calls())

	// A rejected Advance must not leave the Job stuck: a valid one still runs.
	require.Equal(t, http.StatusOK, advanceFromPrintPage(t, s, jobID, plotSettingsValues()).Code)
	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)
}
