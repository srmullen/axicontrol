---
name: axicontrol-axisim
description: 'Axisim: an axicli-compatible CLI that simulates an AxiDraw, so axicontrol can run end to end without hardware'
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-20"
created-by: seanmullen
---

## Parent

See the **Axisim**, **True Position**, **Tracked Position** and **Origin** entries in `CONTEXT.md`, plus [ADR-0001](../docs/adr/0001-node-pinned-device-access.md) (axicli keeps no state between calls), [ADR-0004](../docs/adr/0004-carriage-position-tracking.md) (Tracked Position) and [ADR-0008](../docs/adr/0008-checkpoint-file-persistence.md) (checkpoints).

## Problem Statement

axicontrol only does useful work when a real AxiDraw is attached. Every device action, including Setup, dry runs, and running, pausing, resuming and cancelling Passes, starts the `axicli` subprocess, which fails without hardware. So the full system can't be run or exercised on a laptop, in CI, or in any other environment without the one physical device.

The unit tests swap out the whole axicli call with canned replies. They never test the real process boundary: argument building, SIGINT on pause/cancel, and how exit codes are read. They also have no device state. A test can't ask "is the pen up now?", "are the motors on?" or "where is the carriage really?", and it can't check that axicontrol's Tracked Position matches where the carriage actually is.

## Solution

Build **Axisim**, a Go command-line program named `axisim` that accepts the same argv as `axicli` and behaves like an AxiDraw. axicontrol runs it in place of `axicli` when the new `AXICONTROL_AXICLI_BIN` setting is `axisim`. axicontrol is unaware it isn't talking to hardware.

Between calls, Axisim keeps the state a real unit would hold in a JSON state file: motor power, pen up/down, the True Position (measured from the machine's physical home corner), the Origin (where the motors were last enabled), whether the device is connected, the running plot, and a log of recent calls. A plot takes simulated time, can be paused or cancelled with SIGINT, and can be resumed from its checkpoint. A reserved `axisim sim …` command group shows the state and triggers physical events and failures: disconnecting the device, failing the next call, and moving the carriage by hand.

## User Stories

1. As the operator, I want to run axicontrol with no AxiDraw attached, so that I can develop and try features anywhere.
2. As the operator, I want to switch to Axisim with one environment setting, so that I don't need to install or rename anything as `axicli`.
3. As the operator, I want the setting to accept an absolute path as well as a name, so that I can point axicontrol at a specific `axisim` build without changing `PATH`.
4. As the operator, I want axicontrol to keep running `axicli` when the setting is unset, so that production behaviour doesn't change.
5. As the operator, I want Axisim to accept exactly the argv axicontrol builds for real hardware, so that bugs in how axicontrol builds arguments show up against the simulator.
6. As the operator, I want any mode, manual command or flag that Axisim doesn't simulate to fail clearly with a non-zero exit, so that a new axicontrol feature can't silently pass against an incomplete simulator.
7. As the operator, I want `--mode sysinfo` to return plausible device information, so that "Check status" works without hardware.
8. As the operator, I want `--mode toggle` to flip the pen between up and down, so that Toggle on the print page changes the simulated pen.
9. As the operator, I want `--mode cycle` to lower and then raise the pen, ending up, so that Cycle behaves as it does on the device.
10. As the operator, I want `--mode align` to power down the motors and raise the pen, so that Align puts the simulated device in the same state as a real one.
11. As the operator, I want `manual disable_xy` to power down the motors, so that the simulated motor state follows the print page's motor controls.
12. As the operator, I want `manual enable_xy` to power the motors and make the current physical spot the Origin, so that the simulated Origin follows the same rule as the hardware.
13. As the operator, I want `manual walk_x` and `walk_y` with `--dist` to move the True Position by that distance, so that Move on the print page actually moves the simulated carriage.
14. As the operator, I want `manual walk_home` to return the carriage to the Origin, not the physical corner, so that homing behaves as it does on the hardware.
15. As the operator, I want any move made while the motors are off to power them first and make the current spot the Origin, so that the Origin follows the hardware's rule.
16. As the operator, I want `--mode plot` to plot every drawable element in the file, taking simulated time per element, so that a whole-mode Pass runs long enough to watch and interrupt.
17. As the operator, I want `--mode layers --layer N` to plot only the elements in Layer N, using the same layer rules as axicontrol, so that Axisim and axicontrol agree on what "Layer N" contains.
18. As the operator, I want asking for a Layer that doesn't exist to plot nothing and succeed, as a real AxiDraw does, so that an empty Layer doesn't look like a failure.
19. As the operator, I want a finished plot to end with the pen up and the carriage back at the Origin, so that axicontrol's "a completed Pass is back at (0, 0)" rule holds against Axisim.
20. As the operator, I want SIGINT during a plot to finish the current element, write a checkpoint to the `-o` path, raise the pen and exit non-zero, so that pause and cancel work through axicontrol's real interrupt path.
21. As the operator, I want an interrupted plot to leave the True Position wherever the carriage stopped, so that the Tracked Position becoming unknown after an interrupted Pass is realistic.
22. As the operator, I want `--mode res_plot` on a checkpoint to continue from the first element not yet plotted, so that pause and then resume completes the original plot without redrawing anything.
23. As the operator, I want resuming a checkpoint that's already complete to succeed with nothing left to draw, so that resume edge cases behave sensibly.
24. As the operator, I want `--preview --report_time` to make no moves, take no time, ignore busy and disconnected states, and print an estimate, so that dry runs work as they do on the real tool.
25. As the operator, I want each plotted element to take `AXISIM_UNIT_MS` milliseconds (250 by default), so that I have time to pause by hand while tests can run instantly.
26. As the operator, I want Axisim's state to persist between calls in a JSON file at `AXISIM_STATE`, so that each call sees the effects of the ones before it, as on a powered device.
27. As the operator, I want the default state file in the system temp directory, so that a reboot acts like power-cycling the device.
28. As the operator, I want a missing state file to mean a fresh device (motors off, pen up, True Position and Origin at the corner, connected), so that first use needs no setup.
29. As the operator, I want each state change to happen under a file lock, so that two calls at once can't damage the file.
30. As the operator, I want any call that would move the device during a running plot to fail with a port-busy error, so that axicontrol's own device-claim logic is tested against something that pushes back.
31. As the operator, I want a plot whose process died without exiting cleanly (SIGKILL, reboot) to be treated as interrupted by the next call, so that a stale busy flag never locks up the simulator.
32. As the operator, I want the state file updated after every plotted element, so that I can watch a plot's progress and True Position live.
33. As the operator, I want `axisim sim state` to print the full current state, so that I can see what the simulated hardware is doing.
34. As the operator, I want the state to keep a log of recent calls with their argv and outcome, so that tests can check exactly what axicontrol sent and in what order.
35. As the operator, I want `axisim sim reset` to return the device to its power-on state, so that I can start a scenario from a clean state.
36. As the operator, I want `axisim sim disconnect` to make every call that touches the device fail as real axicli does with no AxiDraw attached, so that I can see how axicontrol handles a missing device.
37. As the operator, I want `axisim sim reconnect` to undo a disconnect, so that I can recover without resetting everything else.
38. As the operator, I want `axisim sim fail-next` with an optional message to make the next device call fail with a non-zero exit, so that I can test axicontrol's handling of a failed Pass or Setup action.
39. As the operator, I want `axisim sim fail-next --after N` to fail a plot after N elements, so that I can test a Pass that fails partway with the carriage away from home.
40. As the operator, I want a fail-next to apply once and then clear, so that one injected failure doesn't affect the rest of a session.
41. As the operator, I want `axisim sim hand-move --dx --dy` to move the True Position without changing the Origin, so that I can make the Tracked Position and True Position diverge as they do when someone pushes the carriage.
42. As the operator, I want a hand move refused while the motors are on, so that the simulator doesn't allow something the hardware doesn't.
43. As the operator, I want a hand move followed by `enable_xy` to put the Origin at the new spot, so that I can reproduce "re-enabled after a hand move: (0, 0) is no longer the corner".
44. As the operator, I want everything after `sim` reserved for simulator commands, so that they can never be confused with an axicli input-file path.
45. As a developer, I want `axisim` built alongside `axicontrold`, so that it's available wherever I build the backend.
46. As a developer, I want an integration test that runs axicontrol's real subprocess path against a built `axisim` through enable, move, plot, pause, resume and complete, so that the SIGINT and exit-code handling that the fakes skip gets tested.

## Implementation Decisions

- **New command**, `axisim`, built from a new `cmd/` entry point. All behaviour lives in a new internal package. The command is a thin wrapper that passes argv, environment, stdout/stderr and a context cancelled on SIGINT into the package's entry function, and exits with the code that function returns.
- **One axicontrol change:** configuration gains `AXICONTROL_AXICLI_BIN` (default `axicli`). It's threaded into the `Server`, and `runAxicliCmd` runs that program instead of the hard-coded name. `runAxicliCmd`'s SIGINT-on-cancel and combined-output behaviour stays as is. No other axicontrol code knows about Axisim.
- **What axicli-style calls accept:** exactly what axicontrol builds today.
  - Modes: `sysinfo`, `cycle`, `toggle`, `align`, `manual` (with `--manual_cmd` one of `enable_xy`, `disable_xy`, `walk_home`, `walk_x`, `walk_y`, and `--dist` for the walks), `plot`, `layers` (with `--layer`), and `res_plot`.
  - An optional leading input-file positional, `-o <path>`, `--preview`, `--report_time`, `--port`, `--model`, `--penlift`, `--const_speed`, and every Plot Settings option flag axicontrol emits.
  - Option values are type-checked, otherwise accepted, and they don't change the simulation.
  - Anything else exits non-zero with a "not simulated by axisim" message.
- **Simulator commands:** argv whose first word is `sim` is a simulator command: `state`, `reset`, `disconnect`, `reconnect`, `fail-next [--after N] [--message TEXT]`, `hand-move --dx MM --dy MM`. These are never logged as device calls and never blocked by busy or disconnected states.
- **State file:** JSON at `AXISIM_STATE`, defaulting to an `axisim/state.json` under the OS temp directory. It is created as a fresh device if missing, and every read-modify-write happens under an exclusive file lock. The state holds:
  - motors powered (bool);
  - pen (up/down);
  - True Position (x, y mm from the physical corner);
  - Origin (x, y mm from the physical corner);
  - connected (bool);
  - a pending fail-next (message, optional after-N);
  - the running plot (PID, file, units done/total) or none;
  - a bounded log of recent calls (argv, start/end time, exit code, short outcome).
- **Device rules:**
  - Any move (walk, walk_home, plot or resume) with the motors off powers them first and sets the Origin to the current True Position.
  - `enable_xy` powers the motors and sets the Origin to the current True Position.
  - `disable_xy` powers them down.
  - `align` powers them down and raises the pen.
  - `toggle` flips the pen.
  - `cycle` ends with the pen up.
  - `walk_x`/`walk_y` add `--dist` to the True Position.
  - `walk_home` sets the True Position to the Origin.
  - Positions are not clamped to machine travel.
- **Plotting:**
  - A unit of work is one drawable element (`path`, `line`, `polyline`, `polygon`, `rect`, `circle`, `ellipse`) in scope. That is the whole document for `plot`, or the elements whose Layer number is N for `layers --layer N`, using axicontrol's existing SVG layer-discovery rules so both agree on Layer membership.
  - Each unit takes `AXISIM_UNIT_MS` (default 250, 0 allowed), lowers the pen, and moves the True Position to a made-up but deterministic point within the drawing area relative to the Origin.
  - State, including units done and True Position, is written after every unit.
  - On a clean finish the pen is up, the True Position equals the Origin, `-o` gets a completed checkpoint, and the exit code is 0.
- **Interrupt:**
  - Context cancellation (SIGINT) is honoured between units. Axisim finishes the current unit, raises the pen, writes a checkpoint to `-o` recording the source document and units done, clears the running plot, and exits non-zero.
  - The True Position stays where the carriage stopped.
  - The checkpoint format belongs to Axisim. It should still be a valid SVG (the source document plus Axisim progress metadata), so it remains a sensible file in axicontrol's FileStore.
- **Resume:** `res_plot <checkpoint>` reads the progress metadata and plots only the remaining units. A checkpoint with nothing remaining finishes at once.
- **Preview:** `--preview` (with or without `--report_time`) never touches device state, never waits, and is never refused as busy or disconnected. It prints a time estimate of units × `AXISIM_UNIT_MS` and doesn't write `-o`.
- **Busy:** a call that touches the device fails with a port-busy message and a non-zero exit while a running plot's PID is alive. If the recorded PID is dead, the call first resolves the stale plot as interrupted (pen up, True Position left as last written, running plot cleared) and then continues.
- **Disconnected:** every call that touches the device exits non-zero with an "AxiDraw not found" style message. `sysinfo` reports the device as not connected and also fails.
- **Fail-next:** the next call that touches the device consumes it.
  - Without `--after`, that call fails immediately: non-zero exit, the given message (or a default), no state change.
  - With `--after N` on a plot, it fails after N units, with the pen up and the True Position left away from the Origin.
  - On a non-plot call, `--after` is ignored and the failure happens immediately.
- **Hand move:** this is refused with an error while the motors are on. Otherwise it adds (dx, dy) to the True Position and leaves the Origin alone.
- **Output:** axicontrol only displays axicli's output and never parses it. Axisim's messages only need to be plausible and say clearly what happened. Every device-call output starts with a short line saying it came from axisim.
- **Build:** the Makefile builds `axisim` next to `axicontrold`. The release container image is unchanged.

## Testing Decisions

- Test only what can be seen from outside: exit code, output, state-file contents and checkpoint contents for a given argv and environment. Never test internal types such as the state machine or the unit counter directly. Those are covered by the CLI tests.
- **Seam 1, the CLI entry function:** most tests call Axisim's entry function in-process with argv, a temp state-file path, `AXISIM_UNIT_MS=0` or a small value, and a context. Cancelling the context stands in for SIGINT. A test can set up a scenario with `sim …` calls, run axicli-style calls, and check with `sim state` or by reading the state file. Cover:
  - every supported mode and manual command;
  - the Origin and True Position rules, including a hand move then `enable_xy`;
  - plot, layers, missing Layer, interrupt then resume, and resuming a completed checkpoint;
  - preview;
  - busy (by starting a slow plot), and stale-PID recovery (from a state file holding a dead PID);
  - disconnect/reconnect;
  - fail-next with and without `--after`;
  - rejecting unsupported argv.
- **Seam 2, axicontrol's subprocess path:** one integration test builds the `axisim` binary into a temp dir, sets `AXICONTROL_AXICLI_BIN` to it, and runs the real `runAxicliCmd` path through enable, move, plot, pause (a real SIGINT), resume and complete. It checks both axicontrol's resulting Pass statuses and Tracked Position, and Axisim's True Position and pen state.
- **Prior art:** the `internal/api` tests (e.g. the setup-position, advance and jobs tests) cover the same flows with a fake `runAxicli`. The integration test should mirror their scenarios, replacing the fake with the real binary. The `internal/svg` layer tests are prior art for building small SVG fixtures with labelled Layers.

## Out of Scope

- Simulating any axicli mode, manual command or option axicontrol doesn't use today.
- Accurate geometry: parsing path data, transforms or units, real stroke timing, or real pen trajectories.
- Clamping to machine travel or modelling the Device Config's model dimensions.
- The physical pause button on the AxiDraw, and pauses started from the device.
- A long-running Axisim daemon or HTTP API.
- A UI showing True Position beside Tracked Position, or any banner saying the device is simulated.
- Shipping `axisim` in the release image or as a sidecar.
- Matching axicli's exact output text or exit codes beyond zero versus non-zero.

## Further Notes

- axicontrol counts an interrupted run as paused or cancelled only when the subprocess exits non-zero. Axisim follows that, but nobody has checked what real axicli exits with after SIGINT; see `axicontrol-axicli-sigint-exit-code`. If real axicli exits 0, Axisim would hide a real bug, so update Axisim to match once that's known.

## Execution Report

Implemented on integration branch `axisim` (tip 0dc0cce), reviewed (Standards + Spec) and review findings fixed. `go vet ./...`, `go test ./...` and `go test -race ./internal/axisim/` pass.

Open points: pause does not make the Tracked Position unknown (see ticket 08); axicontrol sends `--dist` in inches while True Position is described in mm (Axisim adds the value as given); manual print-page checks for tickets 04 and 05 are pending.
