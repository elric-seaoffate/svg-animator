# Stage 36A — Consolidated Defect Findings Register

**Audit Date:** `2026-12-30` (UTC)  
**Sources:** Fresh baseline static/test runs + 5 independent read-only domain reviewers (`A` Go Engine, `B` Browser Studio & WASM, `C` Components/Applets/Workflows/AI, `D` Security/Persistence/Export, `E` Build/Distribution/Tests/Docs).  
**Remediation Commits (Branch `stage36a-maintainability-audit`):**
- Checkpoint 1 (Discovery & Inventory): `5c9790c`
- Checkpoint 2 (Go Engine, Security, Rasterizer, Workflow, AI, Cross-OS): `9a8ffe0`
- Checkpoint 3 (Browser Studio, WASM, Agent Skill Parity, CI & Packaging): `54878e3` + `2ec4055`
- Post-Review Remediation (Reviewers B & C): `1acfbef` (5/5 independent reviewers APPROVED / APPROVED WITH OBSERVATIONS)

## Status Legend
- `DISCOVERED` — Confirmed by static inspection / baseline run
- `REPRODUCED` — Verified by failing test or concrete reproduction
- `CORRECTED` — Fix implemented on `stage36a-maintainability-audit`
- `TESTED` — Targeted regression test added & verified green (and/or live E2E verified)
- `INDEPENDENTLY REVIEWED` — Verified by fresh post-fix independent reviewer (updated in Step D)
- `DEFERRED` — Intentionally deferred to Stage 36B (with documented rationale in `docs/roadmap/TECHNICAL-DEBT-REGISTER.md`)

---

## 1. CRITICAL Findings (2 — Both `CORRECTED` & `TESTED`)

| ID | Orig ID | Files / Lines | Problem Description | Verification Evidence | Status |
|---|---|---|---|---|---|
| `S36-C01` | `D-01` | `internal/web/svg_sanitize.go` | Inside `<style>`, `sanitizeCSSChunk` unescaped `&lt;/style&gt;&lt;img...&gt;` / `\3c` to raw `<...>` markup when `hasDangerousCSS` triggered (Stored/Reflected XSS). | `internal/web/stage36a_security_test.go` (`TestStage36A_D01_SanitizeStyleEntityAndCSSEscapeXSS`) — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-C02` | `REV-B-01` | `internal/web/static/js/widget-export-modal.js:72-84` | Called nonexistent `EngineBridge.getGroups()` / `AppCoordinator.getGroups()` instead of `listGroups()` / `getAllGroups()`, blocking Widget Export for every group, Semantic Group Mapping, Composite, and Compiled Go Applet. | Node Scenario `134` PASS (`2ec4055`) + Live Chrome 155 Studio E2E (`wxErrVisible: false` on `cpu-server-status` applet `group-1`, visually verified screenshot). | `INDEPENDENTLY REVIEWED` |

---

## 2. HIGH Findings (26 Deduplicated — All 26 Addressed)

| ID | Orig ID | Files | Summary of Fix | Verification Evidence | Status |
|---|---|---|---|---|---|
| `S36-H01` | `A-01` | `pkg/engine/scene/{stage23_authoring,component_builder}.go` | Eliminated unlocked map/slice reads after `RUnlock` and added `ok` checks after `Lock` to prevent ghost group resurrection. | `pkg/engine/scene/stage36a_audit_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H02` | `A-02` | `pkg/engine/scene/selection.go`, `deepcopy.go` | Added `DeepCopySelection` on all selection getters/mutators so `Items` slice never aliases outside `s.mu`. | `pkg/engine/scene/stage36a_audit_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H03` | `A-03` | `pkg/engine/scene/ai_apply.go` | Added panic-safe defer rollback + selection & history restoration on error/panic (cross-caller lock redesign tracked in `DEBT-02`). | `pkg/engine/scene/stage36a_audit_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H04` | `A-04` | `pkg/engine/scene/lite_effect.go` | Deep-copy `existing` (including `Thresholds`) prior to `ValidateLiteEffect` so rejected updates never corrupt live state. | `pkg/engine/scene/stage36a_audit_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H05` | `A-05` | `pkg/engine/scene/component_builder.go` | Track baseline/current dimensions so repeated `ApplyInstanceOverrides` never scales members exponentially. | `pkg/engine/scene/stage36a_audit_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H06` | `A-06`/`D-06` | `pkg/engine/sva/decoder.go`, `pkg/engine/scene/dt_compat.go` | Overflow-safe `uint64` size/ratio checks before `int64` cast; early return on `> DTMaxArchiveEntries` and bounded reads. | `pkg/engine/sva/stage36a_security_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H07` | `A-07` | `pkg/engine/scene/widget_raster.go` | Added `image.DecodeConfig` pixel ceiling check before decoding raster data URIs (prevents decompression OOM bomb). | `pkg/engine/scene/stage36a_audit_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H08` | `D-02` | `internal/web/server.go`, `internal/generator/generator.go` | Always run `sanitizeSVGMarkup(svgText)` before writing `index.html`; strict `sanitizeCSSDuration`, `sanitizeXMLCommentText`, `sanitizeBase64Payload`, escaped `instanceID`. | `internal/generator/stage36a_generator_test.go`, `internal/web/stage36a_security_test.go` — PASS (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H09` | `D-03` | `internal/web/svg_sanitize.go` | Blocked external `url(https://...)` on SVG presentation attributes (`filter`, `fill`, `stroke`, `clip-path`, `mask`, `marker-*`, `cursor`) and SMIL `style` mutations. | `internal/web/stage36a_security_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H10` | `D-04` | `internal/rasterizer/rasterizer.go` | Rewrote `fanOutDistributor` with derived context cancel, mutex-guarded `worker.err`, `closeChOnce`, `Abort()`, and single-reap `waitOnce`. | `internal/rasterizer/stage36a_fanout_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H11` | `D-05` | `internal/web/agent_api.go`, `internal/rasterizer/rasterizer.go` | Added 256 MiB pre-read ceiling in `agent_api.go` and 64 KiB `limitedBuffer` on FFmpeg subprocess stderr (streaming refactor in `DEBT-11`). | `internal/rasterizer/stage36a_fanout_test.go`, `internal/web` `-race` — PASS (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H12` | `REV-B-02` | `internal/web/static/js/ripples.js` | Replaced nonexistent `FloatingContextEditor.open()` with `syncFromActiveObject()` / `openFor('ripple', rp.id)`. | Node Scenario `135` PASS + Live Chrome 155 Studio E2E (`rippleEditedRadius: 72`, 0 errors). | `INDEPENDENTLY REVIEWED` |
| `S36-H13` | `REV-B-03` | `internal/web/static/js/component-builder.js` | Switched target picker to `EngineBridge.listGroups()` / `AppCoordinator.getAllGroups()`. | Node Scenario `135` PASS + Live Chrome 155 (`groupCount: 1`). | `INDEPENDENTLY REVIEWED` |
| `S36-H14` | `REV-B-04` | `internal/web/static/js/studio-auth.js` | Fixed `ProjectManager.refreshProjectsList()` (plural) + added `__svaAuthFetchWrapped` idempotency guard. | Node Scenario `138` PASS (`54878e3`). | `INDEPENDENTLY REVIEWED` |
| `S36-H15` | `REV-B-05` | `js/{engine-bridge,history,coordinator}.js` | Synced Stage 18 paired numeric & optical/camera controls, added `HistoryManager.recordExternalGoMutation()` called by `syncFromGoSnapshot`, added `updateCanvas` in `history.js`. | Node Scenario `136` PASS (`2ec4055`). | `INDEPENDENTLY REVIEWED` |
| `S36-H16` | `REV-B-06` | `internal/web/static/js/svg-widget.js` | Escaped `<`, `>`, `&`, U+2028/U+2029 in embedded manifest JSON; added `sanitizeMountedSVG()` DOM/string sanitizer on `mount()`. | Node Scenario `137` PASS (`54878e3`). | `INDEPENDENTLY REVIEWED` |
| `S36-H17` | `REV-B-07` | `internal/web/static/index.html` | Loaded `js/svg-widget.js` before `context-editor.js` and `app.js`; updated script order parity to 37/37. | Node Scenarios `74` & `138` PASS + Live Chrome 155 (`svgWidgetLoaded: true`). | `INDEPENDENTLY REVIEWED` |
| `S36-H18` | `REV-B-08` | `js/{app,stage}.js` | Resolved camera target positions via `window.Effects || window.EffectsEngine`. | `54878e3` + Node harness `138/138` PASS. | `INDEPENDENTLY REVIEWED` |
| `S36-H19` | `REV-B-09` | `js/{workflow-studio,app,applet-studio,component-library}.js` | Replaced unsafe `innerHTML` task rows with `textContent` DOM builders; escaped diagnostics fields; added full attribute/URI SVG sanitization in preview boxes. | `54878e3` + Node harness `138/138` PASS. | `INDEPENDENTLY REVIEWED` |
| `S36-H20` | `REV-B-10` | `internal/web/static/js/stage.js` | Fixed `EngineBridge.getSceneState()` (instead of `getSnapshot()`) and `FloatingPropertiesEditor || FloatingContextEditor`. | `54878e3` + Node harness `138/138` PASS. | `INDEPENDENTLY REVIEWED` |
| `S36-H21` | `C-01`/`C-02` | `pkg/engine/workflow/catalogue.go`, `internal/workflow/executor.go` | Implemented `group.create`, wired `flow.create` `from`/`to` node resolution, aligned `optics.configure` schema & executor, wired `presentation.slide.add` `camera`. (`export.media` workflow unification tracked in Stage 36B). | `internal/workflow/stage36a_workflow_test.go` (`TestStage36A_C01_C02_...`) — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H22` | `C-03`/`C-04` | `internal/workflow/{checkpoints,executor}.go` | Keyed checkpoint filenames per `(stage, task)` to stop clobbering, propagated checkpoint errors, added scene rollback on task retry. | `internal/workflow/stage36a_workflow_test.go` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H23` | `C-12` | `internal/workflow/dt_telemetry.go` | Fixed `group-group-1` double-prefix so `SemanticTarget` emits exact `group-1`. | `TestStage36A_C12_DTTelemetryDoesNotDoublePrefixGroupID` — PASS under `-race` (`9a8ffe0`). | `INDEPENDENTLY REVIEWED` |
| `S36-H24` | `C-17`/`C-18` | `internal/ai/keystore_unix.go`, `js/ai-assistant.js` | Added 4s `context.WithTimeout` to `secret-tool` D-Bus calls (`C-18`); wired `syncSettingsForm()` to restore `#aiIncludeContextChk` from persisted `allowContextSharing` while preserving `ErrRemoteConsentRequired` precedence (`DEBT-14` for dedicated Settings toggle). | `internal/ai` `-race` PASS (`9a8ffe0`, `54878e3`). | `INDEPENDENTLY REVIEWED` |
| `S36-H25` | `C-22`/`C-28` | `internal/web/workflow_handlers.go`, `internal/workflow/mcp.go`, `skills/svg-animator/references/*.md` | Applied `category` filter when `projectId != ""` in REST & MCP; reconciled all 11 nonexistent skill IDs, 6 invalid `lite.create` params, routes, `.dtpack` filenames, and `PermissionScope` names in embedded skill references. | `TestStage36A_C22_C27_...`, `skills/stage36a_skill_parity_test.go` — PASS under `-race` (`9a8ffe0`, `54878e3`). | `INDEPENDENTLY REVIEWED` |
| `S36-H26` | `E-CI-01..03`, `E-TEST-01`, `E-BUILD-01` | `.github/workflows/*.yml`, `pkg/animlab/{cpu_other,cpu_linux,session,session_test}.go` | Dynamic tag version derivation + full race & 138-scenario Node CI gates; retired push trigger on legacy Windows workflow; added non-Linux `animlab` stubs (Windows/Darwin `go vet` PASS); env-gated live SSH test behind `SVA_ANIMLAB_SSH_HOST`. | Linux/Windows/Darwin `go vet` 0 errors; `pkg/animlab` `-race` PASS (`9a8ffe0`, `54878e3`). | `INDEPENDENTLY REVIEWED` |

---

## 3. Remediated Medium & Low Findings (Stage 36A)

All surgical Medium & Low items listed in Section 3 of the Stage 36A plan were remediated and verified in Checkpoints 2 & 3 (`9a8ffe0`, `54878e3`, `2ec4055`), including:
- **Go Engine (`A-08..A-17`):** `NaN`/`Inf` guards in `flowpath.go`/`timeline.go`, `ComposePolygons` degenerate check, `SetLayers` two-phase validation, `HistoryManager` marshal error + eviction zeroing, `UpdateThemeTokens` single lock, `Scene.SetState` selection reset, `Widget.GenerateGuide` read-only copy, `ResolveParameterConflict` multi-target preservation, multi-node clip/mask cycle guard, `"play"` reserved group alias, fail-closed `sva.checkVersionCompatibility`, removed shadowed `min`.
- **Browser Studio (`REV-B-11..17`, `REV-B-19`, `REV-B-22`):** `Stage.fitToScreen()`, `Stage.init()` idempotency, `EngineBridge.init()` 5s timeout + listener cleanup, `AppCoordinator.showNotification` / `clearSelection()`, `LayersUI.render()`, `PresentationManager.syncFromEngine()`, null-safe DOM setters (`still-export-modal.js`, `app.js`), `customColorPickerModal` Escape registration, `role="dialog" aria-modal="true"` on all 9 previously missing blocking modals, and `aria-label`/`title` on workflow run controls.
- **Workflows, Applets, AI & `sva-remote` (`C-05`, `C-08`, `C-09`, `C-11`, `C-13..15`, `C-19..20`, `C-23..27`):** `standalone` `groupsByName` + resize err, `PlanImpact` `NextVersion` & `mergeParamMaps`, `ReadRegularFileSafe` + `atomicWriteFileSafe`, all 9 slideshow frame styles + dead code removal, `.dtpack` sceneKey normalization, `Registry.Preview` mode normalization, deduplicated `UNRESOLVED_THEME_TOKEN` + partial `mode: "update"` thresholds, pre-delete AI config validation, presentation actions in `proposalSystemPrompt`, independent `TokenID` + fail-closed expiry + reject negative TTL, post-auth `NewSharedLibraryStore`, `master.{yaml,yml,json}` detection + `X-Artifact-SHA256`, MCP `resources/read` path redaction, and `sva-remote` early `--out` check + non-zero MCP error exit.
- **Security, Runtime & Persistence (`D-07..09`, `D-12..14`, `D-16..19`, `D-21`, `D-23`):** `waitForImagesJS` `EvalAwaitPromise` + 3s timeout, IPv6 `net.JoinHostPort`, `MatchesFileURL` reject host/query/fragment, `pending-open` stat+LimitReader, startup `agent-render-*` sweep, `DiscoverDependencies` mutex, pre-render `bundleCount` cap + `reValidJobID`, async `OpenBrowser` child reap, `handleImportSVA` `RemoveAll()`, cached `HasUserCached()`, `:443`/`:80` origin normalization, `AudioB64` cap, `generator.Run` temp dir.
- **Build, Parity & Docs (`E-DEP-01..02`, `E-PKG-03..04`, `E-SCRIPT-01/04`, `E-DOC-01..03`):** Regenerated `widget-runtime-manifest.json` + automated Go parity tests (`skills/stage36a_skill_parity_test.go`, `internal/recoverycheck/stage36a_parity_test.go`), `.deb` `prerm` + `container-compat.conf` purge, Windows `$OutDir` cleanup, `--purge-data` unsafe-path guard, `0` `shellcheck` warnings, `README.md` (`Go 1.26.0+` + Windows WASM), sanitized `docs/release_notes.md`, and updated `INSTALLATION-TEST-REPORT.md`.

---

## 4. Intentionally Deferred Items (`DEFERRED` → Stage 36B+)

All structural monolith decompositions and larger architectural refactors (`DEBT-01` through `DEBT-14` — including `app.js`, `engine-bridge.js`, `commands.go`, `svg-widget.js`, `stage.js`, `server.go`, `executor.go`, `workflow_handlers.go`, `widget.go`, warm Chromium pool, CI browser E2E, modal focus traps, and `cmd/` lab cleanup) are formally tracked with full 13-field records in [`docs/roadmap/TECHNICAL-DEBT-REGISTER.md`](../../roadmap/TECHNICAL-DEBT-REGISTER.md).
