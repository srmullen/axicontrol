---
name: axicontrol-axisim-04-pause-cancel-resume
description: Axisim SIGINT pause/cancel writes a partial checkpoint and exits 1; res_plot resumes
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
parent: axicontrol-axisim
depends-on: axicontrol-axisim-03-plot-and-layers
---

## Parent

`axicontrol-axisim`. See ADR-0008 (checkpoints) and `axicontrol-axicli-sigint-exit-code`.

## What to build

Pause, Resume and Cancel on the print page work end to end through axicontrol's real interrupt path. After a pause the carriage is away from home and the Tracked Position becomes unknown, as with real hardware.

- **Interrupt:** context cancellation (SIGINT) is honoured between units. Axisim finishes the current unit, raises the pen, writes a checkpoint to `-o` (source document plus units done), clears the running plot, and **exits 1**. That matches real axicli, which exits 1 after a keyboard-interrupt pause and writes `-o` first; see `axicontrol-axicli-sigint-exit-code`.
- **Position after an interrupt:** the True Position stays wherever the carriage stopped.
- **Resume:** `--mode res_plot <checkpoint>` reads the progress metadata and plots only the units not yet done, then finishes as a clean plot (pen up, back at the Origin, completed checkpoint to `-o`, exit 0). It can itself be interrupted and resumed again.
- **Already complete:** resuming a completed checkpoint succeeds at once with nothing to draw.

## Acceptance criteria

- [ ] Cancelling the context mid-plot finishes the current unit, then pen up, partial checkpoint to `-o`, exit 1
- [ ] The True Position after an interrupt is the last unit's point, not the Origin
- [ ] `res_plot` on a partial checkpoint plots exactly the remaining units, never redrawing any, and ends at the Origin with exit 0
- [ ] Interrupting a `res_plot` and resuming again completes the original plot
- [ ] `res_plot` on a completed checkpoint exits 0 at once
- [ ] Manual check: Pause, Resume and Cancel work on the print page against `axisim` with the default unit time

## Blocked by

- `axicontrol-axisim-03-plot-and-layers`

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.

Not done: the manual check of Pause, Resume and Cancel on the print page against `axisim` needs a person.
