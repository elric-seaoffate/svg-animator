# 03 — Parametric Primitive Builder, Compound Booleans & Go SVG Compiler (WS-2)

## Objective
Implement an authoritative, deterministic parametric primitive shape builder, 2D Boolean compound geometry engine, polygonal `perimeter-tracer`, and pure-Go `Scene.CompileSVG` compiler inside `pkg/engine/`.

## Existing Implementation Reused
- `pkg/engine/geometry/shapes.go` (`ShapeElement`, `ShapeBounds`, `ShapeAnchors`, `TextPlacement`, `ShapeGeometryDescription`, `formatCoord`).
- `pkg/engine/scene/model.go` (`Node`, `LiteEffect`), `deepcopy.go`, `lite_effect.go`, `dt_compat.go`.
- `pkg/engine/protocol/commands.go` and `internal/web/static/js/nodes.js`.

## Required Functionality
1. `PrimitiveSpec` in `pkg/engine/geometry/primitives.go` supporting: `rect`, `rounded-rect`, `circle`, `ellipse`, `line`, `polyline` (arrowheads `none|triangle|diamond|circle|bar`), `regular-polygon` (`sides: 3..64`, `cornerRadius`, `rotationOffsetDeg`), `irregular-polygon`, `star` (`points: 3..64`, `innerRatio: 0.1..0.95`), `arc`, `sector`, `ring`, `annular-sector`, `chamfered-panel`, `notched-panel`, `bezier`, `path` (allowlisted `M L H V C S Q T A Z`), and `projected-polyhedron` (`dodecahedron-2d`, `icosahedron-2d`, `cube-isometric-2d`, `octahedron-2d` — explicit 2D orthographic projections).
2. `pkg/engine/geometry/boolean.go`: deterministic pure-Go `ComposePolygons(op, polyA, polyB)` for `union`, `difference`, `intersection`, `exclusion` + `Scene.ComposeNodesBoolean`.
3. `pkg/engine/scene/lite_effect.go`: polygonal & custom-path `perimeter-tracer` (`Sides`, `PathD`, `Variant: "polygon"|"chamfered"|"path"`).
4. `pkg/engine/scene/svg_compile.go`: pure-Go `(s *Scene) CompileSVG(opts SVGCompileOptions) (string, error)` supporting Standard/Widget mode and `DTSafeMode: true` (matching `ValidateDTSafeSceneSVG`).

## Interfaces & Data Structures
- `Node.Primitive *geometry.PrimitiveSpec`, `Node.ScaleX`, `Node.ScaleY`, `Node.ClipTargetID`, `Node.MaskTargetID`.
- `LiteEffect.Sides`, `LiteEffect.PathD`.
- WASM commands: `Primitive.Create`, `Primitive.Update`, `Primitive.ComposeBoolean`, `Scene.CompileSVG`.

## Files Likely to Change
`pkg/engine/geometry/primitives.go`, `boolean.go`, `shapes.go`, `pkg/engine/scene/model.go`, `deepcopy.go`, `lite_effect.go`, `svg_compile.go`, `dt_compat.go`, `pkg/engine/protocol/commands.go`, `internal/web/static/js/nodes.js`, `internal/web/static/wasm/engine.wasm`.

## Constraints & Security Considerations
- Zero duplicate JS geometry engine; preserve `.sva` v1.2.0 backward compatibility.
- Enforce `SEC-04` (XML-safe SVG compilation, zero CSS `url(`/`data:`, zero `<script>`/SMIL in DT mode) and `SEC-05` (`sides <= 64`, `d <= 16384`, Boolean vertex cap `<= 2048`).

## Tests & Completion Criteria
- `primitives_test.go`, `boolean_test.go`, `svg_compile_test.go`, WASM rebuild (`build-wasm.sh`), `go test ./pkg/engine/...`, and 108/108 Node regressions pass.
- Dependencies: Guided by `01-ARCHITECTURE-AUDIT.md`, `02-SECURITY-REVIEW.md`, `14-DT-ARCHITECTURE-AND-COMPATIBILITY.md`; prerequisite for WS-3 & WS-4.
