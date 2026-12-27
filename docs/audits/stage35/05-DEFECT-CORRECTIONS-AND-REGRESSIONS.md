# Stage 35 — Complete Defect Corrections & Regression Suite Record

**Branch:** `stage35-comprehensive-platform-audit`  
**Audit Date:** 2026-12-27  
**Baseline `main` Commit (Untouched):** `513fb7fe03dbf6a406fc901584d9b12aabde13a6`  
**Deployed Stage 34A Host Commit (Untouched):** `6b59ef0ca84a1445245857ea480af720a0ce5032`

---

## 1. Consolidated Register of Defects Remediated (37 Total Findings)

### A. Rasterizer & Multi-Frame Small-Viewport Exports (`TODO-RAST-001`)
- **`RAST-01` (`TODO-RAST-001`, High — Fixed & Verified on Linux Chrome 155 & Windows 11 Chrome):**
  - **Root cause:** Chrome 155's headless Aura/Ozone window compositor throttles/stalls `BeginFrame` frame delivery after frames 4–5 when `--window-size=W,H` is small (`120×25`, `240×64`, `<= 480×128`), and `normalizeParams` previously rounded odd dimensions (`120×25 -> 120×26`, `333×111 -> 334×112`) for all formats instead of only H.264 `yuv420p` MP4.
  - **Fix (`internal/rasterizer/rasterizer.go`):** Preserved exact user-requested odd/even pixel dimensions in `normalizeParams`; added native single-frame `"png"` export in `ExportContext`; decoupled Chrome's outer OS window (`--window-size=max(W+160,800),max(H+200,600)`) + anti-occlusion compositor flags from exact `Emulation.setDeviceMetricsOverride(W, H, 1.0)` and `Page.captureScreenshot` `Clip{0, 0, W, H, Scale: 1.0}`; kept `-vf pad=ceil(iw/2)*2:ceil(ih/2)*2` exclusively on MP4 H.264 `yuv420p`.

### B. Go Engine, Applets, `CompileSVG` Parity (`UI-001`), `.sva` & Timeline
- **`ENG-01` & `ENG-02` (High/Medium — Fixed):** Recursive `deepCopyAny` for nested maps/slices in `Group.Metadata`, `CompositeDef`, `ComponentDef`, `ThemeConfig`, and `Snapshot`; deep-copy isolation across `SetGroupExtensionMetadata`, `GetSelection()`, and all getters/setters (`pkg/engine/scene/deepcopy.go`, `group.go`, `scene.go`).
- **`ENG-03` (High — Fixed):** Clipboard copy/paste deep-copies member payloads, remaps `Group.Slots`, assigns a unique `appletInstance` slug when pasting an applet group, and remaps `WidgetParameter.Targets` fan-out bindings (`pkg/engine/scene/clipboard.go`).
- **`ENG-04` (High — Fixed):** `RecordHistory()` and all 12 mutation methods honor `s.historySuppressed`; `Scene.RunAtomic` rolls back `history` and `historyIndex` cleanly on error (`pkg/engine/scene/history.go`, `scene.go`).
- **`ENG-05` & `DB-01` (Medium — Fixed):** `.sva` `SceneData` / `StudioState` now preserves `Theme *scene.ThemeConfig` across encode/decode and hardened ZIP validation against cumulative multi-entry ratio bombs and spoofed headers (`pkg/engine/sva/decoder.go`, `encoder.go`, `model.go`).
- **`ENG-06` (Medium — Fixed):** `timeline.EvaluateSceneAtTime` now honors `Flow.IsPlaying()`, `Flow.PlaybackMode` (`loop`/`once`/`pingpong`), `Glow.IsPlaying()`, `Ripple.IsPlaying()`, and `Node` `AnimDur`/`AnimDelay`/entry modes (`pkg/engine/timeline/evaluator.go`).
- **`ENG-07` / `UI-001` (High — Fixed):** Complete Go `CompileSVG` parity with JS `LiteEffects` and `SVGWidget` across all 5 `gauge-lite` styles (`hbar` exact height + single `"LABEL: VAL%"` readout without stacked bottom label, `vbar`, `segmented`, `level`, `ring`, `.lite-payload` classes, sorted ascending thresholds, `ShowGuide=false` `visibility="hidden"`), `text-lite` alignment/padding/letter-spacing, `flow-lite` `GenerateFlowLitePath` & `dashLen+gapLen` cycle, `perimeter-tracer` `ComputePerimeterDash`, `flash` `Repeat`, `Glow` `static`/`once`, `Node` entry keyframes, and `LiteEffect.Rotation` (`pkg/engine/scene/svg_compile.go`, `internal/web/static/js/svg-widget.js`).
- **`ENG-08`..`ENG-10` (Medium/Low — Fixed):** Finite float guards (`!math.IsNaN && !math.IsInf`) in `toFloat`, `SetCanvas` minimum/duration clamps, `HasAnyObjects()` checking `Images` and `LiteEffects`, dead-lock-safe `*Locked` naming helpers, and panic recovery in `protocol.Dispatch`.
- **`ENG-11`..`ENG-15` (High/Medium — Fixed):** `applets.Registry.Invoke` captures pre-apply snapshot before `RunAtomic` so partial mutations always roll back without nested-lock deadlock; `Registry.Preview` calls `PrepareParamsForScene` when `InstanceName == ""`; `lifecycle_helpers.go` derives live moved `x`/`y` from canvas geometry on update and enforces member lock checks; all 3 built-in applets recreate deleted slot members cleanly; `pkg/engine/ai` accepts `"applet"` alias, validates applet params during `ValidateActionPlan`, and aligns `MaxCanvasDimension` (`4096`) between `pkg/engine/ai` and `internal/ai`.

### C. Frontend Studio, UX, Accessibility & Layer Separation (`UI-002..006`, `ARCH-01`, `TODO-S27-005`)
- **`UI-002` (Medium — Fixed & Pixel-Verified in Chrome on Linux & Windows 11):**
  - `AppCoordinator.selectObject('group', id)` now delegates to `selectGroup(id)` and `applet-studio.js` invokes `selectGroup(grpId)`.
  - `FloatingPropertiesEditor._syncMultiBar()` reads authoritative `grp.members.length` (`(6 members)` / `(1 member)`).
  - `openFor()` clears stale `_clickCoords`, and `updatePosition()` docks `#floatingContextEditor` across rail-bounded viewport margins (`[52 .. winW - 52]`, dynamically fitting `300..380px` over side drawers or below/above `#svgContainer`) so auto-zoomed compact canvases (`320×180`, `280×280`, `260×340`, `120×25`) have **`0.0 px` overlap**.
- **`UI-003` (Medium — Fixed):** Escaped all dynamic `innerHTML` interpolations in `component-builder.js`, `app.js`, and `export-modal.js`.
- **`UI-004` (Medium — Fixed):** Added centralized `window.isBlockingModalOpen()` and `window.closeTopmostBlockingModal()` across all 8 Studio modals, blocking accidental canvas `Delete`/`Backspace`/nudge/`Ctrl+Z` shortcuts while a modal is open.
- **`UI-005` & `UI-006` (Low — Fixed):** `LiteEffects.deleteLiteEffect` clears active selection and syncs `ObjectGroups`; `AppCoordinator.coordinatePostRestore` restores `image` selections; fixed `previewImage` and `stillPreviewImage` DOM IDs on modal close.
- **`ARCH-01` (`TODO-ARCH-001`, Low — Fixed):** Removed all `document.getElementById` calls from `internal/web/static/js/engine-bridge.js`, routing control synchronization exclusively through `ControlStateAdaptor` and `SceneState`.
- **`TODO-S27-005` (Low — Fixed):** Added read-only **Server Access Policy & Output Storage** summary card (`#aiServerPolicySummaryCard`) inside AI Assistant Settings (`index.html`, `ai-assistant.js`).

### D. Security, Workflows, Persistence, Cross-Platform & Packaging
- **`SEC-01..06` (High/Medium — Fixed):** Documented in [04-SECURITY-AUDIT.md](file:///root/projects/svg-animator/docs/audits/stage35/04-SECURITY-AUDIT.md).
- **`WF-01..04` (Medium — Fixed):** Bounded async workflow runs + graceful shutdown (`WF-01`), recursive nested map merge + recursive `ParamString`/`ParamObject`/`ParamArray` unresolved theme-token check (`WF-02`), unconditional HTTP MCP host-path redaction (`WF-03`, including error responses, plus `64 MiB` JSON / `2 GiB` download caps in `cmd/sva-remote`), and rollback-safe stale `master.json`/`master.yml` removal on atomic batch update (`WF-04`).
- **`DB-02` (Medium — Fixed):** Transactional `SaveProject`, explicit `PRAGMA user_version = 1` schema migration stamping on `studio_library.db` and `workflow.db`, and exact `Version` / `HeadVersion` metadata on historical `GetComponent`.
- **`WIN-01` (Medium — Fixed, Discovered on Physical Windows 11):** Stripped optional UTF-8 BOM (`0xEF 0xBB 0xBF`, emitted by Windows PowerShell 5.1 `Set-Content -Encoding UTF8` and Notepad) when parsing `config.json` (`cmd/svg-animator/main.go`) and JSON/YAML workflow scripts (`pkg/engine/workflow/schema.go`).
- **`LAB-01` (Low — Fixed):** Replaced hardcoded historical ports `:8091`/`:8092` in `pkg/animlab/session_test.go` with dynamic pre/post listening-port preservation checks.
- **`TODO-S27-004` (Low — Fixed):** Added `-export-skill-bundle <zip>` to `cmd/svg-animator` and wired `svg-animator-skill-<version>.zip` + expanded cross-platform `go vet`/`go test` into `scripts/build-windows-installer.ps1` and `.github/workflows/build-windows-installer.yml`.

---

## 2. Regression Test Matrix Results

| Test Suite | Command | Result | Details |
| :--- | :--- | :--- | :--- |
| **Go Unit & Integration (`18/18` packages)** | `go test -count=1 ./...` | **PASS** | Includes `pkg/animlab`, `pkg/engine/*`, `internal/*`, `cmd/*`, `skills` |
| **Go Race Detector** | `go test -race -count=1 ./pkg/engine/... ./internal/... ./cmd/... ./skills/...` | **PASS** | Zero data races across engine, web, workflow, DB, rasterizer, CLI |
| **Static Analysis (Linux / Windows / macOS)** | `GOOS={linux,windows,darwin} go vet ...` | **PASS** | Zero warnings across all cross-platform packages |
| **WASM Engine + Node Regression Harness** | `./scripts/build-wasm.sh && node scripts/regression-harness.js` | **PASS (`133/133`)** | All 128 prior scenarios preserved + 5 new Stage 35 scenarios (`129–133`) |
| **Chrome 155 Small-Viewport Multi-Frame Suite** | `go test -v -run "TestNormalizeParams|TestSmallViewportMultiFrameExport_LiveChrome" ./internal/rasterizer/...` | **PASS (`6.62s`)** | `120×25`, `240×64`, `480×128`, `640×360`, mid-stream cancel on Chrome `155.0.8059.84` + FFmpeg `6.1.1` |
| **Isolated Kiwiberry Linux Chrome + E2E** | `stage35-live-verify` on `127.0.0.1:18095` | **PASS** | 23 Stage 34A DB projects migrated, `UI-001` & `UI-002` (`0 px` overlap), MCP workflow, 8 exports, `:8088` untouched |
| **Isolated Hazelnut Windows 11 Chrome + E2E** | `verify-win11.ps1` + `stage35-live-verify.exe` on `127.0.0.1:18095` | **PASS** | Stripped `PATH`, spaced paths, UTF-8 BOM `config.json`, `0 px` overlap, 0 orphan processes, `:8088` untouched |
