# Stage 36A — Prioritised Refactoring Recommendations (Stage 36B Blueprint)

**Purpose:** Define safe, incremental, zero-regression structural refactoring slices justified by Stage 36A findings. None of these structural rewrites were forced into Stage 36A to keep defect remediation clean and auditable; they form the recommended **Stage 36B** scope.

---

## Priority 1 — High-ROI Structural Decompositions (Do First in Stage 36B)

### 1. Split `internal/web/static/js/app.js` (`8,409` LOC → 6 Focused Presentation Modules)
- **Why:** Highest defect concentration in the frontend (`REV-B-07/08/09/13/17/21`).
- **Target Modules:** `canvas-panel.js`, `camera-panel.js`, `optics-panel.js`, `widget-params-panel.js`, `diagnostics-panel.js`, `app-bootstrap.js`.
- **Safety Invariant:** Preserve exact global symbols (`window.renderWidgetParametersOverview`, `window.triggerAppRender`, `window.syncUI`) and update `scripts/regression-harness.js` Scenario 74 script-order parity test.

### 2. Split `pkg/engine/protocol/commands.go` (`5,383` LOC → Domain Handler Files)
- **Why:** Eliminates 5k-line switch review fatigue and makes read-only vs mutating command boundaries obvious (`A-13`).
- **Target Files:** `cmd_scene.go`, `cmd_objects.go`, `cmd_lite_effects.go`, `cmd_groups_components.go`, `cmd_widgets.go`, `cmd_timeline.go`, `cmd_applets.go`, `cmd_ai.go` with a central `map[string]commandHandler` registry.
- **Safety Invariant:** Wire protocol remains `1.0.0` with zero request/response schema changes.

### 3. Split `internal/web/static/js/engine-bridge.js` (`5,702` LOC) & `stage.js` (`3,477` LOC)
- **Why:** Prevents snapshot hydration drift (`REV-B-05`) and stale helper calls (`REV-B-10`).
- **Approach:** Keep `window.EngineBridge` as a single facade hydrated from modular domain sub-files; split `stage.js` into viewport, selection/marquee, transform handles, and overlay layers.

---

## Priority 2 — Backend & Widget Runtime Modularisation

### 4. Split `internal/web/server.go` (`2,520` LOC), `workflow_handlers.go` (`1,787` LOC) & `internal/workflow/executor.go` (`2,448` LOC)
- **Why:** Prevents middleware/auth ordering mistakes (`C-24`) and separates DAG scheduling from skill handlers.
- **Approach:** Extract reusable auth + CSRF + rate-limit handler wrappers and split `executeSkill` into per-category Go files (`exec_scene.go`, `exec_components.go`, `exec_exports.go`).

### 5. Source-Modularize `svg-widget.js` (`4,140` LOC) + Shared `js/svg-sanitize.js`
- **Why:** Eliminates 3 copies of browser SVG sanitization (`DEBT-06`) and makes the embeddable widget runtime clean to maintain while still shipping a single zero-dependency `js/svg-widget.js` file (`DEBT-04`).

---

## Priority 3 — Automated Verification & Cleanup

### 6. Real-Browser Headless Chrome E2E Gate in GitHub Actions (`DEBT-07`)
- **Why:** Catches DOM/CSS/layout/script-loading defects (`REV-B-07`, `S36-C02`, Stage 35 `UI-002`) that synthetic Node DOM mocks cannot detect.

### 7. Coverage Uplift & Auxiliary Lab Consolidation (`DEBT-08`, `DEBT-12`, `DEBT-13`)
- **Why:** Bring `internal/effects`, `internal/generator`, `cmd/sva-remote`, and `internal/web` to `>= 65%` statement coverage; relocate `cmd/ai-endurance-lab` and `cmd/stage22-e2e-verify` out of release-binary `cmd/`; add modal keyboard focus trapping in `workspace.js`.
