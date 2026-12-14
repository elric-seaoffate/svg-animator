# Stage 23 Durable Test Results Ledger

**Branch:** `stage23-visual-authoring`  
**Base Verified `main`:** `54f62d8` (Windows CI Run `49298586650` `success`)

| Run | Commit | Command / Suite | Result | Notes |
|---|---|---|---|---|
| Baseline | `54f62d8` | Merged Stage 21+22 `main` full post-merge suite + Windows CI `49298586650` | **PASS** | 14/14 Go pkgs, 110/110 Node, 20/20 E2E, strict-TLS DT `0.5.0-rc1`, Windows CI `success` |
| S23-WS1 | `2591a64` | `go test -count=1 ./pkg/engine/...` (incl. `TestStage23_*`) | **PASS** | All 7 engine packages PASS: Bézier anchors, non-destructive Booleans, `<mask>` DT-safe, active layout constraints, nested components + cascading upgrade, Theme tokens, animation presets |
| S23-WS2 | `eaf2a34` | `go test -count=1 ./pkg/engine/... ./internal/workflow/... ./internal/web/...` + `build-wasm.sh` | **PASS** | All 9 packages PASS, 36 built-in skills + 13 WASM commands, `engine.wasm` (`9.1M`) rebuilt |
| S23-WS3 | `60699d2` | `node scripts/regression-harness.js` + `DEF-S23-001` fix | **PASS** | **116 / 116** Node/WASM scenarios PASS (Scenarios 111–116 cover all Stage 23 authoring features & thin JS adapter) |
| S23-WS4 (Race/Vet/Win) | `60699d2` → final | Linux/Windows `go vet`, Win64 cross-build (`36M`), `go test -race` (9 pkgs), `cmd/stage22-e2e-verify` (20/20) | **PASS** | `0` vet warnings, `0` data races, `20/20` Stage 22 E2E backward compat PASS |
| S23-WS4 (External AI + DT) | `60699d2` → final | Isolated external-AI subagent (`3eed334d`) over live `127.0.0.1:18093` REST + `-workflow-mcp` + live DT `0.5.0-rc1` (`68a0e4a`) | **PASS** | 74/74 blind-authored tasks (`examples/stage23-nested-scifi-netmon/`), HTTP 428 gate, child-only `v1.0.0→v1.1.0` upgrade refreshed 4/4 nested rack cards (`v1→v2`) while unrelated masked reticle retained byte-identical `v1` SHA-256; DT `dtpack.LoadFile`+`ImportPackage`+`dt-presenter` 5/5 PASS (incl. `<mask>`); `DEF-S23-002`/`003` fixed |
| S23-WS4 (Hazelnut Win11) | `f8bbe34` | Native Win11 `svg-animator-s23-console.exe` (`run-s23-win11.ps1`) + Chrome headless PNG visual inspection + Windows CI Run `49304814549` | **PASS** | `36` skills / `12` MCP tools, `75/75` full run, `35/35` single-call cascading rerun (`rackCoreV2=True`, `rackDbV2=True`, `reticleV2=False`), 5/5 Chrome PNGs visually inspected & verified, `LEFTOVER_PROCESSES=0`, Windows CI `49304814549` `success` |
| Post-Merge `main` Integration (2026-12-14) | `2f6ad84` | `--no-ff` merge into `main`, `go test -count=1` (14 pkgs), Linux/Windows `go vet`, WASM build, `116/116` Node/WASM, `20/20` E2E, strict-TLS DT `0.5.0-rc1` (`68a0e4a`), `release/v1.3.0/` (8/8) | **PASS** | All 14 Go packages, 0 vet warnings, 116/116 Node/WASM, 20/20 E2E, strict-TLS DT `0.5.0-rc1`, and `release/v1.3.0/` 8/8 OK; pushed over strict TLS to `origin`, `gitea`, `github` |
