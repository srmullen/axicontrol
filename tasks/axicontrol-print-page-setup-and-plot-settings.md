---
name: axicontrol-print-page-setup-and-plot-settings
description: Merge the testing panel into the print page as Setup controls, and replace Preset+overrides with fully populated Plot Settings that every action uses
board: main
lane: done
tags: ready-for-agent
created-at: "2026-12-19"
created-by: seanmullen
---

## Parent

See [ADR-0018](../docs/adr/0018-passes-snapshot-plot-settings.md), which replaces the per-Pass part of ADR-0003, plus [ADR-0004](../docs/adr/0004-carriage-position-tracking.md), [ADR-0017](../docs/adr/0017-per-upload-print-page-as-job-entry-point.md), and the **Plot Settings**, **Preset** and **Device Config** entries in `CONTEXT.md`.

## Problem Statement

Getting a plot ready means checking pen heights, toggling the pen, jogging the carriage and homing it. Today those controls are on a separate Testing page, so the operator keeps switching between Testing and the Upload's print page. The controls also don't use any of the values the operator is about to print with. Toggle, Cycle and Move run axicli with its built-in defaults, so tuning the pen-down height on the Testing page tells you nothing about the print.

The print page's settings are an "override" form: a required Preset, plus a row of blank "override" inputs that say "preset default". The operator can't see the values a Job will actually use. Choosing a Preset doesn't show its values. A Pass stores only a link to its Preset plus a diff, so editing a Preset later quietly changes what a retry of an old Pass would do.

In a Layers-mode Job, the operator swaps pens between layers, but every Testing control is rejected during that wait. The settings are also fixed when the Job is created, even though a new pen may need a different pen-down height.

## Solution

The print page becomes the single place to set up and run a plot:

- **Plot Settings** section: every plot-affecting value is shown as a filled-in input, starting from the built-in defaults. Choosing a Preset (optional) fills in all the inputs with that Preset's values. If the operator then edits any value, the selector shows the Preset as "modified".
- **Setup** section: everything from the old Testing page (check status, cycle and toggle pen, align, enable/disable motors, home, move to coordinate, tracked carriage position). Every action runs with the current Plot Settings on the page.
- Print, Dry run, Advance (to the next layer) and Retry all use the current Plot Settings. Each Pass records a full snapshot of what it ran with.
- During the wait between layers in a Layers-mode Job, all Setup controls are available, with guards that protect the alignment between layers.
- The Testing page is removed.

## User Stories

1. As an operator, I want the pen and motion controls on the print page, so that I can set up a plot without switching pages.
2. As an operator, I want the Testing page and its nav link removed, so that there is only one place for these controls.
3. As an operator, I want every Plot Settings input filled in with a value when the print page loads, so that I can see exactly what a plot will use.
4. As an operator, I want the starting values to be the built-in defaults, so that I can print without creating a Preset first.
5. As an operator, I want to choose a Preset and have it fill in every Plot Settings input, so that I can start from a saved configuration.
6. As an operator, I want choosing a Preset to be optional, so that I can submit a Job using only the defaults or my own values.
7. As an operator, I want to edit any Plot Settings value after choosing a Preset, so that I can tweak it for this plot without saving a new Preset.
8. As an operator, I want the Preset selector to show "(modified)" after I edit a value it filled in, so that I know the values no longer match the saved Preset.
9. As an operator, I want the inputs labelled by what they are (for example "Pen down position") rather than as "overrides", so that the form is easy to read.
10. As an operator, I want Toggle pen to raise or lower the pen using the pen-up/pen-down positions, rates and delays currently on the page, so that I can find the right pen height by trying it.
11. As an operator, I want Cycle pen to use the current Plot Settings, so that the cycle shows the same motion the plot will use.
12. As an operator, I want Move to coordinate to use the current Plot Settings, so that jogging behaves like the plot will.
13. As an operator, I want Home and Align to use the current Plot Settings, so that every device action is consistent.
14. As an operator, I want unsaved edits to be used by Setup actions, so that I can tune a value and test it right away.
15. As an operator, I want to submit a Job with exactly the Plot Settings on screen, so that what I tested is what gets plotted.
16. As an operator, I want Dry run to use the current Plot Settings, so that the time estimate matches what I'd print.
17. As an operator, I want each Pass to record the full Plot Settings it ran with, so that history shows what actually happened.
18. As an operator, I want each Pass to record which Preset (if any) its settings came from and whether they were modified, so that I can tell where the values came from.
19. As an operator, I want editing a Preset to leave recorded Passes unchanged, so that history stays accurate.
20. As an operator, I want to be able to delete a Preset without breaking job history, so that I can tidy up Presets I no longer use.
21. As an operator, I want existing Passes to keep showing correct settings after the upgrade, so that history from before this change still makes sense.
22. As an operator, I want every Setup control to work while a Layers-mode Job is waiting between layers, so that I can test the new pen before continuing.
23. As an operator, I want Advance to use the current Plot Settings for the next layer, so that I can change the pen height for a different pen.
24. As an operator, I want Advance to be blocked while the motors are disabled, so that I can't start a layer from an unknown carriage position.
25. As an operator, I want a warning whenever the motors are disabled during the wait between layers, telling me to push the carriage back to the home corner by hand before re-enabling the motors, so that the next layer lines up with the previous ones.
26. As an operator, I want a warning next to Advance when the tracked position isn't (0, 0), saying the next layer will start from there, so that I know the next layer may be offset. The warning doesn't block Advance.
27. As an operator, I want Advance never to home the carriage on its own, so that I decide where the next layer starts.
28. As an operator, I want all Setup controls blocked while a Pass is printing, so that nothing interferes with a running plot.
29. As an operator, I want all Setup controls blocked while a Pass is paused, so that resuming from the checkpoint still lines up with the work already plotted.
30. As an operator, I want the tracked carriage position reset to (0, 0) when a Pass completes, so that tracking matches the carriage, which finishes every Pass at home.
31. As an operator, I want Move blocked after a Pass fails or is cancelled until I click Home, so that I can't jog from a wrong tracked position.
32. As an operator, I want to retry a failed Pass from the print page's Current job section, so that I can fix a bad value before retrying.
33. As an operator, I want a retry to use the current Plot Settings and record them on the Pass, so that a retry works the same way as Advance.
34. As an operator, I want the `/jobs` page to be read-only history, so that the print page is the only place that starts work on the device.
35. As an operator, I want the values I've entered to stay in place when a Setup action re-renders its section, so that clicking Toggle never resets the form.
36. As an operator, I want a page reload to reset the inputs to the defaults, so that the page always starts from a known state.
37. As an operator, I want Setup actions to show the device-busy message when another Job is using the device, so that I understand why an action was rejected.
38. As an operator, I want the tracked carriage position and motor state shown in the Setup section, so that I know where the carriage is before moving or advancing.

## Implementation Decisions

- **Glossary:** the set of plot-affecting values is called **Plot Settings**. The name "overrides" disappears from the UI, form field labels and code. A Preset is a named, saved set of Plot Settings and only ever serves as a template. Device Config (model, penlift) is separate and is not part of Plot Settings.
- **One Plot Settings value type:** a single type holds every plot-affecting field, always fully filled in: pen-down/pen-up speed, acceleration, pen-down/pen-up position, pen lower/raise rate, pen down/up delay, and const speed. It has one parser for form data that requires every field and reports a clear error for each invalid value. It replaces both the overrides type and the plot-affecting fields that were duplicated inside the Preset view. The existing preset-form defaults function is the single source of default values.
- **Converting Plot Settings to axicli arguments:** one function combines Device Config and Plot Settings into axicli option arguments. Every axicli call that touches the device uses it: Pass runs, dry runs, and every Setup action (cycle, toggle, align, walk_x/walk_y, walk_home, enable_xy, disable_xy, sysinfo where axicli accepts the options).
- **Print page structure:** in order: preview and Plot Mode → Plot Settings (optional Preset selector plus all inputs) → Setup → Print/Dry run → Current job (Advance/Retry). Every action on the page includes the Plot Settings inputs in its request (the same pattern already used to include the Plot Mode/layer selection). The Setup section and the Plot Settings section are each their own template block that re-renders independently. A Setup action re-renders only the Setup section and never resets the Plot Settings inputs.
- **Choosing a Preset:** changing the Preset selector requests a server-rendered Plot Settings fragment filled with that Preset's values (an htmx swap, no client-side storage of Preset values). Choosing "none" leaves the current values as they are. The "modified" state compares the current inputs with the chosen Preset's values. It is shown in the selector and recorded on the Pass.
- **Setup routes:** the old testing endpoints move under the print page's URL space, or become device-level endpoints the print page calls. In either case the `/testing` page, its template and its nav link are removed. Each Setup action reads Plot Settings from the request. Existing behaviour is kept: the device is claimed and released around each action, Move/Home are blocked while motors are disabled, and Move works out relative walk distances from the tracked position.
- **When Setup controls are allowed:** the device claim is currently held for a whole Job, including the wait between layers. That changes:
  - The claim check distinguishes "a Pass is running or paused", where all Setup actions are rejected with the device-busy message, from "a Job is waiting for the next layer", where all Setup actions are allowed.
  - A Setup action during the wait must still never run alongside a Pass. Advance must not start while a Setup action is running, and the reverse.
  - Unrelated Jobs are still blocked during the wait.
- **Advance:**
  - The request carries Plot Settings. The next Pass's snapshot is written from them just before it starts.
  - Advance is rejected (with an explanation) while motors are disabled.
  - If the tracked position isn't (0, 0), the page shows a warning that doesn't block Advance.
  - Advance never homes the carriage automatically.
  - Whenever motors are disabled during the wait, the page shows a warning to return the carriage to the home corner by hand before re-enabling.
- **Tracked position after a Pass:** a Pass that completes resets the tracked position to (0, 0). A Pass that fails or is cancelled marks the position unknown: Move is rejected until Home (or Enable motors) sets a known zero again.
- **Retry:** Retry moves to the print page's Current job section, and the `/jobs` Retry button is removed. A retry request carries Plot Settings, and they become the retried Pass's new snapshot.
- **Schema change (migration):**
  - Passes get columns for the full Plot Settings snapshot (one column per field, or one JSON column; implementer's choice, consistent with existing store conventions), the Preset's name as nullable text, and a "modified" flag.
  - The `preset_id` link to the presets table and the `overrides` column are removed.
  - The migration fills in each existing Pass's snapshot from its Preset's current values with its overrides applied. It records the Preset name, and sets "modified" when the overrides were not empty.
  - The down migration is lossy-but-valid, in line with how existing migrations are written.
- **Job creation:** no longer requires a Preset. The job-creation and dry-run handlers take Plot Settings plus an optional Preset name and modified flag. The Current job panel and `/jobs` history show "based on <Preset name>" with "(modified)" when it applies, or "custom settings" when there's no Preset.
- **ADR:** ADR-0018 records the snapshot decision and replaces the per-Pass part of ADR-0003.

## Testing Decisions

- **Seam:** the HTTP interface of the API server, using the existing test-server setup (real embedded SQLite database plus a fake axicli runner that records arguments and returns scripted output or failures). No new seams. The migration that fills in snapshots is tested in the store package by migrating a database that already has Passes.
- **What a good test looks like:** it asserts on things you can see from outside: the rendered HTML fragments and status codes, the axicli arguments each action produced, and what later requests show (for example the Pass's recorded settings on the Current job panel or the `/jobs` history). It never asserts on internal structs or private helpers.
- **Coverage:**
  - The print page renders every Plot Settings input filled with defaults, and no "override" wording.
  - Choosing a Preset returns a fragment with that Preset's values. Edited values produce "modified".
  - Every Setup action passes the submitted Plot Settings to axicli (for example Toggle with pen-down 35 gives `--pen_pos_down 35`).
  - Submitting a Job without a Preset works. The recorded snapshot matches the submitted values. Editing or deleting the Preset afterwards leaves the recorded Pass unchanged.
  - Dry run uses the submitted Plot Settings.
  - Setup actions are rejected while a Pass is printing or paused, and allowed during the wait between layers.
  - A Setup action and a Pass never run concurrently.
  - Advance uses the submitted Plot Settings for the next Pass, is rejected while motors are disabled, and shows the not-at-home warning when the tracked position isn't (0, 0).
  - The motors-disabled warning appears during the wait between layers.
  - A completed Pass resets the tracked position. A failed Pass blocks Move until Home.
  - Retry from the print page uses the submitted Plot Settings. `/jobs` has no Retry button.
  - `/testing` returns 404 and the nav has no Testing link.
- **Prior art:** the existing testing-panel tests (arguments for each action, motors-disabled guards, tracked-position deltas, device-busy rejection, claim-so-a-Job-can't-start), print page tests, jobs tests (layers-mode advance, retry), dry-run tests (resolved config reaching axicli), and the store tests for migrations. Rename or move the testing-panel tests rather than deleting their scenarios.

## Out of Scope

- Saving the current Plot Settings as a new Preset from the print page.
- Keeping edited Plot Settings across reloads or between Uploads, and marking a Preset as the default.
- Homing the carriage automatically before Advance.
- Changing Device Config from the print page.
- Changing Plot Settings in the middle of a Pass, or while a Pass is paused.

## Further Notes

- The default pen-down position in the existing preset-form defaults (40) is different from axicli's own default (30). Values used to come from axicli when no override was given. From now on the app's defaults are used explicitly, so check that these are the values the operator wants.
- axicli treats wherever the carriage is when a run starts as its origin, and re-enabling motors sets a new zero wherever the carriage happens to be (ADR-0004). The guards for the wait between layers exist to keep each layer lined up with the previous ones, so keep that reasoning visible in code comments.

## Execution Report

Implemented on integration branch `print-page-setup-and-plot-settings` (tip 6cc1d5d), reviewed (Standards + Spec) and review findings fixed. `go test -race ./...` and `go vet ./...` pass.
