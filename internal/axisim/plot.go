package axisim

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/srmullen/axicontrol/internal/svg"
)

// Plotting: --mode plot and --mode layers run a plotJob over its units of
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

// scopeOf returns the plot scope of a plot or layers call.
func scopeOf(c call) plotScope {
	if c.mode == "layers" {
		return plotScope{Mode: "layers", Layer: c.layer}
	}
	return plotScope{Mode: "plot"}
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
	if scope.Mode != "layers" {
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

// plotJob is one run of the plot loop: the source document, its scope,
// how many of its units are already done (non-zero when resuming), and
// where the checkpoint goes.
type plotJob struct {
	file       string // the input file named on the command line
	source     []byte // the source SVG document (never a checkpoint)
	scope      plotScope
	unitsDone  int
	unitsTotal int
	outputFile string // -o; empty writes no checkpoint
}

// newPlotJob starts a fresh plot of a plot or layers call's input file.
func newPlotJob(c call) (plotJob, error) {
	if c.inputFile == "" {
		return plotJob{}, errors.New("no input SVG file given")
	}
	source, err := os.ReadFile(c.inputFile)
	if err != nil {
		return plotJob{}, fmt.Errorf("read input: %w", err)
	}
	scope := scopeOf(c)
	total, err := unitsInScope(source, scope)
	if err != nil {
		return plotJob{}, fmt.Errorf("input %s: %w", c.inputFile, err)
	}
	return plotJob{file: c.inputFile, source: source, scope: scope, unitsTotal: total, outputFile: c.outputFile}, nil
}

// plot runs --mode plot and --mode layers.
func plot(req deviceRequest) error {
	job, err := newPlotJob(req.call)
	if err != nil {
		return err
	}
	return runPlot(req, job)
}

// runPlot is the plot loop: it records the running plot, plots each
// remaining unit (one state update per unit, so progress is live), then
// finishes cleanly. Checks between units (an interrupt, a fail-after)
// belong at the top of the loop body: an interrupt is honoured there, so
// the unit in progress always finishes first.
func runPlot(req deviceRequest, job plotJob) error {
	if err := req.st.update(func(s *State) error {
		s.startMove()
		s.Plot = &runningPlot{PID: os.Getpid(), File: job.file, UnitsDone: job.unitsDone, UnitsTotal: job.unitsTotal}
		return nil
	}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(req.out, "axisim: plotting %s: %d of %d units to go\n", job.file, job.unitsTotal-job.unitsDone, job.unitsTotal)

	startDone := job.unitsDone
	for job.unitsDone < job.unitsTotal {
		if req.ctx.Err() != nil {
			return interruptPlot(req, job)
		}
		if f := req.failAfter; f != nil && job.unitsDone-startDone >= *f.After {
			return failPlot(req, job, f.Message)
		}
		time.Sleep(req.env.unitDuration)
		i := job.unitsDone
		if err := req.st.update(func(s *State) error {
			s.Pen = PenDown
			s.TruePosition = unitPoint(s.Origin, i)
			s.Plot.UnitsDone = i + 1
			return nil
		}); err != nil {
			return err
		}
		job.unitsDone++
	}
	return finishPlot(req, job)
}

// finishPlot ends a plot that drew every unit: pen up, carriage back at
// the Origin, running plot cleared, and a completed checkpoint at -o.
func finishPlot(req deviceRequest, job plotJob) error {
	if err := req.st.update(func(s *State) error {
		s.Pen = PenUp
		s.TruePosition = s.Origin
		s.Plot = nil
		return nil
	}); err != nil {
		return err
	}
	if err := writeCheckpoint(job); err != nil {
		return err
	}
	_, err := fmt.Fprintf(req.out, "axisim: plot complete (%d units)\n", job.unitsTotal)
	return err
}

// errInterrupted fails a plot stopped by an interrupt (SIGINT): like real
// axicli after a keyboard-interrupt pause, the call exits non-zero after
// writing its checkpoint.
var errInterrupted = errors.New("plot interrupted")

// interruptPlot ends a plot stopped between units: pen up, the carriage
// left where it stopped, running plot cleared, and a partial checkpoint at
// -o so res_plot can carry on.
func interruptPlot(req deviceRequest, job plotJob) error {
	if err := req.st.update(func(s *State) error {
		s.Pen = PenUp
		s.Plot = nil
		return nil
	}); err != nil {
		return err
	}
	if err := writeCheckpoint(job); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(req.out, "axisim: plot interrupted after %d of %d units\n", job.unitsDone, job.unitsTotal)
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
	return runPlot(req, plotJob{
		file: p.File, source: source, scope: p.Scope,
		unitsDone: p.UnitsDone, unitsTotal: p.UnitsTotal, outputFile: c.outputFile,
	})
}

// failPlot ends a plot that a fail-next --after stopped partway: pen up,
// the carriage left where the last unit put it, running plot cleared.
func failPlot(req deviceRequest, job plotJob, msg string) error {
	if err := req.st.update(func(s *State) error {
		s.Pen = PenUp
		s.Plot = nil
		return nil
	}); err != nil {
		return err
	}
	return fmt.Errorf("%s (after %d of %d units)", msg, job.unitsDone, job.unitsTotal)
}

// unitPoint is where unit i leaves the carriage: a made-up but
// deterministic point within a 200 x 150 mm drawing area from origin.
func unitPoint(origin Point, i int) Point {
	return Point{
		X: origin.X + float64(10+(i*37)%180),
		Y: origin.Y + float64(10+(i*53)%130),
	}
}
