# Stage 22 Architecture Decision Records (DECISIONS.md)

## ADR-S22-01 — Pure-Go Authoritative Scene SVG Compiler (`Scene.CompileSVG`)
- **Date:** 2026-12-09
- **Decision:** Implement `(s *Scene) CompileSVG(opts SVGCompileOptions) (string, error)` directly in `pkg/engine/scene/svg_compile.go` rather than relying on browser JS `buildFullSVG()` for headless macro execution.
- **Rationale:** Enables deterministic, headless SVG/Widget/DT export from CLI, REST API, MCP, and Go tests using the exact same authoritative Go `Scene` and `pkg/engine/geometry` models as WASM.

## ADR-S22-02 — Attach Parametric Primitives to Existing `scene.Node`
- **Date:** 2026-12-09
- **Decision:** Add optional `Primitive *geometry.PrimitiveSpec`, `ScaleX`, `ScaleY`, `ClipTargetID`, and `MaskTargetID` fields (`omitempty`) to `scene.Node` rather than creating a parallel primitive entity table.
- **Rationale:** Every parametric primitive automatically inherits stable IDs, transforms, layers, groups, undo/redo, animation targeting, and `.sva` v1.2.0 backward compatibility with zero engine duplication.

## ADR-S22-03 — Zero-Modification Dual Compatibility with Digital Twin (`0.5.0-rc1` `68a0e4a`)
- **Date:** 2026-12-09
- **Decision:** Keep `nigel/digital-twin` completely unmodified. Support both existing Stage 16F Widget Packages (`export.widget_package` + `ValidateWidgetPackageDTCompatibility`) and native DT `0.5.0-rc1` `dt-scene-v1` Safe-SVGs & `dt-pack-v1` `.dtpack` archives (`export.dt_svg`, `export.dtpack`, `ValidateDTSafeSceneSVG`) verified live against a read-only clone of `nigel/digital-twin`.
- **Rationale:** Respects DT's strict repository governance (`.agents/rules/dt-workflow.md`) and avoids breaking any DT component while guaranteeing native interoperability.

## ADR-S22-04 — Loopback-Only Scoped Bearer Auth & Sandboxed Workspaces for External AI / MCP
- **Date:** 2026-12-09
- **Decision:** Protect `/api/workflow/v1/*` with SHA-256 hashed Bearer tokens (`0600` `workflow_tokens.json`) carrying explicit least-privilege scopes (`workflow:discover`, `workflow:validate`, `workflow:execute`, `workflow:artifacts:read`, `workflow:modify`, `workflow:restore`), confine all external workspaces to `<DataDir>/workflows/` with symlink rejection, and require explicit approval flags for gated executions.
- **Rationale:** Mitigates `SEC-01`, `SEC-03`, `SEC-06`, and `SEC-07` without exposing an unauthenticated remote execution service or disrupting interactive same-origin Studio GUI sessions on loopback.

## ADR-S22-05 — 2D Projected Representation for 3D-Inspired Polyhedra
- **Date:** 2026-12-09
- **Decision:** Implement `projected-polyhedron` (`dodecahedron-2d`, `icosahedron-2d`, `cube-isometric-2d`, `octahedron-2d`) as deterministic 2D orthographic SVG `<polygon>` faces.
- **Rationale:** Explicitly honours the requirement to provide editable 2D projected geometry without misrepresenting Studio as a 3D modelling engine.
