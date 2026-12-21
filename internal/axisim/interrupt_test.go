//go:build unix

package axisim_test

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/srmullen/axicontrol/internal/axisim"
)

// runCtx is run with a context, cancelled as SIGINT would.
func (s *sim) runCtx(ctx context.Context, args ...string) result {
	var out bytes.Buffer
	code := axisim.Run(ctx, args, func(k string) string { return s.env[k] }, &out, &out)
	return result{code: code, out: out.String()}
}

// interruptAfter runs args, cancelling the context (SIGINT) once the
// running plot has done at least n units, and returns the result.
func (s *sim) interruptAfter(n int, args ...string) result {
	s.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan result)
	go func() { done <- s.runCtx(ctx, args...) }()
	require.Eventually(s.t, func() bool {
		st := s.state()
		return st.Plot != nil && st.Plot.UnitsDone >= n
	}, 5*time.Second, 2*time.Millisecond)
	cancel()
	return <-done
}

func TestInterruptWritesAPartialCheckpointAndExits1(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "30"
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")

	r := s.interruptAfter(2, writeSVG(t, layeredSVG), "--mode", "plot", "-o", ckpt)

	assert.Equal(t, 1, r.code, r.out)
	p := readCheckpoint(t, ckpt)
	assert.Equal(t, "plot", p.Mode)
	assert.Equal(t, 5, p.UnitsTotal)
	assert.False(t, p.Complete)
	assert.GreaterOrEqual(t, p.UnitsDone, 2, "units done before the interrupt are kept")
	assert.Less(t, p.UnitsDone, 5, "the plot stops before the end")
	st := s.state()
	assert.Equal(t, "up", st.Pen)
	assert.Nil(t, st.Plot, "the running plot is cleared")
	assert.NotEqual(t, st.Origin, st.TruePosition, "the carriage stays where it stopped")
}

func TestInterruptFinishesTheCurrentUnit(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "200"
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")

	// Cancel as soon as unit 1 is done: unit 2 is then in progress.
	r := s.interruptAfter(1, writeSVG(t, layeredSVG), "--mode", "plot", "-o", ckpt)

	assert.Equal(t, 1, r.code, r.out)
	assert.Equal(t, 2, readCheckpoint(t, ckpt).UnitsDone, "the unit in progress is finished, then the plot stops")
}

func TestInterruptBeforeAnyUnitIsAPartialCheckpoint(t *testing.T) {
	s := newSim(t)
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	r := s.runCtx(ctx, writeSVG(t, layeredSVG), "--mode", "plot", "-o", ckpt)

	assert.Equal(t, 1, r.code, r.out)
	assert.Equal(t, progress{Mode: "plot", UnitsTotal: 5}, readCheckpoint(t, ckpt))
}

func TestResumePlotsOnlyTheRemainingUnits(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "30"
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")
	r := s.interruptAfter(2, writeSVG(t, layeredSVG), "--mode", "plot", "-o", ckpt)
	require.Equal(t, 1, r.code, r.out)
	done := readCheckpoint(t, ckpt).UnitsDone

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resumed := make(chan result)
	go func() { resumed <- s.runCtx(ctx, ckpt, "--mode", "res_plot", "-o", ckpt) }()
	var lowest = -1
	for {
		select {
		case r = <-resumed:
		default:
			if st := s.state(); st.Plot != nil && (lowest < 0 || st.Plot.UnitsDone < lowest) {
				lowest = st.Plot.UnitsDone
			}
			time.Sleep(2 * time.Millisecond)
			continue
		}
		break
	}

	require.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, fmt.Sprintf("%d of 5 units to go", 5-done))
	assert.GreaterOrEqual(t, lowest, done, "no unit already done is redrawn")
	assert.Equal(t, progress{Mode: "plot", UnitsDone: 5, UnitsTotal: 5, Complete: true}, readCheckpoint(t, ckpt))
	st := s.state()
	assert.Equal(t, "up", st.Pen)
	assert.Equal(t, st.Origin, st.TruePosition)
	assert.Nil(t, st.Plot)
}

func TestInterruptedResumeCanBeResumedAgain(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "30"
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")
	// Layer 2 has eight drawables, Layer 1 one.
	src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape">
  <g inkscape:groupmode="layer" inkscape:label="1"><path d="M0 0"/></g>
  <g inkscape:groupmode="layer" inkscape:label="2">`+strings.Repeat(`<path d="M0 0"/>`, 8)+`</g>
</svg>`)

	r := s.interruptAfter(2, src, "--mode", "layers", "--layer", "2", "-o", ckpt)
	require.Equal(t, 1, r.code, r.out)
	first := readCheckpoint(t, ckpt).UnitsDone
	r = s.interruptAfter(first+2, ckpt, "--mode", "res_plot", "-o", ckpt)
	require.Equal(t, 1, r.code, r.out)
	second := readCheckpoint(t, ckpt)
	require.Greater(t, second.UnitsDone, first)
	require.False(t, second.Complete)
	r = s.run(ckpt, "--mode", "res_plot", "-o", ckpt)

	require.Equal(t, 0, r.code, r.out)
	assert.Contains(t, r.out, fmt.Sprintf("%d of 8 units to go", 8-second.UnitsDone))
	assert.Equal(t, progress{Mode: "layers", Layer: "2", UnitsDone: 8, UnitsTotal: 8, Complete: true}, readCheckpoint(t, ckpt))
}

func TestResumeOfACompletedCheckpointSucceedsAtOnce(t *testing.T) {
	s := newSim(t)
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")
	s.ok(writeSVG(t, layeredSVG), "--mode", "plot", "-o", ckpt)
	s.env["AXISIM_UNIT_MS"] = "1000"

	start := time.Now()
	s.ok(ckpt, "--mode", "res_plot", "-o", ckpt)

	assert.Less(t, time.Since(start), 500*time.Millisecond)
	assert.Equal(t, progress{Mode: "plot", UnitsDone: 5, UnitsTotal: 5, Complete: true}, readCheckpoint(t, ckpt))
	st := s.state()
	assert.Nil(t, st.Plot)
	assert.Equal(t, st.Origin, st.TruePosition)
}

func TestResumeWithoutACheckpointFails(t *testing.T) {
	s := newSim(t)

	assert.NotEqual(t, 0, s.run("--mode", "res_plot").code)
	assert.NotEqual(t, 0, s.run(writeSVG(t, layeredSVG), "--mode", "res_plot").code, "a plain SVG has no progress to resume")
}
