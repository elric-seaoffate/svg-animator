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
| WS-5 | `58af891` | `go test ./internal/workflow/... ./internal/web/...` + CLI smoke + `node scripts/regression-harness.js` | **PASS** | `internal/workflow` (11 tests), `internal/web` (`TestWorkflowAPI_AuthEnforcementAndEndToEndFlow` + existing suite), CLI `-workflow-discover capabilities` (26 skills, 12 MCP tools), 110/110 Node/WASM regression scenarios PASS |
| WS-6 (E2E) | `WS-6` | `go run ./cmd/stage22-e2e-verify -out testlab/stage22/e2e` | **PASS** | 20/20 external REST API + CLI + real MCP stdio checks PASS; 58 tasks; `network.hex-status-gauge` x20 upgraded `v1.0.0->v1.1.0` with overrides preserved; selective single-instance rerun + immutable `v1`/`v2`/`v3` + MCP compare/restore |
| WS-6 (DT) | `WS-6` | `bash scripts/verify-stage22-dt-compat.sh testlab/stage22/e2e/artifacts` | **PASS** | Verified directly against `nigel/digital-twin` `0.5.0-rc1` (`68a0e4a`): `dtpack.LoadFile` + `sceneexport.ImportPackage` PASS (`scifi-netmon.dtpack`, 8352B SVG); `dt-presenter` `ValidateAndExtractSVGWithAssets` PASS on all 5 SVGs (`28/19/19/10/10` extractable IDs); fixed `DEF-S22-003` & `DEF-S22-004` |
| WS-7 (Endurance) | `a178441` | `go run ./cmd/stage22-e2e-verify -endurance -out testlab/stage22/endurance` | **PASS** | 10 full project runs, 200 component instantiations, 60 selective reruns, 100 SQLite reopens, 20 version restores in `16.95s`; `heapStart=932KB -> heapEnd=1378KB` (stable) |
| WS-7 (Vet & Race) | `WS-7` | `go vet ./pkg/... ./internal/... ./cmd/...`, `GOOS=windows go vet ./pkg/engine/... ./internal/... ./cmd/svg-animator`, `go test -race` across all engine/internal packages | **PASS** | Zero vet warnings on all Linux & Windows shipped packages; zero data races across `pkg/engine/*`, `internal/runtime`, `internal/generator`, `internal/workflow`, `internal/web` |
| WS-7 (Regressions) | `WS-7` | `node scripts/regression-harness.js` + `go run ./cmd/ai-endurance-lab -out testlab/stage22/stage21-reg` | **PASS** | 110/110 Node/WASM scenarios PASS; 300/300 Stage 21 endurance scenarios PASS (`Quality Avg: 100.00/100`) |
| WS-7 (Hazelnut Win11) | `ffb9c56` | `svg-animator-console.exe` on `svg@192.168.111.20` (`run-stage22-win11.ps1`) + headless Chrome PNG visual inspection | **PASS** | Discover (26 skills, 12 MCP tools, ffmpeg+browser true), Validate, Full 58-task Run, Selective `hex-gauge-07` Rerun, 4 Chrome PNG previews visually verified (`DEF-S22-005`/`006`/`007` fixed & re-verified), `LEFTOVER_PROCESSES=0` |
| WS-7 (GitHub Win CI) | `ffb9c56` | `.github/workflows/build-windows-installer.yml` (`version: 1.3.0-stage22`) | **PASS** | Run ID [`48367246623`](https://github.com/elric-seaoffate/svg-animator/actions/runs/48367246623) — `status=completed`, `conclusion=success` |
| WS-7 (Blind Antigrav External AI + DT Live) | `a761e37` → final | Blind Antigrav subagent (`8c4a9cef`) over live `127.0.0.1:18088` REST + `-workflow-mcp` + real DT `0.5.0-rc1` (`68a0e4a`) + Hazelnut Chrome PNGs + post-fix Go/WASM/110 Node regressions | **PASS** | 88/88 tasks authored blind; `network.hex-status-gauge` v1.0.0→v1.1.0 upgraded 12/12 hex instances while 12/12 unrelated menu/device outputs retained byte-identical `v1` SHA-256; MCP `history`+`compare` PASS; DT `dtpack.LoadFile`+`ImportPackage`+`ValidateAndExtractSVGWithAssets` (5/5) PASS; `DEF-S22-008`/`009` fixed & 110/110 Node + 20/20 E2E + Go tests/vet PASS |
