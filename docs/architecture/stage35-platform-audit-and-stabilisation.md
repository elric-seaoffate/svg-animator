# Stage 35 — Platform Audit, Stabilisation, SVG Sanitizer Canonicalisation & Compact-Viewport Architecture Notes

**Status:** Implemented, Tested & Independently Reviewed on branch `stage35-comprehensive-platform-audit` *(Pending Owner Merge & Deployment Approval; live `main` remains at `513fb7f` / deployed `6b59ef0`)*.

---

## 1. Architectural Invariants Reinforced in Stage 35

1. **Deep-Copy State & Snapshot Isolation (`pkg/engine/scene/`):**
   - Recursive `deepCopyAny` (`deepcopy.go`) clones arbitrarily nested `map[string]any` and `[]any` structures across `Group.Metadata` (e.g. `appletParams`), `CompositeDef`, `ComponentDef`, `ThemeConfig`, `ClipboardPayload`, `Image`, `Flow`, and `HistoryManager` snapshots so concurrent `Applet.Preview` reads, `PastePayload` clones, and `RunAtomic` rollbacks never share mutable backing maps or slices.
   - `Scene.RunAtomic` and `applets.Registry.Invoke` suppress intermediate history entries (`s.historySuppressed`) and restore pre-invocation scene + selection + history state atomically on validation errors or panics without nested `aiApplyMu` deadlocks.
2. **Zero-DOM Layer 3 WASM Bridge (`internal/web/static/js/engine-bridge.js`):**
   - All direct `document.getElementById` calls were removed from `engine-bridge.js` (`ARCH-01` / `TODO-ARCH-001`), routing control state synchronization through `ControlStateAdaptor` and `SceneState`.
3. **Go `CompileSVG` ↔ JS `LiteEffects` ↔ `SVGWidget` Runtime Hook Parity (`UI-001` / `ENG-07`):**
   - `pkg/engine/scene/svg_compile.go` now emits complete Stage 16C/16F runtime DOM hooks across all 8 `LiteEffect` kinds (`.lite-payload` across all 5 `gauge-lite` styles plus `pulse`/`flash`/`radar-lite`, `data-gauge-direction="forward"|"reverse"`, logical `data-cell-index`, `.lite-text-box` / `.lite-text-element` + 10 curated font stacks, `.lite-osc-screen` / `.lite-osc-wave`, and ascending threshold evaluation).
4. **Rail-Bounded Non-Overlapping Floating Inspector (`UI-002`, `context-editor.js`):**
   - `#floatingContextEditor` retains its `380px` CSS baseline width (`style.css`) while dynamically docking into available rail-bounded side-drawer or vertical margins (`[52 .. winW - 52]`, narrowing inline width `300..380px` only when needed) so auto-zoomed compact canvases (`320×180`, `280×280`, `120×25`) achieve `0 px²` canvas overlap while keeping both `48px` vertical icon rails unobstructed.
5. **Chrome 155 Headless Small-Viewport Decoupling (`TODO-RAST-001`, `internal/rasterizer/rasterizer.go`):**
   - Chromium's outer Aura/Ozone window is floored at `max(W+160, 800) × max(H+200, 600)` with anti-occlusion headless compositor flags so `BeginFrame` delivery never stalls on compact banners/buttons (`<= 480×128`), while `Emulation.setDeviceMetricsOverride(W, H, 1.0)` and `Page.captureScreenshot` `Clip{0, 0, W, H, 1.0}` preserve exact odd and even pixel dimensions (`120×25` PNG/APNG/WebP; `-vf pad=ceil(iw/2)*2:ceil(ih/2)*2` exclusively for H.264 `yuv420p` MP4).
6. **Canonical XML/HTML5-Aligned SVG Sanitization (`internal/web/svg_sanitize.go`):**
   - Eliminated raw-copy tag fast paths and parser-differential states (`<?...>` HTML5 bogus comments, `<!-->`/`<!--->`/`--!>` abrupt comments, unquoted-attribute quote desync, self-closing `<style/>`, outer HTML/CDATA, and CSS entity/hex-escape/comment-merge tricks), canonically re-serializing validated `<svg>...</svg>` trees and pairing server sanitization with client `DOMParser` (`image/svg+xml`) + `document.importNode` thumbnail mounting (`component-library.js`).
7. **Windows UTF-8 BOM & Process Job Object Hardening (`WIN-01`, `WIN-JOB-01`):**
   - Stripped optional UTF-8 BOM (`0xEF 0xBB 0xBF`, emitted by Windows PowerShell 5.1 and Notepad) from `config.json` and JSON/YAML workflow scripts, and attached Windows `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` immediately after `flag.Parse()` across all server, desktop, and CLI modes.
