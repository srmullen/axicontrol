---
name: axicontrol-axisim-06-port-busy
description: Axisim refuses device calls during a running plot and recovers from a dead plot
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
parent: axicontrol-axisim
depends-on: axicontrol-axisim-03-plot-and-layers
---

## Parent

`axicontrol-axisim`. See ADR-0001 (one device, no state between calls).

## What to build

Axisim pushes back like a real, single device. axicontrol's own device-claim logic is then tested against something that refuses a second caller, and a crashed plot can never wedge the simulator.

- **Busy:** while a running plot's recorded PID is alive, any call that touches the device fails with a port-busy message and a non-zero exit. `sim` commands and previews are never refused.
- **Dead plot:** if the recorded PID is dead (SIGKILL, reboot), the next device call resolves the stale plot as interrupted: pen up, True Position left as last written, running plot cleared. Then it carries on normally.

## Acceptance criteria

- [ ] A device call during a slow running plot exits non-zero with a port-busy message and changes no state
- [ ] `sim state` works during a running plot
- [ ] A state file holding a dead PID is recovered by the next device call, which then succeeds
- [ ] Tests start a slow plot to test busy, and write a state file with a dead PID to test recovery

## Blocked by

- `axicontrol-axisim-03-plot-and-layers`

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.
