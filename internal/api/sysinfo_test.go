package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandleSysinfoSuccess(t *testing.T) {
	s := NewServer(nil, newTestFileStore(t), "", "axicli", testLogger())
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("model: AxiDraw V3\n"), nil
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sysinfo", nil)
	s.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, []string{"--mode", "sysinfo"}, gotArgs, "no device path configured, should not pass --port")

	var body struct {
		Output string `json:"output"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "model: AxiDraw V3\n", body.Output)
}

func TestHandleSysinfoPassesDevicePath(t *testing.T) {
	s := NewServer(nil, newTestFileStore(t), "/dev/axidraw", "axicli", testLogger())
	var gotArgs []string
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		gotArgs = args
		return []byte("ok"), nil
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sysinfo", nil)
	s.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, []string{"--mode", "sysinfo", "--port", "/dev/axidraw"}, gotArgs)
}

func TestHandleSysinfoCommandFailure(t *testing.T) {
	s := NewServer(nil, newTestFileStore(t), "", "axicli", testLogger())
	s.runAxicli = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("device not found"), errors.New("exit status 1")
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sysinfo", nil)
	s.ServeHTTP(rr, req)

	require.Equal(t, http.StatusBadGateway, rr.Code)

	var body struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Contains(t, body.Error, "exit status 1")
}

// The configured axicli program (e.g. axisim) is what actually runs: its
// combined stdout and stderr come back as the sysinfo output.
func TestHandleSysinfoRunsConfiguredAxicliBin(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fake-axicli")
	script := "#!/bin/sh\necho \"args: $*\"\necho \"from stderr\" >&2\n"
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))

	s := NewServer(nil, newTestFileStore(t), "/dev/axidraw", bin, testLogger())

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/sysinfo", nil)
	s.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	var body struct {
		Output string `json:"output"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Contains(t, body.Output, "args: --mode sysinfo --port /dev/axidraw")
	assert.Contains(t, body.Output, "from stderr")
}
