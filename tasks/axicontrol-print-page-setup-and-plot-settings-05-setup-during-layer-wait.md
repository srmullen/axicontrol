---
name: axicontrol-print-page-setup-and-plot-settings-05-setup-during-layer-wait
description: Setup controls are allowed while a Layers-mode Job waits for the next layer and rejected while a Pass is running or paused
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

At the moment the device claim is held for a whole Job, including the wait between layers, so every Setup control is rejected while a Layers-mode Job waits to be advanced. The claim check now separates two states. While a Pass is running or paused, all Setup actions are rejected with the device-busy message, so resuming from the checkpoint still lines up. While a Job is waiting for the next layer, all Setup actions are allowed. A Setup action must never run at the same time as a Pass: Advance must not start while a Setup action is running, and a Setup action must not start once Advance has started a Pass. Unrelated Jobs are still blocked during the wait.

## Acceptance criteria

- [ ] Setup actions are rejected with the device-busy message while a Pass is printing.
- [ ] Setup actions are rejected while a Pass is paused.
- [ ] Every Setup action is allowed while a Layers-mode Job is waiting for the next layer.
- [ ] A Setup action and a Pass never run concurrently (Advance during a running Setup action is rejected, and the reverse).
- [ ] A different Job still can't start during the wait.

## Blocked by

- axicontrol-print-page-setup-and-plot-settings-03-setup-section

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
