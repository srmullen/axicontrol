---
name: axicontrol-print-page-setup-and-plot-settings-02-preset-selector
description: Choosing a Preset fills every Plot Settings input; edits show and record (modified)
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

Choosing a Preset in the Plot Settings section requests a server-rendered Plot Settings fragment filled with that Preset's values (htmx swap; Preset values are not stored client-side). Choosing "none" leaves the current values as they are. When the inputs differ from the chosen Preset's values, the selector shows the Preset as "(modified)" and the submitted Job's Pass records modified = true.

## Acceptance criteria

- [ ] Selecting a Preset returns a Plot Settings fragment with every input set to that Preset's values.
- [ ] Selecting "none" does not change the current values.
- [ ] Editing a value after choosing a Preset shows "(modified)" in the selector.
- [ ] Submitting with edited values records the Preset name and modified on the Pass, shown as "based on <Preset> (modified)".

## Blocked by

- axicontrol-print-page-setup-and-plot-settings-01-plot-settings-snapshot

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
