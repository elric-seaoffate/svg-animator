# SVG Animator Studio — Technical Debt & Deferred Refactoring Register

**Last Updated:** `2027-01-01` (Stage 36A.2 Final Integration Assurance Update — all 14 Stage 36A debt items preserved intact and sequenced into 6 Stage 36B workstreams)  
**Scope:** Architectural, structural, testing, and operational debt intentionally deferred from Stage 36A / 36A.1 / 36A.2 into Stage 36B+ (zero unresolved Critical, High, or Medium security/correctness defects remain). See [`docs/audits/stage36a2/STAGE36B-REFACTORING-PLAN.md`](../audits/stage36a2/STAGE36B-REFACTORING-PLAN.md) for the complete 6-workstream sequenced execution plan (`DEBT-05` → `DEBT-04/06/07` → `DEBT-02/10` → `DEBT-03` → `DEBT-01/09` → `DEBT-08/12/13/14`, with `DEBT-11` retained for Stage 38). Zero structural refactoring has been started.

---

## Summary Table

| ID | Title | Domain | Severity | Effort | Target Stage | Status |
|---|---|---|---|---|---|---|
| `DEBT-01` | Decompose `app.js` monolith (`8,409` LOC) | Browser Studio | High (Maintainability) | L (3–4d) | Stage 36B | OPEN |
| `DEBT-02` | Decompose `pkg/engine/protocol/commands.go` (`5,383` LOC) | Go Engine | High (Maintainability) | M (2d) | Stage 36B | OPEN |
| `DEBT-03` | Decompose `engine-bridge.js` (`5,702` LOC) & `stage.js` (`3,477` LOC) | Browser Studio / WASM | High (Maintainability) | L (3d) | Stage 36B | OPEN |
| `DEBT-04` | Modularize `svg-widget.js` (`4,140` LOC) with deterministic build concatenation | Widget Runtime | Medium | M (2d) | Stage 36B | OPEN |
| `DEBT-05` | Decompose `server.go` (`2,520` LOC), `workflow_handlers.go` (`1,787` LOC) & `executor.go` (`2,448` LOC) | Go Backend / Workflows | Medium | M (2d) | Stage 36B | OPEN |
| `DEBT-06` | Extract shared browser SVG sanitizer (`js/svg-sanitize.js`) | Browser Security | Medium | S (0.5d) | Stage 36B | OPEN |
| `DEBT-07` | Add automated headless Chrome/Playwright browser E2E suite in CI | Testing / CI | Medium | M (1.5d) | Stage 36B | OPEN |
| `DEBT-08` | Uplift Go unit test coverage on `internal/web`, `cmd/sva-remote`, `internal/effects`, `internal/generator` | Testing / Quality | Medium | M (1.5d) | Stage 36B | OPEN |
| `DEBT-09` | Unify `AppCoordinator` vs direct module DOM event listeners & remove remaining legacy JS fallback paths | Browser Studio | Medium | M (2d) | Stage 36B | OPEN |
| `DEBT-10` | Split `pkg/engine/scene/widget*.go` & `svg_compile.go` render builders (`1,897` + `1,769` LOC) | Go Engine | Low | M (1.5d) | Stage 36B | OPEN |
| `DEBT-11` | Replace cold per-render Chromium startup with bounded warm browser pool | Rasterizer / Perf | Medium | M (2d) | Stage 38 | DEFERRED |
| `DEBT-12` | Consolidate duplicate `stage22-e2e-verify` / `ai-endurance-lab` ad-hoc CLI tools under `cmd/` or `scripts/` | Repo Hygiene | Low | S (0.5d) | Stage 36B | OPEN |
| `DEBT-13` | Add explicit `Studio` modal focus-trap & keyboard focus restoration across all 16 blocking modals (`REV-B-19` follow-up) | Accessibility / UX | Low | S (1d) | Stage 36B | OPEN |
| `DEBT-14` | Harmonize `AllowContextSharing` persisted preference with dedicated Settings UI toggle | AI UX | Low | S (0.5d) | Stage 36B | OPEN |

---

## Detailed 13-Field Debt Records

### `DEBT-01` — Decompose `internal/web/static/js/app.js` Monolith (`8,409` LOC)
- **ID:** `DEBT-01`
- **Title:** Decompose `app.js` Monolith into Domain-Scoped Presentation Modules
- **Domain:** Browser Studio (Layer 1 UI Presentation)
- **Severity:** High (Maintainability)
- **Impact:** High cognitive load, fragile global function coupling (`window.*`), higher risk of stale symbol references (such as Stage 36A's `EffectsEngine`, `LayersPanel`, `StageViewport` drift).
- **Evidence / Location:** [`internal/web/static/js/app.js`](file:///root/projects/svg-animator/internal/web/static/js/app.js) (`8,409` lines; handles canvas presets, camera stops, optical shaders, diagnostics banner, widget parameters, export triggers, and bootstrap).
- **Current Risk:** Medium — functionally verified today, but every new UI feature increases merge conflict and regression risk.
- **Remediation Summary:** Extract cohesive modules (`canvas-panel.js`, `camera-panel.js`, `optics-panel.js`, `widget-params-panel.js`, `diagnostics-panel.js`) keeping `index.html` script order explicit and updating `regression-harness.js` load-order parity assertions.
- **Effort Estimate:** Large (`3–4` engineering days)
- **Dependencies:** `scripts/regression-harness.js` Scenarios `74` & `138` (script load order parity)
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Platform Maintainer — `OPEN`
- **Verification Criteria:** Every extracted module `< 1,200` LOC; `138/138` Node/WASM scenarios pass; live Chrome 155 Studio E2E shows 0 console errors.

### `DEBT-02` — Decompose `pkg/engine/protocol/commands.go` (`5,383` LOC)
- **ID:** `DEBT-02`
- **Title:** Split Monolithic WASM Protocol Command Dispatcher by Domain
- **Domain:** Go Engine / WASM Protocol
- **Severity:** High (Maintainability)
- **Impact:** Single 5,383-line `switch` statement mixes scene CRUD, widget generation, timeline evaluation, AI plans, applets, and SVA packaging, making code review and diff auditing expensive.
- **Evidence / Location:** [`pkg/engine/protocol/commands.go`](file:///root/projects/svg-animator/pkg/engine/protocol/commands.go) (`5,383` lines).
- **Current Risk:** Medium — protocol dispatch is tested and race-free, but subtle side-effects (like `A-13` read-only violation in `Widget.GenerateGuide`) are harder to spot in one giant switch.
- **Remediation Summary:** Split into domain handler files (`cmd_scene.go`, `cmd_nodes_flows.go`, `cmd_lite_effects.go`, `cmd_groups_components.go`, `cmd_widgets.go`, `cmd_timeline.go`, `cmd_applets.go`, `cmd_ai.go`) registered in a deterministic command table with zero wire-format changes.
- **Effort Estimate:** Medium (`2` engineering days)
- **Dependencies:** None (pure internal Go package refactor)
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Go Engine Maintainer — `OPEN`
- **Verification Criteria:** Zero protocol schema changes; `go test -race ./pkg/engine/...` + rebuilt `engine.wasm` + `138/138` Node harness pass identically.

### `DEBT-03` — Decompose `engine-bridge.js` (`5,702` LOC) and `stage.js` (`3,477` LOC)
- **ID:** `DEBT-03`
- **Title:** Modularize WASM Bridge Wrapper & Interactive Stage Controller
- **Domain:** Browser Studio / WASM Adapter
- **Severity:** High (Maintainability)
- **Impact:** `engine-bridge.js` duplicates hundreds of thin dispatch wrappers and snapshot hydration blocks; `stage.js` combines pan/zoom viewport math, marquee selection, Bezier anchor editing, crop handles, and camera overlay rendering.
- **Evidence / Location:** [`internal/web/static/js/engine-bridge.js`](file:///root/projects/svg-animator/internal/web/static/js/engine-bridge.js) (`5,702` LOC), [`internal/web/static/js/stage.js`](file:///root/projects/svg-animator/internal/web/static/js/stage.js) (`3,477` LOC).
- **Current Risk:** Medium — snapshot hydration omissions (`REV-B-05`) and stale helper names (`REV-B-10`) recurred because related code is thousands of lines apart.
- **Remediation Summary:** Split `engine-bridge.js` into core transport + domain extension files (preserving zero-DOM invariant and `window.EngineBridge` API); split `stage.js` into `stage-viewport.js`, `stage-selection.js`, `stage-transforms.js`, and `stage-overlays.js`.
- **Effort Estimate:** Large (`3` engineering days)
- **Dependencies:** `DEBT-01`
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Frontend Maintainer — `OPEN`
- **Verification Criteria:** `scripts/verify-architecture.sh` passes with 0 Layer-boundary violations; `138/138` Node scenarios and live Chrome drag/zoom/transform tests pass.

### `DEBT-04` — Modularize `svg-widget.js` (`4,140` LOC) with Deterministic Bundle Generator
- **ID:** `DEBT-04`
- **Title:** Source-Modularize Standalone Widget Runtime (`svg-widget.js`)
- **Domain:** Widget Runtime
- **Severity:** Medium
- **Impact:** Single 4,140-line JS file mixes SVG isolation regexes, manifest parsing, sanitizer, `TextLiteController`, `gauge-lite`/`oscilloscope-lite` renderers, and `IntersectionObserver` suspension.
- **Evidence / Location:** [`internal/web/static/js/svg-widget.js`](file:///root/projects/svg-animator/internal/web/static/js/svg-widget.js) (`4,140` LOC).
- **Current Risk:** Low–Medium — well-tested, but tricky to audit and maintain as a single hand-edited file.
- **Remediation Summary:** Keep `internal/web/static/js/svg-widget.js` as the single zero-dependency generated runtime artifact, built deterministically from clean source modules under `internal/web/widget-runtime-src/` via a tiny Go generator (`go generate`) that also refreshes `widget-runtime-manifest.json`.
- **Effort Estimate:** Medium (`2` engineering days)
- **Dependencies:** `scripts/cmd/gen-runtime-manifest/`
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Widget Runtime Maintainer — `OPEN`
- **Verification Criteria:** Byte-deterministic output; `TestStage36A_RuntimeManifestAndNoticesParity` and Scenarios `76–80`, `129`, `137` pass.

### `DEBT-05` — Decompose `server.go`, `workflow_handlers.go`, and `executor.go`
- **ID:** `DEBT-05`
- **Title:** Split Large Go HTTP Server & Workflow Executor Files by Responsibility
- **Domain:** Go Backend & Workflow Orchestration
- **Severity:** Medium
- **Impact:** `server.go` (`2,520` LOC), `executor.go` (`2,448` LOC), and `workflow_handlers.go` (`1,787` LOC) mix middleware, route registration, request validation, and business logic in large inline closures.
- **Evidence / Location:** [`internal/web/server.go`](file:///root/projects/svg-animator/internal/web/server.go), [`internal/web/workflow_handlers.go`](file:///root/projects/svg-animator/internal/web/workflow_handlers.go), [`internal/workflow/executor.go`](file:///root/projects/svg-animator/internal/workflow/executor.go).
- **Current Risk:** Medium — route auth/pre-check ordering bugs (e.g., `C-24` library store creation before auth) happen easily inside 200-line closures.
- **Remediation Summary:** Extract named handler methods + shared auth/JSON/rate-limit middleware helpers, and separate DAG execution from per-skill dispatch tables in `internal/workflow/`.
- **Effort Estimate:** Medium (`2` engineering days)
- **Dependencies:** None
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Backend Maintainer — `OPEN`
- **Verification Criteria:** Zero HTTP/JSON API contract changes; full `go test -race ./internal/web/... ./internal/workflow/...` passes.

### `DEBT-06` — Extract Shared Browser SVG Sanitizer (`js/svg-sanitize.js`)
- **ID:** `DEBT-06`
- **Title:** Deduplicate Client-Side SVG Preview Sanitization
- **Domain:** Browser Security
- **Severity:** Medium
- **Impact:** Stage 36A added DOM-based SVG sanitization independently in `svg-widget.js`, `applet-studio.js`, and `component-library.js`; keeping three copies risks future drift.
- **Evidence / Location:** [`svg-widget.js`](file:///root/projects/svg-animator/internal/web/static/js/svg-widget.js), [`applet-studio.js`](file:///root/projects/svg-animator/internal/web/static/js/applet-studio.js), [`component-library.js`](file:///root/projects/svg-animator/internal/web/static/js/component-library.js).
- **Current Risk:** Low — Stage 36A.1 (`3a846f0`) partially mitigated `DEBT-06` by delegating `applet-studio.js` and `component-library.js` preview sanitization to `window.SVGWidget.parseAndSanitizeSVGDocument`; extracting a dedicated standalone `js/svg-sanitize.js` remains tracked here for Stage 36B.
- **Remediation Summary:** Expose `window.SVGWidget.sanitizeMountedSVG` (or a dedicated `js/svg-sanitize.js` helper loaded before previews) and reuse it in `applet-studio.js` and `component-library.js`.
- **Effort Estimate:** Small (`0.5` day)
- **Dependencies:** `REV-B-07` (completed in Stage 36A)
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Frontend Security Maintainer — `OPEN`
- **Verification Criteria:** Single source of truth for Studio SVG preview sanitization; XSS payload unit tests pass.

### `DEBT-07` — Add Automated Headless Chrome/Playwright Browser E2E Suite in CI
- **ID:** `DEBT-07`
- **Title:** Automate Real-Browser Studio E2E Verification in GitHub Actions
- **Domain:** Testing & CI
- **Severity:** Medium
- **Impact:** `scripts/regression-harness.js` runs in a synthetic Node DOM where real CSS layout, SVG `getBBox()`, HTML-parsing `innerHTML` (`SVGWidget.mount`), and Chrome CDP rendering are not exercised.
- **Evidence / Location:** [`.github/workflows/build-distributions.yml`](file:///root/projects/svg-animator/.github/workflows/build-distributions.yml), [`scripts/regression-harness.js`](file:///root/projects/svg-animator/scripts/regression-harness.js).
- **Current Risk:** Medium — real-browser-only issues (such as Stage 35 `UI-002` inspector overlap or `REV-B-07` missing script tag) can slip past synthetic DOM tests.
- **Remediation Summary:** Add a lightweight Go `chromedp` or Node CDP smoke test suite running against an ephemeral server in `ubuntu-latest` CI (asserting zero console errors, Applet Studio, Widget Export, Ripple edit, Undo/Redo, and `SVGWidget.mount` in real Chromium).
- **Effort Estimate:** Medium (`1.5` days)
- **Dependencies:** None
- **Target Stage:** `Stage 36B`
- **Owner / Status:** QA / CI Maintainer — `OPEN`
- **Verification Criteria:** Runs cleanly in `< 45s` on GitHub `ubuntu-latest` with zero flakes.

### `DEBT-08` — Uplift Go Unit Test Coverage on Low-Coverage Packages
- **ID:** `DEBT-08`
- **Title:** Raise Direct Unit Test Coverage for `internal/effects`, `internal/generator`, `cmd/sva-remote`, and `internal/web`
- **Domain:** Automated Testing
- **Severity:** Medium
- **Impact:** Baseline Stage 36A audit found `0%` direct coverage on `internal/effects` and `cmd/sva-remote` (partially closed in Stage 36A) and moderate coverage on HTTP handlers in `internal/web` (`server.go`).
- **Evidence / Location:** [`docs/audits/stage36/02-BASELINE-AND-TEST-EVIDENCE.md`](file:///root/projects/svg-animator/docs/audits/stage36/02-BASELINE-AND-TEST-EVIDENCE.md).
- **Current Risk:** Low–Medium — edge cases in CLI subcommands and older optical template generators have lower automated assertion density.
- **Remediation Summary:** Target `>= 65%` statement coverage on `internal/effects`, `internal/generator`, `cmd/sva-remote`, and core `internal/web` export/project handlers.
- **Effort Estimate:** Medium (`1.5` days)
- **Dependencies:** None
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Core Maintainers — `OPEN`
- **Verification Criteria:** `go test -cover` meets package targets with `-race` enabled.

### `DEBT-09` — Unify Event Coordination & Retire Stale Fallback Code Paths
- **ID:** `DEBT-09`
- **Title:** Consolidate Coordinator Events and Remove Dead Legacy JS Fallback Branches
- **Domain:** Browser Studio Architecture
- **Severity:** Medium
- **Impact:** Legacy pre-Stage-9 JS fallback branches and duplicate `window.*` compatibility shims (`EffectsEngine`, `StageViewport`, `Notifications`, `LayersPanel`) obscure the true active code paths.
- **Evidence / Location:** `internal/web/static/js/{app,stage,coordinator,ai-assistant,applet-studio,workflow-studio}.js`.
- **Current Risk:** Low — Stage 36A fixed all broken call sites, but dual fallback shims add maintenance surface.
- **Remediation Summary:** Standardize on canonical global contracts (`window.Effects`, `window.Stage`, `window.LayersUI`, `window.AppCoordinator`, `window.FloatingContextEditor`) and remove dead shims once test fixtures are updated.
- **Effort Estimate:** Medium (`2` days)
- **Dependencies:** `DEBT-01`, `DEBT-03`
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Frontend Maintainer — `OPEN`
- **Verification Criteria:** Zero dead global aliases; `138/138` Node harness + browser E2E pass.

### `DEBT-10` — Split `pkg/engine/scene/widget*.go` and `svg_compile.go`
- **ID:** `DEBT-10`
- **Title:** Decompose Large SVG Compiler & Widget Packaging Source Files
- **Domain:** Go Engine
- **Severity:** Low
- **Impact:** `widget.go` (`1,897` LOC) and `svg_compile.go` (`1,769` LOC) combine XML isolation, CSS scoping, gauge/text/oscilloscope SVG rendering, and manifest handling.
- **Evidence / Location:** [`pkg/engine/scene/widget.go`](file:///root/projects/svg-animator/pkg/engine/scene/widget.go), [`pkg/engine/scene/svg_compile.go`](file:///root/projects/svg-animator/pkg/engine/scene/svg_compile.go).
- **Current Risk:** Low — race-free and heavily tested; purely readability/maintainability debt.
- **Remediation Summary:** Split per-effect SVG emitters into `svg_compile_lite.go`, `svg_compile_nodes.go`, and `widget_isolate.go`.
- **Effort Estimate:** Medium (`1.5` days)
- **Dependencies:** None
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Go Engine Maintainer — `OPEN`
- **Verification Criteria:** Bit-identical `CompileSVG` output verified by golden hash tests.

### `DEBT-11` — Bounded Warm Headless Chromium Pool (`internal/rasterizer/`)
- **ID:** `DEBT-11`
- **Title:** Eliminate Cold Browser Launch Overhead via Warm Bounded Pool
- **Domain:** Rasterizer / Performance
- **Severity:** Medium
- **Impact:** Each PNG/APNG/WebP/MP4 export cold-launches Chromium (~600–1200ms overhead), limiting throughput for multi-asset remote AI export bursts.
- **Evidence / Location:** [`internal/rasterizer/rasterizer.go`](file:///root/projects/svg-animator/internal/rasterizer/rasterizer.go).
- **Current Risk:** Low — functionally solid and race-free after Stage 36A `S36-H10`, only latency impact on high-frequency renders.
- **Remediation Summary:** Implement opt-in bounded warm allocator with isolated incognito contexts, idle timeout, and crash auto-recycling.
- **Effort Estimate:** Medium (`2` days)
- **Dependencies:** Stage 36A `S36-H10` fan-out fix (completed)
- **Target Stage:** `Stage 38`
- **Owner / Status:** Rasterizer Maintainer — `DEFERRED`
- **Verification Criteria:** `>= 3x` faster consecutive 120×25 PNG renders; zero leaked Chrome processes under `-race` stress test.

### `DEBT-12` — Consolidate Auxiliary Lab/Verification Binaries Under `cmd/`
- **ID:** `DEBT-12`
- **Title:** Audit and Document Auxiliary `cmd/` Lab Binaries (`ai-endurance-lab`, `stage22-e2e-verify`)
- **Domain:** Repository Hygiene
- **Severity:** Low
- **Impact:** `cmd/ai-endurance-lab` and `cmd/stage22-e2e-verify` sit alongside production binaries `cmd/svg-animator`, `cmd/sva-remote`, `cmd/wasm`, and permanent `cmd/anim-test-lab`, risking confusion about release binaries.
- **Evidence / Location:** `cmd/ai-endurance-lab/`, `cmd/stage22-e2e-verify/`.
- **Current Risk:** Low — neither is packaged in distributions, and both compile cleanly.
- **Remediation Summary:** Either convert them into `go test` integration suites or relocate under `tools/` with a short README clarifying production vs lab entrypoints.
- **Effort Estimate:** Small (`0.5` day)
- **Dependencies:** None
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Build Maintainer — `OPEN`
- **Verification Criteria:** `cmd/` contains only production binaries + permanent `anim-test-lab`; `go build ./...` succeeds.

### `DEBT-13` — Modal Focus Trap & Keyboard Focus Restoration (`REV-B-19` Follow-Up)
- **ID:** `DEBT-13`
- **Title:** Implement Accessible Focus Trapping & Focus Return Across All 16 Blocking Modals
- **Domain:** Browser Studio Accessibility
- **Severity:** Low
- **Impact:** Stage 36A added `role="dialog" aria-modal="true"` to all missing blocking modals and `aria-label` to workflow buttons, but keyboard Tab focus can still escape open modals to background controls.
- **Evidence / Location:** [`internal/web/static/js/workspace.js`](file:///root/projects/svg-animator/internal/web/static/js/workspace.js), [`internal/web/static/index.html`](file:///root/projects/svg-animator/internal/web/static/index.html).
- **Current Risk:** Low — visual & mouse usability unaffected; keyboard-only accessibility enhancement.
- **Remediation Summary:** Add a shared 40-line focus-trap utility inside `workspace.js` activated whenever any modal in `BLOCKING_MODAL_IDS` opens, restoring focus to the triggering element on close.
- **Effort Estimate:** Small (`1` day)
- **Dependencies:** `REV-B-19` (completed in Stage 36A)
- **Target Stage:** `Stage 36B`
- **Owner / Status:** Frontend Maintainer — `OPEN`
- **Verification Criteria:** Tab/Shift+Tab stays inside open modal; Escape closes topmost modal and returns focus to opener button.

### `DEBT-14` — Dedicated Settings Checkbox for `AllowContextSharing` (`C-17` Follow-Up)
- **ID:** `DEBT-14`
- **Title:** Add Dedicated `AllowContextSharing` Toggle in AI Settings Tab
- **Domain:** AI Assistant UX
- **Severity:** Low
- **Impact:** Stage 36A wired `syncSettingsForm()` in `ai-assistant.js` to restore `#aiIncludeContextChk` from persisted `allowContextSharing`, but the checkbox still resides only on the Guidance tab rather than in the Settings tab alongside `RemoteConsentGranted`.
- **Evidence / Location:** [`internal/web/static/js/ai-assistant.js`](file:///root/projects/svg-animator/internal/web/static/js/ai-assistant.js), [`internal/web/static/index.html`](file:///root/projects/svg-animator/internal/web/static/index.html).
- **Current Risk:** Low — remote consent hard-blocking (`ErrRemoteConsentRequired`) is fully enforced; purely a settings UX polish item.
- **Remediation Summary:** Add an explicit "Default to sharing scene summary with local AI" checkbox in `#aiTabPane_settings` synchronized with `#aiIncludeContextChk`.
- **Effort Estimate:** Small (`0.5` day)
- **Dependencies:** None
- **Target Stage:** `Stage 36B`
- **Owner / Status:** AI Assistant Maintainer — `OPEN`
- **Verification Criteria:** Saving AI Settings persists and restores the preference visibly in both Settings and Guidance tabs.
