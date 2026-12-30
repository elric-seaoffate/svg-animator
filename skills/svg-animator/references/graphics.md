# Graphics, Shapes, Primitives & 2D Booleans

Always query `GET /api/workflow/v1/skills` for live parameter limits, defaults, and enums.

## Canvas Configuration (`canvas.configure`)

- Supports compact non-square widgets from `20×20` up to `3840×3840` pixels (`width`, `height`, `bgColor`, `bgTransparent`, `duration`).
- Node and flow coordinates (`x`, `y`, `startX`, `startY`, `endX`, `endY`) use canvas percentages `0..100`; `width` and `height` are in pixels.

## Studio Shape Nodes (`node.create`, `node.update`)

Registered shapes: `rounded`, `rect`, `pill`, `circle`, `diamond`, `hexagon`, `cylinder`, `cloud`, `parallelogram`, `octagon`.
Built-in node animations: `none`, `pulse-border`, `float`, `breathe`, `glow`, `spin`.

## Parametric Primitives (`primitive.create`, `primitive.update`, `primitive.bezier_edit`)

Supported primitive kinds include: `rect`, `rounded-rect`, `circle`, `ellipse`, `line`, `polyline`, `path`, `bezier`, `arc`, `ring`, `sector`, `annular-sector`, `star`, `regular-polygon`, `irregular-polygon`, `chamfered-panel`, `notched-panel`, `projected-polyhedron`.
Every primitive has a stable semantic `name`/`slot`, geometry bounds, fill, stroke, opacity, rotation, and full SVG export fidelity.

## Non-Destructive 2D Booleans (`primitive.boolean`, `primitive.boolean_update`)

Compositional operations (`union`, `difference`, `intersection`, `exclusion`) computed deterministically in Go across existing primitive targets, preserving editable source inputs.

## Clipping, Masking & Vector Assets

- `node.set_clip_mask` — attach SVG `<clipPath>` or `<mask>` targets cleanly to a node.
- `asset.place_svg` — embeds sanitized SVG icons from the workspace `assets/` directory with automatic ID prefix isolation (rejects `<script>`, `<foreignObject>`, `on*` handlers, and external URLs).

## Network Diagrams & Connectors

Combine `node.create` / `primitive.create` devices (routers, switches, firewalls, servers) with animated `flow.create` connections (`startX`, `startY`, `endX`, `endY`, `color`, `speed`) and `lite.create` status indicators (`pulse`, `radar-lite`, `gauge-lite`, `perimeter-tracer`).
