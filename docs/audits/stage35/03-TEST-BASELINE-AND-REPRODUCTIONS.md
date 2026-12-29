# Stage 35 — Baseline Test Results & Empirical Defect Reproductions

- **Branch:** `stage35-comprehensive-platform-audit` (branched from `main` `513fb7fe03dbf6a406fc901584d9b12aabde13a6`)
- **Timestamp:** `2026-12-26T18:18:04Z`

---

## 1. Pre-Fix Baseline Test Suites

| Suite | Result | Details |
|---|---|---|
| **Node / WASM Regression Harness** (`node scripts/regression-harness.js`) | `PASS` (`128/128` scenarios, `REG-03 PASS`) | Existing Stage 3–34A WASM scenarios green prior to Stage 35 changes. |
| **Go Unit Test Suite** (`go test -count=1 ./...`) | `17/18` packages `PASS`, `1` `FAIL` (`pkg/animlab`) | `pkg/animlab.TestBrowserSessionLifecycle` (`session_test.go:174`) failed Check 5 because it hardcoded historical Kiwiberry ports `:8091` and `:8092` (`:8088` and `:8093` were listening) instead of diffing pre-test vs post-test listening services (`LAB-01`). |

---

## 2. Empirical Pre-Fix Reproduction of `TODO-RAST-001` (`RAST-01`)

Executed compiled `internal/rasterizer` test binary against real Google Chrome `155.0.8059.84` + FFmpeg `6.1.1` on Kiwiberry (`192.168.100.40`, isolated `/tmp/` temp dir; live Studio `:8088` untouched):

1. **Odd-Dimension Silent Padding (`TestNormalizeParams_PreservesExactRequestedDimensions`):**
   - Input: `120 × 25` (`12` FPS, `1.0 s`)
   - Pre-fix output: `FAIL — expected exact dimensions 120x25, got 120x26` (`normalizeParams` incremented odd dimensions unconditionally for all formats, not just H.264 `yuv420p` MP4).
2. **Chrome 155 Multi-Frame Small-Viewport Hang (`TestSmallViewportMultiFrameExport_LiveChrome`):**
   - **`120 × 25` at `10` FPS (`10` frames):**
     `ExportBundleContext(120x25) failed after 25.132s at frame 4 (Streaming & encoding frame 4 of 10): frame capture failed: failed capturing frame 4: context deadline exceeded`
   - **`240 × 64` at `12` FPS (`12` frames):**
     `ExportBundleContext(240x64) failed after 25.129s at frame 5 (Streaming & encoding frame 5 of 12): frame capture failed: failed capturing frame 5: context deadline exceeded`
   - **Confirmed Root Cause:** Passing `--window-size=120,26` or `--window-size=240,64` causes Chrome 155's Aura/Ozone headless window manager to clamp/occlude the top-level window frame below minimum window decorations, starving compositor `BeginFrame` scheduling after frames 4–5 while `Page.captureScreenshot` awaits the next composited frame.

---

## 3. Source-Confirmed Pre-Fix Reproductions (`UI-001`, `UI-002`, `ENG-01..15`, `SEC-01..06`, `WF-01..04`, `DB-01..02`)

- **`UI-001` / `ENG-07` (`pkg/engine/scene/svg_compile.go:1018-1055`):**
  - `gauge-lite` `hbar` squashes height via `barH := math.Min(h*0.42, 24)` (`36 px` -> `15.12 px`), emits `<text y="y0-6">` above the bar PLUS a duplicate bottom label `<text y="cy+min(w,h)*0.48">` that collides with `network-link-status`'s packet flow line, conflates `level` with `hbar`, routes `vbar` and `segmented` into `ring` circles, and evaluates unsorted `Thresholds`.
- **`UI-002` (`internal/web/static/js/{coordinator,applet-studio,context-editor}.js`):**
  - `AppCoordinator.selectObject('group', groupId)` sets `activeType = 'group'` without populating `selectedItems`, so `_syncMultiBar()` displays `(1 members)` even for 6–12 member applet groups, and `FloatingPropertiesEditor.updatePosition()` centers/overlaps `#floatingContextEditor` (`320 px` wide) directly over compact `280×280`, `320×180`, `260×340`, and `120×25` canvases.
- **`ENG-01` & `ENG-02` (`pkg/engine/scene/deepcopy.go:15`, `group.go:469`):**
  - `deepCopyMetadata` copies top-level map entries shallowly, so `Group.Metadata["appletParams"]` (`map[string]any`) aliases across Undo/Redo snapshots, and `SetGroupExtensionMetadata` mutates `grp.Metadata` in-place while `Applet.Preview` reads `baseScene.GetAllGroups()`.
