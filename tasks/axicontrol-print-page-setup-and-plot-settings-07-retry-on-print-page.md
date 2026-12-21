---
name: axicontrol-print-page-setup-and-plot-settings-07-retry-on-print-page
description: Retry a failed Pass from the print page with the current Plot Settings; /jobs becomes read-only history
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

Retrying a failed Pass moves to the print page's Current job section. The retry request carries the current Plot Settings, and they become the retried Pass's new snapshot, along with the Preset name and modified flag. This works the same way as Advance. The Retry button is removed from `/jobs`, which becomes read-only history.

## Acceptance criteria

- [ ] A failed Pass shows a Retry button in the print page's Current job section.
- [ ] Retry runs with the submitted Plot Settings, and the Pass records them.
- [ ] `/jobs` has no Retry button.

## Blocked by

- axicontrol-print-page-setup-and-plot-settings-01-plot-settings-snapshot

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
