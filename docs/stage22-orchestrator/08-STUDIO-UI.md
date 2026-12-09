# 08 — Studio Graphical Workflow, Primitive & Component Interface (WS-5)

## Objective
Add an interactive Studio GUI workflow & primitive/component panel (`#workflowStudioModal` / `window.WorkflowStudio`) calling the exact same Go `/api/workflow/v1/*` endpoints and WASM `EngineBridge` commands without duplicating engine logic.

## Existing Implementation Reused
- `internal/web/static/index.html`, `css/style.css`, `js/engine-bridge.js`, `js/nodes.js`, `js/component-builder.js`, `scripts/regression-harness.js`.

## Required Functionality
1. Toolbar/left-rail launcher opening `#workflowStudioModal` with tabs for:
   - **Project & Tasks Tree:** subproject/stage/task hierarchy, dependency badges, `vN`/`active`/`stale` indicators, live SVG preview pane.
   - **Master & Child Scripts:** viewer/editor with Validate, Dry-Run Plan, Run, Pause, Resume, Cancel, Rerun Selected Task/Component, Compare Revisions, Restore Version, and DT `.dtpack` Export controls.
   - **Skill & Component Catalogue:** searchable view of built-in skills + project-scoped components with parameter schemas.
   - **Parametric Primitive & Component Builder:** UI to insert regular polygons (`sides`), stars, rings/arcs, chamfered sci-fi panels, 2D projected polyhedra, Boolean operations, and parametric components onto the live Studio canvas via `EngineBridge`.

## Files Likely to Change
`internal/web/static/js/workflow-studio.js`, `internal/web/static/index.html`, `internal/web/static/css/style.css`, `scripts/regression-harness.js` (update script parity count `31 → 32` + add Scenarios `109` & `110`).

## Constraints & Security Considerations
- Layer 1 presentation only; zero shadow JS geometry or workflow execution logic; explicit user confirmation for approval-gated runs and version supersedes.

## Tests & Completion Criteria
- `node scripts/regression-harness.js` passes all 110 scenarios including exact 32-script `index.html` load-order parity and WASM primitive/component round-trips.
- Dependencies: Requires WS-2, WS-3, WS-5 API.
