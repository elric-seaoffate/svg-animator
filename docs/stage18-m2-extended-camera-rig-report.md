# Stage 18-M2 — Extended Camera Rig, Cinematic Coordination & Draft Preview Export Implementation & Verification Report

- **Project:** SVG Animator Studio
- **Programme:** Stage 18 — Cinematic Animation and Optical Effects
- **Milestone:** Stage 18-M2 — Extended Camera Rig, Cinematic Coordination & Draft Preview Export
- **Agent:** Hydrogen — Implementation
- **Planning Reference:** [`docs/stage18-animated-optics-and-camera-rig-plan.md`](stage18-animated-optics-and-camera-rig-plan.md) (Sections 1, 3, 4 & 6) & BookStack Project Log Page `532`
- **Starting Baseline:** `6d074bb` (Stage 18-M1 Corrections — **USER ACCEPTED**)
- **Target Deployment:** Kiwiberry at `http://192.168.100.40:8088/`
- **Milestone Status:** **Stage 18-M2 — IMPLEMENTED, AWAITING USER VISUAL ACCEPTANCE**

---

## 1. Executive Summary

Stage 18-M2 completes the Stage 18 programme by transforming SVG Animator Studio's Camera Rig into a Go/WASM-authoritative, multi-movement cinematic animation system coordinated with Stage 18-M1's seven animated optical effects, while introducing viewport-pinned HUD overlays (`Pin to Viewport`) and a fast general-purpose `Export Draft Preview…` workflow:

1. **Extended Camera Rig (13 Movements + Shared Timing & Overscan Clamping):**
   - **13 Camera Movements:** `static` (*Static Locked-Off Shot*), `ken-burns` (*Ken Burns Pan & Zoom*), `pan` (*Guided Pan*), `push-in` (*Push-In*), `pull-back` (*Pull-Back*), `whip-pan` (*Whip-Pan*), `tracking` (*Target / Object Tracking Follow*), `reveal` (*Stage / Overview Reveal*), `camera-roll` (*Camera Roll / Dutch Tilt*), `camera-shake` (*Camera Shake / Impulse*), `multi-stop` (*Multi-Stop Camera Journey*), `perspective-tilt` (*Simulated 2.5D Perspective Tilt* — static & animated), and `handheld-drift` (*Organic Handheld Drift*).
   - **Shared Camera Timing & Playhead Integration:** Independent `StartDelay` (`0..60 s`) with a **`⏱` Set Start Delay from Playhead** button (`#btnCamDelayPlayhead`), `Duration` (`0.2..300 s`), `HoldStart` (`0..120 s`), `HoldEnd` (`0..120 s`), `Easing` (`ease-in-out`, `cinematic`, `linear`, `ease-out`, `ease-in`, `whip`), and `Once` / `Loop` / `Ping-Pong` playback modes.
   - **Prevent Overscan (`ClampToCanvas`, default `true`):** Clamps camera translation to canvas bounds when zoomed in (`zoom >= 1.0`) so background edges are never exposed unintentionally, while unchecking allows `1.0×` diagram pans, `< 1.0×` wide overview shots, and reveal transitions.

2. **Multi-Stop Camera Journeys (`motion: "multi-stop"`, `2..16` Stops):**
   - Ordered camera stop list (`CameraStop` in `pkg/engine/scene/model.go`) supporting `2..16` stops with editable stop name, target selector (`Scene Coordinates` or live `Node`, `LiteEffect`, `ImageObject`, or `Group`), `X%`, `Y%`, `OffsetX%`, `OffsetY%`, `Zoom`, `Roll (°)`, `Move (s)`, `Hold (s)`, and per-segment `Easing`.
   - **Centripetal Catmull-Rom ($\alpha = 0.5$) Path Interpolation with Zero-Overshoot Hold Clamping:** Smooth curved spatial trajectories through multi-stop sequences, with tangents clamped to zero (`(0, 0)`) at any stop where `HoldDuration > 0` so the camera comes to a complete rest during dwell intervals without spatial overshoot.
   - **Stage Trajectory & Numbered Stop Markers:** Interactive dashed trajectory curve (`#cameraJourneyPath`) and numbered stop badges (`①..⑯` in `#cameraStopMarkersGroup`) rendered on the editing stage overlay (`#trajectorySvg`) and never emitted into exported SVG/WebP/APNG/MP4 media.
   - **Non-Destructive Deleted Target Fallback:** If a targeted scene object is deleted, the stop preserves its last resolved `(X, Y)` coordinates and displays an inline warning (`⚠️ Target missing — using saved position.`).

3. **Camera-Fixed Overlays — `📌 Pin to Viewport` (`#scene-hud-layer`):**
   - First-class `PinToViewport bool` (`json:"pinToViewport"`) on `DiagramNode`, `LiteEffect`, `ImageObject`, and `Group`, exposed in both the Left Drawer inspectors (`#nodePinToViewportChk`, `#litePinToViewportChk`, `#imagePinToViewportChk`, `#grpPinChk`) and the Floating Context Inspector (`#fctx-nodePinToViewportChk`, `#fctx-litePinToViewportChk`, `#fctx-imagePinToViewportChk`, `#fctx-groupPinToViewportChk`).
   - Pinned objects and pinned groups are emitted into `<g id="scene-hud-layer">` inside `<g clip-path="url(#viewportClip)">`, outside `<g id="cameraStage3D">`, `.camera-rig`, `#opt-mb-outer`, and `#opt-filter-root`, and below `#frameAssembly`. They remain 100% stationary and optically unblurred while world content pans, zooms, tilts, and blurs underneath.

4. **Camera & Optical Effects Coordination (`OpticalCoordinationConfig`):**
   - **Timing Coordination (`syncTiming`):** `none` (*Independent Optical Timing*), `camera-move` (*Match Camera Move Timing* — inherits camera `StartDelay`, `Duration`, `HoldStart`, `HoldEnd`, `Loop`, and `Easing`), and `camera-stops` (*Follow Multi-Stop Journey Segments*).
   - **Focal Positioning (`focalSpace`):** `viewport` (*Viewport Coordinates*), `scene` (*Scene Space — Project Through Camera* via `ProjectScenePointToViewport`), and `camera-target` (*Follow Active Camera Target / Stop* with optional explicit scene object override).
   - **Velocity-Linked Motion Blur & Chromatic Aberration (`velocityLink`):** Stateless analytical central-difference camera velocity evaluation ($\Delta t = 1/120\text{ s}$) driving directional Motion Blur (`stdDeviation` and angle) and Chromatic Aberration (`dx`/`dy` split) proportional to instantaneous screen-space camera speed (`velocityGain` `0.1..5.0×`, `autoDirection`), automatically returning to `0 px` (`filterBypass: true`) during stationary holds and after movement completion.

5. **Five Editable Cinematic Presets (`#camPresetSelect` in `#acc-camera`):**
   - *Slow Push-In with Focus Shift* (`slow-push-focus`)
   - *Tracking Reveal* (`tracking-reveal`)
   - *Whip-Pan with Motion Blur* (`whip-pan-blur`)
   - *Wide-to-Detail Transition* (`wide-to-detail`)
   - *Focused Diagram Walkthrough* (`diagram-walkthrough` — 3-stop journey targeting live diagram nodes with coordinated radial focus pull)
   - All presets populate real editable controls and record a single Undo/Redo history snapshot.

6. **General-Purpose `⚡ Export Draft Preview…` (`#draftPreviewExportModal`):**
   - Available in `#acc-export` via `#btnOpenDraftPreviewModal` (`⚡ Export Draft Preview…`) and handled by `window.DraftPreviewExporter` (`internal/web/static/js/export-modal.js`).
   - Compact dialog containing only **Output Filename**, **Resolution Scale** (`25%`, `50%` default, `75%`, `100%`), **Frame Rate** (`12`, `15` default, `24`, `30` FPS), **Output Format** (`MP4 (H.264)` default, `Animated WebP`, `APNG`), `Cancel`, and `Export Preview`, without mutating the user's full-quality Export Studio settings.

---

## 2. Verification Results (Checkpoints A–F on Kiwiberry `http://192.168.100.40:8088/`)

Automated verification harness [`scripts/cmd/verify-stage18-m2/main.go`](../scripts/cmd/verify-stage18-m2/main.go), Go unit tests [`pkg/engine/scene/camera_test.go`](../pkg/engine/scene/camera_test.go), and the 104-scenario Node regression suite [`scripts/regression-harness.js`](../scripts/regression-harness.js) were executed against the live studio server on Kiwiberry (`http://192.168.100.40:8088/`).

### 2.1 Go Unit Tests, Node Regression Harness & Panel Layout Stability
- **`./scripts/build-wasm.sh && go vet ./... && go test ./...`:** `100% PASS` across all Go packages (`pkg/engine/scene` including `TestStage18M2ExtendedCameraMovements`, `TestStage18M2MultiStopJourneyAndDeletedTargetFallback`, `TestStage18M2CoordinatedCameraAndOptics`, and `TestStage18M2PinToViewportOnObjectsAndGroups`).
- **`node scripts/regression-harness.js`:** `100% PASS` across all 104 scenarios (including Scenario 101 Stage 17-M1, Scenario 102 Stage 17-M2, Scenario 103 Stage 17-M3, and Scenario 104 Stage 18-M2).
- **`#acc-camera` & `#nodeEditor` Horizontal Overflow Checks:**
  - `#acc-camera` across all 13 camera modes at **`1440 × 900`:** `clientWidth = 310 px`, `scrollWidth = 310 px`, `maxOverflowPx = 0 px` (`passed: true`).
  - `#acc-camera` across all 13 camera modes at **`1280 × 800`:** `clientWidth = 310 px`, `scrollWidth = 310 px`, `maxOverflowPx = 0 px` (`passed: true`).
  - `#nodeEditor` & Floating Inspector (`#nodePinToViewportChk`, `#fctx-nodePinToViewportChk`) at **`1440 × 900`:** `clientWidth = 181 px`, `scrollWidth = 181 px`, `overflowPx = 0 px` (`passed: true`).

### 2.2 Live Managed-Chromium Browser Checkpoints (Checkpoints A, B, C, D, E, F)

| Checkpoint | Test Name | Result | Detail |
| :--- | :--- | :---: | :--- |
| **Checkpoint C-HUD** | Rendered-pixel audit: `Pin to Viewport` HUD remains stationary while world pan + blur moves underneath | **PASS** | `hudTopDiffPx=0 (expected 0), worldBotDiffPx=91828 (expected >2000)` |
| **Checkpoint A** | Camera Start Delay from Playhead (`#btnCamDelayPlayhead`) | **PASS** | `camDelay=0.65` |
| **Checkpoint A-D** | Whip-Pan + Velocity-Linked Motion Blur (`0 px` during holds, active mid-move, deterministic reverse scrub) | **PASS** | `mbStdMid=49.08 0, holdBypass=true, revMatch=true` |
| **Checkpoint A** | 2D Camera Roll + Stateless Camera Shake evaluation | **PASS** | `transform=translate3d(17.155px, -79.761px, 0px) rotateZ(12.138deg) scale(1.6655)` |
| **Checkpoint A** | Animated 2.5D Perspective Tilt stage transform evaluation | **PASS** | `s3dMid=perspective(1000px) rotateX(-16.93deg) rotateY(14.31deg)` |
| **Checkpoint B** | Multi-Stop Camera Journey stage trajectory & numbered stop markers (never emitted in exported SVG) | **PASS** | `markerCount=3, pathLen=456` |
| **Checkpoint B** | Deleted camera stop target fallback warning (`"Target missing — using saved position."`) | **PASS** | `warnText=⚠️ Target missing — using saved position.` |
| **Checkpoint E** | Compact `Export Draft Preview` dialog contains only Filename, Scale (`25–100%`), FPS (`12–30`), Format (`MP4`/`WebP`/`APNG`), `Cancel` & `Export Preview` | **PASS** | `selects=3, inputs=1` |
| **Checkpoint F** | Project save/load round-trip preserves Multi-Stop Camera, Optical Coordination & `Pin to Viewport` | **PASS** | `motion=multi-stop, stops=3, node3Pinned=true` |

### 2.3 Multi-Frame Decoded WebP, APNG & MP4 Media Export Verification
Every exported animation bundle (4 camera/optical movement showcases, 2 Draft Preview scaled exports, and 1 full-resolution `1280 × 1280 @ 30 FPS` mixed-animation export = 21 media files across WebP, APNG, and MP4) was rendered through `rasterizer.ExportBundleContext` and decoded back into individual PNG frames via FFmpeg to verify exact frame counts and non-zero frame deltas:

| Export Bundle | Resolution & FPS | Frames (WebP / APNG / MP4) | File Sizes (WebP / APNG / MP4) | Elapsed Time | Frame Delta Checks |
| :--- | :--- | :---: | :---: | :---: | :---: |
| **`01_whip_pan_velocity_blur`** | `180×180 @ 10 FPS` (`2.4s`) | `24 / 24 / 24` | `42.9 KB / 198.0 KB / 24.5 KB` | `1.86 s` | **PASS** (`f1 vs f12` diff `0.6178`, `f5 vs f17` diff `0.6294`) |
| **`02_push_in_focus_shift`** | `180×180 @ 10 FPS` (`2.4s`) | `24 / 24 / 24` | `47.4 KB / 194.5 KB / 22.8 KB` | `1.94 s` | **PASS** (`f1 vs f12` diff `0.4798`, `f5 vs f17` diff `0.5790`) |
| **`03_camera_roll_shake`** | `180×180 @ 10 FPS` (`2.4s`) | `24 / 24 / 24` | `78.0 KB / 394.0 KB / 66.0 KB` | `2.04 s` | **PASS** (`f1 vs f12` diff `0.5736`, `f5 vs f17` diff `0.5740`) |
| **`04_multistop_walkthrough`** | `180×180 @ 10 FPS` (`2.4s`) | `24 / 24 / 24` | `35.7 KB / 308.3 KB / 17.2 KB` | `2.05 s` | **PASS** (`f1 vs f12` diff `0.5476`, `f5 vs f17` diff `0.5152`) |
| **`draft_25pct_320x320_12fps`** | **`320×320 @ 12 FPS`** (`2.0s`, **25% Draft**) | **`24 / 24 / 24`** | **`48.3 KB / 286.6 KB / 33.6 KB`** | **`2.54 s`** (**`9.58×` speedup**) | **PASS** (`f1 vs f13` diff `0.1750`, `f5 vs f19` diff `0.1986`) |
| **`draft_50pct_640x640_15fps`** | **`640×640 @ 15 FPS`** (`2.0s`, **50% Draft**) | **`30 / 30 / 30`** | **`159.1 KB / 1.08 MB / 92.2 KB`** | **`5.00 s`** (**`4.87×` speedup**) | **PASS** (`f1 vs f16` diff `0.1412`, `f6 vs f23` diff `0.1445`) |
| **`mixed_1280x1280_30fps`** | **`1280×1280 @ 30 FPS`** (`2.0s`, **100% Full**) | **`60 / 60 / 60`** | **`799.3 KB / 5.86 MB / 275.8 KB`** | **`24.34 s`** | **PASS** (`f1 vs f26` diff `0.1274`, `f13 vs f46` diff `0.1679`) |

- **Process Hygiene Check:** `zeroLeftoverProcesses: true` (`0` orphan Chromium or FFmpeg processes after all 21 exports).
