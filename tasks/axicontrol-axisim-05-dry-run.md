---
name: axicontrol-axisim-05-dry-run
description: Axisim --preview --report_time estimates without touching device state
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
parent: axicontrol-axisim
depends-on: axicontrol-axisim-03-plot-and-layers
---

## Parent

`axicontrol-axisim`

## What to build

A dry run works against Axisim as it does on the real tool. `--preview` (with or without `--report_time`) on a `plot` or `layers` call never touches device state, never waits, writes no `-o`, and is never refused as busy or disconnected. It prints a time estimate of units in scope × `AXISIM_UNIT_MS`.

## Acceptance criteria

- [ ] `--preview --report_time` prints an estimate equal to units in scope × `AXISIM_UNIT_MS` and exits 0
- [ ] The state file is unchanged after a preview, apart from the call log
- [ ] No `-o` file is written
- [ ] A preview takes no simulated time even with a large `AXISIM_UNIT_MS`
- [ ] A preview succeeds while a plot is running and while disconnected (add those cases with tickets 06 and 07 if they land first)
- [ ] The dry-run estimate shows on the print page against `axisim`

## Blocked by

- `axicontrol-axisim-03-plot-and-layers`

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.

Not done: the manual check that the dry-run estimate shows on the print page against `axisim` needs a person.
