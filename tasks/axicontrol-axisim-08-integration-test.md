---
name: axicontrol-axisim-08-integration-test
description: Integration test of axicontrol's real subprocess path against a built axisim
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
parent: axicontrol-axisim
depends-on: axicontrol-axisim-04-pause-cancel-resume,axicontrol-axisim-06-port-busy,axicontrol-axisim-07-failure-injection
---

## Parent

`axicontrol-axisim`

## What to build

A Go integration test that exercises what the `runAxicli` fakes skip: argument building, a real SIGINT on pause and cancel, and how exit codes are read. It builds the `axisim` binary into a temp dir, points `AXICONTROL_AXICLI_BIN` at it, and drives axicontrol's real subprocess path with a temp `AXISIM_STATE` and a small `AXISIM_UNIT_MS`.

**Main scenario:** enable motors, move, run a Pass, pause it with a real SIGINT, resume, and complete. Along the way it checks both sides:

- **axicontrol:** the Pass statuses, and a Tracked Position that is unknown after the pause and back at (0, 0) after completion.
- **Axisim:** the True Position and pen state, read through `sim state`.

**Further scenarios:**

- a device call refused as port busy during a running plot;
- a Pass failing partway via `sim fail-next --after N`, which leaves the Pass failed and the carriage away from home;
- a missing device via `sim disconnect`.

Mirror the scenarios in the `internal/api` tests that use a fake `runAxicli` (setup-position, advance, jobs), with the real binary in place of the fake.

## Acceptance criteria

- [ ] The test builds `axisim` and runs it through the real `runAxicliCmd` path, with no fake `runAxicli`
- [ ] The main scenario passes, with Pass statuses and Tracked Position checked on axicontrol's side and True Position and pen checked through `sim state`
- [ ] The busy, fail-next `--after` and disconnect scenarios pass, with axicontrol reporting each as it would for real hardware
- [ ] Runs under `go test ./...` in a few seconds, skipping cleanly if the build fails for environmental reasons

## Blocked by

- `axicontrol-axisim-04-pause-cancel-resume`
- `axicontrol-axisim-06-port-busy`
- `axicontrol-axisim-07-failure-injection`

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.

Deviation: the ticket expects the Tracked Position to be unknown after a pause. axicontrol deliberately keeps it on pause (the paused Job keeps the device claimed; `internal/api/jobs_run.go`), and the spec allows only the `AXICONTROL_AXICLI_BIN` change to axicontrol, so the test asserts the current behaviour. "Unknown" is covered by the fail-next `--after` and cancel scenarios.
