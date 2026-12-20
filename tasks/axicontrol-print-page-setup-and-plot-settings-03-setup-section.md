---
name: axicontrol-print-page-setup-and-plot-settings-03-setup-section
description: Move the Testing controls into a Setup section on the print page that uses the current Plot Settings; remove /testing
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-19"
created-by: seanmullen
parent: axicontrol-print-page-setup-and-plot-settings
depends-on: axicontrol-print-page-setup-and-plot-settings-01-plot-settings-snapshot
---

## Parent

[axicontrol-print-page-setup-and-plot-settings](axicontrol-print-page-setup-and-plot-settings.md). See its Implementation Decisions and Testing Decisions, plus [ADR-0018](../docs/adr/0018-passes-snapshot-plot-settings.md) and the **Plot Settings**, **Preset** and **Device Config** entries in `CONTEXT.md`.

## What to build

Every control from the Testing page moves into a Setup section on the print page, placed after Plot Settings and before Print/Dry run: check status, cycle and toggle pen, align, enable/disable motors, home, move to coordinate, and the tracked carriage position and motor state. Every Setup action includes the current Plot Settings inputs in its request (including unsaved edits) and runs axicli with them via the shared Device Config + Plot Settings argument function. The Setup section is its own template block: an action re-renders only Setup and never resets the Plot Settings inputs. The `/testing` page, its template and its nav link are removed.

Existing behaviour is kept: the device is claimed and released around each action, the device-busy message shows when another Job holds the device, Move/Home are blocked while motors are disabled, and Move works out relative walk distances from the tracked position. Move or rename the testing-panel tests rather than deleting their scenarios.

## Acceptance criteria

- [ ] The print page has a Setup section with all the former Testing controls and the tracked position/motor state.
- [ ] Each Setup action passes the submitted Plot Settings to axicli (e.g. Toggle with pen-down 35 gives `--pen_pos_down 35`).
- [ ] A Setup action's response re-renders only the Setup section.
- [ ] Device-busy rejection, motors-disabled guards and tracked-position deltas still work as before.
- [ ] `/testing` returns 404 and the nav has no Testing link.

## Blocked by

- axicontrol-print-page-setup-and-plot-settings-01-plot-settings-snapshot

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
