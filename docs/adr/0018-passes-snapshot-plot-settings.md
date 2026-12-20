# Passes snapshot full Plot Settings; Presets are templates, not references

Supersedes the per-Pass half of [ADR-0003](./0003-device-config-and-presets.md). The Device Config / Preset split it describes still stands.

ADR-0003 had a Pass reference one Preset plus an optional set of per-Pass overrides, resolved against the live Preset every time the Pass ran. Two problems with that showed up once the print page became the place where a plot is set up (ADR-0017). First, the operator tunes values on the page (for example, toggling the pen to find the right pen-down height) and expects the Job to run with exactly the values on screen, not with "whatever the Preset says now, plus a diff". Second, editing a Preset quietly changed what a retry of an old Pass would do.

From now on the print page always shows a complete set of **Plot Settings**. They start from built-in defaults, and choosing a Preset is optional: it only fills in the inputs. Each Pass stores a full snapshot of the Plot Settings it ran with, plus the name of the Preset they were based on (if any) and whether they were modified from it. Choosing a Preset is no longer required to create a Job. Editing or deleting a Preset never affects a recorded Pass. In a Layers-mode Job, each Pass takes its snapshot from the print page's current Plot Settings when that Pass is started, so the settings can change between pens. A retried Pass also takes a new snapshot of the current Plot Settings, so a bad value can be fixed before retrying. Retry therefore moves to the print page, and `/jobs` becomes read-only history. Passes store the Preset's name as text rather than linking to the Preset row, and a migration fills in snapshots for existing Passes from their Preset plus overrides.

## Considered options

- Keep `preset_id` plus overrides, and have the server work out the difference between the form and the Preset, so only the UI changes. Rejected: a retry would still depend on the live Preset, and "based on Preset X" would remain a live dependency rather than a record of what happened.
