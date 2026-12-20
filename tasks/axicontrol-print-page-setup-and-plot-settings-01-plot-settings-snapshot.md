---
name: axicontrol-print-page-setup-and-plot-settings-01-plot-settings-snapshot
description: Fully populated Plot Settings on the print page, used by Print and Dry run, and snapshotted on every Pass
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-19"
created-by: seanmullen
parent: axicontrol-print-page-setup-and-plot-settings
---

## Parent

[axicontrol-print-page-setup-and-plot-settings](axicontrol-print-page-setup-and-plot-settings.md). See its Implementation Decisions and Testing Decisions, plus [ADR-0018](../docs/adr/0018-passes-snapshot-plot-settings.md) and the **Plot Settings**, **Preset** and **Device Config** entries in `CONTEXT.md`.

## What to build

The tracer bullet for Plot Settings. The print page's Preset+overrides form becomes a Plot Settings section where every plot-affecting value is a filled-in input, starting from the built-in defaults (the existing preset-form defaults function is the single source). Choosing a Preset becomes optional. Print and Dry run take the submitted Plot Settings, and every Pass stores a full snapshot of them plus the Preset name (nullable) and a modified flag. The word "overrides" disappears from the UI, form labels and code.

This ticket introduces:
- one Plot Settings value type, always fully filled in, with one form parser that requires every field and reports a clear error for each invalid value; it replaces the overrides type and the plot-affecting fields duplicated inside the Preset view.
- one function that combines Device Config and Plot Settings into axicli option arguments, used by Pass runs and dry runs (later tickets reuse it for Setup actions).
- a migration that replaces the Pass's `preset_id` and `overrides` columns with the snapshot, Preset name and modified flag, backfilling existing Passes from their Preset's current values with overrides applied (modified = overrides were non-empty). The down migration is lossy-but-valid.

The Preset selector here only needs to record which Preset (if any) was chosen; filling the inputs from a Preset is ticket 02.

## Acceptance criteria

- [ ] The print page renders every Plot Settings input filled with the default values and contains no "override" wording.
- [ ] A Job can be submitted with no Preset; its Pass records exactly the submitted values.
- [ ] Pass runs and Dry run pass the submitted Plot Settings to axicli.
- [ ] An invalid or missing Plot Settings field gives a clear error.
- [ ] Editing or deleting a Preset afterwards leaves recorded Passes unchanged (visible on the Current job panel and `/jobs`).
- [ ] The Current job panel and `/jobs` show "based on <Preset>" with "(modified)" when it applies, or "custom settings".
- [ ] A store test migrates a database containing Passes with a Preset and overrides, and the backfilled snapshot, Preset name and modified flag are correct.

## Blocked by

None (can start immediately).

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
