//go:build unix

package axisim_test

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/srmullen/axicontrol/internal/svg"
)

// layeredSVG has five drawables: one outside any Layer, two in Layer 1
// (split across two groups sharing the number) and two in Layer 2.
const layeredSVG = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" width="100" height="100">
  <rect width="10" height="10"/>
  <g inkscape:groupmode="layer" inkscape:label="1 black"><path d="M0 0 L1 1"/></g>
  <g inkscape:groupmode="layer" inkscape:label="2 red"><circle r="3"/><text>label</text><line x2="5"/></g>
  <g inkscape:groupmode="layer" inkscape:label="1-outlines"><g><ellipse rx="1" ry="2"/></g></g>
</svg>`

// writeSVG writes content to a temp file and returns its path.
func writeSVG(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "drawing.svg")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func TestPlotRunsToACleanFinish(t *testing.T) {
	s := newSim(t)
	s.ok("--mode", "manual", "--manual_cmd", "enable_xy")
	s.ok(manual("walk_x", "--dist", "20")...)
	s.ok(manual("disable_xy")...)
	src := writeSVG(t, layeredSVG)
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")

	s.ok(src, "--mode", "plot", "--speed_pendown", "25", "-o", ckpt)

	st := s.state()
	assert.Equal(t, "up", st.Pen)
	assert.True(t, st.MotorsOn, "a plot with the motors off powers them first")
	assert.Equal(t, point{20, 0}, st.Origin, "powering the motors moves the Origin")
	assert.Equal(t, st.Origin, st.TruePosition)
	assert.Nil(t, st.Plot)
}

func TestPlotWritesProgressAfterEveryUnit(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "40"
	src := writeSVG(t, layeredSVG)

	start := time.Now()
	done := make(chan result)
	go func() { done <- s.run(src, "--mode", "plot", "-o", filepath.Join(t.TempDir(), "ckpt.svg")) }()

	var seen []int
	require.Eventually(t, func() bool {
		st := s.state()
		if st.Plot == nil {
			return false
		}
		assert.Equal(t, os.Getpid(), st.Plot.PID)
		assert.Equal(t, src, st.Plot.File)
		assert.Equal(t, 5, st.Plot.UnitsTotal)
		if n := st.Plot.UnitsDone; n > 0 && !slices.Contains(seen, n) {
			seen = append(seen, n)
			assert.Equal(t, "down", st.Pen)
			assert.NotEqual(t, st.Origin, st.TruePosition, "unit %d moves the carriage", n)
		}
		return st.Plot.UnitsDone >= 4
	}, 5*time.Second, 5*time.Millisecond)

	r := <-done
	require.Equal(t, 0, r.code, r.out)
	assert.GreaterOrEqual(t, time.Since(start), 5*40*time.Millisecond, "each unit takes AXISIM_UNIT_MS")
	assert.GreaterOrEqual(t, len(seen), 3, "progress is visible unit by unit, saw %v", seen)
	assert.Nil(t, s.state().Plot)
}

func TestUnitMSZeroPlotsInstantly(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "0"
	many := "<svg xmlns=\"http://www.w3.org/2000/svg\">" + strings.Repeat("<path d=\"M0 0\"/>", 200) + "</svg>"

	start := time.Now()
	s.ok(writeSVG(t, many), "--mode", "plot", "-o", filepath.Join(t.TempDir(), "ckpt.svg"))

	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestBadUnitMSFails(t *testing.T) {
	s := newSim(t)
	s.env["AXISIM_UNIT_MS"] = "fast"

	r := s.run(writeSVG(t, layeredSVG), "--mode", "plot")

	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.out, "AXISIM_UNIT_MS")
}

// progress is the axisim progress metadata in a checkpoint.
type progress struct {
	Mode       string `xml:"mode,attr"`
	Layer      string `xml:"layer,attr"`
	UnitsDone  int    `xml:"units-done,attr"`
	UnitsTotal int    `xml:"units-total,attr"`
	Complete   bool   `xml:"complete,attr"`
}

// readCheckpoint requires path to be a valid SVG document carrying axisim
// progress metadata, and returns the metadata.
func readCheckpoint(t *testing.T, path string) progress {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc struct {
		XMLName  xml.Name
		Progress []progress `xml:"progress"`
	}
	require.NoError(t, xml.Unmarshal(data, &doc), string(data))
	require.Equal(t, "svg", doc.XMLName.Local)
	require.Equal(t, "http://www.w3.org/2000/svg", doc.XMLName.Space)
	require.Len(t, doc.Progress, 1, string(data))
	return doc.Progress[0]
}

func TestPlotWritesACompletedCheckpoint(t *testing.T) {
	s := newSim(t)
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")

	s.ok(writeSVG(t, layeredSVG), "--mode", "plot", "-o", ckpt)

	assert.Equal(t, progress{Mode: "plot", UnitsDone: 5, UnitsTotal: 5, Complete: true}, readCheckpoint(t, ckpt))
	data, err := os.ReadFile(ckpt)
	require.NoError(t, err)
	assert.Contains(t, string(data), `inkscape:label="1-outlines"`, "the source document is kept")
	assert.Contains(t, string(data), `<circle r="3"/>`)
}

func TestLayersPlotsOnlyThatLayersElements(t *testing.T) {
	// Layer 1 is split across two groups and one element sits in a plain
	// group inside it; Layer 2's text isn't drawable; the rect is in no
	// Layer.
	tests := map[string]struct {
		layer string
		units int
	}{
		"layer 1": {"1", 2},
		"layer 2": {"2", 2},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := newSim(t)
			ckpt := filepath.Join(t.TempDir(), "ckpt.svg")

			s.ok(writeSVG(t, layeredSVG), "--mode", "layers", "--layer", tc.layer, "-o", ckpt)

			assert.Equal(t, progress{Mode: "layers", Layer: tc.layer, UnitsDone: tc.units, UnitsTotal: tc.units, Complete: true}, readCheckpoint(t, ckpt))
			st := s.state()
			assert.Equal(t, "up", st.Pen)
			assert.Equal(t, st.Origin, st.TruePosition)
			assert.Nil(t, st.Plot)
		})
	}
}

// Layer membership follows axicontrol's layer discovery: every Layer
// DiscoverLayers finds gets exactly the drawables IsolateLayer keeps in it,
// including the sublayer edge cases.
func TestLayersMatchAxicontrolLayerDiscovery(t *testing.T) {
	const nested = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape">
  <g inkscape:groupmode="layer" inkscape:label="3 outer">
    <path d="M0 0"/>
    <g inkscape:groupmode="layer" inkscape:label="3-sub"><path d="M0 0"/><rect width="1" height="1"/></g>
    <g inkscape:groupmode="layer" inkscape:label="4 inner"><path d="M0 0"/></g>
  </g>
  <g inkscape:groupmode="layer" inkscape:label="4 top"><polygon points="0,0 1,1 1,0"/></g>
</svg>`
	layers, err := svg.DiscoverLayers([]byte(nested))
	require.NoError(t, err)
	require.Equal(t, []int{3, 4}, svg.Numbers(layers))

	want := map[int]int{3: 3, 4: 1}
	for _, n := range svg.Numbers(layers) {
		s := newSim(t)
		ckpt := filepath.Join(t.TempDir(), "ckpt.svg")
		s.ok(writeSVG(t, nested), "--mode", "layers", "--layer", strconv.Itoa(n), "-o", ckpt)
		assert.Equal(t, want[n], readCheckpoint(t, ckpt).UnitsTotal, "layer %d", n)
	}
}

func TestMissingLayerPlotsNothingAndSucceeds(t *testing.T) {
	s := newSim(t)
	s.ok("--mode", "manual", "--manual_cmd", "enable_xy")
	ckpt := filepath.Join(t.TempDir(), "ckpt.svg")

	r := s.run(writeSVG(t, layeredSVG), "--mode", "layers", "--layer", "9", "-o", ckpt)

	require.Equal(t, 0, r.code, r.out)
	assert.Equal(t, progress{Mode: "layers", Layer: "9", Complete: true}, readCheckpoint(t, ckpt))
	st := s.state()
	assert.Equal(t, "up", st.Pen)
	assert.Equal(t, point{0, 0}, st.TruePosition)
	assert.Nil(t, st.Plot)
}

func TestPlotWithoutAnInputFileFails(t *testing.T) {
	s := newSim(t)

	assert.NotEqual(t, 0, s.run("--mode", "plot").code)
	assert.NotEqual(t, 0, s.run(filepath.Join(t.TempDir(), "missing.svg"), "--mode", "plot").code)
	assert.NotEqual(t, 0, s.run(writeSVG(t, "not svg"), "--mode", "plot").code)
	assert.Nil(t, s.state().Plot)
}
