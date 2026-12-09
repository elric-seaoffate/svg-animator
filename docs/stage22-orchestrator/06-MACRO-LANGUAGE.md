# 06 — Macro Language, Authoritative Skill Registry & Deterministic Executor (WS-4)

## Objective
Implement the concrete Go skill wrappers and deterministic sequential macro executor driving the authoritative Go `Scene`, post-task validation checks, pause/resume/cancel lifecycle, and DT `.dtpack` / Safe-SVG / Widget Package exports.

## Existing Implementation Reused
- `pkg/engine/workflow/catalogue.go`, `jsonschema.go`, `validate.go`, `graph.go`.
- `pkg/engine/scene/` (`Scene`, `CompileSVG`, `BuildWidgetPackageZip`, `ValidateDTSafeSceneSVG`, `component_builder.go`), `pkg/engine/sva/`.

## Required Functionality
1. Expand `pkg/engine/workflow/catalogue.go` with `primitive.create`, `primitive.boolean`, `assembly.create`, `component.define`, `component.instantiate`, `export.widget_package`, `export.dt_svg`, `export.dtpack` (all synchronized with JSON Schema & `TestSkillCatalogueAndExamplesSynchronized`).
2. `internal/workflow/skills.go` & `executor.go`: execute `ExecutionGraph.Order` sequentially, evaluate allowlisted `When` conditions, sanitize `asset.place_svg` via strict XML token validation, run declared `ValidationCheck`s (`non_empty`, `valid_svg`, `dt_safe_svg`, `bounds_check`, `contrast_min`, `object_count_min`, `file_exists`, `sha256_recorded`) before marking `completed`, support `Pause`/`Resume`/`Cancel`.
3. `internal/workflow/dtpack_export.go`: emit deterministic `dt-pack-v1` `.dtpack` archives (`dtpack.json`, `scene-manifest.yaml` `dt-scene-v1`, `<scene>.svg`).

## Interfaces & Data Structures
- `Executor`, `RunController`, `ExecuteOptions{Scope, Approved, SupersedeApproved}`.

## Files Likely to Change
`pkg/engine/workflow/catalogue.go`, `jsonschema.go`, `validate.go`, `internal/workflow/skills.go`, `executor.go`, `dtpack_export.go`.

## Constraints & Security Considerations
- Enforces `SEC-02`, `SEC-04`, `SEC-05`, `SEC-07`; respects Stage 20-M3 FFmpeg/browser capability gating on `export.media`.

## Tests & Completion Criteria
- `internal/workflow/executor_test.go` and `dtpack_export_test.go` covering all skills, condition skips, failure policies, cancellation, pause/resume, and `.dtpack` integrity.
- Dependencies: Requires WS-2 & WS-3; feeds WS-5 & WS-6.
