# 09 — Comprehensive Test, Endurance & Regression Strategy (WS-6 & WS-7)

## Objective
Define automated unit, integration, cross-repo DT compatibility, security negative, endurance, WASM/Node, Windows CI, and live Hazelnut Windows 11 verification covering Quality Gates A–F.

## Existing Implementation Reused
- `go test`, `go vet`, `scripts/build-wasm.sh`, `scripts/regression-harness.js`, `cmd/ai-endurance-lab/`, `.github/workflows/build-windows-installer.yml`.

## Required Verification Coverage
1. **Go Engine & Workflow Unit Tests (`go test -race ./pkg/... ./internal/... ./cmd/...`):** primitives, Booleans, polygonal tracers, `CompileSVG` (Standard + DT-Safe), 4-level components & override preservation, macro executor, selective reruns, version diff/restore, auth/scopes/sandbox, MCP stdio server.
2. **End-to-End API/CLI/MCP Demo (`cmd/stage22-e2e-verify`):** Fantasy Sci-Fi Network Monitoring GUI + `network.hex-status-gauge` x20 instances, `v1.0.0 → v1.1.0` decorative master update preserving all 20 overrides, single-instance + Router Widget selective rerun with SHA-256 non-mutation proof, stale tracking, version restore, and SQLite restart recovery.
3. **Real Cross-Repo DT Compatibility (`scripts/verify-stage22-dt-compat.sh`):** Read-only clone of `nigel/digital-twin` (`68a0e4a`) running DT's own tests + real Go import of Stage 22 `.dtpack` and DT-Safe SVGs through `pkg/dtpack.LoadFile`, `sceneexport.ImportPackage`, and `dt-presenter` `ValidateAndExtractSVGWithAssets`.
4. **Endurance Workload (`cmd/stage22-e2e-verify -endurance`):** >= 10 full project generations, >= 200 component instantiations, >= 60 selective reruns, >= 100 close/reopen cycles, >= 20 version restores, recording latencies and `runtime.MemStats` heap stability.
5. **Cross-Platform Regressions:** `go vet` (Linux + Windows), `node scripts/regression-harness.js` (110 scenarios), Stage 21 `ai-endurance-lab` (300/300), GitHub Actions Windows CI (`build-windows-installer.yml`), and Hazelnut Windows 11 CLI/API execution + real Chrome PNG preview rendering.

## Completion Criteria
Zero test failures, zero skipped mandatory checks, zero unverified claims; real remote cloud AI provider marked `BLOCKED` if none configured.
