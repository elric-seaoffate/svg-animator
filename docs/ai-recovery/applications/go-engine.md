# Authoritative Go Graphics Engine

- **Purpose:** Single authoritative engine for scene state, shape catalog, parametric primitives, 2D Boolean geometry, SVG compilation, timeline evaluation, groups, layers, undo/redo history, and typed protocol dispatch.
- **Status:** `VERIFIED` (Stage 27 fixes in `pkg/engine/scene/svg_compile.go` tested on `stage27-remote-ai-integration`).
- **Ownership:** `pkg/engine/scene/`, `pkg/engine/geometry/`, `pkg/engine/timeline/`, `pkg/engine/protocol/`.
- **Entrypoints:** `pkg/engine/scene/scene.go` (`NewScene`, `SetFromSnapshot`), `pkg/engine/scene/svg_compile.go` (`Scene.CompileSVG`), `pkg/engine/protocol/commands.go` (`Dispatch`).
- **Primary source files:** `pkg/engine/scene/model.go`, `pkg/engine/scene/svg_compile.go`, `pkg/engine/scene/lite_effect.go`, `pkg/engine/scene/group.go`, `pkg/engine/scene/component.go`, `pkg/engine/scene/stage23_authoring.go`, `pkg/engine/scene/theme.go`, `pkg/engine/scene/widget.go`, `pkg/engine/scene/ai_apply.go`, `pkg/engine/scene/history.go`, `pkg/engine/geometry/shapes.go`.
- **Important types/interfaces:** `scene.Scene`, `scene.Snapshot`, `scene.Node`, `scene.LiteEffect`, `scene.Group`, `scene.ComponentDef`, `scene.SVGCompileOptions`, `protocol.ProtocolVersion` (`1.0.0`).
- **Inputs:** Typed protocol JSON commands, `scene.Snapshot` (`v1.2.0`), macro skill invocations.
- **Outputs:** Mutated authoritative scene state, deterministic standalone SVG (`CompileSVG`), Stage 16C widget ZIP (`BuildWidgetPackageZip`), deterministic timestamp evaluations.
- **State/persistence:** In-memory scene + 50-entry history stack; serialized by `internal/db` or `pkg/engine/sva`.
- **Dependencies:** Pure Go stdlib only (`pkg/engine/*` has zero external DB or browser dependencies).
- **Called by:** `cmd/wasm`, `internal/workflow/executor.go`, `internal/web/agent_api.go`, `internal/web/server.go`.
- **Calls:** `pkg/engine/geometry`, `pkg/engine/timeline`.
- **Failure modes:** CSS `transform` animations overriding outer SVG `transform="translate(cx,cy)"` (fixed in `c01b3ff` via inner `<g class="sva-anim-...">`), non-object `overlays` in externally authored JSON, canvas dimension out of range (`MinCanvasDimension = 20.0`).
- **Security boundaries:** `SanitizeInlineSVGFragment` / `ValidateDTSafeSceneSVG` strip `<script>`, `<foreignObject>`, `<iframe>`, `on*` handlers, and XXE/DOCTYPE.
- **Tests:** `go test -count=1 ./pkg/engine/...`, `go test -race ./pkg/engine/...`, `node scripts/regression-harness.js`.
- **Known limitations:** Complex multi-breakpoint responsive layout adaptation is not yet implemented (see [../FUTURE-PLANS.md](../FUTURE-PLANS.md)).
- **Change impact:** Changes to `CompileSVG` or `model.go` affect Studio WASM, `workflow` exports, `agent_api.go` exports, widget packages, and Digital Twin exports—run both Go tests and real raster PNG visual inspection.
- **Related documents:** [animation-rendering.md](./animation-rendering.md), [components-libraries.md](./components-libraries.md), [../SYSTEM-MAP.md](../SYSTEM-MAP.md).
