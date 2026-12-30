# Stage 36A — Repository Inventory

**Audit Branch:** `stage36a-maintainability-audit`  
**Baseline `main` HEAD:** `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af`  
**Released `v1.4.1` Tag Commit:** `2d95af9d46c0c1847b60e4fef2822280be6ceb76` (preserved untouched)  
**Machine-Readable Inventory:** [`repository-inventory.json`](./repository-inventory.json)  
**Generated:** `2026-12-30` (UTC)

---

## 1. High-Level Codebase Metrics

| Category | Count | Production / Source Lines | Test Lines | Notes |
|---|---:|---:|---:|---|
| Go packages (all incl. `scripts/cmd/*`) | 59 | 98,593 | 28,574 | Includes 34 legacy one-off `scripts/cmd/verify-*` harnesses (~18,587 LOC) |
| Core Go packages (`cmd/`, `internal/`, `pkg/`, `skills/`) | 25 | ~80,006 | 28,574 | Pure Go (`CGO_ENABLED=0`), Go `1.26.0` |
| Frontend JavaScript modules (`internal/web/static/js/`) | 37 | 53,657 | — | Embedded via `//go:embed`; 36 loaded in `index.html` (`svg-widget.js` omitted — see `REV-B-07`) |
| Frontend CSS (`internal/web/static/css/`) | 2 | 3,857 | — | `style.css` (3,742L), `export-modal.css` (115L) |
| Frontend HTML (`internal/web/static/*.html`) | 10 | 7,000+ | — | `index.html` (6,602L) + 9 embedded showcase/demo HTML pages (~318 KB) |
| Build, install & test scripts (`scripts/`) | 30 | — | — | Includes 15,801L `regression-harness.js`, installers, builders, and dead historical scripts |
| Packaging assets (`packaging/`) | 11 | — | — | Linux `systemd` units, desktop icon/MIME, Windows Inno Setup `.iss` |
| GitHub Actions CI workflows (`.github/workflows/`) | 2 | — | — | `build-distributions.yml`, legacy duplicate `build-windows-installer.yml` |
| Embedded Agent Skill (`skills/svg-animator/`) | 23 | — | — | `SKILL.md`, `manifest.json`, `references/`, `schemas/`, `examples/` |

---

## 2. Core Subsystem & Package Inventory

| Subsystem / Package | Prod Files | Prod LOC | Test Files | Test LOC | Baseline Statement Coverage | Primary Responsibility |
|---|---:|---:|---:|---:|---:|---|
| `pkg/engine/scene` | 31 | 25,379 | 29 | 9,448 | 73.7% | Authoritative scene graph, shapes, flows, glows, ripples, 8 Low-Load Effects, groups, composites, parametric/nested components, themes, SVG compiler, widget isolator, DT compatibility |
| `internal/web` | 11 | 8,671 | 13 | 4,136 | 52.6% | HTTP server, REST APIs, access policy, trusted reverse proxy, Studio auth/CSRF, SVG sanitizer, output storage, agent/workflow/component/AI handlers |
| `internal/workflow` | 14 | 8,369 | 15 | 3,950 | 67.6% | Macro DAG executor, SQLite `workflow.db`, checkpoints, impact planner, selective rerun, shared libraries, Bearer auth, 22-tool MCP server, native `slideshow.build`, `.dtpack` export |
| `pkg/animlab` | 12 | 6,178 | 2 | 690 | 62.6% | Permanent SVG animation benchmark & Chrome CDP test lab |
| `pkg/engine/protocol` | 1 | 5,385 | 2 | 3,793 | 52.8% | Versioned `1.0.0` JSON command dispatch (204 command cases in `commands.go`) across Go/WASM |
| `pkg/engine/applets` | 6 | 4,039 | 2 | 743 | 75.8% | Compiled Go applet registry (`cpu-server-status`, `network-link-status`, `server-rack-status`), isolated `Preview`, atomic `Invoke` |
| `pkg/engine/workflow` | 4 | 3,293 | 2 | 396 | 71.9% | Pure-Go `sva-macro` YAML/JSON parser, 43-skill catalogue, static validator, DAG builder |
| `pkg/engine/geometry` | 7 | 3,016 | 5 | 477 | 65.4% | Parametric primitives, Bézier paths, 2D Boolean polygons, flow routing, snapping, shapes |
| `internal/rasterizer` | 1 | 2,191 | 2 | 366 | 23.1% | Headless Chrome CDP frame capture, 1,450L inline scrubber JS, FFmpeg WebP/APNG/MP4 fan-out |
| `cmd/svg-animator` | 5 | 1,883 | 4 | 483 | 22.2% | Primary desktop/server/CLI/MCP entrypoint, config loader, `-smoke-test`, `-studio-user-*`, `-applet-*`, `-workflow-*` |
| `pkg/engine/sva` | 4 | 1,563 | 3 | 1,073 | 75.2% | Native `.sva` ZIP project format encoder, decoder, security/ZIP-bomb validator |
| `internal/effects` | 15 | 1,501 | 0 | 0 | **0.0%** | Legacy optical/frame SVG generators (`master.go`, `frame.go`, `calcSlopes` live; 11 files dead) |
| `cmd/sva-remote` | 1 | 1,074 | 1 | 132 | 11.9% | Zero-dependency remote HTTP/MCP CLI client for external AI hosts |
| `internal/db` | 2 | 948 | 3 | 557 | 73.6% | Pure-Go SQLite (`modernc.org/sqlite`) `studio_library.db` (projects, drafts, components) |
| `internal/ai` | 7 | 892 | 2 | 397 | 59.0% | Optional Ollama/OpenAI provider client, proposal/presentation prompts, OS keystores |
| `internal/runtime` | 6 | 766 | 1 | 268 | 64.8% | OS paths, single-instance lock, Chromium/FFmpeg discovery, subprocess/browser helpers |
| `pkg/engine/timeline` | 3 | 653 | 1 | 124 | 39.2% | Deterministic animation timeline & scene evaluator |
| `pkg/engine/ai` | 1 | 655 | 1 | 183 | 73.7% | AI action plan schema & strict validator |
| `internal/generator` | 3 | 559 | 1 | 38 | 11.3% | Standalone SVG/HTML wrapper generation (`templates.go` dead) |
| `skills` | 1 | 183 | 1 | 240 | 75.5% | Embedded `skills/svg-animator/` deterministic ZIP builder & parity tests |
| `cmd/wasm` | 1 | 154 | 0 | 0 | — | Browser WebAssembly bridge (`GOOS=js GOARCH=wasm`) |
| `internal/recoverycheck` | 0 | 0 | 2 | 560 | — | Automated Go validator for `docs/ai-recovery/` & `docs/installation/` |
| Auxiliary CLIs (`cmd/anim-test-lab`, `cmd/ai-endurance-lab`, `cmd/stage22-e2e-verify`) | 3 | 850 | 0 | 0 | — | Benchmark lab + historical Stage 21/22 verification tools |

---

## 3. Direct & Indirect Go Dependencies (`go.mod`)

- **Go Toolchain:** `go 1.26.0`
- **Direct Dependencies (5):**
  1. `github.com/chromedp/chromedp v0.21.0` (MIT)
  2. `github.com/chromedp/cdproto v0.157.8` (MIT)
  3. `golang.org/x/sys v0.49.0` (BSD-3-Clause)
  4. `gopkg.in/yaml.v3 v3.0.1` (MIT / Apache-2.0)
  5. `modernc.org/sqlite v1.61.0` (BSD-3-Clause — pure Go SQLite, `CGO_ENABLED=0`)
- **Indirect Dependencies (9):** All permissive (`MIT`, `BSD-3-Clause`), accurately tracked in `THIRD_PARTY_NOTICES.md`.
- **Zero-Dependency Binaries:** `cmd/sva-remote` and `cmd/wasm` import only the Go standard library.
- **WASM Runtime Alignment:** `internal/web/static/js/wasm_exec.js` (`16,992` B) is bit-for-bit identical to Go `1.26.0`'s `GOROOT/lib/wasm/wasm_exec.js`.

---

## 4. Major Complexity Hotspots (Pre-Refactoring Baseline)

| Rank | File / Function | Size | Risk / Maintainability Impact |
|---:|---|---:|---|
| 1 | `scripts/regression-harness.js` | 15,801 lines | Monolithic 133-scenario JS test file; hard to navigate and not wired into CI |
| 2 | `internal/web/static/js/app.js` | 8,322 lines | Mixes bootstrap, image baking, widget inspector, group mapping modal, camera/optics UI, and ~200L dead legacy handlers |
| 3 | `internal/web/static/index.html` | 6,602 lines | Single HTML document holding entire Studio shell + 16 modals + 23 inline `onclick` handlers |
| 4 | `internal/web/static/js/engine-bridge.js` | 5,673 lines | Mixes WASM bridge, incomplete snapshot sync, offline JS fallbacks, and 3 manager singletons |
| 5 | `pkg/engine/protocol/commands.go` (`Dispatch`) | 5,385 lines (3,792L func) | 204-case switch with repeated TOCTOU `Get -> Patch -> Update` patterns |
| 6 | `internal/web/static/js/svg-widget.js` | 4,070 lines | Self-contained widget runtime; mixes isolation, validation, gauge/osc/text controllers, and DOM mounting |
| 7 | `internal/web/static/js/lite-effects.js` | 3,445 lines | Duplicates SVG/waveform/text rendering with `svg-widget.js` and Go `CompileSVG` |
| 8 | `pkg/engine/applets/{cpu,network,rack}_status.go` | 3,130 lines | ~45% verbatim theme/validation/upsert boilerplate across 3 applets |
| 9 | `internal/rasterizer/rasterizer.go` | 2,191 lines | Embeds 1,450L of raw unlinted JS (`scrubberJS`) inside a Go file alongside Chrome CDP & FFmpeg concurrency |
| 10 | `internal/workflow/executor.go` (`executeSkill`) | 2,288 lines (1,078L func) | Giant 41-case switch allowed `group.create`/`export.media` catalogue-vs-executor drift |
| 11 | `internal/web/workflow_handlers.go` (`registerWorkflowRoutesWithState`) | 1,746 lines (1,493L func) | Monolithic route closure duplicating workspace operations with `mcp.go` |
