# Stage 22 Durable Test Results Ledger

**Branch:** `stage22-scriptable-skills`  
**Protected Baselines:** `main` (`7784440`), `stage21-ai-authoring` (`83cda07`), `stage21-m4-endurance` (`bd5e1af`), `release/v1.3.0/`

---

## Verified Historical Runs

| Run | Commit | Command / Suite | Result | Notes |
|---|---|---|---|---|
| M1-1 | `a411def` / `4338e56` | `go test ./pkg/engine/workflow/... ./internal/workflow/...` + GitHub Actions `build-windows-installer.yml` | **PASS** | Windows CI run `48347647202` PASSED |
| WS-2 | `2640f3a` | `go test ./pkg/engine/geometry/... ./pkg/engine/scene/... ./pkg/engine/protocol/...` + `bash scripts/build-wasm.sh` | **PASS** | 20/20 primitive subtests + security ceilings + 2D Booleans + `CompileSVG` + `ValidateDTSafeSceneSVG` |
| WS-3 | `fc5db62` | `go test ./pkg/engine/scene/...` + `bash scripts/build-wasm.sh` | **PASS** | `TestParametricComponent_20InstancesUpgradeAndOverrideIsolation` (20 instances upgraded `v1.0.0 -> v1.1.0`, overrides preserved, DT-safe compile) |
| WS-4 | `ea85c45` | `go test -v ./pkg/engine/workflow/... ./internal/workflow/...` + `bash scripts/build-wasm.sh` | **PASS** | All `pkg/engine/workflow` + `internal/workflow` tests PASS (1.489s): `TestBuildDTPack_*`, `TestExecuteWorkspace_*`, `TestSelectiveRerun_*`, `TestWorkspaceLoad*`, `TestVersionedHistory*`; `engine.wasm` 8.9M |
| WS-5 | `WS-5` | `go test ./internal/workflow/... ./internal/web/...` + CLI smoke + `node scripts/regression-harness.js` | **PASS** | `internal/workflow` (11 tests), `internal/web` (`TestWorkflowAPI_AuthEnforcementAndEndToEndFlow` + existing suite), CLI `-workflow-discover capabilities` (26 skills, 12 MCP tools), 110/110 Node/WASM regression scenarios PASS |
