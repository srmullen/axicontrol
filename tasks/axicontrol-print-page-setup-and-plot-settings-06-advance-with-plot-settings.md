---
name: axicontrol-print-page-setup-and-plot-settings-06-advance-with-plot-settings
description: Advance uses the current Plot Settings, is blocked while motors are disabled, and warns about carriage alignment
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-19"
created-by: seanmullen
parent: axicontrol-print-page-setup-and-plot-settings
depends-on: axicontrol-print-page-setup-and-plot-settings-01-plot-settings-snapshot,axicontrol-print-page-setup-and-plot-settings-04-tracked-position-after-pass,axicontrol-print-page-setup-and-plot-settings-05-setup-during-layer-wait
---

## Parent

[axicontrol-print-page-setup-and-plot-settings](axicontrol-print-page-setup-and-plot-settings.md). See its Implementation Decisions and Testing Decisions, plus [ADR-0018](../docs/adr/0018-passes-snapshot-plot-settings.md) and the **Plot Settings**, **Preset** and **Device Config** entries in `CONTEXT.md`.

## What to build

Advance (start the next layer in a Layers-mode Job) carries the current Plot Settings, and the next Pass's snapshot is written from them just before it starts, so the operator can change the pen-down height for a new pen. Guards keep the next layer aligned with the previous ones (ADR-0004: axicli treats wherever the carriage is as its origin, and re-enabling motors sets a new zero). Keep that reasoning visible in code comments.

- Advance is rejected, with an explanation, while motors are disabled.
- Whenever motors are disabled during the wait, the page warns the operator to push the carriage back to the home corner by hand before re-enabling the motors.
- When the tracked position isn't (0, 0), a warning next to Advance says the next layer will start from there. It doesn't block Advance.
- Advance never homes the carriage by itself.

## Acceptance criteria

- [ ] Advance runs the next Pass with the submitted Plot Settings, and that Pass records them, its Preset name and the modified flag.
- [ ] Advance is rejected while motors are disabled.
- [ ] The motors-disabled warning appears during the wait between layers.
- [ ] The not-at-home warning appears when the tracked position isn't (0, 0), and Advance still works.
- [ ] Advance issues no home command to axicli.

## Blocked by

- axicontrol-print-page-setup-and-plot-settings-01-plot-settings-snapshot
- axicontrol-print-page-setup-and-plot-settings-04-tracked-position-after-pass
- axicontrol-print-page-setup-and-plot-settings-05-setup-during-layer-wait

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
