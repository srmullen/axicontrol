---
name: axicontrol-axisim-07-failure-injection
description: Axisim sim disconnect/reconnect and sim fail-next (with --after N)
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

The operator can make the simulated hardware misbehave, to see how axicontrol handles a missing device, a failed Setup action, and a Pass that fails partway with the carriage away from home.

- **Disconnect:** after `sim disconnect`, every call that touches the device exits non-zero with an "AxiDraw not found" style message. `sysinfo` reports the device as not connected and also fails. `sim reconnect` undoes it and leaves the rest of the state alone.
- **Fail-next:** `sim fail-next [--message TEXT]` makes the next device call fail at once, with a non-zero exit, the message (or a default), and no state change.
  - With `--after N` on a plot, the plot fails after N units with the pen up and the True Position left away from the Origin.
  - On a non-plot call, `--after` is ignored and the failure happens at once.
  - It applies once and then clears.

## Acceptance criteria

- [ ] While disconnected, device calls exit non-zero with a not-found message. `sysinfo` reports not connected and fails
- [ ] `sim reconnect` restores normal behaviour without resetting other state
- [ ] `sim fail-next` fails exactly the next device call, with the given or default message and no state change, then clears
- [ ] `sim fail-next --after N` on a plot fails after N units, with the pen up and the True Position away from the Origin
- [ ] `--after` on a non-plot call fails at once
- [ ] `sim` commands themselves are never blocked by a disconnect or fail-next

## Blocked by

- `axicontrol-axisim-03-plot-and-layers`

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.
