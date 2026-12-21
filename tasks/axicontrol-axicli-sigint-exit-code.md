---
name: axicontrol-axicli-sigint-exit-code
description: Confirm what real axicli exits with after SIGINT; axicontrol treats only a non-zero exit as an intentional pause/cancel
board: main
lane: done
tags: ""
created-at: "2026-12-20"
created-by: seanmullen
related: axicontrol-axisim
---

## Question

What exit status does real `axicli` return when it gets SIGINT during a plot (`--mode plot`, `--mode layers`, `--mode res_plot` with `-o`)? Does it still write the `-o` checkpoint before exiting?

## Why it matters

axicontrol's Pass execution treats an interrupted run as paused or cancelled only when the subprocess returns an error, that is, a non-zero exit. If real axicli exits 0 after a SIGINT pause, axicontrol records the Pass as **complete**, marks the carriage home, and deletes nothing it should keep. That would be a real bug. Axisim (`axicontrol-axisim`) exits non-zero on SIGINT to match axicontrol's assumption, so testing against it would hide the problem.

## How to answer

On the real device, start a plot with `-o`, send SIGINT partway through, and record `$?` and whether the checkpoint file was written. Do the same for `res_plot`. If the exit code is 0, file a bug for axicontrol's pause/cancel handling and update Axisim to match.

## Execution Report

Answered from the source of `evil-mad/axidraw` (GitHub, commit a0df054, Jan 2024). No device run. **Real axicli exits 1 on a SIGINT pause, and it writes the `-o` file with resume data before exiting.** axicontrol's assumption holds, Axisim already matches, and no bug needs filing.

How it happens:

1. `inkscape driver/axidraw_control.py:78` installs a SIGINT handler that only sets a pause event, so the process isn't killed.
2. `pause_check()` (`inkscape driver/axidraw.py:900`) sees the event and sets `stopped = -103` ("Plot paused by keyboard interrupt"). It raises the pen and records `pause_dist` for `plot`, `layers` and `res_plot`, then flips the code to `+103` (`axidraw.py:942`).
3. The plot loop ends and `resume.write_to_svg(self.svg)` saves the position and pause distance in the document (`axidraw.py:~432`).
4. `axidraw_control.py:240` copies `stopped` into `status_code` (103).
5. `cli/axicli/axidraw_cli.py:369-374` writes `-o` when the document changed (it has, because resume data was added), then runs `if adc.status_code >= 100: sys.exit(1)`.

The exit is a flat 1, not 103. A pause-button press (102) and a lost USB connection (104) also exit 1, and both also save resume data.

Cases that exit 0, both correct:

- **SIGINT during the page delay between copies.** `stopped = -2` ("ended between copies") ends as 2, which is below 100, so the exit is 0. The copy had finished. This only matters if axicontrol ever runs `copies > 1` with a page delay.
- **SIGINT after the last pause check.** The flag is ignored and the plot really did finish.

Caveat: the Dockerfile installs `AxiDraw_API.zip` from the Evil Mad Scientist CDN, which could be newer than the GitHub copy. To check, look in the image's installed `axicli/axidraw_cli.py` for the `status_code >= 100` → `sys.exit(1)` lines.
