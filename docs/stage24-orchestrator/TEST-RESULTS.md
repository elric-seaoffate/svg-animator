# Stage 24 — Test & Verification Evidence

**Branch:** `stage24-resilient-orchestration`  
**Date:** 2026-12-14  

## 1. Automated Go, Static Analysis, Race & Regression Suites

- **Full Go Engine & Backend Suite (14/14 packages):** `go test -count=1 ./pkg/engine/... ./internal/...` — **PASS**
- **Go Race Detector:** `go test -race -count=1 ./internal/workflow/... ./internal/web/... ./pkg/engine/workflow/... ./pkg/engine/scene/...` — **PASS (0 data races)**
- **Linux Static Analysis:** `go vet ./pkg/engine/... ./internal/... ./cmd/svg-animator` — **PASS (0 warnings)**
- **Windows x64 Cross-Vet:** `GOOS=windows GOARCH=amd64 go vet ./pkg/engine/... ./internal/... ./cmd/svg-animator` — **PASS (0 warnings)**
- **WebAssembly Build:** `bash scripts/build-wasm.sh` -> `internal/web/static/wasm/engine.wasm` (`9.1M`) — **PASS**
- **Node/WASM Regression Harness:** `node scripts/regression-harness.js` — **120 / 120 PASS** (34 scripts verified in exact dependency order; Scenarios 117–120 verify Stage 24 GUI tabs, dry-run impact formatter, checkpoint/recovery formatter, and shared library formatter)
- **Stage 22 External API/CLI/MCP E2E Verifier:** `go run ./cmd/stage22-e2e-verify` — **20 / 20 PASS** (`skillCount=41`, `toolCount=19`)

## 2. Genuine Blind External-AI Acceptance Demo (`examples/stage24-resilient-shared-lib-netmon/`)

- **Discovery (REST + Live MCP stdio):** `skillCount=41`, `mcpToolCount=19`, `resourcesSupported=true`, `resources/list` + `resources/read` (`workflow://libraries`, `workflow://projects/s24-resilient-netmon/manifest`) verified.
- **Shared Library Reuse (`scifi-netmon-lib`):** Consumer project `s24-resilient-netmon` imported `network.hex-telemetry-gauge@1.0.0`, `network.status-beacon@1.0.0`, and `aether-dark@1.0.0` via `library.import` / `library.import_theme` with zero primitive duplication, nested both inside `network.rack-telemetry-card`, and exported DT-safe SVGs, `.dtpack`, and `dt-telemetry-bindings-v1`.
- **Approval Gate & Atomic Batch Rollback:** Unapproved `POST /execute` returned `HTTP 428 Precondition Required`; invalid `POST /scripts/batch` (`os.shell_forbidden`) returned `HTTP 422` leaving live workspace 100% untouched.
- **Shared-Library Upgrade (`v1.1.0`), Dry-Run Impact & Selective Regeneration:**
  - Published compatible `network.hex-telemetry-gauge@1.1.0` (`compatibleWithPrevious=true`, `added params: glowAccent`).
  - Valid atomic `POST /scripts/batch` updated `s24-resilient-netmon` to `v1.1.0` + `cpuLoad: 84`.
  - Pre-execution `POST /impact` identified exact `tasksToUpdate`, `approvedArtifactsSuperseded`, `outputsToRegenerate`, and historical `estimatedDurationMs`.
  - Selective `POST /rerun` regenerated `rack-core-01.svg` to `v2` (`4c96419cc8f8...`, vs `v1` `c05e62ebd174...`), while unrelated `standalone-ops-badge.svg` remained `v1` with byte-identical SHA-256 `b1e0355e69f7d4c322ea95588eafa08c78560d27cf68202d8c8d5149c4d01b65`.
- **Compare & Restore:** Verified both task-level `compare`/`restore` (`v1 <-> v2`) and shared-library `POST /libraries/components/restore` (`1.0.0 <-> 1.1.0`) preserving all historical immutable versions.

## 3. Real OS `SIGKILL` (`kill -9`) Mid-Run Crash & Durable Recovery Proof

- **Crash Trigger:** Real `os.kill(PID 936649, signal.SIGKILL)` (`exit_code=-9`) fired while `run-1797259536960691261` was actively executing (`completed_at_kill=6`, `in_flight_running=1` on `import-aether-theme`).
- **Post-Restart Durable Lookup (`DEF-S24-001`):** Fresh server process returned `HTTP 200` on `GET /runs/run-1797259536960691261` (`durable=true`, `status=running`, `checkpoints=7`).
- **Reconciliation (`POST /recover`):** `recoveredRuns=1`, `verifiedCheckpoints=6`, `reconciledForRetry=1` (`import-aether-theme: interrupted in-flight -> needs_retry`).
- **Durable Resume (`POST /resume`):** `status=completed`, `completedTasks=25`, `skippedVerifiedTasks=6`, `executedNow=19`; pre-crash `standalone-ops-badge.svg` retained version `v1` and identical SHA-256 `b1e0355e69f7d4c322ea95588eafa08c78560d27cf68202d8c8d5149c4d01b65`.

## 4. Real Cross-Repo Digital Twin `0.5.0-rc1` (`68a0e4a`) Interoperability

- Cloned `https://blackgrape.seaoffate.net/nigel/digital-twin.git` read-only over strict TLS (`68a0e4a`, zero modifications/pushes).
- `dt-designer` (`pkg/dtpack.LoadFile` + `sceneexport.ImportPackage`): **PASS** importing Stage 24 `rack-core-01.dtpack` (`sceneKey=rack-core-01`, `svgBytes=5600`).
- `dt-presenter` (`ValidateAndExtractSVGWithAssets`): **PASS** on `rack-core-01.svg` (20 extractable IDs), `rack-edge-02.svg` (20 extractable IDs), and `standalone-ops-badge.svg` (7 extractable IDs).
- `rack-core-01-telemetry.json`: verified `schemaVersion: "dt-telemetry-bindings-v1"`, `dtCompatTarget: "0.5.0-rc1"`, `safeSvgCompatible: true`, 3 instances.

## 5. Hazelnut Windows 11 Pro (`192.168.111.20`) Native Verification & Chrome PNG Visual Inspection

- Executed `svg-animator-s24-console.exe` natively on Hazelnut Windows 11 Pro (`C:\Users\svg\stage24-verify`):
  - `-workflow-discover capabilities`: `SKILL_COUNT=41 MCP_TOOLS=19`
  - `-workflow-lib-list`: `SHARED_LIBS=1` (`scifi-netmon-lib`)
  - `-workflow-impact`: `IMPACT_INITIAL_CREATE=25 TOTAL=25`
  - `-workflow-run -workflow-approve -workflow-interrupt-after 6`: `STATUS=paused CHECKPOINTS=6`
  - `-workflow-recover` + `-workflow-resume`: `RECOVER_VERIFIED=6 RESUMABLE=1`, `RESUMED_STATUS=completed SKIPPED_VERIFIED=6 COMPLETED=25`
  - Chrome Headless PNG captures visually inspected (`s24-rack-core-01.png`, `s24-rack-edge-02.png`, `s24-standalone-ops.png`): nested shared hex gauge (`84%` cyan nominal / `92%` crimson critical) and shared status beacon (`LIVE`) render cleanly inside chamfered rack frames; minor visual note that standalone `NETOPS WATCH` banner text used low-contrast fill in the external AI's sample script.
  - `LEFTOVER_PROCESSES=0`; remote workspace cleaned up.
