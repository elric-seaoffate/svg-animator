# Stage 36A — Maintainability & Architecture Health Assessment

**Date:** `2026-12-30` (UTC)  
**Scope:** Complete repository (`59` Go packages, `98.6k` prod Go LOC, `28.6k+` test Go LOC, `37` Browser Studio JS modules, `53.7k` JS LOC, `23` embedded Agent Skill files, `12` installation manual documents, CI & packaging scripts).

---

## 1. Executive Scorecard

| Dimension | Pre-Stage 36A | Post-Stage 36A | Assessment |
|---|---|---|---|
| **Go-Authoritative Architecture Integrity** | Strong | **Strong** | Engine (`pkg/engine/`) remains clean, deterministic, zero-DOM, and race-free across all 19 testable packages. |
| **Security Posture (SVG/CSS/Auth/SVA/Sandbox)** | Good (2 Critical/High gaps) | **Hardened** | Closed `<style>` XSS (`S36-C01`), external `url()` bypass (`S36-H09`), SVA/DT ZIP overflow (`S36-H06`), image bomb (`S36-H07`), `SVGWidget` manifest/DOM XSS (`S36-H16`), pre-auth disk I/O (`C-24`), and token prefix leak (`C-23`). |
| **Concurrency & Subprocess Reliability** | Good (latent races) | **Verified Clean** | Fixed `scene` lock races (`S36-H01/02`), `fanOutDistributor` deadlock/double-reap (`S36-H10`), `secret-tool` hang (`C-18`), and browser zombie reaps (`D-17`). |
| **Browser Studio & WASM Coherence** | Moderate (drift across 9 files) | **Stabilised** | Fixed `S36-C02` Widget Export blocker, ripple/component-builder/auth/camera/stage broken symbol calls, Stage 18 snapshot sync, and History sidecar alignment; live Chrome 155 E2E passes with 0 exceptions. |
| **External AI / Agent Skill / MCP Parity** | Moderate (reference drift) | **Enforced by CI Tests** | Reconciled all embedded skill reference drift (`C-28`) and locked parity with automated Go tests (`skills/stage36a_skill_parity_test.go`, `internal/recoverycheck/stage36a_parity_test.go`). |
| **Cross-Platform Build & Packaging Hygiene** | Moderate (Windows `vet` gap) | **Verified Green** | Linux, Windows, and Darwin `go vet` all pass (`0` errors); `shellcheck -S warning scripts/*.sh` = `0` warnings; CI updated to dynamic tag versions + full race & Node harness gates. |
| **Structural Modularity (File Size & Coupling)** | **Needs Work** | **Tracked for Stage 36B** | 9 god files (`1.7k–8.4k` LOC) remain the primary maintainability bottleneck (`DEBT-01..05`, `DEBT-10`). |

---

## 2. Structural Concentration ("God Files" Driving Defect Density)

Stage 36A confirmed a direct correlation between file size and defect concentration: **over 70% of the 28 Critical/High findings originated inside the 9 largest files in the repository**:

| File | Approx. LOC | Primary Responsibilities Mixed | Stage 36A Defects Found | Stage 36B Debt ID |
|---|---:|---|---:|---|
| `internal/web/static/js/app.js` | `8,409` | Canvas presets, camera stops, optical shaders, diagnostics, widget params, exports, bootstrap | 6 | `DEBT-01` |
| `internal/web/static/js/engine-bridge.js` | `5,702` | WASM bootstrap, 140+ command wrappers, snapshot hydration, fallback glue | 3 | `DEBT-03` |
| `pkg/engine/protocol/commands.go` | `5,383` | Single monolithic switch across all WASM protocol domains | 3 | `DEBT-02` |
| `internal/web/static/js/svg-widget.js` | `4,140` | SVG isolation, manifest parser, sanitizer, TextLite/Gauge/Scope runtimes, suspension | 2 | `DEBT-04` |
| `internal/web/static/js/stage.js` | `3,477` | Viewport zoom/pan, drag/select, Bézier handles, crop, camera overlays | 4 | `DEBT-03` |
| `internal/web/server.go` | `2,520` | HTTP routing, auth middleware, projects, assets, exports, diagnostics | 5 | `DEBT-05` |
| `internal/workflow/executor.go` | `2,448` | DAG scheduler, retries, checkpoints, 43-skill execution switch | 6 | `DEBT-05` |
| `pkg/engine/scene/widget.go` | `1,897` | SVG isolation, CSS scoping, parameter binding, conflict resolution | 2 | `DEBT-10` |
| `internal/web/workflow_handlers.go` | `1,787` | REST workflow, library, token, artifact, and impact endpoints | 4 | `DEBT-05` |

---

## 3. Architectural Boundary Verification

1. **Zero-DOM Engine Invariant:** Preserved — `pkg/engine/` and `internal/web/static/js/engine-bridge.js` remain cleanly decoupled from browser DOM rendering (verified via `scripts/verify-architecture.sh` and `internal/recoverycheck`).
2. **Go Authoritative Persistence:** Preserved — SQLite (`studio_library.db`), `.sva` ZIP archives, and `.dtpack` bundles remain 100% Go-owned and cross-platform deterministic.
3. **Offline & Licensing Separation:** Preserved — AI defaults to `disabled`, `sva-remote` & Windows/Linux Studio run under stripped `PATH` with zero Go/Node/Python/Bash, and FFmpeg/Chrome remain opt-in external dependencies.
4. **Test Coverage Trajectory:** Stage 36A added **11 new Go regression test files** and **5 new Node/WASM harness scenarios (`134–138`)**, raising zero-coverage packages (`cmd/sva-remote` `0% → 26.2%`, `internal/effects` `0% → 39.6%`) and strengthening `internal/generator` (`49.4%`), `internal/rasterizer` (`34.4%`), `internal/web` (`52.2%`), and `internal/workflow` (`68.3%`). Further coverage uplift to `>= 65%` is scheduled in `Stage 36B` (`DEBT-08`).
