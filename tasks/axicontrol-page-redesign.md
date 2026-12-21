---
name: axicontrol-page-redesign
description: Restyle the UI to match the companion tsdraw app (Workbench layout)
board: main
lane: review
created-at: "2026-12-21"
created-by: seanmullen
---

axicontrol was largely unstyled. Give it a facelift based on the companion app, tsdraw (`?sketch=vert` in its dev server), so the two tools read as one family.

## Execution Report

**Question settled:** what should axicontrol look like, given tsdraw's visual language?

**Prototype (primary source):** branch `prototype/page-redesign` (commit `8869b09`). It has three layout variants plus the old layout, switchable via `?variant=` under `make run-prototype`:
- a "Workbench": tsdraw's shell, a fixed aside plus a toolbar band. The print page shows the drawing fixed on the grey pane, with a right-hand inspector (Plot Settings → Setup → Print)
- b "Console": top tab band. The print page has a params column, the sheet, and a bottom dock for Setup and Print
- c "Sheet": each page is a paper sheet on the grey pane. The print page is a numbered step flow

**Verdict:** Workbench (a). It was folded into `layout.html` and `style.css` on `page-redesign`. Review feedback was applied during the fold-in:
- Removed the decorative "● AxiDraw" label beside the wordmark. It was not wired to any device state and read as a live connection indicator.
- Print section: Submit is a full-width primary button with Dry run under it at the same width. Previously Submit was squeezed and wrapped.
- Setup buttons are an even grid, and a lone button (Enable/Disable motors) spans the row.
