---
name: axicontrol-axisim-01-walking-skeleton
description: 'Walking skeleton: axicontrol runs axisim for Check status via AXICONTROL_AXICLI_BIN'
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
parent: axicontrol-axisim
---

## Parent

`axicontrol-axisim`. See its spec for the full design, and **Axisim**, **True Position** and **Origin** in `CONTEXT.md`.

## What to build

The thinnest end-to-end path. The operator sets `AXICONTROL_AXICLI_BIN=axisim` (or an absolute path to an `axisim` build) and starts axicontrol. "Check status" on the print page then reports a plausible simulated AxiDraw, with no hardware attached. When the setting is unset, axicontrol still runs `axicli`, so production is unchanged.

This sets up the frame every later ticket builds on:

- **The `axisim` command:** a thin wrapper that passes argv, environment, stdout/stderr and a context cancelled on SIGINT into an internal package's entry function, and exits with the code it returns.
- **Build:** a Makefile target builds `axisim` next to `axicontrold`.
- **State file:** JSON at `AXISIM_STATE`, defaulting to `axisim/state.json` under the OS temp directory. Every read-modify-write happens under an exclusive file lock. A missing file means a fresh device: motors off, pen up, True Position and Origin at the corner, connected.
- **Call log:** a bounded log of recent device calls (argv, start/end time, exit code, short outcome).
- **Argument parsing:** accepts the axicli-style argv axicontrol builds today, with option values type-checked. Any mode, manual command or flag that isn't simulated (yet) exits non-zero with a "not simulated by axisim" message.
- **Simulator commands:** argv starting with `sim` is reserved for them. They are never logged as device calls. This ticket adds `sim state` (prints the full state) and `sim reset` (power-on state).
- **Output:** every device-call output starts with a short line saying it came from axisim.

## Acceptance criteria

- [ ] Configuration reads `AXICONTROL_AXICLI_BIN` (default `axicli`, name or absolute path). `runAxicliCmd` runs that program and keeps its SIGINT-on-cancel and combined-output behaviour
- [ ] `make build` (or a sibling target) produces `bin/axisim`. The release image is unchanged
- [ ] `axisim --mode sysinfo` with any `--port`/`--model` flags axicontrol emits exits 0 and prints plausible device info
- [ ] A missing state file is created as a fresh device. State changes happen under an exclusive lock
- [ ] `axisim sim state` prints the full state, including the call log. `axisim sim reset` restores the power-on state
- [ ] Unsupported modes, manual commands and flags exit non-zero with "not simulated by axisim"
- [ ] Tests call the entry function in-process with a temp state file and check exit code, output and state

## Blocked by

None (can start immediately).

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.
