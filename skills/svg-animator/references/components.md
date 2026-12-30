# Parametric & Nested Reusable Components

SVG Animator Studio supports versioned parametric components, nested composition, layout constraints, theme tokens, and cross-project shared libraries.

## Core Component Workflow Skills

- `group.create` — group scene objects with group-level opacity, visibility, and speed multiplier (`Effective Speed = Master × Group × Member`).
- `assembly.create` — assemble named slots (`outer-body`, `inner-gauge`, `label`) into a structured visual unit.
- `component.define` — publish a named, versioned parametric component definition with typed parameters, defaults, constraints, and optional animation states.
- `component.instantiate` — place concrete independent instances with per-instance `overrides` (and optional `standalone: true` SVG output).
- `component.nest_child` — embed child component definitions inside parent composite components.
- `component.set_layout_anchors` / `component.resize` — apply anchor/constraint layouts and responsive resizing.
- `component.define_anim_preset` / `component.set_anim_state` — declare and switch component-local visual/animation states (e.g. `normal`, `warning`, `critical`).

## Theme Tokens & Shared Component Libraries

- Declare global palettes, typography, spacing, and backgrounds under `theme:` in `master.yaml`, and reference tokens via `${theme.palette.<key>}` or `${theme.backgrounds.<key>}`.
- Update scene theme tokens dynamically via `theme.update_tokens`.
- Publish or import reusable components and themes across projects via workflow skills `library.publish`, `library.import`, `library.publish_theme`, `library.import_theme`, or REST `POST /api/workflow/v1/libraries/components` (or MCP `workflow_publish_library_component`), and inspect available libraries via `GET /api/workflow/v1/libraries`.

## Studio SQLite Component Library (`/api/components*`)

Direct Studio component CRUD is also available at `GET /api/components`, `GET /api/components/get?id=<id>`, `POST /api/components/save`, and `GET /api/components/revisions?id=<id>`.
