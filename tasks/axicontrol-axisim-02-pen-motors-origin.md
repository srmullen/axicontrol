---
name: axicontrol-axisim-02-pen-motors-origin
description: Axisim pen, motor and move commands, the Origin rules, and sim hand-move
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
parent: axicontrol-axisim
depends-on: axicontrol-axisim-01-walking-skeleton
---

## Parent

`axicontrol-axisim`. See **True Position** and **Origin** in `CONTEXT.md` and ADR-0004 (Tracked Position).

## What to build

The print page's Setup controls drive the simulated device as they would a real one: Toggle, Cycle, Align, motor power, Move and Home. The Origin follows the hardware's rule, and the operator can push the carriage by hand to make Tracked Position and True Position diverge.

- `--mode toggle` flips the pen. `--mode cycle` lowers then raises it, ending up. `--mode align` powers down the motors and raises the pen.
- `manual enable_xy` powers the motors and sets the Origin to the current True Position. `manual disable_xy` powers them down.
- `manual walk_x` / `walk_y` with `--dist` add that distance to the True Position. `manual walk_home` sets the True Position to the Origin, not the physical corner.
- Any move made while the motors are off powers them first and sets the Origin to the current True Position.
- Positions are not clamped to machine travel.
- `sim hand-move --dx MM --dy MM` adds to the True Position and leaves the Origin alone. It's refused with an error while the motors are on.

## Acceptance criteria

- [ ] toggle, cycle and align leave pen and motor state as described
- [ ] enable_xy, disable_xy, walk_x, walk_y and walk_home update motors, True Position and Origin as described
- [ ] A walk made with the motors off powers them and moves the Origin to the pre-move True Position
- [ ] `sim hand-move` is refused while the motors are on, and otherwise moves only the True Position
- [ ] A hand move followed by `enable_xy` puts the Origin at the new spot, so (0, 0) is no longer the corner
- [ ] Each device call appears in the call log
- [ ] In-process CLI tests cover each command and rule, checked through `sim state`

## Blocked by

- `axicontrol-axisim-01-walking-skeleton`

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.
