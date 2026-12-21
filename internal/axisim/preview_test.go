//go:build unix

package axisim_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreviewReportsUnitsTimesUnitDuration(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "250"
	src := writeSVG(t, layeredSVG)

	r := s.run(src, "--mode", "plot", "--speed_pendown", "25", "--preview", "--report_time")

	assert.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "Estimated print time: 1.25s", "5 units x 250 ms")
}

func TestPreviewOfALayerCountsOnlyThatLayer(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "250"
	src := writeSVG(t, layeredSVG)

	r := s.run(src, "--mode", "layers", "--layer", "2", "--preview", "--report_time")

	assert.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "Estimated print time: 500ms", "2 units in Layer 2 x 250 ms")
}

func TestPreviewLeavesDeviceStateAndWritesNoOutputFile(t *testing.T) {
	s := newSim(t)
	s.ok(manual("enable_xy")...)
	s.ok(manual("walk_x", "--dist", "15")...)
	before := s.state()
	src := writeSVG(t, layeredSVG)
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")

	r := s.run(src, "--mode", "plot", "--preview", "-o", ckpt)

	require.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "Estimated print time", "an estimate prints without --report_time too")
	after := s.state()
	assert.Equal(t, len(before.Calls)+1, len(after.Calls), "the preview is logged")
	after.Calls, before.Calls = nil, nil
	assert.Equal(t, before, after)
	assert.NoFileExists(t, ckpt)
}

func TestPreviewTakesNoSimulatedTime(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "60000"
	src := writeSVG(t, layeredSVG)

	start := time.Now()
	r := s.run(src, "--mode", "plot", "--preview", "--report_time")

	assert.Equal(t, 0, r.code, r.out)
	assert.Less(t, time.Since(start), time.Second)
	assert.Contains(t, r.out, "Estimated print time: 5m0s")
}

func TestPreviewSucceedsWhileAPlotIsRunning(t *testing.T) {
	s := newSim(t)
	done := startSlowPlot(t, s)

	r := s.run(writeSVG(t, layeredSVG), "--mode", "plot", "--preview", "--report_time")

	assert.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, "Estimated print time: 500ms", "5 units x 100 ms")
	assert.NotNil(t, s.state().Plot, "the running plot carries on")
	require.Equal(t, 0, (<-done).code)
}

func TestPreviewSucceedsWhileDisconnectedAndLeavesFailNextPending(t *testing.T) {
	s := newSim(t)
	s.ok("sim", "disconnect")
	src := writeSVG(t, layeredSVG)

	r := s.run(src, "--mode", "layers", "--layer", "1", "--preview", "--report_time")
	assert.Equal(t, 0, r.code, r.out)

	s.ok("sim", "reconnect")
	s.ok("sim", "fail-next", "--message", "boom")
	r = s.run(src, "--mode", "plot", "--preview")
	assert.Equal(t, 0, r.code, r.out)

	r = s.run("--mode", "toggle")
	assert.NotEqual(t, 0, r.code, "the fail-next is still waiting for a device call")
	assert.Contains(t, r.out, "boom")
}
