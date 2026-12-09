# Stage 22 Programme Status (Durable Checkpoint)

**Branch:** `stage22-scriptable-skills`  
**Active Workstream:** WS-5 (Scoped Bearer Auth, Workspace Sandbox, Full REST API, Batch CLI, MCP Stdio Server & Studio Workflow GUI)  
**Last Updated:** 2026-12-09T17:30:00Z

## Workstream Progress
- [x] **Baseline & Stage 22-M1:** Macro parser (`sva-macro` v1.0.0), JSON Schema, 18-skill catalogue, Kahn DAG, SQLite `workflow.db`, read-only discovery API/CLI (`a411def`, `4338e56`, Windows CI `48347647202` PASSED).
- [x] **WS-1:** Created all 18 orchestrator documents in `docs/stage22-orchestrator/`, completed Architecture Audit, Security Threat Model, and ground-truth Digital Twin (`nigel/digital-twin` `0.5.0-rc1` `68a0e4a`) Compatibility Matrix (`be60667`).
- [x] **WS-2:** Parametric Primitive Builder (`primitives.go`), 2D Boolean Geometry (`boolean.go`), Polygonal `perimeter-tracer`, Pure-Go `Scene.CompileSVG`, DT Safe-SVG Validator (`ValidateDTSafeSceneSVG`), WASM commands & `engine.wasm` rebuilt (`2640f3a`).
- [x] **WS-3:** Four-Level Reusable Component Builder (`Group.Slots`, `LayoutAnchors`, `InstanceOverrides`, `CompositeDef.ComponentParameters`, `CreateAssembly`, `DefineParametricComponent`, `InstantiateParametricComponent`, `ApplyInstanceOverrides`, `UpgradeComponentInstances`), 20-instance upgrade test passing & `engine.wasm` rebuilt (`fc5db62`).
- [x] **WS-4:** Expanded 26-skill Registry, Dynamic `component.use:<qualifiedName>` Skills, Deterministic Macro Executor, Selective Reruns (`task:`, `stage:`, `subproject:`, `component:`), Version Compare & Restore, DT `.dtpack` Exporter, and Mandatory Recovery Protocol (`RECOVERY.md`, `TASK-QUEUE.json`, `TEST-RESULTS.md`).
- [ ] **WS-5:** Scoped Bearer Token Auth, Workspace Sandbox, Full REST API, Batch CLI, MCP Stdio Server, Studio Workflow GUI (`js/workflow-studio.js`).
- [ ] **WS-6:** Fantasy Sci-Fi Network Monitoring GUI + `network.hex-status-gauge` x20 E2E Demo + Real Cross-Repo DT Verification + Antigrav/Claude Integration Guide.
- [ ] **WS-7:** Code Review, Security Retest, Endurance Campaign, Full Go/WASM/Node/Windows CI & Hazelnut Verification, BookStack Page 551 & Final Report.

## Known Blockers / Escalations
- None. Remote cloud AI provider testing remains transparently recorded as `BLOCKED` unless an authorised provider is configured.

## Next Safe Operation
Proceed immediately to WS-5 (`internal/workflow/auth.go`, authenticated `/api/workflow/v1/*`, `internal/workflow/mcp.go`, `cmd/svg-animator/workflow_cli.go`, and Studio GUI `js/workflow-studio.js`).
