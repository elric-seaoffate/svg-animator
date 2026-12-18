# Digital Twin Interoperability (`.dtpack` & DT-Safe SVG)

- **Purpose:** Deterministic export and validation of Digital Twin `0.5.0-rc1` compliant SVG graphics and `.dtpack` archives with strict sanitization and semantic telemetry targets.
- **Status:** `VERIFIED` (Stages 22–25 merged on `main`; exposed via Stage 27 `POST /api/agent/v1/export` `format: "dtpack"`).
- **Ownership:** `pkg/engine/scene/dt_compat.go`, `internal/workflow/dtpack_export.go`, `internal/workflow/dt_telemetry.go`.
- **Entrypoints:** `scene.ValidateDTSafeSceneSVG`, `workflow.BuildDTPack`, CLI `-workflow-dt-export`, REST `POST /api/workflow/v1/projects/{id}/dt-export`, REST `POST /api/agent/v1/export` (`format: "dtpack"` / `dtSafe: true`), workflow skill `export.dt_svg`.
- **Primary source files:** `pkg/engine/scene/dt_compat.go`, `pkg/engine/scene/svg_compile.go` (`DTSafeMode`), `internal/workflow/dtpack_export.go`, `internal/workflow/dtpack_export_test.go`, `internal/workflow/dt_telemetry.go`.
- **Important types/interfaces:** `scene.SVGCompileOptions.DTSafeMode`, `workflow.BuildDTPack`.
- **Inputs:** Authoritative `scene.Scene` or validated workspace SVG file + `sceneKey`, `sceneTitle`, `svgFilename`.
- **Outputs:** DT-safe SVG (zero `<script>`, `<foreignObject>`, SMIL, `on*`, or external `http:`/`data:` images) and deterministic `.dtpack` ZIP (`application/vnd.dt-pack+zip`).
- **State/persistence:** Stateless archive builder; SVG Animator does **NOT** access Digital Twin's external database directly.
- **Dependencies:** `pkg/engine/scene`, Go stdlib `archive/zip`, `encoding/xml`, `crypto/sha256`.
- **Called by:** Workflow engine (`export.dt_svg`), REST API, CLI.
- **Calls:** `scene.ValidateDTSafeSceneSVG`.
- **Failure modes:** Non-compliant SVG containing scripts, SMIL, or external URLs rejected with `DTPACK_FAILED` (`422`).
- **Security boundaries:** Strict XML tokenization (`dec.Strict = true`) rejecting XXE/DOCTYPE and active content; DT export over REST requires Bearer `workflow:execute`.
- **Tests:** `internal/workflow/dtpack_export_test.go`, `pkg/engine/scene/svg_compile_test.go`, Node Scenarios `109`, `113`.
- **Known limitations:** Integration is file/archive contract only (`0.5.0-rc1`); live DT service push is out of scope.
- **Change impact:** Any edit to `svg_compile.go` `DTSafeMode` or `ValidateDTSafeSceneSVG` must preserve `dtpack_export_test.go` and update `skills/svg-animator/references/digital-twin.md`.
- **Related documents:** [go-engine.md](./go-engine.md), [../DATABASES.md](../DATABASES.md).
