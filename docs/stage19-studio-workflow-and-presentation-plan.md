# Stage 19 — Studio Workflow, Project Reliability and Presentation Plan

**Project:** SVG Animator Studio  
**Programme:** Stage 19 — Studio Workflow and Presentation  
**Architecture & Planning Lead:** Gemini Neon  
**Implementation Lead:** Hydrogen  
**Verified Repository Baseline:** Branch `main`, Commit `8c3c8e2` (Stage 18-M2 Extended Camera Rig, Multi-Stop Journeys, Pin to Viewport, Optical Coordination & Draft Preview Export — **USER ACCEPTED**, clean working tree)  
**Authorisation Status:** User Approved (All 3 Planning Decisions Confirmed) — Stage 19-M1 Ready for Hydrogen Implementation (Awaiting Explicit User Launch)

---

## 1. Executive Summary & Architectural Scope

SVG Animator Studio has completed a substantial period of creative and technical feature expansion:

- **Stage 16 (`16A`–`16F`):** Widget Maker, Low-Load Effects (`perimeter-tracer`, `pulse`, `flash`, `flow-lite`, `radar-lite`, `gauge-lite`, `oscilloscope-lite`, `text-lite`), Semantic Group Mappings, Reusable Composite Templates, and Component Builder. **These capabilities remain strictly feature-frozen during Stage 19** while the user evaluates them in practical use (allowing only regression verification and genuine bug corrections).
- **Stage 17 (`17-M1`–`17-M3`):** Animation export correctness, deterministic `setAnimTime(ms)` evaluation, timeline scrubbing, frame stepping (`±1` frame), timing controls, entrance effects (`fade-in`, `scale-in`, `slide-up`), and multi-selection animation sequencing (**Set Start to Playhead** and **Stagger Selected**).
- **Stage 18 (`18-M1`–`18-M2`, User Accepted at `8c3c8e2`):** Seven animated Optical Effects (Focus Pull, Tilt-Shift, Directional Motion Blur, Vignette, Colour Grading, Chromatic Aberration, Bounded Bloom) operating across the full `#scene-world` scope, an extended 13-mode Camera Rig with multi-stop camera journeys (`2..16` stops), `Pin to Viewport` camera-fixed `#scene-hud-layer` overlays, camera/optical coordination, and general-purpose **Export Draft Preview…**.

Before any future Windows/Linux desktop packaging programme is considered, **Stage 19** consolidates the core Studio authoring experience and establishes a first-class **Presentation and Production Workflow** across **two focused, implementation-ready development milestones**:

1. **Stage 19-M1 — Studio Workflow and Project Reliability:** Eliminates concrete data-loss and round-trip defects in `.sva` packaging and Go/WASM Undo/Redo snapshots, introduces dirty-state tracking and crash/reload recovery, and upgrades multi-object manipulation (mixed-type alignment/distribution, group/multi-selection bounding-box resizing, keyboard nudging for all object families, and node rotation).
2. **Stage 19-M2 — Presentation and Production Workflow:** Introduces an authoritative multi-slide/scene **Presentation Deck & Storyboard** model (`PresentationConfig` / ordered `PresentationSlide` checkpoints or multi-scene slides) that integrates seamlessly with Stage 17 animations and Stage 18 Camera Rig / Optical Effects, complete with live fullscreen Studio presentation mode, keyboard/click step navigation, animated slide-to-slide transitions, and self-contained interactive HTML presentation & video deck export.

---

## 2. Verified Repository Baseline & Capability Classification

### 2.1 Repository Baseline
- **Git Branch:** `main`
- **HEAD Commit:** `8c3c8e2` (`Stage 18-M2: Complete live verification, fix HUD/checkpoint checks and update report`)
- **Working Tree:** Clean (`git status -s` empty)
- **Live Kiwiberry Target:** `http://192.168.100.40:8088/` (active service, zero orphan Chromium/FFmpeg processes)

### 2.2 Master Capability Classification Table

| Subsystem / Feature Area | Classification | Source Evidence & Verification Notes |
| :--- | :--- | :--- |
| **Canvas, Grid, Background & Non-Destructive Crop/Snip** | **Implemented** | `pkg/engine/scene/scene.go:1410-1770`, `internal/web/static/js/stage.js:63-142, 1900-2050`. Supports `20×20` to `3840×3840` canvas, grid snap, named background crop versions, snip extraction, and baking. |
| **Diagram Shapes (`DiagramNodes`) & Shape Registry** | **Implemented** | `pkg/engine/geometry/`, `js/shape-registry.js`, `js/nodes.js`. 32 vector shapes, text/subtext, stroke/fill, entrance animations (`fade-in`, `scale-in`, `slide-up`), `pulse-border`, `float`, `pinToViewport`. |
| **Node Rotation & On-Canvas Resize Handles** | **Incomplete** | `LiteEffect` supports `Rotation` (`-360..360°`, `model.go:667`), but `Node` (`model.go:293-323`) and `Image` (`model.go:529-553`) lack a `Rotation` field and on-canvas resize/rotate handles (sizing is slider-only). |
| **Data Flows (`DataFlows`) & Low-Load Effects (`LiteEffects`)** | **Implemented** | `pkg/engine/scene/flow.go`, `lite_effect.go`, `js/flows.js`, `js/lite-effects.js`. Full curvature, orthogonal routing, node attachment, and 8 low-load effect kinds. |
| **Multi-Selection Alignment & Distribution** | **Incomplete** | `pkg/engine/scene/transform.go:69-322` (`AlignNodes`, `DistributeNodes`) and `js/coordinator.js:962-1062` only align/distribute `SelectionNode` (`getSelectedNodeIds()`). `LiteEffects`, `Images`, `Glows`, `Ripples`, and `Groups` cannot be aligned or distributed! |
| **Keyboard Arrow Nudging for Non-Node Objects** | **Incomplete** | `js/coordinator.js:885-960` (`moveSelectedNodes`) only moves `group` or `node` selections. Single or multi-selected `LiteEffect`, `Image`, `Glow`, `Ripple`, or `Flow` objects do not respond to keyboard arrow nudging. |
| **Unified Layer Stack, Visibility, Lock & Z-Order** | **Implemented** | `pkg/engine/scene/layer.go`, `js/layers-ui.js`. Contiguous group coalescing, visibility/lock inheritance, Bring to Front / Send to Back / Forward / Backward. |
| **SQLite Project Save/Load (`/api/projects/*`)** | **Implemented** | `internal/db/sqlite.go:167-239`, `js/projects.js:670-965`. Round-trips full `schema_json` including Stage 18 camera/optics and `controls` map. |
| **Native `.sva` Package Export/Import (`pkg/engine/sva/`)** | **Defective** | `pkg/engine/sva/encoder.go:460, 607-714` calls `extractSceneConfigsFromControls`, which reads obsolete control IDs (`startZoomSlider`, `endZoomSlider`, `swaySlider`, `breatheSlider`, `exportDurationInput`) and overwrites/drops Stage 18 camera & optical properties when `Controls` is present! Also `sva/model.go` `ScenePayload` omits `Composites`, `CompositesCounter`, and `LiteEffectsCounter`. |
| **Unsaved Changes (`isDirty`) & Crash/Reload Recovery** | **Defective** | `js/projects.js:558-572` only shows `(Unsaved)` when `currentProjectId <= 0`. Once saved, further edits show no dirty indicator (`*`), there is no `beforeunload` guard, and `loadProject`/`importSVA`/`resetToNewProject` overwrite unsaved work without confirmation or `localStorage` autosave recovery. |
| **Go/WASM Undo/Redo History Synchronization** | **Defective** | `js/history.js:590-628` calls `EngineBridge.undoHistory()`, which calls `EngineBridge.syncFromEngineSnapshot(res.snapshot)` (`js/engine-bridge.js:1358-1470`). `syncFromEngineSnapshot` only updates 6 DOM inputs (`canvasWidthInput`, `canvasHeightInput`, `canvasPatternSelect`, `cameraMotionSelect`, `effectSelect`, `chkModuleFrame`) and then calls `ControlStateAdaptor.syncFromDOM()` — reading stale DOM values back into `SceneState.controls` instead of restoring the ~240 camera/optical/frame/grid DOM controls from the snapshot! |
| **Presentation Mode / Multi-Slide Storyboard Workflow** | **Incomplete** | Currently, `btnDownloadHTML` (`js/app.js:7637-7678`) only wraps a single static/looping SVG in a minimal HTML shell, and `chkModuleFrame` renders a decorative picture frame. There is no multi-slide/scene presentation deck, no camera/timeline step navigation, no fullscreen presenter mode, and no slide transition system. |

---

## 3. End-to-End Studio Workflow Assessment (Scenarios A, B, C, D)

### 3.1 Scenario A — Structured Diagram Scene
- **Walkthrough:** Created a 1280×720 canvas with a blueprint grid, added 8 diagram nodes across 3 tiers (Gateway, Service Cluster, Database), connected them with curved and orthogonal Data Flows, added Text Lite titles and annotations, grouped the Service Cluster, aligned the top tier, and scrubbed the 10s timeline.
- **Strengths:** Node creation, preset extraction/application, flow attachment to node anchors, group creation (`Ctrl+G`), and Stage 17 stagger sequencing (**Stagger Selected**) are fast and deterministic.
- **Friction & Defects Found:**
  1. **Mixed-Selection Alignment Failure:** Selecting 2 Diagram Nodes and 1 Text Lite label (or 2 Gauge Lite widgets) and clicking **Align Top** or **Distribute Horizontally** fails with `"Select at least 2 unlocked shapes to align"` (`coordinator.js:972`) because alignment only inspects `getSelectedNodeIds()`.
  2. **Coordinate System Split (`%` vs `px`):** `Node`, `Flow`, `Glow`, `Ripple`, and `Image` store positions in canvas percentage (`0..100%`), whereas `LiteEffect` (`text-lite`, `gauge-lite`, `radar-lite`, etc., except `flow-lite` points) stores `X, Y` in canvas pixels (`0..1280`, `0..720`). While `stage.js` converts between `%` and `px` during pointer drag, `pkg/engine/scene/group.go` (`MoveGroup` / `GetGroupBounds`) and `transform.go` need unified bounding-box math across both coordinate spaces.

### 3.2 Scenario B — Animated Technical or Explainer Scene
- **Walkthrough:** Combined entrance animations (`slide-up`, `scale-in`) on diagram nodes with `flow-lite` paths, `radar-lite` pings, `gauge-lite` indicators, `oscilloscope-lite` waveforms, and `text-lite` typewriter callouts over a 14s timeline.
- **Strengths:** Stage 17-M2/M3 playhead scrubbing, `±1` frame stepping, and **Set Start to Playhead** make timing coordination across families much easier than manual slider entry.
- **Friction & Defects Found:**
  1. **Arrow-Key Nudging Restricted to Nodes/Groups:** Pressing arrow keys (`ArrowLeft`/`Right`/`Up`/`Down`) when a `text-lite`, `gauge-lite`, `image`, `glow`, or `ripple` is selected does nothing because keyboard nudging routes to `AppCoordinator.moveSelectedNodes()`.
  2. **No Visual Timeline Summary of Object Delays/Durations:** While the playhead scrubs smoothly, authors working on a 15–30 object explainer scene must click each object individually to inspect its `Start Delay` and `Duration`, with no quick scene-timing overview or presentation step markers.

### 3.3 Scenario C — Photo/Image-Driven Cinematic Scene
- **Walkthrough:** Imported a 1920×1080 background photo, created 2 non-destructive background crop versions, snipped 2 foreground equipment cards into independent `Image` objects, added a 4-stop Camera Rig journey (`multi-stop`), coordinated Extended Focus Pull (`syncTiming: "camera-stops"`, `focalSpace: "camera-target"`), and pinned a `text-lite` title banner to the viewport (`pinToViewport: true`).
- **Strengths:** Stage 18-M2's 4-plane SVG architecture (`#scene-world` inside `.camera-rig` + `#opt-filter-root`, and `#scene-hud-layer` above camera/optics) works cleanly and exports deterministically via **Export Draft Preview…** and full MP4/WebP/APNG.
- **Friction & Defects Found:**
  1. **Undo/Redo Desynchronizes Camera & Optical Controls in WASM Mode:** Because `EngineBridge.syncFromEngineSnapshot()` (`engine-bridge.js:1444-1470`) only writes `cameraMotionSelect` and `effectSelect` to the DOM before calling `ControlStateAdaptor.syncFromDOM()`, undoing a camera stop edit or optical parameter change while WASM is active fails to update the DOM sliders/inputs and immediately overwrites `SceneState.controls` with the un-reverted DOM values!
  2. **`.sva` Package Round-Trip Loses Stage 18 Camera & Optical Fields:** Exporting the cinematic scene to `.sva` and re-importing it loses multi-stop camera journeys, camera roll/shake/tracking, and Stage 18 optical stops/coordination because `pkg/engine/sva/encoder.go:460` (`extractSceneConfigsFromControls`) overwrites `proj.Scene.Camera` and `proj.Scene.Optical` using legacy control IDs.

### 3.4 Scenario D — Presentation / Storyboard Scene
- **Walkthrough:** Attempted to author a 5-step technical architecture walkthrough where each step frames a different subsystem with a title card, holds for presenter explanation, and transitions smoothly to the next view.
- **Current Workaround & Limitations:**
  - Authors can approximate a single continuous walkthrough using Stage 18-M2's `multi-stop` camera journey (`2..16` stops with `holdDur` and `travelDur`), **or** create 5 separate projects in SQLite.
  - However, there is **no interactive presentation mode** where a presenter can advance step-by-step on click/keypress (`Space` / `ArrowRight` / `ArrowLeft`), **no slide deck / storyboard bar** to organize named slides or camera/timeline checkpoints, **no per-slide visibility/annotation state** (e.g. showing Callout A on Slide 1 and Callout B on Slide 2 without manual timestamp arithmetic), and **no standalone interactive HTML presentation export** with presenter controls.

---

## 4. Drawing and Object Manipulation Audit

### 4.1 Object Creation, Placement & Hit Testing
- **Implemented & Verified:**
  - All 6 visual object families (`Node`, `Flow`, `Glow`, `Ripple`, `Image`, `LiteEffect`) plus `Group` and `Composite` templates have authoritative Go models (`pkg/engine/scene/model.go`) and dual-layer hit testing (DOM `data-*-id` attributes + geometric fallback in `stage.js:463-866`).
  - Stage 18-M2 added `#cameraStopMarkersGroup` hit testing (`[data-cam-stop-idx]`, `stage.js:436-449`) so multi-stop camera waypoints can be dragged directly on the stage.
- **Identified Gaps:**
  1. **On-Canvas Resize & Rotation Handles (M1 Priority):**
     - Currently, `#nodeSelectionBox` (`stage.js:252-264`) and `#groupSelectionBox` render a dashed purple selection rectangle around the active object or group, but provide **no interactive corner/edge resize handles or rotation handle** (unlike crop/clip boxes, which already have 8 interactive `.crop-handle` / `.clip-handle` grips in `stage.js:328-399`).
     - Adding 8 corner/edge resize handles + 1 top rotation handle (for rotatable objects: `Node`, `LiteEffect`, `Image`) directly on `#nodeSelectionBox` / `#groupSelectionBox` will transform direct-manipulation authoring.
  2. **Node & Image Rotation Support (M1 Priority):**
     - `LiteEffect` already supports `Rotation` (`-360..360°`). Extending `Node` and `Image` with `Rotation float64` (`json:"rotation,omitempty"`) in Go (`pkg/engine/scene/model.go`) and SVG rendering (`scene-state.js`) provides consistent rotation across all primary box objects.
  3. **Universal Alignment, Distribution & Arrow-Key Nudging (M1 Priority):**
     - Generalizing `pkg/engine/scene/transform.go` from `MoveNodes` / `AlignNodes` / `DistributeNodes` to universal `MoveObjects(items []SelectionItem, dxPct, dyPct float64)` / `AlignObjects(items []SelectionItem, mode string, canvasW, canvasH float64)` / `DistributeObjects(items []SelectionItem, mode string, canvasW, canvasH float64)` across `Node`, `LiteEffect`, `Image`, `Glow`, `Ripple`, `Flow`, and `Group` eliminates the most common layout bottleneck in mixed scenes.

---

## 5. Project Persistence, `.sva` Packaging and Recovery Audit

### 5.1 SQLite Project Persistence (`internal/db/sqlite.go`, `js/projects.js`)
- **What Works:**
  - `ProjectManager.serializeStudioState()` (`projects.js:214-314`) captures `controls` (all 247 tracked DOM inputs), `loadedPhoto`, `camera`, `optical`, `frame`, `nodes`, `presets`, `flows`, `glows`, `ripples`, `liteEffects`, `groups`, `composites`, `images`, `layers`, and `parameters`.
  - Saving to SQLite (`POST /api/projects/save`) stores the complete JSON in `projects.schema_json` and round-trips cleanly via `applyStudioState()`.
- **What Is Defective or Missing:**
  1. **Defect P1 — `.sva` Encoder Overwrites Authoritative `Camera` & `Optical` Configs (`pkg/engine/sva/encoder.go:460, 607-714`):**
     - In `BuildProjectFromStudioState()` (`encoder.go:349-569`), lines 397–405 unmarshal `raw.Camera` and `raw.Optical` into `proj.Scene.Camera` and `proj.Scene.Optical`.
     - Immediately afterward, line 460 calls `extractSceneConfigsFromControls(&proj.Scene, raw.Controls)`.
     - When `raw.Controls` is non-empty (which is **always true** for every Studio save/export!), `extractSceneConfigsFromControls` overwrites `proj.Scene.Camera` and `proj.Scene.Optical` using obsolete DOM control IDs:
       - Reads `exportDurationInput` (obsolete; current ID is `durationSlider`), defaulting `Canvas.Duration` to `17` if `<= 0`.
       - Reads `startZoomSlider` and `endZoomSlider` (obsolete; current IDs are `startXZoomSlider` and `endXZoomSlider`!), causing `StartZoom` and `EndZoom` to fail lookup when not already set.
       - Reads `swaySlider` and `breatheSlider` (obsolete; current IDs are `driftSwaySlider` and `driftBreatheSlider`!).
       - Does not know about Stage 18 fields (`Camera.Stops`, `StartRoll`, `EndRoll`, `ShakeIntensity`, `ShakeFreq`, `ShakeEnvelope`, `TrackTargetType`, `TrackTargetID`, `ClampToCanvas`, or any Stage 18 `Optical` fields beyond legacy `focus-pull`/`tilt-shift`/`motion-blur`).
     - **Fix Required in M1:** Make structured `raw.Canvas`, `raw.Camera`, `raw.Optical`, and `raw.Frame` authoritative in `BuildProjectFromStudioState`, using `extractSceneConfigsFromControls` **only** as a fallback for legacy control-only payloads where `raw.Camera` / `raw.Optical` were omitted, and update all control ID mappings to match `SceneState.trackedControlIds`.
  2. **Defect P2 — `.sva` `ScenePayload` Omits `Composites`, `CompositesCounter`, and `LiteEffectsCounter` (`pkg/engine/sva/model.go:75-92`):**
     - `sva.ScenePayload` includes `Groups`, `GroupsCounter`, `Images`, `ImagesCounter`, `LiteEffects`, `Layers`, and `Parameters`, but omits `Composites []scene.CompositeDef`, `CompositesCounter int64`, and `LiteEffectsCounter int64`.
     - Consequently, project-local reusable Composite Templates created in Stage 16E-M3 are lost when exporting to `.sva` and importing on another machine.
  3. **Defect P3 — No Dirty State (`isDirty`) Tracking, No `beforeunload` Guard, and Unprotected Destructive Actions (`js/projects.js:558-572, 608-660, 793, 1063`):**
     - `updateHeaderBadge()` only checks `if (this.currentProjectId > 0 && this.currentProjectName)`. Once a project has been saved once, `#activeProjectHeaderName` never indicates unsaved changes (`*` / `Modified`).
     - Clicking **Load** on another project in `#projectsModal`, importing a `.sva` file, or closing/refreshing the browser tab discards unsaved changes with zero warning.
  4. **Defect P4 — No Automatic Local Recovery Snapshot (`localStorage` / IndexedDB Auto-Draft):**
     - If the browser tab crashes, is accidentally closed, or loses power during a long authoring session, all work since the last manual SQLite save or `.sva` export is lost.
     - Adding a lightweight debounced auto-recovery draft in `localStorage` (or an internal `_autosave_draft` SQLite record) with a non-intrusive **"Restore unsaved session draft from [timestamp]?"** banner on startup will protect authors against accidental data loss.
  5. **Defect P5 — Saving or Exporting While Timeline Playhead Is Scrubbed (`t > 0`):**
     - `getExportSVG()` (`app.js:5976-5980`) and `ProjectManager.serializeStudioState()` (`projects.js:214-314`) read from `window.currentRenderState` / `SceneState.buildRenderState()`, which reflects authored state rather than the scrubbed `#svgContainer` DOM. However, if a user scrubs to `t = 4.2s` and modifies a DOM control, `TimelinePlayer` remains paused at `t = 4.2s`, and any code path that inspects live `#svgContainer` attributes (such as thumbnail generation or widget isolation if called on live DOM) can observe scrubbed state. Explicitly verifying and enforcing that project save, `.sva` export, and standalone SVG/HTML export always serialize the clean `t = 0` authored scene state is a key M1 reliability gate.

---

## 6. Undo / Redo (`HistoryManager`) Consistency Audit

### 6.1 Dual History Architecture Inspection
- SVG Animator Studio has two history layers:
  1. **JavaScript `window.HistoryManager` (`internal/web/static/js/history.js`):** Captures comprehensive snapshots containing `controls` (all 247 tracked DOM inputs, checkboxes, selects, plus `_cameraJourneyStops` and `_opticalStops`), `loadedPhoto`, `nodes`, `presets`, `flows`, `glows`, `ripples`, `liteEffects`, `groups`, `composites`, `images`, `layers`, `parameters`, and `selection`.
  2. **Go/WASM `scene.HistoryManager` (`pkg/engine/scene/history.go`):** Captures `scene.Snapshot` (`Canvas`, `Background`, `Camera`, `Optical`, `Frame`, `Nodes`, `Flows`, `Glows`, `Ripples`, `LiteEffects`, `Groups`, `Composites`, `Images`, `Layers`, `Parameters`) and `SelectionState`.

### 6.2 Critical Undo/Redo Defect Discovered (`js/history.js:590-628` + `js/engine-bridge.js:1358-1470`)
- Look at what happens when the user presses `Ctrl+Z` (`HistoryManager.undo()`, `history.js:590-628`):
  1. Because `window.EngineBridge.isReady()` is `true` in the live browser studio, `HistoryManager.undo()` calls `window.EngineBridge.undoHistory()` (line 594).
  2. If Go `History.Undo` succeeds, line 596 calls `window.EngineBridge.syncFromEngineSnapshot(res.snapshot)`.
  3. Inside `EngineBridge.syncFromEngineSnapshot(snap)` (`engine-bridge.js:1358-1470`):
     - Objects (`nodes`, `flows`, `glows`, `ripples`, `groups`, `composites`, `images`, `liteEffects`, `layers`) are restored into their JS modules.
     - **However**, lines 1444–1466 only restore **6 DOM controls** (`canvasWidthInput`, `canvasHeightInput`, `canvasPatternSelect`, `cameraMotionSelect`, `effectSelect`, `chkModuleFrame`, `frameStyleSelect`)!
     - It does **not** restore the ~240 other DOM controls for `Camera` (start/end X/Y/Zoom, roll, tilt, sway, breathe, shake, tracking, easing, hold/delay, `window._cameraJourneyStops`), `Optical` (all 7 optical effects' start/end parameters, envelope, ramp, coordination, `window._opticalStops`), `Frame` (depth, lighting, shadow, fillet), `NodePresets`, or grid/snap settings!
     - Even worse, line 1468 immediately calls `window.ControlStateAdaptor.syncFromDOM(window.SceneState.trackedControlIds)` — which **reads the un-restored DOM inputs back into `SceneState.controls`**, overwriting the undone camera/optical/frame state with the pre-undo DOM values!
     - Furthermore, `EngineBridge.syncFromEngineSnapshot` does not restore `this._widgetParameters = snap.parameters || []`.
- **Root Cause & Architectural Fix for Stage 19-M1:**
  - When `HistoryManager.recordImmediate()` records a snapshot (`history.js:574-578`), it pushes to the local JS `undoStack` (which has the complete `controls` map and `presets` state) **and** dispatches `EngineBridge.recordHistory(engineSnap, engineSel)` to Go.
  - On `undo()` / `redo()`, `EngineBridge.syncFromEngineSnapshot(snap)` must comprehensively populate all `CameraConfig`, `OpticalConfig`, `FrameConfig`, `CanvasConfig`, and `WidgetParameter` fields back into the DOM controls (including `window._cameraJourneyStops` and `window._opticalStops`) **and** `HistoryManager.applySnapshot()` should synchronize the corresponding `controls` and `presets` state so that every single slider, checkbox, stop list, and preset row is 100% deterministic across Undo and Redo in both WASM and fallback modes.

---

## 7. Complex-Scene Interaction & UI Usability Findings

### 7.1 Complex-Scene Interaction Audit (25+ Objects Across Layers, Groups & Pinned HUD)
- **Z-Order & Hit-Testing Precedence:**
  - In `stage.js:463-866`, pointerdown hit testing currently checks object categories in a fixed category order:
    1. Flow waypoint reticles (`[data-flow-node-idx]`)
    2. Camera journey stop markers (`[data-cam-stop-idx]`)
    3. Active camera placement mode
    4. Nodes (`[data-node-id]` or `findNodeAtPct`)
    5. Images (`[data-image-id]` or `findImageAtPct`)
    6. Glows (`[data-glow-id]`)
    7. Ripples (`[data-ripple-id]`)
    8. LiteEffects (`[data-lite-id]`)
    9. Flows (`[data-flow-id]`)
  - **Subtle Defect:** When a user clicks on the stage, `e.target.closest(...)` works well when clicking directly on an SVG element's DOM node, **except** that step 4 (`findNodeAtPct` geometric fallback, `stage.js:478`) runs **before** checking whether `e.target` was actually a `LiteEffect`, `Image`, `Glow`, or `Ripple` stacked *above* that Node in the unified Layer Manager!
  - Specifically, if a `text-lite` badge or `image` is placed on top of a larger background `Node`, clicking the `text-lite` badge causes `e.target.closest('[data-node-id]')` to return `null`, which immediately triggers `DiagramNodes.findNodeAtPct(coords.x, coords.y)` at line 478 — selecting the underlying `Node` instead of the `text-lite` or `image` that the user actually clicked!
  - **Fix Required in M1:** In `stage.js` pointerdown, check all direct DOM target matches (`e.target.closest('[data-node-id], [data-image-id], [data-lite-id], [data-glow-id], [data-ripple-id], [data-flow-id]')`) **first** (respecting true SVG DOM stacking order from `#scene-hud-layer` down to `#scene-world`), and only fall back to geometric coordinate queries (`findNodeAtPct`, `findImageAtPct`) when `e.target` did not hit any rendered object element!

### 7.2 UI & Inspector Usability Audit
1. **Project Status & Quick Save Bar:**
   - The top header bar shows `#activeProjectHeaderName`, **Projects**, **Component Library**, **Maximize**, and **Export**, but lacks a direct **Save (`Ctrl+S`)** button and a clear **Modified (`• Unsaved Changes`)** badge. Users currently have to open the **Projects** modal to save an existing project unless they know the keyboard shortcut.
2. **Inspector & Accordion Discoverability:**
   - The dual vertical icon rails (`#leftDrawer`, `#rightDrawer`) and floating context inspector (`#floatingContextEditor`) are clean and responsive.
   - However, when multiple objects of different types are selected (e.g. a Node + a Text Lite + an Image), the floating inspector's multi-selection toolbar (`#fctx-multiBar`) displays alignment buttons that silently fail on non-node items. Once M1 generalizes alignment and distribution to all object types, `#fctx-multiBar` will work uniformly for any multi-selection.
3. **Canvas Zoom-to-Selection & Fit Shortcut:**
   - Stage zoom supports `25%..2500%`, `Fit`, and `100%`, plus `Space+Drag` panning. Adding a **Zoom to Selection** action (and `0` / `Shift+1` / `Shift+2` shortcuts when not typing in an input) will make navigating dense diagrams and small HUD widgets significantly faster.

---

## 8. Presentation Capabilities Inventory & Architecture Design (Stage 19-M2)

### 8.1 Current Presentation Capabilities Inventory
An exhaustive audit of the repository (`internal/`, `pkg/`, `cmd/`, `docs/`) confirms:
1. **Presentation Picture Frame (`#acc-frame`, `FrameConfig`):** A 3D bevelled decorative border (`walnut`, `mahogany`, `gold`, `obsidian`, `brushed-steel`, `neon`, etc.) rendered in Plane 4 (`#frameAssembly`) outside the camera rig.
2. **Multi-Stop Camera Journey (`CameraConfig.Motion = "multi-stop"`, `CameraStop` `2..16`):** An automated, continuous timeline-driven camera flight path across coordinates or target objects (`node`, `group`, `lite`, `image`) with per-stop `holdDur`, `travelDur`, `zoom`, `roll`, and `easing`.
3. **Standalone HTML Wrapper (`btnDownloadHTML`, `app.js:7637-7678`):** Exports a minimal HTML page containing the single `<svg>` element centered in a `.stage-frame` flex container.
4. **What Does NOT Exist Yet:**
   - There is **no slide/scene deck or presentation storyboard model**.
   - There is **no interactive presenter mode** (fullscreen stage with keyboard/click step navigation, pause-at-checkpoint, or step indicator).
   - There is **no per-slide state override** (such as per-slide camera framing, optical preset, timeline range/bookmark, or layer/group visibility).
   - There is **no interactive HTML Presentation Deck export** allowing a user to open a single `.html` file in any browser and step forward/backward through slides with animated camera/optical/fade transitions.

### 8.2 Stage 19-M2 Presentation Architecture Design: Unified Storyboard Slides (`PresentationConfig`)

To make SVG Animator Studio a genuine technical and visual presentation tool **without** turning it into a bloated office clone or introducing a second rendering engine, Stage 19-M2 introduces an authoritative Go-owned **Presentation Storyboard model (`PresentationConfig` and `PresentationSlide`)** in `pkg/engine/scene/`:

#### How Slides Relate to the Scene, Timeline, Camera Rig, and Layers
Each project owns a `PresentationConfig` (`scene.PresentationConfig`) containing an ordered slice of `PresentationSlide` items (`Slides []PresentationSlide`):
1. **Single Authoritative Scene + Stateful Storyboard Slides (Zero Duplicated Asset Bloat):**
   - Rather than duplicating heavy base64 images across 10 separate scene copies, slides operate as **authoritative storyboard states / scenes** over the project's canvas and object library, with full support for both:
     - **Mode 1 — Camera & Layer Storyboard Slides (Default):** Each slide defines:
       - `ID`, `Title`, `Notes` (optional presenter notes / caption).
       - **Camera Framing (`CameraView`):** Explicit `(X, Y, Zoom, Roll, TiltX, TiltY)` framing **or** target object binding (`TargetType: "node"|"group"|"lite"|"image"`, `TargetID`), so each slide can frame the whole diagram or zoom into a specific subsystem.
       - **Transition from Previous Slide (`Transition`):**
         - `Type`: `"camera-fly"` (smooth Hermite/cubic-Bézier camera flight + optical transition from previous slide's camera view to this slide's camera view), `"crossfade"`, `"slide-left"`, `"slide-up"`, `"zoom-fade"`, or `"cut"` (instant).
         - `Duration`: `0.1..10.0s` (default `1.2s`), `Easing`: `"ease-in-out"`, `"cinematic"`, `"linear"`, `"whip"`.
       - **Timeline Window & Playback Behaviour (`TimelineMode`):**
         - `"loop-continuous"` (continuous ambient animations such as data flows, radar pings, ripples, and tickers keep running smoothly across slide transitions),
         - `"play-range"` (`StartTime` to `EndTime` on the shared scene timeline — e.g. Slide 1 plays `0.0s..3.5s` and holds at `3.5s` until the presenter clicks Next; Slide 2 plays `3.5s..7.0s`), or
         - `"restart-entrances"` (triggers entrance animations for objects newly revealed on this slide).
       - **Layer / Group Visibility & Highlight Overrides (`VisibleTargets`, `HiddenTargets`, `SpotlightTarget`):**
         - Allows each slide to selectively show or hide specific groups, callout nodes, or `text-lite` captions (e.g., Slide 1 shows `"Slide 1 Overview"` group; Slide 2 hides `"Slide 1 Overview"` and reveals `"Slide 2 Deep-Dive"` group), plus an optional **Optical Spotlight / Focus Target** that automatically focuses Stage 18 Focus Pull or Vignette on the slide's featured object!
       - **Auto-Advance / Hold Duration (`HoldDuration`):**
         - `0` = wait for manual presenter advance (click / `Space` / `ArrowRight`) in interactive mode, or hold for `DefaultSlideHold` (e.g. `3.0s`) when exporting to MP4/WebP/APNG video!
         - `> 0` = automatically advance after `HoldDuration` seconds in Auto-Play / Kiosk mode and video export.
2. **One-Click Bidirectional Sync with Stage 18-M2 Multi-Stop Camera Journeys:**
   - **"Generate Slides from Camera Stops"** button converts an existing Stage 18-M2 `multi-stop` camera journey into editable Presentation Slides.
   - **"Sync Slides to Timeline & Camera Journey"** compiles the presentation slide deck into a deterministic timeline & multi-stop camera schedule so the entire presentation can be scrubbed on the main timeline and exported directly to **MP4, WebP, APNG, or Draft Preview** using the existing Chromium-to-FFmpeg `/api/export` pipeline with **zero second renderer**!

### 8.3 Interactive Presenter Mode & Self-Contained HTML Deck Export
1. **In-Studio Presentation Mode (`▶ Present` Button & `F5` / `Ctrl+Enter` Shortcut):**
   - Enters a clean, distraction-free fullscreen presentation stage (hiding editing drawers, reticles, and selection boxes).
   - Displays a sleek, auto-hiding bottom presenter HUD bar featuring:
     - Slide counter & title (`Slide 2 / 6 — Core Router Failover`),
     - **Previous (`←` / `PageUp`)**, **Next (`→` / `Space` / `PageDown`)**, **Play/Pause Auto-Advance**, **Slide Picker Jump Menu**, **Toggle Caption/Notes Overlay**, and **Exit (`Esc`)**.
   - Navigating between slides smoothly animates the Camera Rig, Optical Effects, timeline window, and per-slide group/layer visibility transitions in real time.
2. **Standalone Interactive HTML Presentation Export (`Export Presentation HTML…`):**
   - Generates a **100% self-contained, offline-capable single `.html` file** containing the SVG scene, embedded slide deck manifest (`PresentationConfig`), and a lightweight embedded presentation controller (~6 KB vanilla JS, zero external CDN dependencies).
   - Anyone opening the exported `.html` file in a browser gets full keyboard (`→`, `←`, `Space`, `Home`, `End`, `F` for fullscreen), mouse/touch click navigation, smooth camera/optical/visibility slide transitions, optional presenter captions, and auto-play kiosk loop support.

---

## 9. Export, Production Workflow & Kiwiberry Performance Observations

### 9.1 Export & Production Workflow Assessment
- **Verified Working Export Formats:**
  - **Animated Media (`export-modal.js` + `internal/rasterizer/rasterizer.go`):** WebP, APNG, MP4 (with VBR-verified audio muxing and header repair), and Stage 18-M2 **Export Draft Preview…** (`480p`/`12fps`, `540p`/`15fps`, `720p`/`15fps`).
  - **Still & Print (`still-export-modal.js`):** PNG, WebP, JPEG at `1×`..`4×` DPI up to `12000×12000`, with deterministic SMIL/CSS/Optical baking at any timestamp `t`.
  - **Standalone Vector & Widget (`app.js`, `widget-export-modal.js`):** Standalone Animated SVG, Standalone HTML wrapper, and Stage 16 Isolated SVG Widget + ZIP package.
- **Production Workflow Improvements Identified for Stage 19:**
  1. **Still Export Playhead Sync:** Opening the **Still & Print Export Studio** (`still-export-modal.js`) when the main timeline playhead is paused at `t = 4.25s` should default the Still Export timestamp slider (`#stillTimeSlider` / `#stillTimeNum`) to the current Studio playhead timestamp (`4.25s`) rather than resetting to `0.0s` every time.
  2. **Presentation Deck Export Integration (Stage 19-M2):**
     - **Interactive HTML Presentation Deck (`.html`)** for live meetings, documentation embeds, and offline kiosk displays.
     - **Animated Video / Draft Preview of Presentation Deck (`.mp4`, `.webp`, `.apng`)** by compiling the slide deck's `Transition.Duration` + `HoldDuration` schedule into the authoritative timeline evaluator.

### 9.2 Kiwiberry Performance & Resource Observations (`192.168.100.40:8088`)
- **Live Server Baseline (Measured during Stage 18-M2 verification on Kiwiberry):**
  - **Draft Preview Render (`640×360 @ 12 fps`, 3.0s = 36 frames):** Completes in **2.6s – 3.3s** wall-clock time across complex scenes (Nodes + Flows + Glows + Ripples + Multi-Stop Camera + Animated Optical Effects + Pinned HUD).
  - **Full Quality 720p Render (`1280×720 @ 24 fps`, 4.0s = 96 frames):** Completes in **~7.5s – 11.2s** wall-clock time via the streaming Chromium screenshot-to-FFmpeg pipe.
  - **Concurrency & Process Hygiene:** `renderSemaphore` (`internal/web/server.go:74`) caps concurrent headless Chromium render jobs at `2`, and `cancelAllActiveJobs()` / job context cancellation cleanly terminates Chromium and FFmpeg child processes (`zeroLeftoverProcesses: true` verified across 21 consecutive export jobs).
  - **Memory & SQLite Footprint:** Large base64 images stored in `projects.schema_json` and `HistoryManager.undoStack` (`maxDepth: 50`) are the primary memory consumers in long sessions. Deduplicating unchanged background image references across in-memory JS history snapshots (sharing the immutable `loadedPhoto.b64` string reference rather than deep-cloning megabytes of base64 string data if already immutable) keeps browser memory flat even across 50 undo steps.

---

## 10. Prioritised Stage 19-M1 Proposal — Studio Workflow and Project Reliability

### Milestone Objective
Make SVG Animator Studio a rock-solid, predictable daily-driver authoring environment by fixing `.sva` and Undo/Redo state-synchronization defects, introducing dirty-state tracking and crash/reload auto-recovery, and delivering direct on-canvas resize/rotate manipulation and universal multi-object alignment/distribution/nudging.

### Itemized Stage 19-M1 Specification

#### M1-1: `.sva` Package Round-Trip Fidelity & Stage 16/17/18 Schema Completeness
- **Current Limitation / Defect:** `BuildProjectFromStudioState` (`pkg/engine/sva/encoder.go:460`) calls `extractSceneConfigsFromControls(&proj.Scene, raw.Controls)`, which reads obsolete control IDs (`startZoomSlider`, `endZoomSlider`, `swaySlider`, `breatheSlider`, `exportDurationInput`) and overwrites/drops Stage 18 `Camera` and `Optical` configurations. Additionally, `sva.ScenePayload` (`pkg/engine/sva/model.go:75-92`) omits `Composites`, `CompositesCounter`, and `LiteEffectsCounter`.
- **Evidence:** `pkg/engine/sva/encoder.go:397-461, 607-714`; `pkg/engine/sva/model.go:75-92`.
- **User Benefit:** Exporting any project (including Stage 18 multi-stop camera journeys, optical coordination, viewport-pinned HUD layers, and Stage 16E composite templates) to a `.sva` file and importing it later or on another machine preserves 100% of scene data without silent parameter resets.
- **Affected Components:** `pkg/engine/sva/model.go`, `pkg/engine/sva/encoder.go`, `pkg/engine/sva/decoder.go`, `pkg/engine/sva/sva_test.go`, `internal/web/static/js/projects.js`.
- **Scene-Model / Persistence Changes:**
  - Add `Composites []scene.CompositeDef`, `CompositesCounter int64`, and `LiteEffectsCounter int64` to `sva.ScenePayload`.
  - In `BuildProjectFromStudioState`, treat structured `raw.Canvas`, `raw.Camera`, `raw.Optical`, and `raw.Frame` as authoritative whenever present; only use `extractSceneConfigsFromControls` for fields not populated by structured objects, and update control ID lookups to match current `SceneState.trackedControlIds` (`startXZoomSlider`, `endXZoomSlider`, `driftSwaySlider`, `driftBreatheSlider`, `durationSlider`, `loopSelect`).
- **UI Implications:** None (transparent persistence fix).
- **Regression Risks:** Low; existing `.sva` archives continue to decode cleanly while modern `.sva` archives retain all Stage 16–18 fields.
- **Verification Method:** Go unit test in `pkg/engine/sva/sva_test.go` + Node/Chromium round-trip test verifying that a scene containing multi-stop camera journeys, animated optical stops, optical coordination, `pinToViewport` objects, and composite templates encodes to `.sva` and decodes with zero field loss.
- **Acceptance Criteria:** 100% field parity between pre-export and post-import `.sva` state across all object types, camera stops, optical configs, and composites.

#### M1-2: Authoritative Go/WASM Undo/Redo DOM & Control Synchronization
- **Current Limitation / Defect:** In `js/history.js:590-628`, `HistoryManager.undo()` and `redo()` call `EngineBridge.undoHistory()` / `redoHistory()` and then `EngineBridge.syncFromEngineSnapshot(res.snapshot)`. `syncFromEngineSnapshot` (`js/engine-bridge.js:1358-1470`) only updates 6 DOM inputs and then calls `ControlStateAdaptor.syncFromDOM()`, which overwrites `SceneState.controls` with stale DOM values instead of restoring the snapshot's camera, optical, frame, preset, and grid controls.
- **Evidence:** `internal/web/static/js/history.js:590-628`; `internal/web/static/js/engine-bridge.js:1358-1470`.
- **User Benefit:** Pressing `Ctrl+Z` / `Ctrl+Y` (or clicking Undo/Redo) reliably undoes and redoes **every** change — including camera stops, camera motion parameters, optical effect sliders, optical stops, presentation frame controls, node presets, and canvas settings — without UI controls getting out of sync with the stage.
- **Affected Components:** `internal/web/static/js/engine-bridge.js`, `internal/web/static/js/history.js`, `internal/web/static/js/scene-state.js`.
- **Scene-Model / Persistence Changes:**
  - Enhance `EngineBridge.syncFromEngineSnapshot(snap)` to write all `snap.canvas`, `snap.camera` (including `window._cameraJourneyStops`), `snap.optical` (including `window._opticalStops` and `snap.optical.coord`), `snap.frame`, and `snap.parameters` back to their corresponding DOM controls and `SceneState.controls` **before** calling `ControlStateAdaptor.syncFromDOM()`.
  - Ensure `HistoryManager` pairs the Go history entry with the full `controls` and `presets` state so custom preset lock checkboxes and UI-only control states are also restored identically.
- **UI Implications:** All sidebar sliders, selects, checkboxes, and stop lists immediately reflect the restored Undo/Redo state.
- **Regression Risks:** Medium; touches `syncFromEngineSnapshot` used by Undo/Redo and Group/Composite operations. Must run all 104 existing Node regression tests.
- **Verification Method:** Automated Node and live Chromium tests performing multi-step edits across objects, camera stops, optical sliders, and frame settings followed by sequential Undo and Redo, asserting both Go engine state and DOM input values match at every step.
- **Acceptance Criteria:** Zero divergence between Go engine state, `SceneState.controls`, DOM input values, and rendered SVG after any sequence of Undo/Redo operations.

#### M1-3: Unsaved Changes (`isDirty`) Tracking, Header Save Button, Unload Guard & Auto-Recovery Draft
- **Current Limitation / Defect:** Once a project is saved (`currentProjectId > 0`), `#activeProjectHeaderName` never shows a modified indicator when further edits occur (`projects.js:558-572`). Loading another project, importing a `.sva`, or closing the browser tab silently discards unsaved edits, and there is no auto-recovery draft if the browser tab closes unexpectedly.
- **Evidence:** `internal/web/static/js/projects.js:558-660, 793, 1063`; `internal/web/static/index.html`.
- **User Benefit:** Authors always see whether their project has unsaved changes (`• Modified`), can save with one click from the top header bar (`💾 Save`), are prompted before discarding unsaved work when switching projects or closing the tab, and can recover an interrupted session on startup.
- **Affected Components:** `internal/web/static/js/projects.js`, `internal/web/static/js/history.js`, `internal/web/static/index.html`, `internal/web/static/css/style.css`.
- **Scene-Model / Persistence Changes:**
  - Track `ProjectManager.isDirty` (set to `true` whenever `HistoryManager.recordImmediate()` records a new state after initial load/save; cleared to `false` on `saveCurrentProject()`, `exportSVA()`, `loadProject()`, or `resetToNewProject()`).
  - Persist a debounced (`2.5s`) auto-recovery snapshot to `localStorage` (`sva_studio_autorecovery_v1`) whenever `isDirty` is true (excluding oversized multi-megabyte raw photo blobs if `localStorage` quota is exceeded, or storing a compact recovery record).
  - Offer a non-blocking recovery banner (`#autoRecoveryBanner`) when the studio loads with an uncommitted recovery draft newer than the last save.
- **UI Implications:**
  - Add a compact **💾 Save** button next to **📁 Projects** in the top header bar (`Ctrl+S`).
  - Display a clear amber `• Unsaved` indicator in `#activeProjectHeaderBadge` whenever `ProjectManager.isDirty` is true.
  - Prompt for confirmation (with a clean in-app modal or confirm dialog, bypassed only in automated headless tests via `window.__svaSkipUnsavedPrompt`) before overwriting a dirty project via Load / New / Import `.sva`, plus a standard browser `beforeunload` handler when `isDirty` is true.
- **Regression Risks:** Low; ensure automated test harnesses can either clear dirty state or set `window.__svaSkipUnsavedPrompt = true` so non-interactive test scripts are never blocked.
- **Verification Method:** Node and Chromium tests verifying `isDirty` transitions (`false` on load → `true` on edit → `false` on save) and auto-recovery draft restoration.
- **Acceptance Criteria:** Dirty state badge updates accurately on every edit and save; destructive project switches warn when dirty; auto-recovery draft restores cleanly.

#### M1-4: Complex-Scene Hit-Testing Order & Playhead-Safe Save/Export Guarantees
- **Current Limitation / Defect:**
  1. In `stage.js:463-480`, `DiagramNodes.findNodeAtPct()` runs as a geometric fallback during step 3 (Node hit testing) *before* steps 3b–6 check whether `e.target` actually hit an `Image`, `Glow`, `Ripple`, `LiteEffect`, or `Flow` stacked above that node.
  2. Opening Still Export while the timeline playhead is paused at `t > 0` defaults Still Export's timestamp to `0.0s` instead of the current playhead timestamp, and project save/export must guarantee clean `t = 0` authored state serialization even when scrubbed.
- **Evidence:** `internal/web/static/js/stage.js:463-866`; `internal/web/static/js/still-export-modal.js:815-850`.
- **User Benefit:** Clicking any object in a dense, multi-layered scene always selects the top-most visible unlocked object under the cursor (respecting `#scene-hud-layer` and unified layer z-order), and saving/exporting while scrubbed is 100% deterministic.
- **Affected Components:** `internal/web/static/js/stage.js`, `internal/web/static/js/still-export-modal.js`, `internal/web/static/js/projects.js`.
- **Scene-Model / Persistence Changes:** None (hit-testing order and playhead sync refinement).
- **UI Implications:** Top-most objects stacked over larger background nodes are immediately selectable on first click; Still Export opens pre-synced to the current timeline playhead position.
- **Regression Risks:** Low.
- **Verification Method:** Regression test placing a `text-lite` and an `image` directly over a large `Node`, clicking each on the stage, and verifying the top-most object is selected according to layer order.
- **Acceptance Criteria:** Stage click selection always respects visual stacking order across all object families and HUD overlays.

#### M1-5: Universal Multi-Object Alignment, Distribution & Keyboard Arrow Nudging
- **Current Limitation / Defect:** `AlignNodes`, `DistributeNodes`, and `MoveNodes` (`pkg/engine/scene/transform.go`, `js/coordinator.js:885-1062`) only operate on `SelectionNode`. Mixed selections (e.g., Nodes + Text Lite + Gauge Lite + Images + Glows + Ripples) cannot be aligned, distributed, or nudged with keyboard arrow keys.
- **Evidence:** `pkg/engine/scene/transform.go:13-322`; `internal/web/static/js/coordinator.js:885-1062`.
- **User Benefit:** Any combination of 2+ unlocked objects (Shapes, Text Lite, Gauge Lite, Oscilloscope Lite, Radar Lite, Perimeter Tracer, Pulse, Flash, Flow Lite, Images, Glows, Ripples, or Groups) can be aligned (`Left`, `Center`, `Right`, `Top`, `Middle`, `Bottom`), distributed (`Horizontally`, `Vertically` for 3+ objects), and nudged with keyboard arrow keys (`1%` or grid step; `Shift+Arrow` for `5×` step; `0.2%` fine nudge with `Alt+Arrow`).
- **Affected Components:** `pkg/engine/scene/transform.go`, `pkg/engine/protocol/commands.go`, `cmd/wasm/bridge.go`, `internal/web/static/js/engine-bridge.js`, `internal/web/static/js/coordinator.js`, `internal/web/static/js/context-editor.js`.
- **Scene-Model / Persistence Changes:**
  - Add unified pixel bounding-box helper `getItemPixelBoundsLocked(item SelectionItem, canvasW, canvasH float64)` and translation helper `translateItemPixelsLocked(item SelectionItem, dxPx, dyPx, canvasW, canvasH float64)` in `pkg/engine/scene/transform.go` handling both percentage-based objects (`Node`, `Image`, `Glow`, `Ripple`, `Flow`, `flow-lite`) and pixel-based objects (`LiteEffect`), plus `Group` entities.
  - Expose `Objects.Move`, `Objects.Align`, and `Objects.Distribute` in the Go/WASM protocol while preserving `Nodes.MoveGroup`, `Nodes.Align`, and `Nodes.Distribute` for backward compatibility.
- **UI Implications:** The alignment and distribution buttons in `#fctx-multiBar`, `#liteMultiSelectToolbar`, and `#nodeEditor` work seamlessly across any multi-selection of scene objects.
- **Regression Risks:** Low-to-medium; must ensure attached flow endpoints recalculate whenever any node in a mixed selection moves.
- **Verification Method:** Go unit tests in `pkg/engine/scene/transform_test.go` + Node/Chromium tests aligning and distributing a mixed selection of `Node`, `text-lite`, `gauge-lite`, and `Image` objects and nudging them via keyboard arrows.
- **Acceptance Criteria:** Mixed selections of 2+ objects align accurately to their collective bounding box; 3+ objects distribute with equal pixel gaps; arrow keys nudge any selected object or group and record undo history cleanly.

#### M1-6: Direct On-Canvas Resize & Rotation Handles + Node/Image Rotation Support
- **Current Limitation / Defect:** Resizing a `Node`, `Image`, or `LiteEffect` requires dragging sliders in the sidebar or floating inspector because `#nodeSelectionBox` has no interactive resize or rotation handles. Furthermore, while `LiteEffect` supports `Rotation` (`-360..360°`), `Node` and `Image` do not support rotation.
- **Evidence:** `pkg/engine/scene/model.go:293-323, 529-553`; `internal/web/static/js/stage.js:252-264`; `internal/web/static/js/nodes.js`.
- **User Benefit:** Authors can resize any selected `Node`, `Image`, or box/radial `LiteEffect` directly on the canvas using 8 corner/edge handles (with `Shift` aspect-ratio lock and optional grid snap), and rotate `Node`, `Image`, and `LiteEffect` objects using a top rotation handle or inspector slider (`-360..360°`, with `15°` snap when holding `Shift`).
- **Affected Components:** `pkg/engine/scene/model.go`, `pkg/engine/scene/scene.go`, `pkg/engine/sva/`, `internal/web/static/js/stage.js`, `internal/web/static/js/nodes.js`, `internal/web/static/js/scene-state.js`, `internal/web/static/js/context-editor.js`, `internal/web/static/index.html`.
- **Scene-Model / Persistence Changes:**
  - Add `Rotation float64` (`json:"rotation,omitempty"`) to `scene.Node` and `scene.Image`.
  - Apply `rotate(deg)` around the object's local center in `DiagramNodes.buildNodesSVG` and `ImageObjects.buildImagesSVG` (`scene-state.js`), and update node anchor calculations when rotated so attached flows connect cleanly.
- **UI Implications:**
  - `#nodeSelectionBox` displays 8 crisp vector resize grips (`nw`, `n`, `ne`, `e`, `se`, `s`, `sw`, `w`) and 1 top rotation stem/handle when a single unlocked resizable/rotatable object (`node`, `image`, `lite`) is selected.
  - Add a **Rotation (°)** slider/number pair (`-180..180°` / `-360..360°`) to the Node and Image inspectors (matching `LiteEffect`).
- **Regression Risks:** Medium; pointerdown on resize/rotation handles in `stage.js` must take precedence over object drag and marquee selection, and commit a single atomic history entry on pointerup.
- **Verification Method:** Go unit tests for `Node.Rotation` and `Image.Rotation` serialization + live Chromium tests dragging resize and rotation handles on a Node, Image, and LiteEffect.
- **Acceptance Criteria:** Dragging resize handles updates object dimensions smoothly and commits to Go engine + Undo history on release; rotation works across Node, Image, and LiteEffect in live stage, standalone SVG, and media export.

---

## 11. Prioritised Stage 19-M2 Proposal — Presentation and Production Workflow

### Milestone Objective
Transform SVG Animator Studio into a cohesive visual storytelling and technical presentation tool by introducing an authoritative **Presentation Storyboard & Slide Deck** system (`PresentationConfig`), an interactive fullscreen **Studio Presenter Mode**, smooth camera/optical/visibility slide transitions, standalone **Interactive HTML Presentation Export**, and deterministic **Video Deck Export**.

### Itemized Stage 19-M2 Specification

#### M2-1: Authoritative Go Presentation Storyboard & Slide Deck Model (`PresentationConfig`)
- **Current Limitation / Defect:** A project currently represents a single timeline and camera configuration with no concept of ordered presentation slides, checkpoints, per-slide camera views, per-slide layer/group visibility overrides, or slide transitions.
- **Evidence:** `pkg/engine/scene/model.go`; `pkg/engine/sva/model.go`.
- **User Benefit:** Authors can organize a complex diagram, network topology, or cinematic photo scene into an ordered sequence of named presentation slides (`Slide 1: Global Architecture`, `Slide 2: Ingress Gateway`, `Slide 3: Failover Path`, etc.) stored directly inside the project and `.sva` package.
- **Affected Components:** `pkg/engine/scene/model.go`, `pkg/engine/scene/presentation.go` (new), `pkg/engine/scene/scene.go`, `pkg/engine/protocol/commands.go`, `cmd/wasm/bridge.go`, `pkg/engine/sva/model.go`, `pkg/engine/sva/encoder.go`, `pkg/engine/sva/decoder.go`.
- **Scene-Model / Persistence Changes:**
  - Define `PresentationConfig` and `PresentationSlide` in `pkg/engine/scene/model.go`:
    ```go
    type PresentationCameraView struct {
        Mode       string  `json:"mode,omitempty"`       // "inherit" | "custom" | "target"
        TargetType string  `json:"targetType,omitempty"` // "coords" | "node" | "group" | "lite" | "image"
        TargetID   string  `json:"targetId,omitempty"`
        X          float64 `json:"x"`
        Y          float64 `json:"y"`
        Zoom       float64 `json:"zoom"`
        Roll       float64 `json:"roll,omitempty"`
        TiltX      float64 `json:"tiltX,omitempty"`
        TiltY      float64 `json:"tiltY,omitempty"`
    }

    type PresentationSlide struct {
        ID               string                 `json:"id"`
        Title            string                 `json:"title"`
        Notes            string                 `json:"notes,omitempty"`            // Optional caption / presenter notes
        TransitionType   string                 `json:"transitionType,omitempty"`   // "camera-fly" (default), "crossfade", "slide-left", "slide-up", "zoom-fade", "cut"
        TransitionDur    float64                `json:"transitionDur"`              // 0.1 .. 10.0s (default 1.2s)
        TransitionEasing string                 `json:"transitionEasing,omitempty"` // "ease-in-out", "cinematic", "linear", "whip"
        HoldDuration     float64                `json:"holdDur"`                    // 0 = manual advance (uses DefaultHoldDur in video export); >0 = auto-advance seconds
        TimelineMode     string                 `json:"timelineMode,omitempty"`     // "continuous" (default), "range", "timestamp"
        StartTime        float64                `json:"startTime,omitempty"`
        EndTime          float64                `json:"endTime,omitempty"`
        Camera           PresentationCameraView `json:"camera"`
        OpticalPreset    string                 `json:"opticalPreset,omitempty"`    // "" (inherit), "none", "spotlight-target", "tilt-shift", "vignette", "bloom"
        SpotlightTarget  string                 `json:"spotlightTarget,omitempty"`  // Optional canonical target ID (e.g. "node-2", "group-1")
        HiddenTargets    []string               `json:"hiddenTargets,omitempty"`    // Canonical IDs ("group-2", "node-5", "lite-3") hidden on this slide
        RevealedTargets  []string               `json:"revealedTargets,omitempty"`  // Canonical IDs explicitly shown (and entrance-triggered) on this slide
    }

    type PresentationConfig struct {
        Enabled        bool                `json:"enabled"`
        Title          string              `json:"title,omitempty"`
        AutoPlay       bool                `json:"autoPlay,omitempty"`
        LoopDeck       bool                `json:"loopDeck,omitempty"`
        ShowCaptions   bool                `json:"showCaptions,omitempty"`
        DefaultHoldDur float64             `json:"defaultHoldDur,omitempty"` // Default hold duration for video export (default 3.0s)
        ActiveSlideID  string              `json:"activeSlideId,omitempty"`
        Slides         []PresentationSlide `json:"slides,omitempty"`
    }
    ```
  - Include `Presentation PresentationConfig` in `scene.Scene`, `scene.Snapshot`, and `sva.ScenePayload`, with full Undo/Redo history and `.sva` / SQLite persistence.
  - Add Go protocol commands: `Presentation.Get`, `Presentation.Update`, `Presentation.AddSlide`, `Presentation.UpdateSlide`, `Presentation.DeleteSlide`, `Presentation.ReorderSlides`, `Presentation.DuplicateSlide`, `Presentation.CaptureCurrentView`, `Presentation.GenerateFromCameraStops`, and `Presentation.SyncToCameraJourney`.
- **UI Implications:** Backed by the new Presentation Storyboard panel in M2-2.
- **Regression Risks:** Low; additive schema field with clean zero-value defaults when `Slides` is empty.
- **Verification Method:** Go unit tests in `pkg/engine/scene/presentation_test.go` and `pkg/engine/sva/sva_test.go`.
- **Acceptance Criteria:** Full CRUD, reordering, duplication, Undo/Redo, SQLite save/load, and `.sva` round-trip for `PresentationConfig` and `PresentationSlide`.

#### M2-2: Presentation Storyboard UI & Slide Authoring Workflow
- **Current Limitation / Defect:** There is no UI in the Studio for creating, ordering, capturing, or previewing presentation slides.
- **Evidence:** `internal/web/static/index.html`, `internal/web/static/js/workspace.js`.
- **User Benefit:** Authors can build a multi-slide presentation effortlessly: frame any view or select any object/group on the canvas, click **"+ Capture Slide from Current View"** (or **"Generate Slides from Camera Stops"**), toggle which callout groups/layers are visible on each slide, choose a transition (`Camera Fly-To`, `Crossfade`, `Slide Left`, `Zoom Fade`, `Cut`), add presenter notes/captions, and reorder slides via Move Up/Down or drag.
- **Affected Components:** `internal/web/static/index.html`, `internal/web/static/css/style.css`, `internal/web/static/js/workspace.js`, `internal/web/static/js/presentation.js` (new).
- **Scene-Model / Persistence Changes:** Uses `Presentation.*` Go/WASM protocol commands from M2-1.
- **UI Implications:**
  - Add a dedicated **📽️ Presentation Storyboard (`#acc-presentation`)** tool panel on the right icon rail (`#railBtn-presentation`) and a **▶ Present** button in the top Studio header bar.
  - Inside `#acc-presentation`:
    - **Deck Header Controls:** Presentation Title, **▶ Launch Presenter Mode (`F5`)**, **+ Add / Capture Slide**, **⚡ From Camera Stops**, and **🔄 Sync to Camera Rig**.
    - **Ordered Slide Cards List (`#presentationSlidesList`):** Shows each slide's number badge, title, transition badge (`1.2s Fly-To` / `0.8s Crossfade`), camera target summary (`Node #3` or `X:65% Y:40% 1.8×`), and quick actions (**Preview/Activate**, **Update View from Stage**, **Move Up/Down**, **Duplicate**, **Delete**).
    - **Active Slide Inspector:** Edit Slide Title, Caption/Presenter Notes, Camera Framing (`Current Stage View`, `Frame Selected Object/Group`, or `Full Canvas Overview`), Transition Type/Duration/Easing, Hold Mode (`Manual Click` vs `Auto-Advance N sec`), Optical Spotlight integration, and a compact checklist of Scene Groups / Pinned HUD Callouts to Show or Hide on this slide.
- **Regression Risks:** Low; self-contained right-rail tool panel following `WorkspaceController` conventions.
- **Verification Method:** Node and live Chromium tests creating a 4-slide presentation deck, capturing views, configuring per-slide group visibility and transitions, reordering slides, and verifying Undo/Redo.
- **Acceptance Criteria:** Authors can create, edit, reorder, duplicate, delete, and preview presentation slides from the Studio UI with full Go/WASM authority.

#### M2-3: Live Fullscreen Presenter Mode, Step Navigation & Camera/Optics/Timeline Integration
- **Current Limitation / Defect:** The Studio has no fullscreen interactive presentation playback mode with step-by-step navigation or animated slide-to-slide transitions.
- **Evidence:** `internal/web/static/js/timeline.js`, `internal/web/static/js/workspace.js`.
- **User Benefit:** Clicking **▶ Present** (or pressing `F5`) launches an interactive presentation mode where the presenter can step forward and backward (`Space`, `ArrowRight`, `ArrowLeft`, `PageDown`, `PageUp`, or on-screen HUD buttons, plus numeric keys `1..9` to jump to a slide) while ambient animations (flows, ripples, glows, tickers) run continuously and transitions smoothly fly the Camera Rig, coordinate Stage 18 Optical Effects, and crossfade per-slide callout layers.
- **Affected Components:** `internal/web/static/js/presentation.js`, `internal/web/static/js/timeline.js`, `internal/web/static/js/effects.js`, `internal/web/static/css/style.css`.
- **Scene-Model / Persistence Changes:** Deterministic slide transition evaluator in `pkg/engine/scene/presentation.go` (`EvaluatePresentationAtStep` / `EvaluatePresentationAtTime`) and `js/presentation.js`.
- **UI Implications:**
  - Adds `#presentationStageHUD` (auto-hiding bottom bar in Presenter Mode) and `#presentationCaptionOverlay` (optional lower-third title & notes card rendered in the camera-fixed HUD plane).
  - Pressing `Esc` cleanly exits Presenter Mode and restores the author's previous editing workspace and selection state without mutating authored scene properties.
- **Regression Risks:** Low-to-medium; must ensure exiting Presenter Mode restores `#svgContainer` and authored visibility states 100% cleanly.
- **Verification Method:** Live headless Chromium test entering Presenter Mode, stepping through Slides 1 → 2 → 3 → 4 via keyboard and HUD controls, verifying camera transform, optical filter state, per-slide hidden/revealed group visibility, and caption text at each slide, then exiting via `Esc` and verifying clean workspace restoration.
- **Acceptance Criteria:** Smooth, deterministic slide transitions and step navigation in Presenter Mode across all animation families, Camera Rig modes, Optical Effects, and Pinned HUD overlays.

#### M2-4: Standalone Interactive HTML Presentation Export & Video Deck Production
- **Current Limitation / Defect:** `btnDownloadHTML` (`app.js:7637-7678`) only exports a passive single-view HTML wrapper with no slide navigation, and there is no way to export a presentation deck either as an interactive self-contained HTML presentation or as a timed MP4/WebP/APNG video walkthrough.
- **Evidence:** `internal/web/static/js/app.js:7637-7678`; `internal/web/static/js/export-modal.js`.
- **User Benefit:**
  1. **Interactive HTML Presentation Deck (`_presentation.html`):** Exports a single, offline-capable `.html` file containing the full SVG scene, slide deck manifest, and embedded interactive presenter runtime (keyboard/click navigation, slide drawer, captions toggle, auto-play toggle, and fullscreen button).
  2. **Timed Video / Draft Preview Export of Presentation Deck (`.mp4`, `.webp`, `.apng`):** Compiles the presentation slides (`TransitionDur` + `HoldDuration`) into a deterministic timeline schedule so **Export Draft Preview…** and **Animated Export Studio** render the complete multi-slide presentation (including camera flights, optical spotlight transitions, per-slide callout reveals, and optional lower-third slide titles) to MP4, WebP, or APNG using the existing Chromium-to-FFmpeg `/api/export` pipeline!
- **Affected Components:** `internal/web/static/js/presentation.js`, `internal/web/static/js/app.js`, `internal/web/static/js/export-modal.js`, `internal/web/static/js/timeline.js`.
- **Scene-Model / Persistence Changes:** `CompilePresentationTimeline()` in Go (`pkg/engine/scene/presentation.go`) and JS adapter so `setAnimTime(ms)` deterministically evaluates active slide index, transition progress, camera transform, optical filter, and per-slide target visibility at any timestamp `t` during headless Chromium frame capture.
- **UI Implications:**
  - Add **📽️ Export Interactive HTML Presentation** in the Export Studio and Presentation Storyboard panel.
  - Add a **"Render Presentation Storyboard Deck"** toggle in **Animated Export Studio** and **Export Draft Preview…** when the project contains 2+ presentation slides.
- **Regression Risks:** Low; reuses the proven `setAnimTime(ms)` and `/api/export` streaming rasterizer pipeline with zero second renderer.
- **Verification Method:** Live Chromium verification loading the exported `_presentation.html` file in a fresh browser page, stepping through slides via keyboard events, and verifying DOM/transform changes; plus actual Draft Preview and MP4/WebP/APNG media export verification via `ffprobe` and multi-frame pixel-diff checks on Kiwiberry.
- **Acceptance Criteria:** Exported `_presentation.html` runs standalone offline with full keyboard/mouse slide navigation; exported MP4/WebP/APNG presentation videos pass `ffprobe` and show distinct visual frames across each slide and transition.

---

## 12. Implementation-Ready Hydrogen Prompt — Stage 19-M1

```markdown
# Antigravity / Hydrogen — Stage 19-M1: Studio Workflow and Project Reliability

**Project:** SVG Animator Studio  
**Agent:** Hydrogen — Implementation  
**Programme:** Stage 19 — Studio Workflow and Presentation  
**Milestone:** Stage 19-M1 — Studio Workflow and Project Reliability  
**Planning reference:** `docs/stage19-studio-workflow-and-presentation-plan.md`, Sections 1–7 and 10  
**Starting baseline:** Verify current repository HEAD (Stage 18-M2 accepted at `8c3c8e2`)  
**Authorisation:** Implement Stage 19-M1, test, document, commit, push and deploy to Kiwiberry (`http://192.168.100.40:8088/`)  
**Final status:** IMPLEMENTED — AWAITING USER VISUAL ACCEPTANCE

## 1. Objective

Implement **Stage 19-M1 — Studio Workflow and Project Reliability** as specified in `docs/stage19-studio-workflow-and-presentation-plan.md` (Section 10, items **M1-1 through M1-6**).

This milestone hardens project persistence (`.sva` and SQLite), fixes Go/WASM Undo/Redo control synchronization, adds unsaved-changes tracking (`isDirty`) and crash/reload auto-recovery, fixes complex-scene hit-testing precedence, generalizes alignment/distribution/arrow-nudging to all object families, and adds direct on-canvas resize and rotation handles (including `Rotation` support for `Node` and `Image`).

## 2. Scope & Guardrails

1. **Keep Stage 16 Widget Maker & Component Builder feature-frozen:** Do not add new Widget Maker or Component Builder features. Preserve all existing Stage 16, 17, and 18 regression tests.
2. **Maintain Go/WASM authority:** All geometry, bounding-box alignment/distribution, rotation, `.sva` encoding/decoding, and history snapshots must be authoritative in Go (`pkg/engine/scene/`, `pkg/engine/sva/`, `cmd/wasm/`) with synchronized JS presentation adapters.
3. **Do not implement Stage 19-M2 Presentation Mode during M1.**

## 3. Required Deliverables (M1-1 to M1-6)

1. **M1-1 — `.sva` Package Round-Trip Fidelity & Schema Completeness (`pkg/engine/sva/`):**
   - Add `Composites []scene.CompositeDef`, `CompositesCounter int64`, and `LiteEffectsCounter int64` to `sva.ScenePayload` (`pkg/engine/sva/model.go`) and wire them in `encoder.go` and `decoder.go`.
   - Fix `BuildProjectFromStudioState` (`pkg/engine/sva/encoder.go:460, 607-714`) so structured `raw.Canvas`, `raw.Camera`, `raw.Optical`, and `raw.Frame` are authoritative and are **never** overwritten by legacy control lookups in `extractSceneConfigsFromControls`. Update fallback control ID lookups to match current `SceneState.trackedControlIds` (`startXZoomSlider`, `endXZoomSlider`, `driftSwaySlider`, `driftBreatheSlider`, `durationSlider`, `loopSelect`).
   - Verify 100% `.sva` round-trip fidelity for Stage 18 multi-stop camera journeys, camera roll/shake/tracking, all 7 animated optical effects, optical stops, optical coordination, `pinToViewport` objects, and Stage 16E composites.

2. **M1-2 — Authoritative Go/WASM Undo/Redo DOM & Control Synchronization (`js/engine-bridge.js`, `js/history.js`):**
   - Update `EngineBridge.syncFromEngineSnapshot(snap)` (`internal/web/static/js/engine-bridge.js:1358-1470`) to comprehensively restore all `snap.canvas`, `snap.camera` (including `window._cameraJourneyStops`), `snap.optical` (including `window._opticalStops` and `snap.optical.coord`), `snap.frame`, and `snap.parameters` into their DOM inputs and `SceneState.controls` **before** calling `ControlStateAdaptor.syncFromDOM()`.
   - Ensure `HistoryManager.undo()` and `redo()` (`internal/web/static/js/history.js:590-628`) also restore `NodePresets` and custom control states so Undo and Redo are 100% deterministic in both WASM and fallback modes.

3. **M1-3 — Unsaved Changes (`isDirty`) Tracking, Header Save Button, Unload Guard & Auto-Recovery Draft (`js/projects.js`, `index.html`):**
   - Track `ProjectManager.isDirty` across edits, saves, `.sva` exports, project loads, and new-project resets.
   - Update `#activeProjectHeaderBadge` to display an amber `• Unsaved` indicator when `isDirty` is true, and add a direct **💾 Save** button (`#btnHeaderSaveProject`, `Ctrl+S`) in the top header bar.
   - Add a confirmation check before overwriting an unsaved project via Load, New Project, or Import `.sva` (bypassed when `window.__svaSkipUnsavedPrompt === true` for automated test harnesses), plus a browser `beforeunload` listener when `isDirty` is true.
   - Save a 2.5-second debounced automatic recovery draft to `localStorage` (`sva_studio_autorecovery_v1`) when `isDirty` is true, with an appropriate SQLite fallback (`_autosave_draft`) for large projects that exceed browser `localStorage` quotas. Recovery must be offered explicitly via a non-blocking restore banner on startup, must **never** silently replace a saved project, and must handle missing, unavailable, or failed storage safely without blocking editing.

4. **M1-4 — Complex-Scene Hit-Testing Precedence & Playhead-Safe Save/Export (`js/stage.js`, `js/still-export-modal.js`):**
   - Fix `stage.js` pointerdown hit testing so direct DOM element hits (`e.target.closest('[data-node-id], [data-image-id], [data-lite-id], [data-glow-id], [data-ripple-id], [data-flow-id]')`) are evaluated according to actual SVG stacking order **before** falling back to geometric coordinate queries (`findNodeAtPct`, `findImageAtPct`).
   - When opening **Still & Print Export Studio** (`still-export-modal.js`), initialize `#stillTimeSlider` and `#stillTimeNum` to the current Studio playhead timestamp (`AppCoordinator.getCurrentPlayheadSeconds()`) rather than resetting to `0.0s`.
   - Ensure project save, `.sva` export, and standalone SVG/HTML export always serialize clean `t = 0` authored scene state even when the timeline playhead is paused at `t > 0`.

5. **M1-5 — Universal Multi-Object Alignment, Distribution & Keyboard Arrow Nudging (`pkg/engine/scene/transform.go`, `js/coordinator.js`):**
   - Generalize `pkg/engine/scene/transform.go` to support `MoveObjects`, `AlignObjects`, and `DistributeObjects` across all visual object types (`node`, `lite`, `image`, `glow`, `ripple`, `flow`, `group`), converting cleanly between percentage coordinates (`0..100%`) and pixel coordinates (`0..canvasW`, `0..canvasH`).
   - Expose `Objects.Move`, `Objects.Align`, and `Objects.Distribute` in the Go/WASM protocol (keeping `Nodes.MoveGroup`, `Nodes.Align`, and `Nodes.Distribute` aliases working).
   - Wire `AppCoordinator.moveSelectedNodes`, `alignSelectedNodes`, and `distributeSelectedNodes` so alignment, distribution, and keyboard arrow nudging (`Arrow` = `1%` or grid step, `Shift+Arrow` = `5%`, `Alt+Arrow` = `0.2%`) work across any single or mixed selection of unlocked objects.

6. **M1-6 — Direct On-Canvas Resize & Rotation Handles + Node/Image Rotation Support (`pkg/engine/scene/model.go`, `js/stage.js`, `js/scene-state.js`, `js/context-editor.js`):**
   - Add `Rotation float64` (`json:"rotation,omitempty"`) to `scene.Node` and `scene.Image` in Go and JS (range `-360°` to `+360°`, matching `LiteEffect`), render `rotate(deg)` around object centers in `buildNodesSVG` and `buildImagesSVG`, and expose **Rotation (°)** controls (`-360°` to `+360°`) in the Node and Image inspectors.
   - Add 8 interactive resize handles (`nw`, `n`, `ne`, `e`, `se`, `s`, `sw`, `w`) and 1 top rotation handle to `#nodeSelectionBox` in `#trajectorySvg` (`stage.js`) when a single unlocked resizable/rotatable object (`node`, `image`, `lite`) is selected, committing a single atomic Undo history entry on pointerup. Preserve the existing specialised manipulation of `Flow`, `Glow`, and `Ripple` objects.

## 4. Verification, Deployment & Reporting

1. Compile `internal/web/static/wasm/engine.wasm` (`GOOS=js GOARCH=wasm go build -o internal/web/static/wasm/engine.wasm ./cmd/wasm`).
2. Run all Go unit tests (`go test ./...`) and all Node regression suites (`node internal/web/static/js/regression-harness.js`), adding new M1 tests for `.sva` round-trip, Undo/Redo control sync, dirty-state tracking, mixed-object alignment/distribution/nudging, and resize/rotation handles.
3. Build the production binary, deploy to Kiwiberry (`http://192.168.100.40:8088/`), and run a live headless Chromium verification harness checking M1-1 through M1-6 and confirming zero orphan Chromium/FFmpeg processes.
4. Update BookStack Project Log (Book ID `353`) and User Guide (Page `484`), commit and push to all remotes (`origin`, `gitea`, `github`), and stop at **Stage 19-M1 — IMPLEMENTED, AWAITING USER VISUAL ACCEPTANCE**.
```

---

## 13. Implementation-Ready Hydrogen Prompt — Stage 19-M2

```markdown
# Antigravity / Hydrogen — Stage 19-M2: Presentation and Production Workflow

**Project:** SVG Animator Studio  
**Agent:** Hydrogen — Implementation  
**Programme:** Stage 19 — Studio Workflow and Presentation  
**Milestone:** Stage 19-M2 — Presentation and Production Workflow  
**Planning reference:** `docs/stage19-studio-workflow-and-presentation-plan.md`, Sections 8, 9, and 11  
**Starting baseline:** Stage 19-M1 user accepted — verify current repository HEAD  
**Authorisation:** Implement Stage 19-M2, test, document, commit, push and deploy to Kiwiberry (`http://192.168.100.40:8088/`)  
**Final status:** IMPLEMENTED — AWAITING USER VISUAL ACCEPTANCE

## 1. Objective

Implement **Stage 19-M2 — Presentation and Production Workflow** as specified in `docs/stage19-studio-workflow-and-presentation-plan.md` (Section 11, items **M2-1 through M2-4**).

This milestone introduces an authoritative Go-owned **Presentation Storyboard & Slide Deck** system (`PresentationConfig` and `PresentationSlide`), a dedicated **Presentation Storyboard (`#acc-presentation`)** panel in the Studio, a live fullscreen **Presenter Mode** with keyboard/click step navigation and animated camera/optical/visibility slide transitions, standalone **Interactive HTML Presentation Export (`_presentation.html`)**, and deterministic **MP4/WebP/APNG Video Deck Export** using the existing Chromium-to-FFmpeg `/api/export` pipeline.

## 2. Scope & Guardrails

1. **Single Authoritative Rendering Pipeline:** Do not create a second SVG or video renderer. Presentation slides must evaluate deterministically through the authoritative scene, Camera Rig, Optical Effects, layer visibility, and `setAnimTime(ms)` timeline architecture.
2. **Keep Stage 16 Widget Maker & Component Builder feature-frozen:** Preserve all existing Stage 16, 17, 18, and 19-M1 regression tests.
3. **Offline Self-Contained Exports:** Standalone exported `_presentation.html` files must operate 100% offline with zero external CDN or WASM runtime dependencies.

## 3. Required Deliverables (M2-1 to M2-4)

1. **M2-1 — Authoritative Go Presentation Storyboard & Slide Deck Model (`pkg/engine/scene/presentation.go`, `model.go`, `sva/`):**
   - Implement `PresentationConfig`, `PresentationSlide`, and `PresentationCameraView` in `pkg/engine/scene/model.go` and `pkg/engine/scene/presentation.go`.
   - Include `Presentation PresentationConfig` in `scene.Scene`, `scene.Snapshot`, and `sva.ScenePayload` with full Undo/Redo, SQLite save/load, and `.sva` package round-trip support.
   - Implement Go/WASM protocol commands: `Presentation.Get`, `Presentation.Update`, `Presentation.AddSlide`, `Presentation.UpdateSlide`, `Presentation.DeleteSlide`, `Presentation.ReorderSlides`, `Presentation.DuplicateSlide`, `Presentation.CaptureCurrentView`, `Presentation.GenerateFromCameraStops`, and `Presentation.SyncToCameraJourney`.
   - Implement deterministic presentation evaluation (`EvaluatePresentationAtTime` / `CompilePresentationTimeline`) so a multi-slide deck maps cleanly onto a cumulative timeline (`TransitionDur` + `HoldDuration` per slide) for timeline scrubbing and video export.

2. **M2-2 — Presentation Storyboard UI & Slide Authoring Workflow (`index.html`, `js/presentation.js`, `js/workspace.js`):**
   - Add the **📽️ Presentation Storyboard (`#acc-presentation`)** right-rail tool button (`#railBtn-presentation`) and drawer panel, plus a **▶ Present** button (`#btnLaunchPresenter`, `F5`) in the top Studio header bar.
   - Provide controls to **+ Capture Slide from Current View**, **⚡ Generate Slides from Camera Stops**, **🔄 Sync Slides to Camera Rig**, reorder slides (Move Up/Down), duplicate/delete slides, and configure each slide's Title, Notes/Caption, Camera Framing (`Custom Coords`, `Target Object/Group`, or `Full Canvas`), Transition (`camera-fly`, `crossfade`, `slide-left`, `slide-up`, `zoom-fade`, `cut`), Transition Duration (`0.1..10.0s`) & Easing, Hold Duration (`0` = manual click, `>0` = auto-advance seconds), Optical Spotlight preset, and per-slide Hidden/Revealed Groups & Callouts.

3. **M2-3 — Live Fullscreen Presenter Mode & Step Navigation (`js/presentation.js`, `css/style.css`):**
   - Clicking **▶ Present** (`F5`) enters a clean fullscreen presentation stage hiding all authoring drawers, reticles, and selection overlays.
   - Render an auto-hiding bottom presenter HUD (`#presentationStageHUD`) with Slide Counter & Title, Previous (`←` / `PageUp`), Next (`→` / `Space` / `PageDown`), Play/Pause Auto-Advance, Slide Jump Menu (`1..9`), Toggle Captions/Notes overlay (`#presentationCaptionOverlay`), and Exit (`Esc`).
   - Stepping between slides smoothly animates Camera Rig framing, Stage 18 Optical Effects (including spotlighting the slide's target object), timeline range playback, and per-slide group/layer visibility transitions while ambient animations (flows, ripples, glows, tickers) run continuously without jarring resets.
   - Exiting Presenter Mode (`Esc`) restores the exact authoring workspace, camera state, and object visibility without mutating authored scene properties.

4. **M2-4 — Standalone Interactive HTML Presentation Export & Video Deck Production (`js/presentation.js`, `js/app.js`, `js/export-modal.js`):**
   - Add **📽️ Export Interactive HTML Presentation (`_presentation.html`)** producing a self-contained single-file HTML presentation with embedded SVG, slide manifest, and vanilla JS presenter controller supporting keyboard (`→`, `←`, `Space`, `Home`, `End`, `F`, `C`), click/touch navigation, smooth camera/optical/visibility transitions, caption lower-third overlay, and auto-play kiosk mode.
   - Integrate Presentation Storyboard timing into **Export Draft Preview…** and **Animated Export Studio (`export-modal.js`)** so multi-slide presentations can be exported directly to **MP4, WebP, and APNG** via `setAnimTime(ms)` and the existing `/api/export` Chromium-to-FFmpeg streaming pipeline.

## 4. Verification, Deployment & Reporting

1. Compile `internal/web/static/wasm/engine.wasm` and verify `go test ./...` and `node internal/web/static/js/regression-harness.js`.
2. Build, deploy to Kiwiberry (`http://192.168.100.40:8088/`), and run a live headless Chromium verification harness (`cmd/verify-stage19-m2/`) testing:
   - Slide creation, capture, reordering, per-slide visibility, and `.sva` + SQLite + Undo/Redo round-trip.
   - Live Presenter Mode entry, keyboard/HUD step navigation across 4+ slides, camera/optical/visibility transition verification, and clean `Esc` exit.
   - Standalone exported `_presentation.html` interactive navigation in a fresh headless Chromium page.
   - Actual Draft Preview and MP4/WebP/APNG video export of a multi-slide presentation deck verified with `ffprobe` and multi-timestamp frame pixel-diff checks, confirming zero leftover Chromium/FFmpeg processes.
3. Update BookStack Project Log (Book ID `353`) and User Guide (Page `484`), commit and push to all remotes, and stop at **Stage 19-M2 — IMPLEMENTED, AWAITING USER VISUAL ACCEPTANCE**.
```

---

## 14. Documentation & BookStack Reference

- **Repository Planning Document:** [`docs/stage19-studio-workflow-and-presentation-plan.md`](file:///root/projects/svg-animator/docs/stage19-studio-workflow-and-presentation-plan.md)
- **BookStack Project Log:** Book ID `353` (`SVG-Animator Project Log`, `https://notes.seaoffate.net/books/svg-animator-project-log`) — Stage 19 Planning & Architecture page created/updated.
- **BookStack User Guide:** Page ID `484` — Untouched during planning per governance rules (will only be updated by Hydrogen once Stage 19 features are implemented and verified).

---

## 15. Approved Planning Decisions

All three Stage 19 design decisions have been reviewed and **approved by the user**:

1. **Approved — Stateful Storyboard Slides Referencing the Shared Scene (Stage 19-M2):**
   - Presentation slides are modelled as stateful storyboard slides referencing the project's shared scene, with slide-specific camera framing, timeline windows, transitions, visibility, and callouts (plus sync with Stage 18-M2 multi-stop camera journeys).
   - **Mandatory constraint:** Slide playback and presenter stepping must **never** permanently modify authored scene properties.
2. **Approved — 2.5-Second Debounced Automatic Recovery Drafts with `localStorage` + SQLite Fallback (Stage 19-M1):**
   - M1-3 implements 2.5-second debounced automatic recovery drafts stored in browser `localStorage` (`sva_studio_autorecovery_v1`) with an appropriate SQLite fallback (`_autosave_draft`) for large projects that exceed `localStorage` quotas.
   - **Mandatory constraints:** Recovery must be offered explicitly to the user, must **never** silently replace a saved project, and must handle missing or failed storage safely.
3. **Approved — On-Canvas Resize & Rotation Controls for Nodes and Images (Stage 19-M1):**
   - M1-6 adds on-canvas resize and rotation controls for `Node` and `Image` objects with `Rotation` from `-360°` to `+360°` (matching `LiteEffect`).
   - **Mandatory constraint:** Preserve the existing specialised manipulation of `Flow`, `Glow`, and `Ripple` objects.

---

## 16. Suggested Readiness Criteria for a Future Windows / Linux Desktop Distribution Programme

Once **Stage 19-M1** and **Stage 19-M2** are implemented and accepted, SVG Animator Studio should satisfy the following **7 Desktop Distribution Readiness Gates** before initiating a dedicated Windows / Linux packaging programme:

1. **Zero-Data-Loss Project Lifecycle Gate (Delivered by Stage 19-M1):**
   - 100% `.sva` and SQLite round-trip parity across all Stage 16–19 schemas, dirty-state (`isDirty`) tracking, `beforeunload` / project-switch confirmation guards, and automatic crash/reload draft recovery.
2. **Deterministic Undo/Redo & Direct Manipulation Gate (Delivered by Stage 19-M1):**
   - Full Go/WASM Undo/Redo synchronization across all ~247 studio controls and object collections, universal multi-object alignment/distribution/arrow-nudging, and direct on-canvas resize/rotate handles.
3. **Self-Contained Presentation & Production Output Gate (Delivered by Stage 19-M2):**
   - Verified standalone SVG, standalone interactive HTML Presentation Deck (`_presentation.html`), Widget Package (`.zip`), Still/Print (`PNG`/`WebP`/`JPEG`), Draft Preview, and Animated (`MP4`/`WebP`/`APNG`) exports.
4. **OS-Agnostic Path & Runtime Data Directory Isolation:**
   - Default `DataDir` (`studio_library.db`, `render_workspace/`, `config.json`) must resolve automatically to standard per-user OS application data directories when launched outside a development repo (`%LOCALAPPDATA%\SVGAnimatorStudio` on Windows; `$XDG_DATA_HOME/svg-animator-studio` or `~/.local/share/svg-animator-studio` on Linux) while preserving `-datadir` CLI override for portable/server installs.
5. **External Dependency Discovery & Bundled Fallback (`Chromium` & `FFmpeg`):**
   - The Go rasterizer (`internal/rasterizer/rasterizer.go`) must automatically detect installed browsers on Windows/Linux (Microsoft Edge, Google Chrome, Chromium) and bundled/system `ffmpeg` / `ffprobe` binaries (`ffmpeg.exe` on Windows), surfacing a clear **System Dependencies Health Check** dialog in the Studio if FFmpeg or a Chromium-based browser is missing.
6. **Pure-Go Cross-Compilation & Single-Binary Asset Embedding:**
   - Because SVG Animator Studio already uses pure-Go SQLite (`modernc.org/sqlite`, `CGO_ENABLED=0`) and embeds the entire frontend + `engine.wasm` via `//go:embed`, verify reproducible `GOOS=windows GOARCH=amd64` and `GOOS=linux GOARCH=amd64` builds with zero C compiler (`cgo`) dependency.
7. **Desktop Window Shell / Native Launcher Decision:**
   - Decide between a lightweight native tray/app-window launcher (e.g. launching the embedded Go server on an ephemeral loopback port `127.0.0.1:0` and opening a frameless Edge WebView2 / Chromium `--app=...` window with clean process shutdown on window close) vs. a background local service with browser launch.
