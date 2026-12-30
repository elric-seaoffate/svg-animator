# Stage 36A — Baseline & Pre-Remediation Test Evidence

**Branch:** `stage36a-maintainability-audit` (branched from `main` `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af`)  
**Host:** Blackgrape (Debian Linux, Go `1.26.0`, Node `v24.22.2`, FFmpeg `5.1.9`, `shellcheck`)  
**Timestamp:** `2026-12-30` (UTC)

---

## 1. Git & Remote Baseline Verification

- `main` HEAD: `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af` (clean working tree)
- Annotated tag `v1.4.1`: `7ae0c013b12ed1db60d3af3862713c3329ba5f7c` → commit `2d95af9d46c0c1847b60e4fef2822280be6ceb76`
- Annotated tag `v1.4.0`: `d681caa33d7282dfd594e309ae5cb01738c28c7d` → commit `34809bf443aa24cd0200bc478da46eae9476a738`
- `origin`, `gitea`, and `github` verified 100% synchronised on `refs/heads/main`, `refs/tags/v1.4.1`, and `refs/tags/v1.4.0`.
- Development branch `stage36a-maintainability-audit` created cleanly at `c80dee4`.

---

## 2. Pre-Remediation Automated Test & Static Analysis Baseline

| Check | Scope / Command | Baseline Result | Defects Surfaced |
|---|---|---|---|
| `go test -count=1 -cover` | `./cmd/... ./internal/... ./pkg/... ./skills/...` | **19/20 PASS** (`pkg/animlab` flaky/failing under contention; 4 zero-test pkgs: `internal/effects`, `cmd/ai-endurance-lab`, `cmd/anim-test-lab`, `cmd/stage22-e2e-verify`) | `E-TEST-01` (`TestBrowserSessionLifecycle` hardcodes live SSH to `192.168.100.40` & false-positives on its own `rm -rf` cleanup), `E-TEST-02` (low coverage in `internal/effects` 0%, `internal/generator` 11.3%, `cmd/sva-remote` 11.9%, `cmd/svg-animator` 22.2%, `internal/rasterizer` 23.1%) |
| `go test -race -count=1` | `./cmd/svg-animator ./cmd/sva-remote ./internal/... ./pkg/engine/... ./skills/...` | **19/19 PASS** (`0` races observed under existing tests; static audit found uncovered races `A-01`, `A-02`, `D-04`) | Highlighted missing concurrent `-race` tests for `stage23_authoring.go`, `component_builder.go`, `selection.go`, and `fanOutDistributor` |
| `GOOS=linux go vet` | `./cmd/... ./internal/... ./pkg/... ./skills/...` | **PASS** | None |
| `GOOS=windows go vet` | `./cmd/... ./internal/... ./pkg/... ./skills/...` | **FAIL** on `pkg/animlab` (PASS on `./pkg/engine/...`) | `E-BUILD-01`: `pkg/animlab/runner.go:365:64: undefined: BrowserOwnership` (missing non-Linux build stub) |
| `GOOS=darwin go vet` | `./cmd/svg-animator ./cmd/sva-remote ./internal/... ./pkg/engine/... ./skills/...` | **PASS** (fails on `pkg/animlab` for same `BrowserOwnership` reason) | Same as `E-BUILD-01` |
| `node scripts/regression-harness.js` | All 133 WASM/Node scenarios | **133/133 PASS** | `E-CI-03`: Not executed in GitHub Actions CI |
| `shellcheck -S warning scripts/*.sh` | All shell scripts | **6 warnings** (`SC2164`, `SC2046` in `scripts/verify-{architecture,phase1,regression,runtime}.sh`) | `E-SCRIPT-04`: Easy low-risk shellcheck hygiene fixes |
| `scripts/verify-architecture.sh` | Legacy Phase 1 architecture script | **FAIL** (`ARCH-09`/`ARCH-10` stale JS file-count list) | `E-SCRIPT-03`: Legacy Phase 1 script rotted vs current 37 JS modules |
| `widget-runtime-manifest.json` SHA check | `sha256sum internal/web/static/js/svg-widget.js` vs manifest | **MISMATCH** | `E-DEP-01`: Manifest `runtimeSha256` (`247df6f0...`) mismatches live `svg-widget.js` (`aa6096a9...`) |

---

## 3. Baseline Statement Coverage Snapshot

- **High coverage (>=70%):** `pkg/engine/applets` (75.8%), `skills` (75.5%), `pkg/engine/sva` (75.2%), `pkg/engine/scene` (73.7%), `pkg/engine/ai` (73.7%), `internal/db` (73.6%), `pkg/engine/workflow` (71.9%)
- **Moderate coverage (50–69%):** `internal/workflow` (67.6%), `pkg/engine/geometry` (65.4%), `internal/runtime` (64.8%), `pkg/animlab` (62.6%), `internal/ai` (59.0%), `pkg/engine/protocol` (52.8%), `internal/web` (52.6%)
- **Low coverage (<40% — Stage 36A expansion targets):** `pkg/engine/timeline` (39.2%), `internal/rasterizer` (23.1%), `cmd/svg-animator` (22.2%), `cmd/sva-remote` (11.9%), `internal/generator` (11.3%), `internal/effects` (0.0%)
