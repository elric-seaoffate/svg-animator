# Stage 24 — Defect Register

| ID | Severity | Discovery Source | Description | Resolution | Verification |
|---|---|---|---|---|---|
| **DEF-S24-000** | Medium | WS-2 unit test (`stage24_library_test.go`) | `scene.CheckComponentUpgradeCompatibility` checked `WidgetParameter` (`Parameters`) but did not check Stage 22/23 typed `ComponentParameters` for removed parameters, type changes, or removed enum options. | Extended `CheckComponentUpgradeCompatibility` in `pkg/engine/scene/component.go` to check both `Parameters` and `ComponentParameters`, and rebuilt `engine.wasm`. | `TestStage24SharedLibraryCompatibilityRestoreAndSecurity` PASS (`df38b1b`) |
| **DEF-S24-001** | Medium | Blind External AI Client (Phase 2 post-restart check) | `GET /api/workflow/v1/runs/{runId}` only checked the in-memory async `st.runs` map and returned HTTP 404 after a server restart even though the run and its checkpoints were durably persisted in SQLite. | Added durable SQLite fallback in `internal/web/workflow_handlers.go` scanning sandboxed workspaces for `runID` and returning `durable: true`, `run`, and `checkpoints`. | `TestStage24WorkflowRESTEndpointsAndSecurity` + live real `SIGKILL` post-restart `GET /runs/{runId}` HTTP 200 PASS |
| **DEF-S24-002** | Low | Blind External AI Client (Phase 2 version compare check) | `GET /api/workflow/v1/projects/{id}/compare` only accepted `vA`/`vB` query params while MCP `workflow_compare_versions` used `versionA`/`versionB`, and `/capabilities` did not list `GET /compare`. | Accepted both `vA`/`vB` and `versionA`/`versionB` query aliases in `internal/web/workflow_handlers.go` and documented `GET /compare` in `/capabilities` `restRequestSchemas`. | `go test ./internal/web/...` PASS |

**Open Critical / High / Medium Defects:** `0`
