# Stage 36B — Sequenced Structural Refactoring & Maintainability Plan

**Prepared:** `2027-01-01` (UTC)  
**Status:** **PLAN ONLY — ZERO STRUCTURAL REFACTORING STARTED IN STAGE 36A.2**  
**Debt Preservation Guarantee:** All **14** Stage 36A / 36A.1 technical debt items (`DEBT-01` through `DEBT-14` in [`docs/roadmap/TECHNICAL-DEBT-REGISTER.md`](../../roadmap/TECHNICAL-DEBT-REGISTER.md)) are retained verbatim and mapped below into 6 sequenced, risk-ordered workstreams (with `DEBT-11` explicitly retained for Stage 38 as scheduled).

---

## 1. Execution Ordering Rationale

Based on Stage 36A.1 adversarial findings, Stage 36B executes **security-bearing and verification-multiplying decompositions first** (Workstreams 1–3) before tackling the largest Studio UI monoliths (Workstreams 4–5) and finishing with coverage/accessibility/hygiene polish (Workstream 6). Each workstream lands on its own checkpoint commit, preserves 100% wire/API/SVA/SVG compatibility, and passes the full regression gate before the next begins.

---

## 2. Workstream 1 — Go HTTP Server & Workflow Executor Decomposition (`DEBT-05`)

- **Debt Items Covered:** `DEBT-05` (`internal/web/server.go` `2,520` LOC, `internal/web/workflow_handlers.go` `1,787` LOC, `internal/workflow/executor.go` `2,448` LOC)
- **Current Coupling:** Route registration, auth/CSRF/rate-limit middleware, export semaphore gating, JSON decoding, and business logic live inside 150–250-line inline closures in `server.go` and `workflow_handlers.go`; `executor.go` mixes DAG dependency traversal, checkpoint orchestration, retry/rollback mechanics, and per-skill execution switch cases in one file.
- **Target Responsibilities:**
  - `internal/web/`: Split into cohesive files (`routes_projects.go`, `routes_export.go`, `routes_components.go`, `middleware_guards.go`) plus focused `workflow_handlers_{runs,artifacts,libraries}.go`.
  - `internal/workflow/`: Separate `executor_dag.go` (run loop, locking, checkpoint/rollback lifecycle) from `executor_skills_*.go` (typed skill dispatch table).
- **Module Boundaries:** All HTTP handlers stay within package `web` using shared request-guard helpers (`requireAuth`, `decodeJSONStrict`, `acquireExportSlotAfterValidation`); workflow skill handlers implement a clean internal `skillHandlerFunc(ctx, s, task)` signature inside package `workflow`.
- **Public Interface Compatibility:** Zero changes to any HTTP path, status code, JSON schema, header (`X-Artifact-SHA256`, `X-CSRF-Token`, `X-Accel-Buffering`), MCP tool schema, or exported Go signature.
- **Security Invariants That Must Remain Unchanged:** Auth/CSRF/access-policy checks and JSON body decoding MUST execute strictly before export semaphore acquisition (`D-HIGH-03`) or store creation (`C-24`); read-only routes MUST use `OpenExistingWorkspace` (`C-SEC-05`, `C-REV-01`); write routes MUST hold `LockCanonicalDirContext` (`ADV-B-04`, `MED-B-01`); `/api/export*` HTTP 500s MUST never leak FFmpeg stderr (`S36A2-INT-03`); `IsProtectedWorkflowDBPath` & `ValidateSafePathSegment` MUST guard every artifact/export route (`C-SEC-01`, `D-HIGH-01`).
- **Existing Tests Covering This Area:** `internal/web/*_test.go` (incl. `stage29`, `stage32`, `stage36a`, `stage36a1` security tests), `internal/workflow/*_test.go` (incl. `stage36a_workflow_test.go`, `stage36a1_workflow_security_test.go`).
- **Additional Tests Required Before/After Refactoring:** Route-matrix table test asserting every protected mutating route rejects unauthenticated/wrong-Origin requests BEFORE side effects; skill-dispatch parity test confirming 43/43 catalogue skills map 1-to-1 to registered executor handlers.
- **Expected Risk Reduction:** Eliminates the #1 recurring class of backend bugs (auth/lock/semaphore ordering mistakes inside giant closures) and cuts backend PR review scope by ~65%.
- **Independent Review Requirements:** Dedicated read-only Backend & Security reviewer verifying zero route-middleware ordering regressions and zero `-race` anomalies.

---

## 3. Workstream 2 — Standalone Widget Runtime & Browser SVG Sanitizer Consolidation (`DEBT-04`, `DEBT-06`, `DEBT-07`)

- **Debt Items Covered:** `DEBT-04` (`svg-widget.js` `4,140` LOC), `DEBT-06` (standalone `js/svg-sanitize.js`), `DEBT-07` (automated headless Chrome CI E2E suite)
- **Current Coupling:** `internal/web/static/js/svg-widget.js` hand-combines SVG/CSS sanitization, XML isolation, manifest parsing, `ALLOWED_WIDGET_PROPERTIES`, `TextLiteController`, `gauge-lite`/`oscilloscope-lite` renderers, and `IntersectionObserver` suspension in one 4.1k-line file; `applet-studio.js` and `component-library.js` currently delegate to `SVGWidget.parseAndSanitizeSVGDocument` with inline fallbacks; real-browser DOMParser/XSS/layout behavior is only tested manually outside CI.
- **Target Responsibilities:**
  - `internal/web/widget-runtime-src/` (`01-sanitize.js`, `02-manifest.js`, `03-text-lite.js`, `04-effects.js`, `05-mount.js`) deterministically concatenated by a tiny Go generator into the single zero-dependency `internal/web/static/js/svg-widget.js` + `widget-runtime-manifest.json`.
  - Canonical `internal/web/static/js/svg-sanitize.js` shared by Studio previews (`applet-studio.js`, `component-library.js`) and generated identically into `svg-widget.js`.
  - Lightweight Go `chromedp` or Node CDP CI E2E job running in `<45s` on `ubuntu-latest` GitHub Actions (`DEBT-07`).
- **Module Boundaries:** Exported widgets remain 100% standalone single-file `js/svg-widget.js` with zero external runtime dependencies; Studio loads `js/svg-sanitize.js` explicitly in `index.html` (updating `verify-architecture.sh` & Scenario `74`/`138` parity counts).
- **Public Interface Compatibility:** `window.SVGWidget` (`mount`, `setParameter`, `setParameters`, `parseAndSanitizeSVGDocument`, `destroy`) and `widget-manifest.json` (`1.2.1`, 63 properties) remain 100% backwards-compatible.
- **Security Invariants That Must Remain Unchanged:** `ALLOWED_WIDGET_PROPERTIES` & `paramDef.type` enforcement (`ADV-A-01`), strict SVG root namespace & DOMParser checks (`ADV-A-06`), CSS `image-set()`/backslash/comment sanitization (`ADV-A-05`), `>` child combinator preservation (`ADV-A-11`), zero-click XSS neutralization (`xssMarker: 0`), and deterministic `widget-runtime-manifest.json` SHA-256 parity.
- **Existing Tests Covering This Area:** `TestStage36A_RuntimeManifestAndNoticesParity`, Node Scenarios `74`, `76–80`, `129`, `134`, `137–139`.
- **Additional Tests Required Before/After Refactoring:** Byte-determinism check (`go generate` twice produces identical SHA-256), shared XSS corpus test across `svg-sanitize.js` and `svg-widget.js`, and automated headless Chromium CI E2E test (`DEBT-07`) running live `SVGWidget.mount()`, Applet Studio, Widget Export, and Undo/Redo on every push.
- **Expected Risk Reduction:** Directly mitigates **`RES-01`** (single canonical browser sanitizer with zero copy drift) and establishes an automated real-browser safety net in CI before Workstreams 4–5 touch Studio UI monoliths.
- **Independent Review Requirements:** Dedicated Browser Security reviewer verifying byte-identical runtime behavior, zero sanitizer regressions, and green real-Chromium CI run.

---

## 4. Workstream 3 — Go Engine Protocol Dispatcher & SVG/Widget Compiler Decomposition (`DEBT-02`, `DEBT-10`, plus `LOW-B-01`/`LOW-B-02`)

- **Debt Items Covered:** `DEBT-02` (`pkg/engine/protocol/commands.go` `5,383` LOC), `DEBT-10` (`pkg/engine/scene/widget.go` `1,897` LOC & `svg_compile.go` `1,769` LOC), plus residual `LOW-B-01` (`image.go` deep copies) & `LOW-B-02` (`component_builder.go` pointer clones)
- **Current Coupling:** `commands.go` routes every WASM protocol command in one 5.4k-line `switch`; `widget.go` and `svg_compile.go` interleave XML isolation, CSS scoping, raster downsampling, and per-effect SVG emitters; `ApplyAIPlan` cross-caller lock unification noted in `S36-H03`.
- **Target Responsibilities:**
  - `pkg/engine/protocol/`: Split into `cmd_scene.go`, `cmd_nodes_flows.go`, `cmd_lite_effects.go`, `cmd_groups_components.go`, `cmd_widgets.go`, `cmd_timeline.go`, `cmd_applets.go`, `cmd_ai.go` dispatched via a deterministic `map[string]commandHandler`.
  - `pkg/engine/scene/`: Split into `svg_compile_nodes.go`, `svg_compile_lite.go`, `svg_compile_groups.go`, `widget_isolate.go`, `widget_manifest.go`.
  - Close residual `LOW-B-01` (8 `image.go` crop/clip/bake mutators return deep copies) & `LOW-B-02` (`DefineParametricComponent` clones inner `*bool`/`*float64` pointers).
- **Module Boundaries:** Strictly internal file splits within `pkg/engine/protocol` and `pkg/engine/scene`; zero new package cycles; `engine.wasm` rebuilt cleanly via `./scripts/build-wasm.sh`.
- **Public Interface Compatibility:** Protocol version `1.0.0`, every command name/payload/response JSON structure, and every `CompileSVG` / `IsolateSVGWidget` byte output remain 100% identical.
- **Security Invariants That Must Remain Unchanged:** Unbounded length-decreasing `<script>`-strip convergence (`S36A2-INT-02`), full DT XML tag & URI parity (`S36A2-INT-01`), safe `<image href>` & color sanitization in `CompileSVG(dtSafe=false)` (`ADV-A-09`), read-only `Widget.GenerateGuide` (`A-13`), 64M cumulative raster pixel ceiling (`S36-H07`), and `defer s.mu.Unlock()` lock discipline (`ADV-B-07`).
- **Existing Tests Covering This Area:** `pkg/engine/...` full `-race` suite, `stage36a_audit_test.go`, `stage36a1_widget_security_test.go`, `stage36a1_dt_archive_test.go`, `139/139` Node/WASM harness.
- **Additional Tests Required Before/After Refactoring:** Golden SHA-256 snapshot tests comparing `CompileSVG` and `IsolateSVGWidget` output across all 8 lite-effect kinds, all 3 applets, and complex groups **before vs after** the file split (requiring bit-for-bit identical SVG output); protocol command table completeness test.
- **Expected Risk Reduction:** Shrinks engine files to `<800` LOC each, eliminates mutex/aliasing blind spots, and simplifies future applet & geometry development.
- **Independent Review Requirements:** Dedicated Go Engine & Concurrency reviewer verifying golden SVG hash parity, `-race` cleanliness, and canonical `engine.wasm` determinism.

---

## 5. Workstream 4 — WASM Bridge & Interactive Stage Modularization (`DEBT-03`)

- **Debt Items Covered:** `DEBT-03` (`internal/web/static/js/engine-bridge.js` `5,702` LOC, `internal/web/static/js/stage.js` `3,477` LOC)
- **Current Coupling:** `engine-bridge.js` mixes core WASM transport, command dispatch wrappers, snapshot hydration, and 5 retained non-WASM fallback blocks; `stage.js` mixes pan/zoom viewport transforms, marquee selection, Bezier editing, crop handles, and camera overlays.
- **Target Responsibilities:**
  - `engine-bridge.js` (core transport & dispatch) + domain bridge mixins (`bridge-scene.js`, `bridge-effects.js`, `bridge-widgets.js`, `bridge-applets.js`), preserving the **zero-DOM invariant (`0` `document.*` calls)** enforced by `verify-architecture.sh`.
  - `stage.js` split into `stage-viewport.js`, `stage-selection.js`, `stage-transforms.js`, and `stage-overlays.js`.
- **Module Boundaries:** Layer 2 (`EngineBridge`, `AppCoordinator`) remains strictly DOM-free; Layer 1 (`Stage*`) delegates all geometry mutations to `EngineBridge` and never invents parallel JS geometry state.
- **Public Interface Compatibility:** `window.EngineBridge.*` and `window.Stage.*` public method signatures remain 100% preserved so all Studio modules and `regression-harness.js` stay green.
- **Security Invariants That Must Remain Unchanged:** `0` DOM calls in `engine-bridge*.js` (`TODO-ARCH-001`), strict SVG/HTML escaping in stage overlays (`ADV-A-10`), and `__svaSkipEngineSyncDepth` / `_lastGoUndoCount` Undo/Redo guards (`REV-E-01`).
- **Existing Tests Covering This Area:** `scripts/verify-architecture.sh` (`ARCH-01..10`), `139/139` Node/WASM scenarios, and Workstream 2's automated headless Chromium CI E2E suite (`DEBT-07`).
- **Additional Tests Required Before/After Refactoring:** Extended `verify-architecture.sh` checking `0` `document.*` calls across all `bridge-*.js` files; interactive Chrome E2E covering drag, zoom, marquee select, Bezier edit, and Undo/Redo.
- **Expected Risk Reduction:** Prevents snapshot-hydration omissions (`REV-B-05`) and stale helper regressions (`REV-B-10`).
- **Independent Review Requirements:** Dedicated Frontend Architecture reviewer checking Layer 1/2/3 boundaries and real-browser interaction tests.

---

## 6. Workstream 5 — Studio `app.js` Decomposition & Event Coordination Unification (`DEBT-01`, `DEBT-09`)

- **Debt Items Covered:** `DEBT-01` (`internal/web/static/js/app.js` `8,409` LOC), `DEBT-09` (`AppCoordinator` event unification & dead legacy fallback shim retirement)
- **Current Coupling:** `app.js` is the single largest file in the repository (`8.4k` LOC), interleaving canvas presets, camera stops, optical shaders, diagnostics, widget parameter controls, and bootstrap with duplicate legacy global shims (`EffectsEngine`, `StageViewport`, `LayersPanel`, `Notifications`).
- **Target Responsibilities:**
  - Extract cohesive Layer 1 panels (`canvas-panel.js`, `camera-panel.js`, `optics-panel.js`, `widget-params-panel.js`, `diagnostics-panel.js`), bringing every JS file under `<1,200` LOC.
  - Standardize on canonical globals (`window.Effects`, `window.Stage`, `window.LayersUI`, `window.AppCoordinator`, `window.FloatingContextEditor`) and retire verified dead legacy shims (`DEBT-09`).
- **Module Boundaries:** Explicit script load order in `index.html` mirrored in `regression-harness.js` and `verify-architecture.sh`; all cross-panel state updates flow through `AppCoordinator` events.
- **Public Interface Compatibility:** Zero user-facing DOM ID removals (`246` tracked control IDs preserved intact for SQLite project & `.sva` hydration compatibility).
- **Security Invariants That Must Remain Unchanged:** Zero unsafe `innerHTML` regressions (`S36-H19`, `ADV-A-10`), `studio-auth.js` fetch wrapper idempotency (`S36-H14`), and CSRF header attachment on all mutating calls.
- **Existing Tests Covering This Area:** `scripts/verify-architecture.sh` (`246 == 246` tracked controls), `139/139` Node/WASM scenarios, Workstream 2's headless Chrome CI E2E.
- **Additional Tests Required Before/After Refactoring:** Control-ID hydration round-trip test across all 246 tracked controls; zero-console-error real Chrome walkthrough across every Studio drawer tab.
- **Expected Risk Reduction:** Eliminates the primary cognitive-load & merge-conflict hotspot in the repository (`RES-02`).
- **Independent Review Requirements:** Dedicated Frontend & Accessibility reviewer verifying `<1,200` LOC ceiling, zero dead global references, and zero DOM/hydration regressions.

---

## 7. Workstream 6 — Coverage Uplift, Accessibility, AI UX & Repo Hygiene (`DEBT-08`, `DEBT-12`, `DEBT-13`, `DEBT-14`, plus `POST-E-04`)

- **Debt Items Covered:** `DEBT-08` (Go unit test coverage uplift on `internal/web`, `cmd/sva-remote`, `internal/effects`, `internal/generator`), `DEBT-12` (consolidate auxiliary `cmd/ai-endurance-lab` & `cmd/stage22-e2e-verify`), `DEBT-13` (modal focus trap & keyboard focus return across all 16 blocking modals), `DEBT-14` (dedicated Settings UI toggle for `AllowContextSharing` — closes `RES-06`), plus `POST-E-04` (`install-linux-server.sh` `realpath` fallback & `verify-architecture.sh` footer text).
- **Current Coupling:** Low direct unit test density on older template/CLI packages; 16 blocking modals have `role="dialog" aria-modal="true"` (`REV-B-19`) but lack shared Tab focus-trapping; `AllowContextSharing` checkbox lives only on the Guidance tab while server-side policy defaults to `false`; two lab binaries sit beside production binaries in `cmd/`.
- **Target Responsibilities:**
  - Raise `go test -cover` to `>= 65%` on `internal/effects`, `internal/generator`, `cmd/sva-remote`, and core `internal/web` handlers (`DEBT-08`).
  - Add a ~40-line shared modal focus-trap & focus-return helper in `workspace.js` covering all 16 `BLOCKING_MODAL_IDS` (`DEBT-13`).
  - Add dedicated Settings-tab `AllowContextSharing` checkbox synchronized with `#aiIncludeContextChk` (`DEBT-14`).
  - Relocate or document `cmd/ai-endurance-lab` and `cmd/stage22-e2e-verify` under `tools/` (`DEBT-12`) and polish `install-linux-server.sh` / `verify-architecture.sh` (`POST-E-04`).
- **Module Boundaries:** Purely additive tests, isolated `workspace.js` focus helper, isolated AI settings form binding, and clean `cmd/` vs `tools/` directory separation.
- **Public Interface Compatibility:** Zero changes to production binaries (`svg-animator`, `sva-remote`, `anim-test-lab`), CLI flags, or API endpoints.
- **Security Invariants That Must Remain Unchanged:** Server-side `AllowContextSharing` fail-closed default (`false`) and `ErrRemoteConsentRequired` (HTTP 428) precedence MUST remain enforced regardless of UI state (`C-SEC-02`); `install-linux-server.sh --purge-data` canonicalization guard MUST remain fail-closed (`REV-E-07`).
- **Existing Tests Covering This Area:** `go test -race ./...`, `shellcheck -S warning scripts/*.sh`, `verify-architecture.sh`, `139/139` Node/WASM scenarios.
- **Additional Tests Required Before/After Refactoring:** Coverage threshold verification (`go test -cover -race`), real Chrome Tab/Shift+Tab/Escape focus-trap assertions across modals, and AI Settings save/reload persistence check for `AllowContextSharing`.
- **Expected Risk Reduction:** Closes `RES-06`, raises test safety net across previously low-coverage packages, improves keyboard accessibility, and clarifies production vs lab repository entrypoints.
- **Independent Review Requirements:** Final Stage 36B cross-domain reviewer verifying coverage metrics, modal focus behavior, and `cmd/` packaging hygiene.

---

## 8. Explicitly Retained Deferred Item (Stage 38 — Not Dropped)

| ID | Title | Target Stage | Rationale |
|---|---|---|---|
| `DEBT-11` | Replace cold per-render Chromium startup with bounded warm browser pool (`internal/rasterizer/`) | **Stage 38** (Performance & Throughput) | Deliberately excluded from Stage 36B pure refactoring scope because a warm browser pool introduces new process-lifecycle and context-isolation complexity (`RES-01`/`ADV-B-01`) best engineered and stress-tested in a dedicated performance stage. |
