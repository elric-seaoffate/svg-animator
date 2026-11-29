# SVG Animator Studio — Stage 18: Animated Optical Effects and Cinematic Camera Rig Plan (Approved Scope)

- **Programme:** Stage 18 — Cinematic Animation and Optical Effects
- **Milestones (Strictly Two Milestones):**
  - **Stage 18-M1:** Animated Optical Effects (Full-Scene Optical Hierarchy, Defect Fixes & 7 Animated Optical Effects)
  - **Stage 18-M2:** Extended Camera Rig and Cinematic Coordination (Extended Camera Movements, Multi-Stop Journeys, Object Targeting, Camera/Optics Coordination, `Pin to Viewport` Fixed Overlays, Editable Cinematic Presets & General-Purpose `Export Draft Preview…`)
- **Author:** Gemini Neon (Planning and Architecture)
- **Verified Baseline:** Branch `main` @ `2360711` (`23607113cb60271ba0a05a4d71f1ee84ee477607` — Stage 17-M3)
- **Programme Status:** User Scope Decisions Applied — Ready for Stage 18-M1 Hydrogen Implementation
- **Frozen Subsystem Boundaries:** Stage 16F Widget Maker, Component Builder, simplified Export as Widget dialog, `svg-widget.js` external runtime API, Digital Twin, and Sentinel-PVE remain untouched.

---

## 1. Confirmed Architectural Decisions (User Amendments Applied)

1. **No Unnecessary Legacy-Project Compatibility Layer:**
   - There are no legacy production project files requiring obsolete background-only optical fallback or migration shims.
   - **Full Scene (`#scene-world`)** is the single standard optical-processing scope, covering the canvas background and all scene objects (except objects explicitly marked **Pin to Viewport** in M2 and the outer `#frameAssembly` presentation frame).
   - Current functional capabilities and existing automated regression test suites (`go test ./...`, Stage 16F, Stage 17-M1/M2/M3) are preserved while prioritising a clean, coherent scene architecture.
2. **Confirmed Stage 18-M1 Animated Optical Scope (7 Effects):**
   - **Tilt-Shift** (`tilt-shift`)
   - **Directional Motion Blur** (`motion-blur`)
   - **Extended Focus Pull** (`focus-pull`)
   - **Vignette** (`vignette`)
   - **Colour Grading** (`color-grade`)
   - **Chromatic Aberration** (`chromatic-aberration`)
   - **Bloom** (`bloom`)
   - All 7 effects use the shared Stage 17 timeline and deterministic timestamp evaluation, and M1 fixes the existing optical-scope, `45°` directional-blur, and timeline/gradient SMIL scrubbing defects.
   - `<feDisplacementMap>` Lens Distortion and multi-sample temporal shutter blur are excluded.
3. **`Export Draft Preview…` is a General-Purpose Export Feature (Not an Optics Toggle):**
   - Do **not** place a Fast Draft Preview toggle inside `#acc-optics`.
   - Implement **⚡ Export Draft Preview…** as a dedicated entry in `#acc-export` (*Export & Render Studio*), positioned in **Stage 18-M2** after the core optical and camera architecture is stable.
   - Uses the existing Chromium-to-FFmpeg `/api/export` streaming pipeline and the **exact same** animation evaluator as normal exports across all animation families, Camera Rigs, Optical Effects, and mixed scenes (zero second renderer, zero mutation of authored scene properties).
   - Provides **Output Filename**, **Resolution Scale** (`25%`, `50%`, `75%`, `100%`), **Frame Rate** (`12`, `15`, `24`, `30 FPS`), and **Output Format** (`MP4`, `Animated WebP`, `APNG`), with clear UI language explaining that draft preview reduces pixel count and frame count for quick turnaround while preserving full visual and effect fidelity.
4. **Camera-Fixed Overlays (`Pin to Viewport` in Stage 18-M2):**
   - Stage 18-M2 includes an explicit **Pin to Viewport (Fixed Overlay)** property (`pinToViewport: bool`) on scene objects and groups (`Node`, `LiteEffect` / `text-lite`, `Image`, `Group`) that places pinned annotations, titles, and HUD elements into `<g id="scene-hud-layer">` above `.camera-rig` and outside `#scene-world`, keeping them stationary and optically sharp while the camera moves and blurs the scene below.

---

## 2. Verified Baseline & Defect Inventory

| Area | Current Implementation (`2360711`) | Defects & Limitations Corrected in Stage 18 |
| :--- | :--- | :--- |
| **Scene Optical Hierarchy (`js/effects.js:711-780`, `js/scene-state.js:689`)** | `filterAttr` (`#opt-focus`, `#opt-mb-blur`) and `tilt-shift`'s blurred overlay wrap **only** `baseSurfaceMarkup` (background colour/grid/photo), leaving `#scene-layers` (all Nodes, Flows, Glows, Ripples, Images, LiteEffects, Groups) unfiltered. | **Fixed in M1:** Wrap `#scene-background` + `#scene-layers` inside `<g id="scene-world">` under `#opt-filter-root`, and use `<use id="opt-regional-overlay" href="#scene-world" filter="url(#opt-ts-blur)" mask="url(#ts-mask)" pointer-events="none"/>` for regional Tilt-Shift / Focus Pull so full-scene content blurs without duplicating child DOM IDs. |
| **Directional Motion Blur (`pkg/engine/scene/optics.go:85`, `js/effects.js:730`, `js/timeline.js:371`)** | Uses `<feGaussianBlur stdDeviation="bx by"/>`, which is axis-separable and produces an **isotropic circular blur at `45°`** (`along45R=66, perp45R=66`). In addition, `timeline.js:371` writes `stdDeviation = blur + ' 0'`, wiping out vertical blur during live playback/scrubbing. | **Fixed in M1:** Replace 2D axis-split Gaussian blur with the benchmark-verified **Rotated Coordinate Sandwich** (`rotate(+θ, cx, cy)` → 1D `<feGaussianBlur stdDeviation="strength 0"/>` → `rotate(-θ, cx, cy)`), yielding exact directional streaks at any angle (`along45R=120, perp45R=0` at `45°`, faster than 2D blur) and repairing `timeline.js:371`. |
| **Defs / Gradient SMIL Scrubbing (`rasterizer.go:783`, `timeline.js:595`, `still-export-modal.js:552`)** | Manual SMIL scrubbers only query `filter animate, filter animateTransform, mask animate, mask animateTransform`, missing `<linearGradient>`, `<radialGradient>`, `<stop>`, and `<feFuncR/G/B>` animations. | **Fixed in M1:** Extend manual SMIL scrubbers in `rasterizer.go`, `timeline.js`, and `still-export-modal.js` to evaluate `linearGradient`, `radialGradient`, `stop`, `feFuncR/G/B`, and `animateTransform[type="rotate"]` deterministically forwards and backwards. |
| **Camera Rig (`pkg/engine/scene/camera.go`, `js/effects.js:550-610`)** | Supports `static`, 2-point `ken-burns`, 8-segment `handheld-drift` (missing standalone CSS `pingpong`), and static-only `perspective-tilt`. Clamps `zoom >= 1.0` and viewport bounds `[0, W] × [0, H]`, blocking `1.0×` diagram pans and `<1.0×` pull-backs. CSS matrix lerp on `ken-burns` drifts slightly from Go's focal-coordinate lerp mid-move. | **Fixed in M2:** Unified parameterised camera pipeline supporting `pan`, `whip-pan`, geometric `push-in`/`pull-back`, `tracking`, `reveal`, `camera-roll`, deterministic stateless `camera-shake`, animated `perspective-tilt`, `multi-stop` journeys (`CameraStop[]`), object targeting, `ClampToCanvas` toggle, and sampled declarative CSS `@keyframes` matching Go evaluation. |

---

## 3. Unified Scene Rendering Hierarchy

Without rewriting individual object renderers (`nodes.js`, `flows.js`, `glows.js`, `ripples.js`, `images.js`, `lite-effects.js`, `groups.js`), `effects.js` and `scene-state.js` assemble four clean semantic planes inside `<svg viewBox="0 0 W H">`:

```xml
<svg viewBox="0 0 W H">
  <defs>
    <clipPath id="viewportClip"><rect x="0" y="0" width="W" height="H" /></clipPath>
    <!-- Optical filter defs (#opt-focus, #opt-ts-blur, #opt-mb-blur, #opt-grade, #opt-chroma, #opt-bloom) -->
    <!-- Optical mask & gradient defs (#ts-grad, #ts-mask, #focus-spot-mask, #opt-vignette-grad) -->
  </defs>

  <g clip-path="url(#viewportClip)">
    <!-- PLANE 1: Camera-Transformed & Optically-Processed Scene World -->
    <g id="cameraStage3D" class="camera-stage-3d">
      <g class="camera-rig">
        <!-- Optional Motion-Blur rotation wrapper (#opt-mb-outer / #opt-mb-inner) when motion-blur is active -->
        <g id="opt-filter-root" filter="url(#active-fullscene-filter)">
          <g id="scene-world">
            <g id="scene-background"><!-- Canvas Bg Color, Grid/Dots, Background Photo --></g>
            <g id="scene-layers"><!-- Unpinned Scene Objects & Groups --></g>
          </g>
        </g>
        <!-- Regional Optical Blur Pass (Tilt-Shift & Regional Focus Pull):
             References #scene-world via <use> so animated child DOM IDs are NEVER duplicated -->
        <use id="opt-regional-overlay" href="#scene-world" filter="url(#opt-regional-blur)" mask="url(#opt-regional-mask)" pointer-events="none" />
      </g>
    </g>

    <!-- PLANE 2: Viewport-Space Lens Overlay (Vignette radial gradient) -->
    <rect id="opt-vignette-overlay" x="0" y="0" width="W" height="H" fill="url(#opt-vignette-grad)" pointer-events="none" />

    <!-- PLANE 3 (Stage 18-M2): Camera-Fixed, Optically-Sharp Viewport Overlay / HUD Layer -->
    <g id="scene-hud-layer"><!-- Objects and Groups with pinToViewport: true render here --></g>
  </g>

  <!-- PLANE 4: Outer Presentation Picture Frame (always camera-fixed and sharp) -->
  <g id="frameAssembly">...</g>
</svg>
```

---

## 4. Shared Animation Architecture & Interpolation Semantics

### 4.1 Single Scene Clock & Phase Evaluator $u(t) \in [0, 1]$

Camera Rig and Optical Effects share Stage 17's scene clock `t ∈ [0, canvas.Duration]`. Both use the same closed-form timing parameters:
- `mode`: `"static"` | `"animated"` (two modes of the same effect; `focus-pull` defaults to `"animated"`, other optical effects default to `"static"` until switched to `"animated"`).
- `startDelay`: `0.0 .. 300.0 s` (paired with a compact **`⏱ At Playhead`** button).
- `duration`: `0.1 .. 300.0 s` (active transition duration).
- `holdStart`: `0.0 .. 120.0 s` (hold at start state after `startDelay`).
- `holdEnd`: `0.0 .. 120.0 s` (hold at end state before looping or reversing).
- `playbackMode`: `"once"` | `"loop"` | `"pingpong"` (plus `"inherit-camera"` default on `focus-pull`).
- `easing`: `"ease-in-out"` (`0.42, 0, 0.58, 1`), `"cinematic"` (`0.22, 1, 0.36, 1`), `"linear"`, `"ease-out"` (`0.25, 1, 0.5, 1`), `"ease-in"` (`0.42, 0, 1, 1`), `"whip"` (`0.75, 0, 0.25, 1`).

### 4.2 Exact Domain Interpolation Rules

1. **Zoom & Magnification (`zoom`):** Geometric (logarithmic) interpolation $z(u) = z_0 \cdot (z_1 / z_0)^u$ ($z_0, z_1 > 0$) so magnification velocity is perceptually constant across wide-to-detail transitions (2-point legacy `ken-burns` keeps linear zoom when `motion == "ken-burns"` to preserve existing regression tests; all new M2 camera modes and multi-stop journeys use geometric zoom).
2. **2-Point Positions (`posX/Y`, `vigX/Y`, `focusX/Y`):** Eased linear vector interpolation $\mathbf{p}(u) = (1 - u)\mathbf{p}_0 + u\mathbf{p}_1$.
3. **Multi-Stop Camera Trajectories (`CameraStop[]`, $N \ge 3$):** Centripetal Catmull-Rom spline ($\alpha = 0.5$) with **zero-velocity tangent clamping at stops where `HoldDuration > 0`** (or boundary stops $0$ and $N-1$) so the camera never overshoots or drifts while holding on a diagram node, and smooth $C^1$ tangent continuity at fly-through stops (`HoldDuration == 0`).
4. **Wrapped Orientation Angles (`tsAngle`, `mbAng`, `caAngle`):** Shortest-arc modulo-`360°` interpolation $\Delta\theta = \operatorname{atan2}(\sin(\theta_1 - \theta_0), \cos(\theta_1 - \theta_0))$, $\theta(u) = \theta_0 + u\Delta\theta$.
5. **Signed Camera Roll & 2.5D Tilt (`roll`, `tiltX`, `tiltY`):** Direct signed scalar interpolation $\phi(u) = \phi_0 + u(\phi_1 - \phi_0)$.
6. **Blur Radii, Offsets & Envelopes (`blur`, `tsBlur`, `mbInt`, `caOffset`, `bloomRadius`):** Clamped non-negative scalar $b(u) = \max(0, b_0 + u(b_1 - b_0))$, plus **Zero-Strength Filter Bypass** (`b(u) < 0.05` removes live DOM `filter` attribute, saving `14.4 ms/frame` surface allocation overhead). For `motion-blur` and `chromatic-aberration`, supports `envelope: "start-to-end" | "ramp-peak-ramp"` (`0 → peak → 0` with configurable `rampRatio` `0.1..0.5`).
7. **Colours (`vigColor`, `cgTint`):** Linear-light sRGB (`gamma 2.2`) interpolation.

---

## 5. Stage 18-M1 Specification — Animated Optical Effects

### 5.1 The 7 Stage 18-M1 Optical Effects (`#effectSelect`)

| Effect (`optical.type`) | Animatable Parameters (`Start ↔ End` in Animated Mode) | SVG Rendering & Bounds Contract |
| :--- | :--- | :--- |
| **1. `focus-pull`** (*Extended Focus Pull*) | `startBlur → endBlur` (`0..50px`), `focusRegionMode` (`"full-scene"` \| `"radial-spot"` \| `"linear-band"`), `focusPosX/Y → focusEndPosX/Y` (`0..100%`), `focusRadius → focusEndRadius` (`5..150%`), optional `focusStops[]` (`2..6` rack stages with `blur`, `posX`, `posY`, `radius`, `travelDur`, `holdDur`, `easing`). | Full-scene: `<filter id="opt-focus" x="-8%" y="-8%" width="116%" height="116%"><feGaussianBlur/></filter>`. Regional spot/band: composites `<use href="#scene-world" filter="url(#opt-focus)" mask="url(#opt-focus-mask)"/>`. |
| **2. `tilt-shift`** (*Animated Tilt-Shift*) | `tsShape` (`"linear"` / `"horizontal"` / `"vertical"` \| `"radial"`), `tsPosX → tsEndPosX` (`0..100%`), `tsPos → tsEndPos` (`0..100%`), `tsAngle → tsEndAngle` (`-90°..+90°`, `vertical` defaults to `90°`), `tsWidth → tsEndWidth` (`5..80%`), `tsFeather → tsEndFeather` (`2..50%`, default `15%`), `tsBlur → tsEndBlur` (`0..50px`), optional `focusStops[]` (`2..6` stages). | Sharp `#scene-world` base + `<use id="opt-regional-overlay" href="#scene-world" filter="url(#opt-ts-blur)" mask="url(#ts-mask)" pointer-events="none"/>`. `#ts-grad` uses `gradientUnits="userSpaceOnUse"` perpendicular endpoints around `(cx_px, cy_px)` so non-square canvases never skew the angle. |
| **3. `motion-blur`** (*Directional Motion Blur*) | `mbInt → mbEndInt` (`0..50px`), `mbAng → mbEndAng` (`0..360°`, shortest-arc), `mbEnvelope` (`"start-to-end"` \| `"ramp-peak-ramp"`), `mbRampRatio` (`0.1..0.5`, default `0.35`). | **Rotated Coordinate Sandwich:** `<g id="opt-mb-outer" transform="rotate(θ, cx, cy)"><g filter="url(#opt-mb-blur)"><g id="opt-mb-inner" transform="rotate(-θ, cx, cy)">...#scene-world...</g></g></g>` with 1D `<feGaussianBlur stdDeviation="strength 0"/>` (`filterUnits="userSpaceOnUse"` padded by `3*maxStrength`). |
| **4. `vignette`** (*Animated Vignette*) | `vigIntensity → vigEndIntensity` (`0..1`, default `0.65`), `vigRadius → vigEndRadius` (`15..100%`, default `65%`), `vigSoftness → vigEndSoftness` (`5..80%`, default `35%`), `vigRoundness` (`0.5..2.0`, default `1.0`), `vigX/Y → vigEndX/Y` (`0..100%`, default `50, 50`), `vigColor → vigEndColor` (default `#000000`). | Viewport-space `<rect id="opt-vignette-overlay" fill="url(#opt-vignette-grad)" pointer-events="none"/>` (`0ms` `<filter>` overhead). |
| **5. `color-grade`** (*Animated Colour Grading*) | `cgBrightness → cgEndBrightness` (`0.2..2.5`, default `1.0`), `cgContrast → cgEndContrast` (`0.5..2.0`, default `1.0`), `cgSaturation → cgEndSaturation` (`0.0..2.5`, default `1.0`), `cgTintTemp → cgEndTintTemp` (`-100..+100` cool-to-warm, default `0`). | `<filter id="opt-grade" x="0%" y="0%" width="100%" height="100%" color-interpolation-filters="sRGB">` combining `<feColorMatrix type="saturate">` + `<feComponentTransfer>` R/G/B linear `slope` and `intercept` (`91.6 ms/frame` at `1280×1280`). |
| **6. `chromatic-aberration`** (*Animated Chromatic Aberration*) | `caOffset → caEndOffset` (`0..20px` hard cap, default `6px`), `caAngle → caEndAngle` (`-180°..+180°`, default `0°`), `caEnvelope` (`"start-to-end"` \| `"ramp-peak-ramp"`). | `<filter id="opt-chroma" x="-2%" y="-2%" width="104%" height="104%" color-interpolation-filters="sRGB">` splitting R/G/B via `<feColorMatrix>`, offsetting R by `(+dx, +dy)` and B by `(-dx, -dy)` via `<feOffset>`, and recombining via `<feBlend mode="screen">` (`115.4 ms/frame`). |
| **7. `bloom`** (*Bounded Animated Bloom*) | `bloomThreshold → bloomEndThreshold` (`0.3..0.95`, default `0.65`), `bloomIntensity → bloomEndIntensity` (`0.0..2.0`, default `0.85`), `bloomRadius → bloomEndRadius` (`0..24px` hard cap, default `10px`). | `<filter id="opt-bloom" x="-5%" y="-5%" width="110%" height="110%" color-interpolation-filters="sRGB">` extracting bright highlights via luminance threshold `<feColorMatrix>`, blurring via `<feGaussianBlur>`, and screen-blending with `SourceGraphic` (`125.5 ms/frame`). |

### 5.2 Compact M1 Authoring UI (`#acc-optics`)

- **Primary Optical Shader (`#effectSelect`):** `None`, `Focus Pull`, `Tilt-Shift`, `Directional Motion Blur`, `Vignette`, `Colour Grading`, `Chromatic Aberration`, `Bloom / Selective Glow`.
- **Optical Mode (`#optModeSelect`, shown when `effect !== 'none'`):** `Static` | `Animated`.
- **Contextual Effect Panel:**
  - When `Static`: shows single sliders for the active effect.
  - When `Animated`: shows a compact **`[● Start State]` / `[● End State]`** tab toggle (or compact stage list when multi-stage Rack Focus / Tilt-Shift is enabled) so `#acc-optics` never doubles in vertical height or introduces horizontal scrollbars.
- **Shared Timing & Easing Card (`#panel-opt-timing`, shown when `Mode === 'animated'`):**
  - `Playback Mode` (`#optLoopSelect`): `Once & Hold`, `Continuous Loop`, `Ping-Pong` (plus `Match Camera Rig` on Focus Pull).
  - `Start Delay (s)` (`#optDelaySlider` / `#optDelayNum`) + **`⏱ At Playhead`** button.
  - `Duration (s)` (`#focusDurSlider` / `#focusDurNum`).
  - `Start Hold (s)` & `End Hold (s)` (`#optHoldStartNum`, `#optHoldEndNum`).
  - `Easing` (`#optEasingSelect`): `Ease In-Out`, `Cinematic Smooth`, `Linear`, `Ease Out`, `Ease In`, `Whip`.
- *(No Fast Draft Preview checkbox inside `#acc-optics`.)*

---

## 6. Stage 18-M2 Specification — Extended Camera Rig, Cinematic Coordination & Draft Preview Export

### 6.1 Extended Camera Movements & Multi-Stop Camera Journeys (`#acc-camera`)

- **Camera Motion Modes (`camera.motion`):**
  - Existing modes preserved: `static`, `ken-burns`, `handheld-drift` (fixed so standalone CSS honours `pingpong`), `perspective-tilt` (upgraded to support `Static | Animated` mode with `TiltX → EndTiltX`, `TiltY → EndTiltY`, labelled clearly as simulated 2.5D CSS planar perspective).
  - New 2-point & procedural modes on the unified Go camera evaluator: `pan`, `whip-pan`, `push-in`, `pull-back`, `tracking`, `reveal`, `camera-roll` (`StartRoll → EndRoll` in degrees), and composable deterministic stateless `camera-shake` (`ShakeIntensity` `0..5%`, `ShakeFreq` `1..25 Hz`, `ShakeEnvelope`: `"continuous"` | `"decay"` | `"peak"`).
  - Framing & timing controls: `StartDelay` (with **`⏱ At Playhead`**), `HoldStart`, `HoldEnd`, `Easing`, and `ClampToCanvas` (`Prevent Overscan` checkbox: default `true` for photo modes; `false` enables `1.0×` diagram panning and `<1.0×` wide views).
- **Multi-Stop Camera Journey (`motion: "multi-stop"`, `Stops []CameraStop`):**
  - Ordered list of `2..16` stops in `#acc-camera` with `{ id, name, targetType: "coords"|"node"|"group"|"lite"|"image", targetId, x, y, offsetX, offsetY, zoom, roll, travelDur, holdDur, easing }`.
  - Renders numbered stage reticles (`①`, `②`, `③`) and a dashed Catmull-Rom trajectory preview in `stage.js`.
  - Dynamic target resolution in Go: dragging a targeted Node/Group/Image/LiteEffect automatically updates camera framing and caches `(x, y)` on the stop. If a targeted object is deleted, the stop retains its last saved `(x, y)` and displays a non-destructive `⚠️ Target missing (using saved position)` badge.

### 6.2 Camera-Fixed Overlays (`Pin to Viewport` / `#scene-hud-layer`)

- Adds `PinToViewport bool` (`json:"pinToViewport,omitempty"`) to `Node`, `LiteEffect`, `Image`, and `Group` in `pkg/engine/scene/model.go` and partial update payloads in `pkg/engine/protocol/commands.go`.
- Exposes a clear **`📌 Pin to Viewport (Fixed Overlay)`** checkbox in the Node, Low-Load Effect (`text-lite`, `gauge-lite`, etc.), Image, and Group inspectors (and floating context inspector).
- In `scene-state.js` (`buildFullSVG`), objects/groups with `pinToViewport === true` are emitted into `<g id="scene-hud-layer">` (outside `.camera-rig` and `#opt-filter-root`, inside `viewportClip`, below `#frameAssembly`).
- **Explicit Visual & Authoring Distinction:** Pinned objects remain stationary in viewport coordinates and completely unblurred by `#scene-world` optical filters while the Camera Rig pans, zooms, rolls, or shakes the scene underneath.

### 6.3 Camera & Optical Coordination (`OpticalCoordinationConfig`)

Camera and Optics remain independent by default (`syncTiming: "none"`, `focalSpace: "viewport"`, `velocityLink: false`). `#acc-optics` gains a compact **🎥 Camera Rig Coordination** section offering three explicit opt-in links:
1. **`Sync Timing` (`syncTiming`):** `Independent` | `Match Camera Move` | `Match Camera Stops`.
2. **`Focal Space & Target` (`focalSpace`):** `Viewport (Lens-Fixed)` | `Scene Coordinates` | `Track Active Camera Target / Object` (projects scene/object coordinates through $T_{\text{cam}}(t)$ so Tilt-Shift, Radial Focus Pull, or Vignette stays locked onto a targeted Node as the camera moves).
3. **`Velocity-Linked Blur` (`velocityLink: bool`, `velocityGain: 0.0..2.0`, `autoDirection: bool`):** Stateless derivative $\mathbf{v}(t) = \frac{\mathbf{T}(t+\delta)-\mathbf{T}(t-\delta)}{2\delta}$ in Go drives Directional Motion Blur (or Chromatic Aberration) intensity and streak angle (`0px` during camera holds, peaking mid-whip-pan or push-in, `100%` backward-scrub deterministic).

### 6.4 Editable Cinematic Presets (`#acc-camera`)

5 transparent presets in `#acc-camera` that write ordinary undoable `CameraConfig` + `OpticalConfig` parameters:
1. **Slow Push-In with Focus Shift**
2. **Tracking Reveal**
3. **Whip-Pan with Motion Blur**
4. **Wide-to-Detail Transition**
5. **Focused Diagram Walkthrough**

### 6.5 General-Purpose `Export Draft Preview…` (Bounded M2 Deliverable)

Placed in `#acc-export` (*Export & Render Studio*) as `<button id="btnOpenDraftPreviewModal">⚡ Export Draft Preview…</button>`, opening a focused modal (`#draftPreviewExportModal`) implemented in `js/export-modal.js`:

- **Scope & Pipeline:** Works with **all** animation families (Nodes, Flows, Glows, Ripples, Low-Load Effects, Groups, Camera Rigs, Optical Effects, Presentation Frame, and mixed scenes). Uses `constructExportJobPayload` and the existing Chromium-to-FFmpeg `/api/export` streaming pipeline and `setAnimTime(ms)` deterministic evaluator — **no second renderer** and **never mutates authored scene properties**.
- **Dialog Controls:**
  1. **Output Filename** (`#draftExpFilename`, default `animation-draft`).
  2. **Resolution Scale** (`#draftExpScaleSelect`): `25%`, `50%` (default), `75%`, `100%` — displays calculated even pixel dimensions (`Math.max(20, Math.round(canvasW * scale / 2) * 2) × Math.max(20, Math.round(canvasH * scale / 2) * 2)`).
  3. **Frame Rate** (`#draftExpFpsSelect`): `12 FPS`, `15 FPS` (default), `24 FPS`, `30 FPS`.
  4. **Output Format** (`#draftExpFormatSelect`): `MP4 (H.264)` (default), `Animated WebP`, `APNG`.
  5. **Progress & Cancel Bar** + **Generate & Download Draft** button.
- **Explicit Fidelity Copy in Dialog:** *"Draft Preview reduces output pixel dimensions and frame rate for rapid encoding turnaround while preserving 100% of authored animation timing, Camera Rig movement, Optical Effects, and visual effect fidelity."*

---

## 7. Implementation-Ready Hydrogen Prompt — Stage 18-M1

```markdown
# Antigravity / Hydrogen — Stage 18-M1: Animated Optical Effects

**Project:** SVG Animator Studio
**Agent:** Hydrogen — Implementation
**Milestone:** Stage 18-M1 — Animated Optical Effects
**Planning reference:** `docs/stage18-animated-optics-and-camera-rig-plan.md` (Sections 1–5)
**Starting baseline:** Verify current `main` HEAD (`2360711` or latest) before editing
**Authorisation:** Implement Stage 18-M1 only, test, document, commit, and deploy to Kiwiberry (`http://192.168.100.40:8088/`)
**Scope boundary:** Implement Stage 18-M1 only. Do NOT implement Stage 18-M2 (Extended Camera Rig, Multi-Stop Journeys, Pin to Viewport, Cinematic Presets, or Export Draft Preview), and do NOT modify Widget Maker, Component Builder, `svg-widget.js`, Digital Twin, or Sentinel-PVE.

## 1. Objective

Implement the Stage 18-M1 Animated Optical Effects system using the shared Stage 17 timeline and Go/WASM-authoritative deterministic timestamp evaluation:

1. **Adopt Full Scene (`#scene-world`) as the Standard Optical Scope:**
   - Do NOT implement a legacy project migration layer or maintain obsolete background-only optical behaviour.
   - Wrap `#scene-background` + `#scene-layers` inside `<g id="scene-world">` under `#opt-filter-root` (inside `.camera-rig`), keeping `#frameAssembly` outside.
   - For regional effects (`tilt-shift` and regional `focus-pull`), composite the blurred pass over `#scene-world` via `<use id="opt-regional-overlay" href="#scene-world" filter="url(...)" mask="url(...)" pointer-events="none"/>` so animated child elements, flows, and text paths never suffer duplicate DOM IDs.
2. **Implement All 7 Confirmed Animated Optical Effects (`Static | Animated` modes):**
   - **Tilt-Shift (`tilt-shift`):** Arbitrary band angle (`-90°..+90°` via `gradientUnits="userSpaceOnUse"` perpendicular endpoints so non-square canvases never skew), animated `posX/Y`, `width`, `feather` (`2..50%`), `blur` (`0..50px`), and optional `2..6` multi-stage focus stops.
   - **Directional Motion Blur (`motion-blur`):** Replace broken 2D axis-split Gaussian blur with the **Rotated Coordinate Sandwich** (`rotate(+θ, cx, cy)` → 1D `<feGaussianBlur stdDeviation="strength 0"/>` → `rotate(-θ, cx, cy)`), repair `timeline.js` line 371, and support animated `mbInt → mbEndInt` (`0..50px`), shortest-arc `mbAng → mbEndAng` (`0..360°`), and `mbEnvelope` (`"start-to-end"` | `"ramp-peak-ramp"`). Keep honest naming: *Directional Motion Blur*.
   - **Extended Focus Pull (`focus-pull`):** Preserve existing `startBlur`, `endBlur`, `focusDur` while adding `startDelay`, `holdStart`, `holdEnd`, `optLoop` (`inherit-camera` default, `once`, `loop`, `pingpong`), `easing`, `focusRegionMode` (`full-scene`, `radial-spot`, `linear-band`), and `2..6` multi-stage rack focus (`focusStops[]`).
   - **Vignette (`vignette`):** Viewport-space `<radialGradient>` overlay `<rect>` with animated `vigIntensity` (`0..1`), `vigRadius` (`15..100%`), `vigSoftness` (`5..80%`), `vigRoundness` (`0.5..2.0`), `vigX/Y` (`0..100%`), and linear-sRGB `vigColor`.
   - **Colour Grading (`color-grade`):** Single-pass `<feColorMatrix type="saturate">` + `<feComponentTransfer>` (`x="0%" y="0%" width="100%" height="100%"`) with animated `cgBrightness` (`0.2..2.5`), `cgContrast` (`0.5..2.0`), `cgSaturation` (`0.0..2.5`), and `cgTintTemp` (`-100..+100` cool-to-warm).
   - **Chromatic Aberration (`chromatic-aberration`):** 3-channel `<feColorMatrix>` + `<feOffset>` + `<feBlend mode="screen">` (`x="-2%" y="-2%" width="104%" height="104%"`) with animated `caOffset` (`0..20px` cap), shortest-arc `caAngle` (`-180°..+180°`), and `caEnvelope` (`"start-to-end"` | `"ramp-peak-ramp"`).
   - **Bloom (`bloom`):** Highlight luminance threshold `<feColorMatrix>` + `<feGaussianBlur>` (`0..24px` cap, `x="-5%" y="-5%" width="110%" height="110%"`) + `<feBlend mode="screen">` with animated `bloomThreshold` (`0.3..0.95`), `bloomIntensity` (`0.0..2.0`), and `bloomRadius` (`0..24px`).
3. **Timeline, Scrubber & Export Parity:**
   - Implement the closed-form phase evaluator `u(t)` (`once`, `loop`, `pingpong`, `startDelay`, `holdStart`, `holdEnd`, cubic-Bézier easings) and **Zero-Strength Filter Bypass** (`blur/offset < 0.05` or neutral grade removes live DOM `filter` attribute) in Go (`pkg/engine/scene/optics.go`, `pkg/engine/timeline/evaluator.go`) and `js/timeline.js`.
   - Reserve `Coord *OpticalCoordinationConfig` (`json:"coord,omitempty"`) on `OpticalConfig` as a stable interface for Stage 18-M2.
   - Extend manual SMIL scrubbing in `internal/rasterizer/rasterizer.go`, `internal/web/static/js/timeline.js`, and `internal/web/static/js/still-export-modal.js` to evaluate `linearGradient`, `radialGradient`, `stop`, `feFuncR/G/B`, and `animateTransform[type="rotate"]` deterministically forwards and backwards.
4. **Compact `#acc-optics` Authoring UI:**
   - Provide `#effectSelect`, `Mode: Static | Animated` (`#optModeSelect`), `[● Start State | ● End State]` toggle in Animated mode, and shared `#panel-opt-timing` with Stage 17-M3's `⏱ At Playhead` button for `Start Delay`.
   - Do NOT put a Fast Draft Preview toggle in `#acc-optics`. Keep `#acc-optics` free of horizontal scrollbars and register new control IDs in `HistoryManager.trackedControlIds`.

## 2. Verification & Delivery

- Add Go unit tests (`optics_test.go`, `evaluator_test.go`, `sva_test.go`) covering all 7 optical effects, start/intermediate/hold/end timestamps, `once`/`loop`/`pingpong`, shortest-arc angle wrapping, zero-strength filter bypass, reverse scrubbing bit-identity, and `.sva` round-trip.
- Create and run `scripts/cmd/verify-stage18-m1/main.go` on Kiwiberry (`192.168.100.40`) verifying Studio scrubbing, alpha transparency, `viewportClip`, text/image/node full-scene optical filtering, and decoded WebP, APNG, and MP4 frames across all 7 effects (plus a representative `1280 × 1280 @ 30 FPS` mixed-scene export), ensuring `0` orphan Chromium or FFmpeg processes.
- Rebuild `internal/web/static/wasm/engine.wasm`, verify `go test ./...` and Stage 16F/17 regression suites pass, deploy to Kiwiberry (`192.168.100.40:8088`), update BookStack Project Log & User Guide for M1, commit, push, and present for user acceptance.
```

---

## 8. Implementation-Ready Hydrogen Prompt — Stage 18-M2

```markdown
# Antigravity / Hydrogen — Stage 18-M2: Extended Camera Rig, Cinematic Coordination & Draft Preview Export

**Project:** SVG Animator Studio
**Agent:** Hydrogen — Implementation
**Milestone:** Stage 18-M2 — Extended Camera Rig and Cinematic Coordination
**Planning reference:** `docs/stage18-animated-optics-and-camera-rig-plan.md` (Sections 1, 3, 4, 6)
**Starting baseline:** Verified Stage 18-M1 commit on `main`
**Authorisation:** Implement Stage 18-M2, test, document, commit, and deploy to Kiwiberry (`http://192.168.100.40:8088/`)
**Scope boundary:** Stage 18-M2 completes Stage 18 (do NOT create an M3). Do NOT modify Widget Maker, Component Builder, `svg-widget.js`, Digital Twin, or Sentinel-PVE.

## 1. Objective

Expand the Camera Rig into an expressive, timeline-integrated cinematography system, coordinate it with Stage 18-M1's Animated Optical Effects, add explicit camera-fixed viewport overlays, and provide the general-purpose `Export Draft Preview…` workflow:

1. **Unified Extended Camera Movements (`pkg/engine/scene/camera.go` & `js/effects.js`):**
   - Preserve existing `static`, `ken-burns`, `handheld-drift` (fixing standalone CSS `pingpong`), and `perspective-tilt` (adding `Static | Animated` mode for `TiltX → EndTiltX`, `TiltY → EndTiltY`, clearly labelled as simulated 2.5D CSS planar perspective).
   - Add `pan`, `whip-pan`, geometric `push-in` and `pull-back` ($z_0(z_1/z_0)^u$), `tracking`, `reveal`, signed 2D `camera-roll` (`StartRoll → EndRoll`), and composable deterministic stateless `camera-shake` (`ShakeIntensity`, `ShakeFreq`, `ShakeEnvelope`).
   - Add `StartDelay` (with `⏱ At Playhead`), `HoldStart`, `HoldEnd`, `Easing`, and `ClampToCanvas` (`Prevent Overscan` toggle, allowing `1.0×` diagram pans and `<1.0×` wide views when unchecked).
2. **Multi-Stop Camera Journeys (`motion: "multi-stop"`, `Stops []CameraStop`):**
   - Support `2..16` ordered camera stops with `{ id, name, targetType: "coords"|"node"|"group"|"lite"|"image", targetId, x, y, offsetX, offsetY, zoom, roll, travelDur, holdDur, easing }`.
   - Evaluate paths with centripetal Catmull-Rom splines ($\alpha = 0.5$) that clamp spatial tangents to zero at stops with `holdDur > 0` (preventing overshoot during holds) and glide smoothly through `holdDur == 0` waypoints.
   - Render numbered stage reticles (`①`, `②`, `③`) and a dashed trajectory preview in `stage.js`.
   - Resolve `targetId` dynamically in Go when targeted objects move; if a targeted object is deleted, retain the last cached `(x, y)` and show a non-destructive `⚠️ Target missing (using saved position)` badge in `#acc-camera`.
3. **Camera-Fixed Viewport Overlays (`Pin to Viewport` / `<g id="scene-hud-layer">`):**
   - Add `PinToViewport bool` (`json:"pinToViewport,omitempty"`) to `Node`, `LiteEffect`, `Image`, and `Group` models and update payloads.
   - Expose a clear **`📌 Pin to Viewport (Fixed Overlay)`** checkbox in the Node, Low-Load Effect, Image, Group, and floating context inspectors.
   - Route pinned objects/groups into `<g id="scene-hud-layer">` (outside `.camera-rig` and `#opt-filter-root`, inside `viewportClip`, below `#frameAssembly`) so annotations, titles, and HUD elements stay stationary and optically sharp while the camera moves and blurs `#scene-world`.
4. **Camera & Optical Coordination (`OpticalCoordinationConfig` in `#acc-optics`):**
   - Keep independent timing by default; add explicit opt-in coordination controls in `#acc-optics`:
     - `Sync Timing`: `Independent` | `Match Camera Move` | `Match Camera Stops`.
     - `Focal Space & Target`: `Viewport (Lens-Fixed)` | `Scene Coordinates` | `Track Active Camera Target / Object` (projecting scene/target coordinates through $T_{\text{cam}}(t)$ into screen space).
     - `Link Blur to Camera Velocity`: stateless derivative $\mathbf{v}(t)$ driving Directional Motion Blur / Chromatic Aberration intensity and streak direction (`0px` during camera holds, peaking mid-move).
5. **5 Editable Cinematic Presets (`#acc-camera`):**
   - Implement *Slow Push-In with Focus Shift*, *Tracking Reveal*, *Whip-Pan with Motion Blur*, *Wide-to-Detail Transition*, and *Focused Diagram Walkthrough*, populating ordinary undoable `CameraConfig` + `OpticalConfig` controls.
6. **General-Purpose `Export Draft Preview…` (After Core Camera & Optics Are Stable):**
   - Add **`⚡ Export Draft Preview…`** (`#btnOpenDraftPreviewModal`) in `#acc-export` (*Export & Render Studio*), opening `#draftPreviewExportModal` (`js/export-modal.js`).
   - Support all animation families, Camera Rigs, Optical Effects, presentation animations, and mixed scenes using the existing Chromium-to-FFmpeg `/api/export` streaming pipeline and `setAnimTime(ms)` evaluator (no second renderer, no mutation of authored scene properties).
   - Offer **Output Filename**, **Resolution Scale** (`25%`, `50%`, `75%`, `100%`), **Frame Rate** (`12`, `15`, `24`, `30 FPS`), and **Output Format** (`MP4`, `Animated WebP`, `APNG`), with clear UI copy distinguishing reduced pixel count / frame rate from reduced effect fidelity.

## 2. Declarative Export Parity & Verification

- Emit sampled declarative CSS `@keyframes` and SMIL `values`/`keyTimes` tracks from Go's exact curve evaluator so Standalone SVG, Interactive HTML, Still Export, and `rasterizer.go` (WebP/APNG/MP4) match Studio evaluation.
- Add Go unit tests (`camera_test.go`, `evaluator_test.go`, `sva_test.go`) and `scripts/cmd/verify-stage18-m2/main.go` on Kiwiberry verifying legacy camera parity, multi-stop journeys & holds, target movement & deletion resilience, `Pin to Viewport` fixed overlays, coordinated focus & velocity blur, backward scrubbing, all 5 Cinematic Presets, `Export Draft Preview…` (25%/50% scale & 12/15 FPS across MP4/WebP/APNG), and a `1280 × 1280 @ 30 FPS` coordinated export (`0` orphan processes).
- Rebuild `engine.wasm`, pass all Stage 16F/17/18-M1/18-M2 tests, deploy to Kiwiberry (`192.168.100.40:8088`), update BookStack Project Log & User Guide, commit, push, and present for user acceptance.
```
