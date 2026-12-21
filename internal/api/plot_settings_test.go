package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// plotSettingsValues is a complete Plot Settings form submission holding the
// app's built-in defaults, as the print page renders them on load. Callers
// layer their own changes on top with set.
func plotSettingsValues() url.Values {
	return url.Values{
		"speed_pendown":  {"25"},
		"speed_penup":    {"75"},
		"accel":          {"75"},
		"pen_pos_down":   {"40"},
		"pen_pos_up":     {"60"},
		"pen_rate_lower": {"50"},
		"pen_rate_raise": {"50"},
		"pen_delay_down": {"0"},
		"pen_delay_up":   {"0"},
		"const_speed":    {"false"},
	}
}

// withPlotSettings returns form plus every Plot Settings field it doesn't
// already carry, filled with the defaults — the shape of every request the
// print page sends, since its inputs are always filled in.
func withPlotSettings(form url.Values) url.Values {
	merged := url.Values{}
	for k, v := range plotSettingsValues() {
		merged[k] = v
	}
	for k, v := range form {
		merged[k] = v
	}
	return merged
}

func printStatus(t *testing.T, s *Server, jobID int64) string {
	t.Helper()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/jobs/"+strconv.FormatInt(jobID, 10)+"/print-status", nil)
	s.ServeHTTP(rr, req)
	return rr.Body.String()
}

func jobsPage(t *testing.T, s *Server) string {
	t.Helper()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/jobs", nil)
	s.ServeHTTP(rr, req)
	return rr.Body.String()
}

// argPair reports whether args contains flag immediately followed by value.
func argPair(args []string, flag, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}

func TestPrintPageRendersEveryPlotSettingFilledWithDefaults(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)

	body := printPage(t, s, fileID).Body.String()

	for name, want := range map[string]string{
		"speed_pendown":  "25",
		"speed_penup":    "75",
		"accel":          "75",
		"pen_pos_down":   "40",
		"pen_pos_up":     "60",
		"pen_rate_lower": "50",
		"pen_rate_raise": "50",
		"pen_delay_down": "0",
		"pen_delay_up":   "0",
	} {
		require.Contains(t, body, `name="`+name+`" value="`+want+`"`, "input %s must be filled with its default", name)
	}
	require.Contains(t, body, `name="const_speed"`)
	require.Contains(t, body, "Pen down position")
	require.Contains(t, body, `<select name="preset_id" hx-get="/plot-settings"`, "choosing a Preset must request the server-rendered section")
	require.NotContains(t, strings.ToLower(body), "override")
	require.NotContains(t, body, "preset default")
}

func TestJobSubmitWithoutPresetRecordsSubmittedSettings(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)

	argsCh := make(chan []string, 1)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		argsCh <- args
		return []byte("ok"), nil
	}

	form := plotSettingsValues()
	form.Set("pen_pos_down", "35")
	form.Set("const_speed", "true")
	rr := submitJob(t, s, fileID, form)
	require.Equal(t, http.StatusOK, rr.Code)
	require.NotContains(t, rr.Body.String(), `class="error"`)
	jobID := firstPrintJobID(t, rr.Body.String())

	select {
	case args := <-argsCh:
		require.True(t, argPair(args, "--pen_pos_down", "35"), "args: %v", args)
		require.True(t, argPair(args, "--speed_pendown", "25"), "args: %v", args)
		require.Contains(t, args, "--const_speed")
	case <-time.After(2 * time.Second):
		t.Fatal("axicli was not invoked")
	}

	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)

	require.Contains(t, jobRow(t, s, jobID), "custom settings")
	require.Contains(t, jobRow(t, s, jobID), "Pen down position 35")
}

func TestJobSubmitRejectsMissingOrInvalidPlotSetting(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		t.Error("axicli must not run for an invalid submission")
		return nil, nil
	}

	missing := plotSettingsValues()
	missing.Del("pen_pos_down")
	path := "/uploads/" + itoa(fileID) + "/jobs"
	rr := doForm(t, s, http.MethodPost, path, missing) // not submitJob: it would fill the gap
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "Pen down position is required")
	require.NotContains(t, rr.Body.String(), "print-job-")

	invalid := plotSettingsValues()
	invalid.Set("accel", "fast")
	invalid.Set("const_speed", "maybe")
	rr = doForm(t, s, http.MethodPost, path, invalid)
	require.Contains(t, rr.Body.String(), "Acceleration must be a whole number")
	require.Contains(t, rr.Body.String(), "Constant speed must be on or off")
}

func TestJobSubmittedFromPresetShowsBasedOnAndModified(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedFileAndPreset(t, s) // preset "fine-detail" holds the defaults
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}

	form := plotSettingsValues()
	form.Set("preset_id", strconv.FormatInt(presetID, 10))
	rr := submitJob(t, s, fileID, form)
	jobID := firstPrintJobID(t, rr.Body.String())
	require.Contains(t, rr.Body.String(), "based on fine-detail")
	require.NotContains(t, rr.Body.String(), "(modified)")
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)

	form.Set("pen_pos_up", "70")
	rr = submitJob(t, s, fileID, form)
	jobID = firstPrintJobID(t, rr.Body.String())
	require.Contains(t, rr.Body.String(), "based on fine-detail (modified)")
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)
	require.Contains(t, jobsPage(t, s), "based on fine-detail (modified)")
}

func TestEditingOrDeletingPresetLeavesRecordedPassUnchanged(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedLayeredFileAndPreset(t, s)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("ok"), nil
	}

	form := plotSettingsValues()
	form.Set("preset_id", strconv.FormatInt(presetID, 10))
	form.Set("mode", "layers")
	rr := submitJob(t, s, fileID, form)
	jobID := firstPrintJobID(t, rr.Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "awaiting-next-pass")
	}, 2*time.Second, 10*time.Millisecond)

	edited := presetForm("fine-detail")
	edited.Set("pen_pos_down", "12")
	require.Equal(t, http.StatusOK, doForm(t, s, http.MethodPut, "/presets/"+itoa(presetID), edited).Code)

	status := printStatus(t, s, jobID)
	require.Contains(t, status, "based on fine-detail")
	require.Contains(t, status, "Pen down position 40")
	require.NotContains(t, status, "Pen down position 12")

	req := httptest.NewRequest(http.MethodDelete, "/presets/"+itoa(presetID), nil)
	rr = httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	status = printStatus(t, s, jobID)
	require.Contains(t, status, "based on fine-detail")
	require.Contains(t, status, "Pen down position 40")
	jobs := jobsPage(t, s)
	require.Contains(t, jobs, "based on fine-detail")
	require.Contains(t, jobs, "Pen down position 40")
}

func TestDryRunUsesSubmittedPlotSettings(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)

	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	form := plotSettingsValues()
	form.Set("file_id", strconv.FormatInt(fileID, 10))
	form.Set("speed_pendown", "5")
	rr := doForm(t, s, http.MethodPost, "/jobs/dry-run", form)
	require.Equal(t, http.StatusOK, rr.Code)

	require.True(t, argPair(gotArgs, "--speed_pendown", "5"), "args: %v", gotArgs)
	require.True(t, argPair(gotArgs, "--pen_pos_down", "40"), "args: %v", gotArgs)
	require.Contains(t, gotArgs, "--model")
	require.Contains(t, gotArgs, "--penlift")
}

func TestDryRunRejectsInvalidPlotSetting(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)

	form := plotSettingsValues()
	form.Set("file_id", strconv.FormatInt(fileID, 10))
	form.Del("pen_delay_up")
	rr := doForm(t, s, http.MethodPost, "/jobs/dry-run", form)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "Pen up delay is required")
}

// failFirstAxicliCall scripts s's axicli to fail its first call and succeed
// afterwards, capturing every call's arguments in order.
func failFirstAxicliCall(s *Server) (argsCh chan []string) {
	argsCh = make(chan []string, 8)
	var calls int32
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		argsCh <- args
		if atomic.AddInt32(&calls, 1) == 1 {
			return []byte("device not found"), errors.New("exit status 1")
		}
		return []byte("ok"), nil
	}
	return argsCh
}

func retryFromPrintPage(t *testing.T, s *Server, jobID int64, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/jobs/"+itoa(jobID)+"/retry", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Target", "print-job-"+itoa(jobID))
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	return rr
}

func TestFailedPassShowsRetryInPrintPageCurrentJob(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	failFirstAxicliCall(s)

	jobID := firstPrintJobID(t, submitJob(t, s, fileID, url.Values{}).Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)

	status := printStatus(t, s, jobID)
	require.Contains(t, status, `hx-post="/jobs/`+itoa(jobID)+`/retry"`)
	require.Contains(t, status, `hx-include="#plot-settings"`, "Retry sends the current Plot Settings")
}

func TestRetryFromPrintPageRunsWithAndRecordsSubmittedPlotSettings(t *testing.T) {
	s := newTestServer(t)
	fileID, presetID := seedFileAndPreset(t, s) // preset "fine-detail" holds the defaults
	argsCh := failFirstAxicliCall(s)

	form := plotSettingsValues()
	form.Set("preset_id", itoa(presetID))
	jobID := firstPrintJobID(t, submitJob(t, s, fileID, form).Body.String())
	<-argsCh
	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)
	require.NotContains(t, printStatus(t, s, jobID), "(modified)")

	form.Set("pen_pos_down", "35")
	rr := retryFromPrintPage(t, s, jobID, form)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), `id="print-job-`+itoa(jobID)+`"`)

	var args []string
	select {
	case args = <-argsCh:
	case <-time.After(2 * time.Second):
		t.Fatal("retry did not invoke axicli")
	}
	require.True(t, argPair(args, "--pen_pos_down", "35"), "retry runs with the submitted Plot Settings: %v", args)

	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "complete")
	}, 2*time.Second, 10*time.Millisecond)
	status := printStatus(t, s, jobID)
	require.Contains(t, status, "based on fine-detail (modified)")
	require.Contains(t, status, "Pen down position 35")
	require.Contains(t, jobsPage(t, s), "Pen down position 35")
}

func TestRetryRejectsInvalidPlotSetting(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	argsCh := failFirstAxicliCall(s)

	jobID := firstPrintJobID(t, submitJob(t, s, fileID, url.Values{}).Body.String())
	<-argsCh
	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)

	form := plotSettingsValues()
	form.Del("pen_pos_down")
	rr := retryFromPrintPage(t, s, jobID, form)
	require.Equal(t, http.StatusOK, rr.Code, "htmx only swaps a 2xx, so the rejection renders inside the status card")
	require.Contains(t, rr.Body.String(), `id="print-job-`+itoa(jobID)+`"`)
	require.Contains(t, rr.Body.String(), "Pen down position is required")
	require.Contains(t, printStatus(t, s, jobID), "failed", "a rejected retry leaves the Pass failed")
}

// failedJob submits a whole-mode Job for a fresh Upload whose Pass fails,
// and waits for it to land on failed.
func failedJob(t *testing.T, s *Server) (fileID, jobID int64) {
	t.Helper()
	fileID, _ = seedFileAndPreset(t, s)
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("device not found"), errors.New("exit status 1")
	}
	jobID = firstPrintJobID(t, submitJob(t, s, fileID, url.Values{}).Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(printStatus(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)
	return fileID, jobID
}

func TestRetryRejectsUnknownPresetInsideStatusCard(t *testing.T) {
	s := newTestServer(t)
	_, jobID := failedJob(t, s)

	form := plotSettingsValues()
	form.Set("preset_id", "9999")
	rr := retryFromPrintPage(t, s, jobID, form)
	require.Equal(t, http.StatusOK, rr.Code, "htmx only swaps a 2xx, so the rejection renders inside the status card")
	require.Contains(t, rr.Body.String(), `id="print-job-`+itoa(jobID)+`"`)
	require.Contains(t, rr.Body.String(), "preset not found")
	require.Contains(t, printStatus(t, s, jobID), "failed")
}

func TestRetryWhileDeviceBusyRejectsInsideStatusCard(t *testing.T) {
	s := newTestServer(t)
	_, failedID := failedJob(t, s)

	otherFileID, _ := seedFileAndPreset(t, s)
	busyID := startInterruptiblePass(t, s, otherFileID)
	defer func() {
		postJob(t, s, busyID, "cancel")
		require.Eventually(t, func() bool {
			return strings.Contains(printStatus(t, s, busyID), "cancelled")
		}, 2*time.Second, 10*time.Millisecond)
	}()

	rr := retryFromPrintPage(t, s, failedID, plotSettingsValues())
	require.Equal(t, http.StatusOK, rr.Code, "htmx only swaps a 2xx, so the rejection renders inside the status card")
	require.Contains(t, rr.Body.String(), `id="print-job-`+itoa(failedID)+`"`)
	require.Contains(t, rr.Body.String(), deviceBusyMessage)
	require.Contains(t, printStatus(t, s, failedID), "failed")
}

func TestJobsPageHasNoRetryButton(t *testing.T) {
	s := newTestServer(t)
	fileID, _ := seedFileAndPreset(t, s)
	failFirstAxicliCall(s)

	jobID := firstPrintJobID(t, submitJob(t, s, fileID, url.Values{}).Body.String())
	require.Eventually(t, func() bool {
		return strings.Contains(jobRow(t, s, jobID), "failed")
	}, 2*time.Second, 10*time.Millisecond)

	require.NotContains(t, jobsPage(t, s), "/retry")
	require.NotContains(t, jobRow(t, s, jobID), "Retry")
}

// plotSettingsFragment requests the print page's Plot Settings fragment the
// way the Preset selector and the inputs do: with every value currently on
// the page (form) as the query string.
func plotSettingsFragment(t *testing.T, s *Server, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path+"?"+form.Encode(), nil)
	s.ServeHTTP(rr, req)
	return rr
}

// createBoldPreset saves a Preset whose values all differ from the
// defaults, returning its id.
func createBoldPreset(t *testing.T, s *Server) int64 {
	t.Helper()
	form := url.Values{
		"name":           {"bold"},
		"speed_pendown":  {"15"},
		"speed_penup":    {"80"},
		"accel":          {"90"},
		"pen_pos_down":   {"30"},
		"pen_pos_up":     {"65"},
		"pen_rate_lower": {"40"},
		"pen_rate_raise": {"45"},
		"pen_delay_down": {"100"},
		"pen_delay_up":   {"120"},
		"const_speed":    {"on"},
	}
	rr := doForm(t, s, http.MethodPost, "/presets", form)
	require.Equal(t, http.StatusOK, rr.Code)
	return firstPresetID(t, rr.Body.String())
}

func TestChoosingPresetFillsEveryPlotSettingsInput(t *testing.T) {
	s := newTestServer(t)
	presetID := createBoldPreset(t, s)

	form := plotSettingsValues()
	form.Set("preset_id", itoa(presetID))
	rr := plotSettingsFragment(t, s, "/plot-settings", form)
	require.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()

	require.Contains(t, body, `id="plot-settings"`)
	for name, want := range map[string]string{
		"speed_pendown":  "15",
		"speed_penup":    "80",
		"accel":          "90",
		"pen_pos_down":   "30",
		"pen_pos_up":     "65",
		"pen_rate_lower": "40",
		"pen_rate_raise": "45",
		"pen_delay_down": "100",
		"pen_delay_up":   "120",
	} {
		require.Contains(t, body, `name="`+name+`" value="`+want+`"`, "input %s must hold the Preset's value", name)
	}
	require.Contains(t, body, `<option value="true" selected>on</option>`)
	require.Contains(t, body, `<option value="`+itoa(presetID)+`" selected>bold</option>`)
	require.NotContains(t, body, "(modified)")
}

func TestChoosingNoPresetKeepsCurrentValues(t *testing.T) {
	s := newTestServer(t)
	createBoldPreset(t, s)

	form := plotSettingsValues()
	form.Set("preset_id", "")
	form.Set("pen_pos_down", "33")
	form.Set("const_speed", "true")
	rr := plotSettingsFragment(t, s, "/plot-settings", form)
	require.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()

	require.Contains(t, body, `name="pen_pos_down" value="33"`)
	require.Contains(t, body, `name="accel" value="75"`)
	require.Contains(t, body, `<option value="true" selected>on</option>`)
	require.Contains(t, body, `<option value="" selected>None</option>`)
}

func TestEditingValueAfterChoosingPresetShowsModified(t *testing.T) {
	s := newTestServer(t)
	presetID := createBoldPreset(t, s)

	form := plotSettingsValues()
	form.Set("preset_id", itoa(presetID))
	body := plotSettingsFragment(t, s, "/plot-settings", form).Body.String()
	require.NotContains(t, body, "(modified)")

	// The page now holds the Preset's values; the operator edits one.
	filled := url.Values{
		"preset_id":      {itoa(presetID)},
		"speed_pendown":  {"15"},
		"speed_penup":    {"80"},
		"accel":          {"90"},
		"pen_pos_down":   {"30"},
		"pen_pos_up":     {"65"},
		"pen_rate_lower": {"40"},
		"pen_rate_raise": {"45"},
		"pen_delay_down": {"100"},
		"pen_delay_up":   {"120"},
		"const_speed":    {"true"},
	}
	rr := plotSettingsFragment(t, s, "/plot-settings/preset-selector", filled)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), `selected>bold</option>`)
	require.NotContains(t, rr.Body.String(), "(modified)")

	filled.Set("pen_pos_down", "35")
	rr = plotSettingsFragment(t, s, "/plot-settings/preset-selector", filled)
	require.Contains(t, rr.Body.String(), `selected>bold (modified)</option>`)
	require.NotContains(t, rr.Body.String(), `name="pen_pos_down"`, "only the selector is re-rendered")
}
