---
name: axicontrol-architecture-spec
description: System-level architecture spec for axicontrol, ready to hand off for implementation
board: main
lane: done
tags: wayfinder:map
created-at: "2026-07-31"
created-by: seanmullen
---

## Destination

A system-level architecture spec for axicontrol: the data model, services, and API that wrap the AxiDraw CLI, plus the deployment shape for running in k8s — ready to hand off to implementation. Excludes UI/UX design (layout, interaction flow) and speculative "what else could we build on top" features (README's open question).

## Notes

- Consult `docs/agents/issue-tracker.md` for how this map's tickets are expressed in taipir (lanes, tags, blocking via `depends-on`).
- Reference the [AxiDraw CLI docs](https://axidraw.com/doc/cli_api/) for the capabilities being wrapped.
- Default ticket type is `grilling`; use `research` for external lookups (k8s device-access patterns, AxiDraw CLI capabilities) and `prototype` only if a concrete artifact is needed to react to.

## Decisions so far

- [Device access](./axicontrol-architecture-spec-01-device-access.md) — single AxiDraw, fixed node; node-pinned pod reaches it via a udev-stabilized `hostPath` device mount, and owns all job state since the CLI itself is stateless per invocation.
- [Plot job data model](./axicontrol-architecture-spec-02-plot-job-data-model.md) — a Job has an ordered list of Passes (one CLI invocation each; `whole` jobs have 1, `layers` jobs have one per auto-discovered layer number), each independently paused (SIGINT + checkpoint file) and resumed (`res_plot`/`res_home`); advancing to the next Pass always requires an explicit user trigger.
- [Configuration model](./axicontrol-architecture-spec-03-configuration-model.md) — a singleton Device Config (hardware-fixed values) plus named, reusable Presets (plot-affecting values); a Pass references one Preset with optional per-Pass overrides layered on top; uploaded SVGs are sanitized to strip embedded option overrides so the Preset stays the sole source of truth.
- [Testing feature](./axicontrol-architecture-spec-04-testing-feature.md) — two features: a hardware self-test/jog panel (connectivity, pen cycle, alignment, home, move-to-coordinate via axicontrol's own in-memory position tracking since the CLI has none), and a per-file plot dry-run via the CLI's `preview`/`report_time` options layered onto the existing Job/Pass/Preset machinery.
- [File upload & storage](./axicontrol-architecture-spec-05-file-upload-storage.md) — SVG only (a CLI constraint, not a choice); a `FileStore` abstraction backed initially by a PersistentVolume on the device node, swappable later; uploaded SVGs are sanitized on receipt and retained indefinitely as a personal design library. The same `FileStore` will back Pass checkpoint files too.
- [Notifications](./axicontrol-architecture-spec-06-notifications.md) — a generic outbound webhook (POSTs to user-configured URLs) fires on Job `complete`, Pass `failed`, and Job `awaiting-next-pass`; a separate SSE stream carries live Job/Pass state to connected clients. Both emitted from the node-pinned pod, which already owns the state transitions.
- [Service shape](./axicontrol-architecture-spec-07-service-shape.md) — single backend service: the node-pinned pod serves the entire HTTP API directly, no separate web-API/device-controller split. Every prior decision already required that pod for its core operation, so a split would add a network boundary for no benefit at this scale.
- [Checkpoint persistence](./axicontrol-architecture-spec-08-checkpoint-persistence.md) — checkpoints share the `FileStore` with uploads (per file-upload-storage) but diverge in two narrow ways: keyed under their own `checkpoints/<pass-id>.svg` namespace (one stable key per Pass, overwritten in place on every pause — confirmed supported by the AxiDraw CLI), and deleted once their Pass reaches a terminal state rather than retained indefinitely like uploads.
- [Primary datastore](./axicontrol-architecture-spec-09-primary-datastore.md) — embedded SQLite, not a separate database service, since exactly one process (the node-pinned pod) ever touches this data; the SQLite file shares the `FileStore`'s PersistentVolume at its own subpath rather than getting a second PV.
- [SVG preview safety](./axicontrol-architecture-spec-10-svg-preview-safety.md) — both sanitization and a restricted rendering context: the existing upload-time sanitization pass strips `<script>`/event-handler content too, and the browser preview renders via an `<img>` tag (browsers' built-in strictest SVG security context) rather than a custom CSP/sandbox scheme.

## Not yet specified

## Out of scope

- UI/UX design (layout, interaction flow) — left for a later prototyping effort.
- "What else could be built on top of axidraw control" (README's open question) — left for a future effort once the core exists.
