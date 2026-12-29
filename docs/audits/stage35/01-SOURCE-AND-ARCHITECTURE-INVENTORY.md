# Stage 35 — Source & Architecture Inventory

- **Audit Branch:** `stage35-comprehensive-platform-audit`
- **Verified Starting `main` Commit:** `513fb7fe03dbf6a406fc901584d9b12aabde13a6` (deployed Stage 34A binary commit `6b59ef0ca84a1445245857ea480af720a0ce5032`)
- **Audit Date:** `2026-12-26` (UTC)
- **Production Safety Posture:** `main` untouched; Kiwiberry `:8088` (`/home/nigel/svg-animator`) untouched; Hazelnut `C:\SVGAnimator\` untouched; Raisin Nginx (`echo4svg.seaoffate.net`, `e3animator.seaoffate.net`), Cloudflare, and DNS untouched.

---

## 1. Quantitative Codebase Inventory

| Subsystem / Directory | Non-Test Files | Test Files | Total Lines of Code | Primary Responsibility |
|---|---:|---:|---:|---|
| **Go Codebase (`cmd/`, `internal/`, `pkg/`, `skills/`)** | `140` | `87` | `103,890` | Authoritative Go scene engine, WASM runtime, HTTP server, workflows, MCP, applets, SQLite persistence, Chromium/FFmpeg rasterizer, CLI, embedded skill |
| **Frontend Assets (`internal/web/static/`)** | `49` (`HTML`/`CSS`/`JS`) | `1` (`scripts/regression-harness.js`) | `68,979` (static) | Layer 1 UI presentation, Layer 2 `AppCoordinator`, Layer 3 WASM `EngineBridge` + JS compatibility fallbacks, standalone `SVGWidget` runtime, showcase pages |

### Go Package Breakdown
- **`cmd/svg-animator/`**: Unified desktop/server binary, CLI flags (`-version`, `-print-config`, `-workflow-*`, `-applet-*`, `-studio-user-*`), config loading & relative `data_dir` anchoring.
- **`cmd/wasm/`**: Browser WebAssembly entrypoint compiling `pkg/engine/protocol` (`GOOS=js GOARCH=wasm` -> `internal/web/static/wasm/engine.wasm`).
- **`cmd/sva-remote/`**: Zero-dependency cross-platform remote AI / MCP / streaming-export CLI client.
- **`cmd/anim-test-lab/`, `cmd/ai-endurance-lab/`, `cmd/stage22-e2e-verify/`**: Benchmark, endurance, and macro E2E harnesses.
- **`pkg/engine/scene/`**: Authoritative `*scene.Scene` model, deep-copy snapshots, history (`maxDepth: 50`), `RunAtomic`, selection, groups, composites, reusable parametric/nested components, themes, Boolean geometry, `CompileSVG`, widget package builder, Digital Twin `.dtpack`/Safe-SVG validator, AI plan applier.
- **`pkg/engine/applets/`**: Compiled-in Go applet registry (`DefaultRegistry()`), typed parameter validation, isolated `Preview`, `Invoke`, and 3 engineering applets (`cpu-server-status`, `network-link-status`, `server-rack-status`).
- **`pkg/engine/geometry/`**: Shape registry, parametric primitives, 2D Boolean polygon clipping, Bézier/waypoint flow routing, snapping, bounds.
- **`pkg/engine/timeline/`**: Deterministic frame/time evaluator (`EvaluateSceneAtTime`, `EvaluateCycle`) for scrubbing and video export.
- **`pkg/engine/protocol/`**: Versioned (`1.0.0`) JSON command dispatcher across WASM and internal bridges.
- **`pkg/engine/sva/`**: Native `.sva` ZIP encoder, decoder, and validator (`v1.0.0`, project schema `1.2.0`).
- **`pkg/engine/ai/`**: Structured AI proposal/presentation schema (`1.0.0`) and validator.
- **`pkg/engine/workflow/`**: `sva-macro` (`1.0.0`) master/child YAML/JSON parser, token resolver, 43-skill catalogue, and static validator.
- **`internal/web/`**: HTTP studio server, `access_policy` middleware (`authenticated`, `localhost_only`, `cidr_allowlist`, `public_unauthenticated`), `proxy_trust` (RFC 7239 / XFF), Argon2id/PBKDF2 `studio_auth` + CSRF, `/api/agent/v1/*` discovery/OpenAPI/skill/export/MCP/applets, XML-token `svg_sanitize`, `output_storage`, IP rate limiting.
- **`internal/workflow/`**: Dependency-ordered executor, SQLite `workflow.db` store, crash recovery, selective rerun, impact planner, shared libraries, 22-tool stdio/HTTP MCP server, native `slideshow.build` FFmpeg pipeline, `.dtpack` builder, SHA-256 Bearer `TokenManager`.
- **`internal/rasterizer/` & `internal/generator/` & `internal/effects/`**: Standalone HTML/SVG generation, optical/camera pipelines, headless Chromium (`chromedp`) deterministic scrubber, zero-disk RAM pipe to FFmpeg (`MP4`, `Animated WebP`, `APNG`).
- **`internal/db/`**: Pure-Go SQLite (`modernc.org/sqlite`) persistence for `projects`, `assets`, `recovery_drafts`, `components`, and `component_revisions`.
- **`internal/ai/` & `internal/runtime/`**: Configurable Ollama/OpenAI-compatible client, OS keystore (`secret-tool`/DPAPI), platform paths, dependency discovery (`DiscoverDependencies`), Windows Job Object subprocess lifecycle.
- **`internal/recoverycheck/` & `skills/`**: Embedded portable `svg-animator` Agent Skill and automated KB/skill/route parity validators.

---

## 2. Architectural Boundary Assessment (Phase A)

1. **Go Authority (`DEC-001`):** Preserved across scene mutations, geometry, timeline, workflows, applets, `.sva`, and exports. `TestPhase1ArchitecturalInvariants` passes.
2. **Identified Drift & Boundary Findings Scheduled for Stage 35 Remediation:**
   - **Snapshot & Getter/Setter Isolation (`ENG-01`, `ENG-02`):** `deepCopyMetadata` only shallow-copies top-level map keys (`Group.Metadata["appletParams"]` aliases across Undo snapshots), `SetGroupExtensionMetadata` mutates `grp.Metadata` in-place, and `Scene` getters/setters expose internal slices/maps/pointers.
   - **Atomic History Suppression (`ENG-04`):** `RecordHistory()` and 12 direct `s.history.Record` calls bypass `s.historySuppressed` during `RunAtomic` / `ApplyAIPlan`.
   - **Go `CompileSVG` vs Browser `lite-effects.js` Rendering Drift (`ENG-07`, `UI-001`):** `svg_compile.go` lagged behind Stages 16D-B/16D-C `lite-effects.js` for `gauge-lite` (`hbar`/`level`/`vbar`/`segmented`/`ring` & sorted thresholds), `text-lite` alignment, `flow-lite` dash period/guide/Bézier path, `perimeter-tracer` segments/playbackMode, `flash` repeat, `Glow` static mode, and `Node` entry animations.
   - **`EngineBridge` Direct DOM Access (`ARCH-01` / `TODO-ARCH-001`):** `engine-bridge.js` claims `"Zero direct DOM manipulation"` but touches `document.getElementById` in 3 helper paths (`syncFromEngineSnapshot` and 2 fallback dimension lookups). Note: the non-WASM fallback functions in `engine-bridge.js:3799-5670` remain actively tested by 5 scenarios in `scripts/regression-harness.js` and are intentionally retained until owner fallback-retirement policy approval.
