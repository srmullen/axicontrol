---
name: axicontrol-print-page-setup-and-plot-settings-04-tracked-position-after-pass
description: A completed Pass resets the tracked position; a failed or cancelled Pass blocks Move until Home
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-19"
created-by: seanmullen
parent: axicontrol-print-page-setup-and-plot-settings
depends-on: axicontrol-print-page-setup-and-plot-settings-03-setup-section
---

## Parent

[axicontrol-print-page-setup-and-plot-settings](axicontrol-print-page-setup-and-plot-settings.md). See its Implementation Decisions and Testing Decisions, plus [ADR-0018](../docs/adr/0018-passes-snapshot-plot-settings.md) and the **Plot Settings**, **Preset** and **Device Config** entries in `CONTEXT.md`.

## What to build

The tracked carriage position follows what happened to the last Pass. A Pass that completes resets the tracked position to (0, 0), because the carriage finishes every Pass at home. A Pass that fails or is cancelled marks the position unknown: Move is rejected with an explanation until Home (or Enable motors) sets a known zero again. Keep the ADR-0004 reasoning visible in code comments.

## Acceptance criteria

- [ ] After a Pass completes, the Setup section shows the tracked position as (0, 0).
- [ ] After a Pass fails or is cancelled, Move is rejected with an explanation and the Setup section shows the position as unknown.
- [ ] After Home (or Enable motors), Move works again from (0, 0).

## Blocked by

- axicontrol-print-page-setup-and-plot-settings-03-setup-section

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
