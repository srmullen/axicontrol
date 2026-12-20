//go:build unix

package axisim

import (
	"fmt"
	"time"
)

// preview runs a --preview call (with or without --report_time) of a plot
// or layers call: it counts the units in scope and prints the time the
// plot would take, units x AXISIM_UNIT_MS. It reads no device state,
// takes no simulated time, and writes no -o.
func preview(req deviceRequest) error {
	if !req.call.startsPlot() {
		return notSimulated("--preview with --mode %s", req.call.mode)
	}
	run, err := newPlotRun(req.call)
	if err != nil {
		return err
	}
	estimate := time.Duration(run.unitsTotal) * req.env.unitDuration
	_, err = fmt.Fprintf(req.out, "axisim: preview of %s, %d units; nothing was plotted\nEstimated print time: %s\n", run.file, run.unitsTotal, estimate)
	return err
}
