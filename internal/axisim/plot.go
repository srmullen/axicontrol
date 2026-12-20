//go:build unix

package axisim

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/srmullen/axicontrol/internal/svg"
)

// Plotting: --mode plot and --mode layers run a plotRun over its units of
// work, one drawable element each (see Plotting in the axisim spec).

// runningPlot is the plot in progress, recorded in State so its progress
// is visible live and other calls can see the device is busy.
type runningPlot struct {
	PID        int    `json:"pid"`
	File       string `json:"file"`
	UnitsDone  int    `json:"units_done"`
	UnitsTotal int    `json:"units_total"`
}

// plotScope is which of a document's drawables a plot covers: all of them
// (mode plot), or Layer's (mode layers).
type plotScope struct {
	Mode  string `json:"mode"`
	Layer int    `json:"layer,omitempty"`
}

// The --mode values that plot.
const (
	modePlot    = "plot"
	modeLayers  = "layers"
	modeResPlot = "res_plot"
)

// startsPlot reports whether the call starts a fresh plot of an SVG
// (--mode plot or --mode layers).
func (c call) startsPlot() bool {
	return c.mode == modePlot || c.mode == modeLayers
}

// plots reports whether the call runs the plot loop: a fresh plot, or a
// res_plot resuming one.
func (c call) plots() bool {
	return c.startsPlot() || c.mode == modeResPlot
}

// scopeOf returns the plot scope of a plot or layers call.
func scopeOf(c call) plotScope {
	if c.mode == modeLayers {
		return plotScope{Mode: modeLayers, Layer: c.layer}
	}
	return plotScope{Mode: modePlot}
}

// layered reports whether the scope is one Layer rather than everything.
func (s plotScope) layered() bool {
	return s.Mode == modeLayers
}

// unitsInScope counts the units of work for scope in the SVG document
// source: one per drawable element, using internal/svg's Layer rules so
// axisim and axicontrol agree on what Layer N contains. A Layer that
// doesn't exist has no units.
func unitsInScope(source []byte, scope plotScope) (int, error) {
	drawables, err := svg.Drawables(source)
	if err != nil {
		return 0, err
	}
	if !scope.layered() {
		return len(drawables), nil
	}
	n := 0
	for _, d := range drawables {
		if d.InLayer && d.Layer == scope.Layer {
			n++
		}
	}
	return n, nil
}

// plotRun is one run of the plot loop: the source document, its scope,
// how many of its units are already done (non-zero when resuming), and
// where the checkpoint goes.
type plotRun struct {
	file       string // the input file named on the command line
	source     []byte // the source SVG document (never a checkpoint)
	scope      plotScope
	unitsDone  int
	unitsTotal int
	outputFile string // -o; empty writes no checkpoint
}

// newPlotRun starts a fresh plot of a plot or layers call's input file.
func newPlotRun(c call) (plotRun, error) {
	if c.inputFile == "" {
		return plotRun{}, errors.New("no input SVG file given")
	}
	source, err := os.ReadFile(c.inputFile)
	if err != nil {
		return plotRun{}, fmt.Errorf("read input: %w", err)
	}
	scope := scopeOf(c)
	total, err := unitsInScope(source, scope)
	if err != nil {
		return plotRun{}, fmt.Errorf("input %s: %w", c.inputFile, err)
	}
	return plotRun{file: c.inputFile, source: source, scope: scope, unitsTotal: total, outputFile: c.outputFile}, nil
}

// plot runs --mode plot and --mode layers.
func plot(req deviceRequest) error {
	run, err := newPlotRun(req.call)
	if err != nil {
		return err
	}
	return runPlot(req, run)
}

// runPlot is the plot loop: it records the running plot, plots each
// remaining unit (one state update per unit, so progress is live), then
// finishes cleanly. Checks between units (an interrupt, a fail-after)
// belong at the top of the loop body: an interrupt is honoured there, so
// the unit in progress always finishes first. If the running-plot record
// vanishes meanwhile (sim reset, or stale-plot recovery by another call),
// the plot is aborted and leaves the state alone.
func runPlot(req deviceRequest, run plotRun) error {
	if err := req.st.update(func(s *State) error {
		s.startMove()
		s.Plot = &runningPlot{PID: os.Getpid(), File: run.file, UnitsDone: run.unitsDone, UnitsTotal: run.unitsTotal}
		return nil
	}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(req.out, "axisim: plotting %s: %d of %d units to go\n", run.file, run.unitsTotal-run.unitsDone, run.unitsTotal)

	startDone := run.unitsDone
	for run.unitsDone < run.unitsTotal {
		if req.ctx.Err() != nil {
			return interruptPlot(req, run)
		}
		if f := req.failAfter; f != nil && run.unitsDone-startDone >= *f.After {
			return failPlot(req, run, f.Message)
		}
		time.Sleep(req.env.unitDuration)
		i := run.unitsDone
		if err := updateRunningPlot(req.st, func(s *State) {
			s.Pen = PenDown
			s.TruePosition = unitPoint(s.Origin, i)
			s.Plot.UnitsDone = i + 1
		}); err != nil {
			return err
		}
		run.unitsDone++
	}
	return finishPlot(req, run)
}

// errPlotAborted fails a plot whose running-plot record was cleared from
// under it, by `sim reset` or by another call resolving it as stale.
var errPlotAborted = errors.New("plot aborted: its running plot was cleared from the device state (sim reset, or resolved as stale by another call)")

// updateRunningPlot applies fn to the state if this process's plot is
// still the running plot, and otherwise changes nothing and returns
// errPlotAborted.
func updateRunningPlot(st *store, fn func(*State)) error {
	return st.update(func(s *State) error {
		if s.Plot == nil || s.Plot.PID != os.Getpid() {
			return errPlotAborted
		}
		fn(s)
		return nil
	})
}

// endPlot is how every plot ends, cleanly or not: pen up, no running plot.
func (s *State) endPlot() {
	s.Pen = PenUp
	s.Plot = nil
}

// finishPlot ends a plot that drew every unit: pen up, carriage back at
// the Origin, running plot cleared, and a completed checkpoint at -o.
func finishPlot(req deviceRequest, run plotRun) error {
	if err := updateRunningPlot(req.st, func(s *State) {
		s.endPlot()
		s.TruePosition = s.Origin
	}); err != nil {
		return err
	}
	if err := writeCheckpoint(run); err != nil {
		return err
	}
	_, err := fmt.Fprintf(req.out, "axisim: plot complete (%d units)\n", run.unitsTotal)
	return err
}

// errInterrupted fails a plot stopped by an interrupt (SIGINT): like real
// axicli after a keyboard-interrupt pause, the call exits non-zero after
// writing its checkpoint.
var errInterrupted = errors.New("plot interrupted")

// interruptPlot ends a plot stopped between units: pen up, the carriage
// left where it stopped, running plot cleared, and a partial checkpoint at
// -o so res_plot can carry on.
func interruptPlot(req deviceRequest, run plotRun) error {
	if err := updateRunningPlot(req.st, (*State).endPlot); err != nil {
		return err
	}
	if err := writeCheckpoint(run); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(req.out, "axisim: plot interrupted after %d of %d units\n", run.unitsDone, run.unitsTotal)
	return errInterrupted
}

// resPlot runs --mode res_plot: it resumes the plot a checkpoint records,
// plotting only the units not yet done. A completed checkpoint finishes at
// once with nothing to draw.
func resPlot(req deviceRequest) error {
	c := req.call
	if c.inputFile == "" {
		return errors.New("no checkpoint file given")
	}
	data, err := os.ReadFile(c.inputFile)
	if err != nil {
		return fmt.Errorf("read checkpoint: %w", err)
	}
	source, p, err := decodeCheckpoint(data)
	if err != nil {
		return fmt.Errorf("input %s: %w", c.inputFile, err)
	}
	return runPlot(req, plotRun{
		file: p.File, source: source, scope: p.Scope,
		unitsDone: p.UnitsDone, unitsTotal: p.UnitsTotal, outputFile: c.outputFile,
	})
}

// failPlot ends a plot that a fail-next --after stopped partway: pen up,
// the carriage left where the last unit put it, running plot cleared.
func failPlot(req deviceRequest, run plotRun, msg string) error {
	if err := updateRunningPlot(req.st, (*State).endPlot); err != nil {
		return err
	}
	return fmt.Errorf("%s (after %d of %d units)", msg, run.unitsDone, run.unitsTotal)
}

// unitPoint is where unit i leaves the carriage: a made-up but
// deterministic point within a 200 x 150 mm drawing area from origin.
func unitPoint(origin Point, i int) Point {
	return Point{
		X: origin.X + float64(10+(i*37)%180),
		Y: origin.Y + float64(10+(i*53)%130),
	}
}
