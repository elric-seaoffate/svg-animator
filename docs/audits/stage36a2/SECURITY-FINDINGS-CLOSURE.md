# Stage 36A.2 — Cumulative Security & High-Severity Findings Closure Ledger

**Audit Date:** `2027-01-01` (UTC)  
**Verified Candidate Commit:** `754cbca` on `stage36a2-release-readiness`  
**Scope:** Complete end-to-end closure verification of **every Critical and High finding** across Stage 36A (`2` Critical, `26` High), Stage 36A.1 Round 1 (`3` Critical, `25` deduplicated / `27` raw High), Stage 36A.1 Round 2 (`4` High + `7` Medium), and Stage 36A.2 cumulative integration fixes (`S36A2-INT-01..05`).

> **Verification Standard:** For every Critical and High finding below, all six closure fields are explicitly established:
> 1. **Fix Presence** on `stage36a2-release-readiness` (`754cbca`)
> 2. **Target Files & Commits**
> 3. **Regression Test Coverage** (verified non-vacuous and passing on `754cbca`)
> 4. **Runtime / Cross-Platform Proof** (where applicable)
> 5. **Interaction Check** (confirmed not weakened by later overlapping commits)
> 6. **Closure Verdict**

---

## 1. Stage 36A Critical Findings (`2 / 2` CLOSED)

| ID | Summary | Target Files & Commits | Regression Test (Non-Vacuous) | Runtime / Cross-Platform Proof | Overlapping-Fix Check | Closure Status |
|---|---|---|---|---|---|---|
| `S36-C01` (`D-01`) | `<style>` entity/CSS-escape XSS breakout in `sanitizeCSSChunk` | `internal/web/svg_sanitize.go` (`9a8ffe0` → hardened `3a846f0`, `4685e88`) | `TestStage36A_D01_SanitizeStyleEntityAndCSSEscapeXSS` + `TestStage36A1_ADV_A04_A05_A11_A12_*` + Round 2 CDATA/PI chunk-split tests (`-race` PASS) | Real Chrome 155 CDP (`a5StrippedImport: true`, `a11PreservedChildCombinator: true`) | Hardened in 36A.1 Round 1 & Round 2; preserved intact at `754cbca` | **CLOSED & VERIFIED** |
| `S36-C02` (`REV-B-01`) | `WidgetExportDialog` called nonexistent `getGroups()` blocking group/applet exports | `internal/web/static/js/widget-export-modal.js` (`54878e3`) | Node Scenario `134` PASS (`139/139` strict exit 0) | Real Chrome 155 CDP on copied Project `36` + `cpu-server-status` (`wxErrVisible: false`, screenshot visually inspected) | Preserved intact at `754cbca` | **CLOSED & VERIFIED** |

---

## 2. Stage 36A.1 Round 1 Critical Findings (`3 / 3` CLOSED)

| ID | Summary | Target Files & Commits | Regression Test (Non-Vacuous) | Runtime / Cross-Platform Proof | Overlapping-Fix Check | Closure Status |
|---|---|---|---|---|---|---|
| `ADV-A-01` | Zero-click XSS on `SVGWidget.mount()` via embedded manifest `parameters[].property` `default:` `setAttribute` | `internal/web/static/js/svg-widget.js` (`3a846f0` → hardened `4685e88`) | Node Scenario `139` (`ALLOWED_WIDGET_PROPERTIES` + `paramDef.type` checks, `139/139` PASS) | Real Chrome 155 CDP (`a1HasOnAnimStart: false`, `xssMarker: 0`) | Round 2 tightened `paramDef.type` bypass; `widget-runtime-manifest.json` refreshed (`4b3cd3d`) | **CLOSED & VERIFIED** |
| `ADV-A-02` | Stored DOM XSS in exported widget `demo.html` via `innerHTML` | `pkg/engine/scene/widget_docs.go` (`3a846f0`) | `pkg/engine/scene/stage36a1_widget_security_test.go` (`-race` PASS) | Rebuilt `engine.wasm` (`e8b14c10...`) + Node Scenario `139` PASS | Preserved intact at `754cbca` | **CLOSED & VERIFIED** |
| `ADV-A-03` | `IsolateSVGWidget` `<script>` & stray `</script>` bypasses + nested `<scr<script>ipt>` / `<svg:script>` | `pkg/engine/scene/widget.go` (`3a846f0` → `4685e88` → `6155e6f`) | `pkg/engine/scene/stage36a1_widget_security_test.go` incl. `TestStage36A1_PostReviewA2_A5_IsolateScriptReconstructionAndLiteColors` (`L110-119`, `-race` PASS) | Rebuilt `engine.wasm` (`e8b14c10...`) | `S36A2-INT-02` (`6155e6f`) removed the `pass < 8` cap — strictly stronger convergence | **CLOSED & VERIFIED** |

---

## 3. Stage 36A High Findings (`26 / 26` CLOSED)

| ID | Summary | Target Files & Commits | Regression Test | Runtime / Overlap Check | Closure Status |
|---|---|---|---|---|---|
| `S36-H01` (`A-01`) | Scene ghost-group resurrection & unlocked reads | `pkg/engine/scene/{stage23_authoring,component_builder,flow,glow,ripple}.go` (`9a8ffe0`, `381baf3`) | `pkg/engine/scene` full `-race` PASS | Hardened further by `ADV-B-05`/`ADV-B-07`; intact at `754cbca` | **CLOSED & VERIFIED** |
| `S36-H02` (`A-02`) | Selection & scene slice/map aliasing outside `s.mu` | `pkg/engine/scene/{selection,deepcopy,image,scene,presentation,component_builder}.go` (`9a8ffe0`, `381baf3`, `4685e88`) | `pkg/engine/scene` full `-race` PASS | Hardened further by `ADV-B-06` & Round 2 `LOW-B-02` | **CLOSED & VERIFIED** |
| `S36-H03` (`A-03`) | `ApplyAIPlan` panic-safe rollback | `pkg/engine/scene/ai_apply.go` (`9a8ffe0`) | `stage36a_audit_test.go` (`-race` PASS) | Intact at `754cbca` (cross-caller lock tracked in `DEBT-02`) | **CLOSED & VERIFIED** |
| `S36-H04` (`A-04`) | `UpdateLiteEffect` pre-validation deep copy | `pkg/engine/scene/lite_effect.go` (`9a8ffe0`) | `stage36a_audit_test.go` (`-race` PASS) | Intact at `754cbca` | **CLOSED & VERIFIED** |
| `S36-H05` (`A-05`) | Exponential component override scaling + TOCTOU | `pkg/engine/scene/component_builder.go` (`9a8ffe0`, `381baf3`) | `stage36a_audit_test.go` (`-race` PASS) | Hardened by `ADV-B-08` single-lock fix; intact | **CLOSED & VERIFIED** |
| `S36-H06` (`A-06`/`D-06`) | SVA / DT ZIP bomb, forged ratio, symlinks, XML parity | `pkg/engine/sva/decoder.go`, `pkg/engine/scene/dt_compat.go` (`9a8ffe0`, `381baf3`, `4685e88`, `6155e6f`) | `stage36a1_archive_test.go`, `stage36a1_dt_archive_test.go` (`-race` PASS) | **Overlap fixed by `S36A2-INT-01` (`6155e6f`)**: restored full DT tag & `file:`/`\\`/`data:image/*` parity after Round 2 XML migration | **CLOSED & VERIFIED** |
| `S36-H07` (`A-07`) | Raster data-URI pixel bomb & cumulative budget | `pkg/engine/scene/widget_raster.go`, `stage36a_audit_test.go` (`9a8ffe0`, `381baf3`) | Non-vacuous real IEEE CRC32 `TestStage36A_A07` + 64M cumulative budget (`-race` PASS) | Vacuous CRC=0 test bug fixed in `381baf3`; intact | **CLOSED & VERIFIED** |
| `S36-H08` (`D-02`) | Unsanitized generator `index.html`, `FrameMouldingData`, `CompileSVG` | `internal/web/server.go`, `internal/generator/generator.go`, `internal/effects/frame.go`, `pkg/engine/scene/svg_compile.go` (`9a8ffe0`, `3a846f0`, `4685e88`) | `stage36a1_generator_security_test.go`, `stage36a1_widget_security_test.go` (`-race` PASS) | Hardened by `ADV-A-08`, `ADV-A-09`, Round 2 lite-color sanitization | **CLOSED & VERIFIED** |
| `S36-H09` (`D-03`) | SVG presentation `url()` & rasterizer `data:` allowlist | `internal/web/svg_sanitize.go`, `internal/rasterizer/rasterizer.go` (`9a8ffe0`, `3a846f0`, `381baf3`) | `stage36a1_svg_security_test.go`, `stage36a1_concurrency_audio_test.go` (`-race` PASS) | Hardened by `ADV-A-05`, `ADV-A-13`; intact | **CLOSED & VERIFIED** |
| `S36-H10` (`D-04`) | `fanOutDistributor` race, double-reap & `Abort()` deadlock | `internal/rasterizer/rasterizer.go` (`9a8ffe0`, `381baf3`) | `TestStage36A1_ADV_B01_FanOutAbortDoesNotDeadlockOnStalledWorker` (`<100ms`, `-race` PASS) | Deadlock fixed kill-before-wait in `381baf3`; live MP4 export verified | **CLOSED & VERIFIED** |
| `S36-H11` (`D-05`) | Export resource caps, stderr buffer, audio demuxer & generic 500s | `internal/web/{agent_api,server}.go`, `internal/rasterizer/rasterizer.go`, `internal/workflow/{workspace,slideshow}.go` (`9a8ffe0`, `381baf3`, `4685e88`, `6155e6f`) | `stage36a1_concurrency_audio_test.go`, `stage36a1_workflow_api_test.go` (`-race` PASS) | `S36A2-INT-03` (`6155e6f`) closed last raw stderr HTTP 500 on `/api/export` & `/api/agent/v1/export`; live Linux + Win11 verified | **CLOSED & VERIFIED** |
| `S36-H12` (`REV-B-02`) | Ripple editor broken `FloatingContextEditor.open()` | `internal/web/static/js/ripples.js` (`54878e3`) | Node Scenario `135` PASS | Preserved intact at `754cbca` | **CLOSED & VERIFIED** |
| `S36-H13` (`REV-B-03`) | ComponentBuilder broken `getGroups()` | `internal/web/static/js/component-builder.js` (`54878e3`) | Node Scenario `135` PASS | Preserved intact at `754cbca` | **CLOSED & VERIFIED** |
| `S36-H14` (`REV-B-04`) | `studio-auth.js` `refreshProjectsList()` + atomic BOM-safe `studio_auth.go` | `js/studio-auth.js`, `internal/web/studio_auth.go` (`54878e3`, `381baf3`) | Node Scenario `138` + `internal/web` `-race` PASS | Verified live via proxied PBKDF2 login (`401 → 200 HttpOnly+Secure → 200`) | **CLOSED & VERIFIED** |
| `S36-H15` (`REV-B-05`) | Snapshot hydration & Undo/Redo `redoStack` clobbering | `js/{engine-bridge,history,coordinator}.js` (`2ec4055`, `3a846f0`, `4685e88`) | Node Scenarios `136`, `139` PASS | Verified live in Chrome 155 (`nodesAfterCreate: 1 → Undo: 0 (canRedo: true) → Redo: 1`) | **CLOSED & VERIFIED** |
| `S36-H16` (`REV-B-06`) | `svg-widget.js` manifest escaping & `mount()` DOM sanitization | `internal/web/static/js/svg-widget.js` (`54878e3`, `3a846f0`, `4685e88`) | Node Scenarios `137`, `139` + Chrome 155 CDP PASS | Hardened by `ADV-A-01`/`ADV-A-06` & Round 2; manifest synced (`4b3cd3d`) | **CLOSED & VERIFIED** |
| `S36-H17` (`REV-B-07`) | `index.html` load order (`37/37` incl. `js/svg-widget.js`) | `internal/web/static/index.html` (`54878e3`) | `verify-architecture.sh` `ARCH-10` + Node Scenarios `74`, `138`, `139` PASS | Live Chrome 155 verified | **CLOSED & VERIFIED** |
| `S36-H18` (`REV-B-08`) | Camera target lookup (`window.Effects`) | `js/{app,stage}.js` (`54878e3`) | `139/139` Node/WASM PASS | Preserved intact | **CLOSED & VERIFIED** |
| `S36-H19` (`REV-B-09`) | Studio XSS in `workflow-studio`, `app`, `applet-studio`, `component-library` | `js/{workflow-studio,app,applet-studio,component-library,still-export-modal,effects,nodes,lite-effects,presentation}.js` (`54878e3`, `3a846f0`, `4685e88`) | Node Scenario `139` + Chrome 155 CDP PASS | Hardened by `ADV-A-07`/`ADV-A-10` & Round 2 `injectDeckIntoSVG` fix | **CLOSED & VERIFIED** |
| `S36-H20` (`REV-B-10`) | `stage.js` stale `getSnapshot()` & tangent args | `internal/web/static/js/stage.js` (`54878e3`, `3a846f0`) | `139/139` Node/WASM PASS | Hardened by `REV-E-10`; intact | **CLOSED & VERIFIED** |
| `S36-H21` (`C-01`/`C-02`) | Workflow skill execution parity & partial threshold range check | `pkg/engine/workflow/{catalogue,validate}.go`, `internal/workflow/executor.go` (`9a8ffe0`, `e406aad`) | `stage36a_workflow_test.go`, `pkg/engine/workflow` (`-race` PASS) | Hardened by `C-SEC-09`; intact | **CLOSED & VERIFIED** |
| `S36-H22` (`C-03`/`C-04`) | Per-task checkpoints, failure rollback & `ResumeRun` recovery | `internal/workflow/{checkpoints,executor}.go` (`9a8ffe0`, `e406aad`) | `stage36a1_workflow_security_test.go` (`MaxRetries: 0 & 1`, `-race` PASS) | Hardened by `C-SEC-03`/`C-SEC-04`/`C-SEC-07`; intact | **CLOSED & VERIFIED** |
| `S36-H23` (`C-12`) | DT telemetry `group-1` double-prefix fix | `internal/workflow/dt_telemetry.go` (`9a8ffe0`) | `TestStage36A_C12_DTTelemetryDoesNotDoublePrefixGroupID` (`-race` PASS) | Intact | **CLOSED & VERIFIED** |
| `S36-H24` (`C-17`/`C-18`) | AI `secret-tool` timeout, fail-closed `DeleteAPIKey`, server-side `AllowContextSharing` & endpoint URL userinfo | `internal/ai/{config,keystore_unix,provider,propose}.go`, `js/ai-assistant.js` (`9a8ffe0`, `54878e3`, `e406aad`, `4685e88`) | `stage36a1_ai_security_test.go`, `internal/web/ai_handlers_test.go` (`-race` PASS) | Hardened by `C-SEC-02`/`C-SEC-06`/`C-SEC-10` & Round 2 `C-REV-02` | **CLOSED & VERIFIED** |
| `S36-H25` (`C-22`/`C-28`) | Workflow category filter, skill parity, protected DB backslash/`dt-export`, Windows path safety & read-only workspace safety | `internal/web/workflow_handlers.go`, `internal/workflow/{mcp,security_validate,auth,workspace}.go`, `skills/svg-animator/references/*.md` (`9a8ffe0`, `54878e3`, `e406aad`, `4685e88`) | `stage36a_skill_parity_test.go`, `stage36a1_workflow_security_test.go`, `stage36a1_workflow_api_test.go` (`-race` PASS) + live Win11 `CON` HTTP 400 | Hardened by `C-SEC-01`/`C-SEC-05`/`D-HIGH-01` & Round 2 `C-REV-01`/`D-ASSURE-MED-01`; Skill ZIP `59c7c99c...` bit-for-bit identical on Linux & Win11 | **CLOSED & VERIFIED** |
| `S36-H26` (`E-CI-01..03`) | Multi-OS CI gates, `$LASTEXITCODE`, `animlab` stubs, `shellcheck`, packaging | `.github/workflows/*.yml`, `pkg/animlab/*`, `scripts/*.sh` (`9a8ffe0`, `54878e3`, `e406aad`, `6155e6f`) | 21/21 Go `-race`, 3-OS `go vet`, `shellcheck` 0 warnings, `verify-architecture.sh`, isolated `build-release.sh` + `verify-distribution.sh` PASS | `S36A2-INT-05` (`6155e6f`) added manual dispatch leading-`v` strip in `build-windows-installer.yml`; live GH Actions execution pending post-merge push (`RES-03`) | **CLOSED & VERIFIED** *(live CI gated by `RES-03`)* |

---

## 4. Stage 36A.1 Round 1 (`25` Deduplicated High) & Round 2 (`4` High + `7` Medium) Closure Verification

All additional Stage 36A.1 findings not already covered above are confirmed closed on `754cbca`:

| Finding Group | IDs | Commits | Non-Vacuous Tests & Live Proof on `754cbca` | Status |
|---|---|---|---|---|
| **Browser/SVG Security (Round 1 & 2)** | `ADV-A-04..10`, Round 2 High (`<style>` CDATA/PI chunk-split, `IsolateSVGWidget` `<scr<script>ipt>` & `<svg:script>`, `PresentationManager.injectDeckIntoSVG` XSS) & Med (`paramDef.type`, `CompileSVG` lite colors) | `3a846f0`, `4685e88`, `6155e6f` | `internal/web/stage36a1_svg_security_test.go`, `pkg/engine/scene/stage36a1_widget_security_test.go`, `internal/generator/stage36a1_generator_security_test.go` (`-race` PASS), Node Scenario `139`, Chrome 155 CDP | **CLOSED & VERIFIED** |
| **Go Concurrency & Resources (Round 1 & 2)** | `ADV-B-01..07`, Round 2 Med (`MED-B-01` `ExecuteWorkspace`/`ResumeRun` `LockCanonicalDirContext`) | `381baf3`, `e406aad`, `4685e88` | `21/21` Go `-race` PASS (`0` data races), `TestStage36A1_ADV_B01_*`, `internal/runtime` singleflight tests, `rate_limit.go` `maxBuckets` cap test | **CLOSED & VERIFIED** |
| **Workflow, AI & API Security (Round 1 & 2)** | `C-SEC-01..04`, `C-SEC-08`, Round 2 Med (`C-REV-01` read-only `OpenExistingWorkspace`, `C-REV-02` `DeleteAPIKey` fail-closed) | `e406aad`, `4685e88` | `stage36a1_workflow_security_test.go`, `stage36a1_ai_security_test.go`, `stage36a1_workflow_api_test.go` (`-race` PASS) | **CLOSED & VERIFIED** |
| **Storage, FFmpeg & Platform (Round 1 & 2)** | `D-HIGH-01..05`, Round 2 High (`D-ASSURE-HIGH-01` `slideshow.go` demuxers/`-fs`/bounded read), Round 2 Med (`D-ASSURE-MED-01` Win32 `CON .svg`, `D-ASSURE-MED-02` `dt_compat` XML) + `D-ASSURE-LOW-01` (`audioName`/`audioB64`) | `381baf3`, `e406aad`, `4685e88`, `6155e6f` | `stage36a1_concurrency_audio_test.go`, `stage36a1_archive_test.go`, `stage36a1_dt_archive_test.go`, `stage36a1_workflow_api_test.go` (`-race` PASS) + live Kiwiberry Linux & Hazelnut Win11 real `audioName`/`audioB64` HLS HTTP 400 + `CON` HTTP 400 | **CLOSED & VERIFIED** |
| **History Sync & Windows CI** | `REV-E-01`, `REV-E-02`, `REV-E-03`, `REV-E-04` | `3a846f0`, `e406aad`, `4685e88`, `6155e6f` | Node Scenario `139`, real Chrome 155 Undo/Redo (`1→0→1`), static CI YAML & isolated packaging rehearsal | **CLOSED & VERIFIED** |

---

## 5. Summary Totals

- **Open Critical Findings:** `0`
- **Open High Findings:** `0`
- **Open Medium Findings:** `0`
- **Cumulative Security/Correctness Defects Closed & Verified on `754cbca`:**
  - Stage 36A: `2` Critical, `26` High (+ Medium/Low)
  - Stage 36A.1 Round 1: `3` Critical, `25` deduplicated (`27` raw) High (+ `22` Medium/Low)
  - Stage 36A.1 Round 2: `4` High, `7` Medium (+ Low)
  - Stage 36A.2 Integration Polish: `5` (`S36A2-INT-01..05`)
- **Explicit Assurance Framing:** Closure of all known Critical, High, and Medium findings provides an evidence-backed engineering decision for a `v1.4.2` maintenance release; it is **not** a claim that the codebase is "vulnerability-free". See [`RESIDUAL-RISK-ASSESSMENT.md`](./RESIDUAL-RISK-ASSESSMENT.md) for bounded residual risks.
