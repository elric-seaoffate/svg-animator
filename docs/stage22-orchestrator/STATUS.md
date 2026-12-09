# Stage 22 Programme Status (Durable Checkpoint)

**Branch:** `stage22-scriptable-skills`  
**Starting Commit:** `4338e56` (Stage 22-M1 complete & Windows CI `48347647202` passed)  
**Active Workstream:** WS-4 (Skill Registry, Dynamic Component Skills, Macro Executor, Selective Reruns & DT `.dtpack` Exporter)  
**Last Updated:** 2026-12-09

## Workstream Progress
- [x] **Baseline & Stage 22-M1:** Macro parser (`sva-macro` v1.0.0), JSON Schema, 18-skill catalogue, Kahn DAG, SQLite `workflow.db`, read-only discovery API/CLI (`a411def`, `4338e56`, Windows CI `48347647202` PASSED).
- [x] **WS-1:** Created all 18 orchestrator documents in `docs/stage22-orchestrator/`, completed Architecture Audit, Security Threat Model, and ground-truth Digital Twin (`nigel/digital-twin` `0.5.0-rc1` `68a0e4a`) Compatibility Matrix (`be60667`).
- [x] **WS-2:** Parametric Primitive Builder (`primitives.go`), 2D Boolean Geometry (`boolean.go`), Polygonal `perimeter-tracer`, Pure-Go `Scene.CompileSVG`, DT Safe-SVG Validator (`ValidateDTSafeSceneSVG`), WASM commands & `engine.wasm` rebuilt (`2640f3a`).
- [x] **WS-3:** Four-Level Reusable Component Builder (`Group.Slots`, `LayoutAnchors`, `InstanceOverrides`, `CompositeDef.ComponentParameters`, `CreateAssembly`, `DefineParametricComponent`, `InstantiateParametricComponent`, `ApplyInstanceOverrides`, `UpgradeComponentInstances`), 20-instance upgrade test passing & `engine.wasm` rebuilt.
- [ ] **WS-4:** Expanded Skill Registry, Dynamic Component Skills, Deterministic Macro Executor, Selective Reruns, Version Restore, DT `.dtpack` Exporter.
- [ ] **WS-5:** Scoped Bearer Token Auth, Workspace Sandbox, Full REST API, Batch CLI, MCP Stdio Server, Studio Workflow GUI (`js/workflow-studio.js`).
- [ ] **WS-6:** Fantasy Sci-Fi Network Monitoring GUI + `network.hex-status-gauge` x20 E2E Demo + Real Cross-Repo DT Verification + Antigrav/Claude Integration Guide.
- [ ] **WS-7:** Code Review, Security Retest, Endurance Campaign, Full Go/WASM/Node/Windows CI & Hazelnut Verification, BookStack Page 551 & Final Report.

## Known Blockers / Escalations
- None. Remote cloud AI provider testing remains transparently recorded as `BLOCKED` unless an authorised provider is configured.

## Next Safe Operation
Commit WS-1 orchestrator suite on `stage22-scriptable-skills` and proceed immediately to WS-2 (`pkg/engine/geometry/primitives.go`, `boolean.go`, `pkg/engine/scene/svg_compile.go`).
