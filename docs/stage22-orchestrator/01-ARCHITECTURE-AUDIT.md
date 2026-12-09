# 01 — Architecture Audit & Existing Codebase Assessment

## 1. Objective
Establish ground-truth ownership, module boundaries, duplication risks, and extension points across SVG Animator Studio (`stage22-scriptable-skills` `4338e56`) before implementing Stage 22 workstreams.

## 2. Existing Implementation Audited
- **Go Geometry (`pkg/engine/geometry/`):** `shapes.go` (`BuiltinShapes`, `DescribeShape`, `ShapeElement`, `ShapeBounds`, `ShapeAnchors`, `TextPlacement`), `flowpath.go`, `flow_geom.go`, `point.go`.
- **Go Scene Engine (`pkg/engine/scene/`):** `model.go` (`Node`, `Flow`, `Glow`, `Ripple`, `Image`, `LiteEffect`, `WidgetParameter`, `CanvasConfig`, `CameraConfig`, `OpticalConfig`, `PresentationConfig`), `scene.go` (`CreateNode`, `HistoryManager`), `group.go` (`Group`, `GroupPropertyMapping`), `composite.go` (`CompositeDef`), `component.go` (`CreateComponentFromSelection`, `InstantiateComponent`, `CheckComponentUpgradeCompatibility`, `ApplyComponentUpdateToInstance`, `DetectComponentCycle`), `lite_effect.go` (8 Low-Load Effects), `widget.go` (`IsolateSVGWidget`, `BuildWidgetPackageZip`), `dt_compat.go` (`ValidateWidgetPackageDTCompatibility`), `ai_apply.go` (`ApplyAIPlan`).
- **Go Persistence & Workflow (`pkg/engine/sva/`, `pkg/engine/workflow/`, `internal/db/`, `internal/workflow/`):** `.sva` v1.0.0 packaging, Stage 22-M1 YAML/JSON macro parser, JSON Schema Draft 2020-12 generator, 18-skill catalogue, Kahn topological DAG, and SQLite `workflow.db` store.
- **WASM & Browser Frontend (`pkg/engine/protocol/commands.go`, `cmd/wasm/`, `internal/web/static/js/`):** 31 `<script>` modules strictly verified for load-order parity in `scripts/regression-harness.js` (lines 9181–9182).

## 3. Architectural Findings & Gaps
| Finding | Severity | Description | Resolution Plan |
|---|---|---|---|
| **ARCH-01** | High | Full scene-to-SVG compilation (`buildFullSVG`) currently exists only in browser JS (`app.js`), blocking headless CLI/API/MCP SVG generation without a browser. | Implement pure-Go `(s *Scene) CompileSVG(opts SVGCompileOptions)` in `pkg/engine/scene/svg_compile.go` (WS-2). |
| **ARCH-02** | Medium | `BuiltinShapes` provides 13 fixed shapes; no parametric `sides`, star `innerRatio`, arcs/rings/sectors, chamfered/notched panels, validated custom SVG `d` paths, or 2D Boolean composition. | Extend `pkg/engine/geometry/` with `primitives.go` and `boolean.go`; attach `Primitive *geometry.PrimitiveSpec` to existing `scene.Node` (zero duplicate scene model) (WS-2). |
| **ARCH-03** | Medium | `LiteEffect` (`perimeter-tracer`) supports `rect`/`rounded`/`circle`/`ellipse` only, not `N`-sided polygons or custom paths. | Add `Sides int` and `PathD string` to `LiteEffect` (`lite_effect.go`) (WS-2). |
| **ARCH-04** | Medium | `Group` & `CompositeDef` already support versioning, nesting, and instance upgrade, but lack named child `Slots`, `LayoutAnchors`, structural geometry parameter bindings (`sides`, `width`, `height`), explicit `InstanceOverrides`, and dynamic skill-catalogue projection. | Extend `Group` & `CompositeDef` directly in `pkg/engine/scene/` (WS-3). |
| **ARCH-05** | High | `dt_compat.go` validates Stage 16F Widget Package ZIPs, whereas `nigel/digital-twin` `0.5.0-rc1` (`dt-presenter/internal/web/svg_validate.go`) strictly rejects `<script>` (even JSON), SMIL tags, `data:` `<image>` URIs, and CSS `url(`. | Add `DTSafeMode` to `Scene.CompileSVG`, `ValidateDTSafeSceneSVG`, and deterministic `dt-pack-v1` `.dtpack` export while preserving Stage 16F Widget Packages unchanged (WS-2 & WS-4). |

## 4. Constraints & Completion Criteria
- Zero shadow JS geometry/scene engine; Go remains authoritative across CLI, API, MCP, and WASM.
- Preserve `.sva` v1.2.0 backward compatibility, all 108 existing Node regression scenarios, Stage 20-M3 Windows installer/dependency gating, and Stage 21 AI authoring.
- Dependencies: Guides WS-2 through WS-7.
