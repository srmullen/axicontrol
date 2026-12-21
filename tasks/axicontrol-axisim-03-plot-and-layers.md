---
name: axicontrol-axisim-03-plot-and-layers
description: Axisim plot and layers modes run to completion with a completed checkpoint
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
parent: axicontrol-axisim
depends-on: axicontrol-axisim-02-pen-motors-origin
---

## Parent

`axicontrol-axisim`. See ADR-0002 (Job/Pass), ADR-0008 (checkpoints) and the Layer entries in `CONTEXT.md`.

## What to build

A whole-mode or single-Layer Pass runs to Complete against Axisim, taking long enough to watch, and leaves the device where real hardware would.

- **Units of work:** one unit is one drawable element (`path`, `line`, `polyline`, `polygon`, `rect`, `circle`, `ellipse`) in scope. `--mode plot` covers the whole document. `--mode layers --layer N` covers only Layer N's elements, using axicontrol's existing SVG layer-discovery rules so both agree on what Layer N contains.
- **Missing Layer:** asking for a Layer that doesn't exist plots nothing and exits 0, as a real AxiDraw does.
- **Each unit:** takes `AXISIM_UNIT_MS` (default 250, 0 allowed), lowers the pen, and moves the True Position to a made-up but deterministic point in the drawing area relative to the Origin.
- **Live progress:** the running plot (PID, file, units done/total) and the True Position are written to the state file after every unit.
- **Motors off:** a plot started with the motors off powers them first and moves the Origin (the rule from ticket 02).
- **Clean finish:** the pen is up, the True Position equals the Origin, the running plot is cleared, and the exit code is 0. A completed checkpoint is written to `-o`: the source SVG plus Axisim progress metadata, still a valid SVG.

## Acceptance criteria

- [ ] `--mode plot` processes every drawable element, writing state after each
- [ ] `--mode layers --layer N` processes only Layer N's elements, and matches axicontrol's layer discovery on a fixture with labelled Layers
- [ ] A missing Layer exits 0 having plotted nothing
- [ ] On finish: pen up, True Position == Origin, running plot cleared, exit 0
- [ ] `-o` receives a valid SVG carrying Axisim's completed-progress metadata
- [ ] `AXISIM_UNIT_MS` controls per-unit time, and 0 runs instantly
- [ ] CLI tests use small SVG fixtures, in the style of the `internal/svg` layer tests

## Blocked by

- `axicontrol-axisim-02-pen-motors-origin`

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.
