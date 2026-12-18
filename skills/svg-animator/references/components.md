# Parametric & Nested Reusable Components

SVG Animator Studio supports versioned parametric components, nested composition, layout constraints, theme tokens, and cross-project shared libraries.

## Core Component Workflow Skills

- `group.create` — group scene objects with group-level opacity, visibility, and speed multiplier (`Effective Speed = Master × Group × Member`).
- `assembly.create` — assemble named slots (`outer-body`, `inner-gauge`, `label`) into a structured visual unit.
- `component.define` — publish a named, versioned parametric component definition with typed parameters, defaults, constraints, and optional animation states.
- `component.instantiate` — place concrete independent instances with per-instance `overrides` (and optional `standalone: true` SVG output).
- `component.nest` — embed child component definitions inside parent composite components.
- `component.layout_apply` / `component.resize` — apply anchor/constraint layouts and responsive resizing.
- `component.state_define` / `component.state_apply` — declare and switch component-local visual/animation states (e.g. `normal`, `warning`, `critical`).
- `component.override_set` — update per-instance overrides cleanly without mutating the master definition.

## Theme Tokens & Shared Component Libraries

- Declare global palettes, typography, spacing, and backgrounds under `theme:` in `master.yaml`, and reference tokens via `${theme.palette.<key>}` or `${theme.backgrounds.<key>}`.
- Update scene themes dynamically via `theme.define` / `theme.apply`.
- Publish reusable components across projects via `POST /api/workflow/v1/libraries/{lib}/publish` (or MCP `workflow_publish_library_component`) and inspect available libraries via `GET /api/workflow/v1/libraries`.

## Studio SQLite Component Library (`/api/components*`)

Direct Studio component CRUD is also available at `GET /api/components`, `GET /api/components/get?id=<id>`, `POST /api/components/save`, and `GET /api/components/revisions?id=<id>`.
