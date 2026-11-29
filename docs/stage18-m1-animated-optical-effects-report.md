# Stage 18-M1 — Animated Optical Effects Implementation & Verification Report

- **Project:** SVG Animator Studio
- **Programme:** Stage 18 — Cinematic Animation and Optical Effects
- **Milestone:** Stage 18-M1 — Animated Optical Effects
- **Agent:** Hydrogen — Implementation
- **Planning Reference:** [`docs/stage18-animated-optics-and-camera-rig-plan.md`](stage18-animated-optics-and-camera-rig-plan.md) (Sections 1–5) & BookStack Project Log Page `532`
- **Starting Baseline:** `2360711` (Stage 17-M3) → `54e8dbb` (Stage 18-M1 Initial Implementation)
- **Milestone Status:** **Stage 18-M1 — CORRECTIONS IMPLEMENTED, AWAITING USER VISUAL ACCEPTANCE**

---

## 1. Executive Summary

Stage 18-M1 transforms SVG Animator Studio's optical effects from background-only static treatments into a **Go/WASM-authoritative, full-scene animated optical pipeline** covering seven deterministic optical effects:

1. **Animated Tilt-Shift (`tilt-shift`)** — Horizontal Band, Vertical Band, or Radial Spot with animated position (`X`/`Y`), band angle (`-180°..180°` shortest-arc), sharp band width, feather falloff, blur radius, and `2..6` multi-stage stops.
2. **Directional Motion Blur (`motion-blur`)** — Anisotropic velocity streak across all `0°..360°` angles using a rotated coordinate sandwich (`#opt-mb-outer` → `#opt-filter-root` 1D blur → `#opt-mb-inner`) with four velocity envelopes (`constant`, `ramp-in`, `ramp-out`, `ramp-peak-ramp`).
3. **Extended Focus Pull (`focus-pull`)** — Full-Frame or Regional (`horizontal`, `vertical`, `radial-spot`) rack focus with animated blur radius, focal centre, radius/width, feather falloff, and `2..6` multi-stage stops.
4. **Animated Vignette (`vignette`)** — Peripheral lens falloff overlay (`#opt-vignette-overlay`) with animated intensity, aperture radius, feather softness, centre X/Y, and linear-sRGB tint colour interpolation.
5. **Animated Colour Grading (`color-grade`)** — Analytical `<feColorMatrix>` + `<feComponentTransfer>` grading pipeline with animated Exposure (`-2.0..+2.0 EV`), Contrast (`0.5..2.0`), Saturation (`0.0..2.0`), Temperature (`-100..+100`), Tint (`-100..+100`), and Sepia (`0.0..1.0`).
6. **Animated Chromatic Aberration (`chromatic-aberration`)** — Lateral Red/Blue channel refraction offset (`0..40 px`) and angle (`-180°..180°`) with green luminance anchor and shortest-arc angular interpolation.
7. **Animated Bloom (`bloom`)** — Bounded highlight luminance threshold (`0.30..0.95`), glow radius (`0..40 px`), and additive screen intensity (`0.0..1.5`) with luminance-weighted alpha extraction so dark objects on transparent canvases never cast dark halos.

---

## 2. Core Optical Rendering Repairs & Architectural Improvement Over `<use>`

### 2.1 Full-Scene `#scene-world` Scope
- Previously, `Effects.build(state)` applied `filter="url(#opt-shader)"` only to the background `<rect>` / `<image>`, leaving vector nodes, data flows, glows, ripples, independent images, and Low-Load Effects completely unaffected.
- Stage 18-M1 wraps both `<g id="scene-background">` and `<g id="scene-layers">` inside `<g id="scene-world">`, governed by `<g id="opt-mb-outer"><g id="opt-filter-root"><g id="opt-mb-inner"><g id="scene-world">...</g></g></g></g>`.
- `<g id="frameAssembly">` (3D presentation frame) and `<g id="scene-hud-layer">` (reserved for Stage 18-M2 viewport-pinned overlays) remain outside `#opt-mb-outer` and `#opt-filter-root`.

### 2.2 Single-Pass `<filter>` Regional Composite vs `<use href="#scene-world">`
- **Empirical Finding:** In accordance with Section 2.2 of the assignment, we benchmarked `<use id="opt-regional-overlay" href="#scene-world">` in headless Chromium on Kiwiberry against mixed CSS `@keyframes` and SMIL scenes. We discovered a critical browser limitation: `<use>` instantiates a closed SVG shadow tree whose CSS animations are **not returned by `document.getAnimations({ subtree: true })`**. During timeline scrubbing or frame-stepped video export (`rasterizer.go`), any CSS-animated child inside `<use>` runs on an unpaused wall clock out of sync with the primary `#scene-world` tree.
- **Implemented Solution:** We replaced `<use>` with a **Single-Pass SVG `<filter>` Regional Composite** applied directly to `#opt-filter-root`:
  1. `<feGaussianBlur in="SourceGraphic" stdDeviation="R" result="blurred"/>`
  2. `<feImage id="opt-ts-fe-mask" href="data:image/svg+xml;base64,..." x="0" y="0" width="W" height="H" result="mask"/>` (generated deterministically by `BuildRegionalMaskDataURI` with `gradientUnits="userSpaceOnUse"`)
  3. `<feComposite in="SourceGraphic" in2="mask" operator="out" result="sharpPart"/>` (contributes $(1 - \alpha_{\text{mask}}) \cdot \text{Sharp}$)
  4. `<feComposite in="blurred" in2="mask" operator="in" result="blurPart"/>` (contributes $\alpha_{\text{mask}} \cdot \text{Blurred}$)
  5. `<feComposite in="sharpPart" in2="blurPart" operator="arithmetic" k1="0" k2="1" k3="1" k4="0"/>`
- **Advantages:**
  - `#scene-world` exists **only once** in the DOM (zero `<use>` shadow clock, zero duplicate IDs, zero pointer-event interference).
  - Across the feather zone, $(1 - \alpha_{\text{mask}}) + \alpha_{\text{mask}} = 1.0$, eliminating the double-blended semi-transparent background bleeding of the legacy overlay rect.
  - Works identically on solid backgrounds, photo backgrounds, and transparent canvases.
  - Updating `feImage.setAttribute('href', maskURI)` updates synchronously in Chromium (`0` additional `requestAnimationFrame` wait needed).

### 2.3 Directional Motion Blur Rotated Coordinate Sandwich
- SVG `<feGaussianBlur stdDeviation="sx sy"/>` is axis-aligned to the filter coordinate axes (`sx = cos(45°)*D, sy = sin(45°)*D` produces an isotropic 2D box/disc blur at diagonal angles, and `timeline.js:371` previously wiped the Y component during scrubbing).
- Stage 18-M1 wraps `#opt-filter-root` in `<g id="opt-mb-outer" transform="rotate(+θ, cx, cy)">` and wraps `#scene-world` in `<g id="opt-mb-inner" transform="rotate(-θ, cx, cy)">`, while `<feGaussianBlur id="opt-mb-fe-blur" stdDeviation="strength 0"/>` blurs strictly along the 1D X axis of the rotated filter space.
- Because the outer rotation $+θ$ and inner counter-rotation $-θ$ cancel identically on the unblurred geometry, scene objects remain at their exact orientation while the blur kernel streaks strictly along angle $θ$ across all `0°..360°` angles.

---

## 3. Shared Optical Timing, Multi-Stage Stops & Zero-Strength Bypass

All seven effects share a unified Go/WASM-authoritative timing evaluator (`pkg/engine/scene/optics.go` & `internal/web/static/js/effects.js`):

- **Optical Mode (`Mode`):** `"static"` or `"animated"` (`EffectiveOpticalMode` automatically infers `"animated"` when start and end parameters differ or multi-stage stops are configured).
- **Start Delay (`StartDelay` `0..60 s`):** Holds the effect in its exact `Start` state for `t < StartDelay`. Includes a `⏱` (**Set Start Delay from current timeline playhead position**) button (`#btnOptDelayPlayhead`) with full Undo/Redo registration.
- **Hold Start (`HoldStart` `0..30 s`) & Hold End (`HoldEnd` `0..30 s`):** Explicit dwell intervals before and after each active transition (`FocusDur` `0.2..120 s`).
- **Playback Behaviour (`OptLoop`):** `"inherit-camera"` (default), `"once"`, `"loop"`, or `"pingpong"`.
- **Easing (`Easing`):** `"linear"`, `"ease-in-out"`, `"ease-in"`, or `"ease-out"`.
- **Multi-Stage Focus Stops (`Stops []OpticalStop`, `2..6` stops):** Configurable normalized time (`T`), `X`, `Y`, `Radius`/`Width`, `Blur`, and `Angle` waypoints for **Tilt-Shift** and **Extended Focus Pull**.
- **Zero-Strength Filter Bypass (`FilterBypass`):** When an active optical effect evaluates to a neutral state at timestamp `t` (e.g., `Blur <= 0.05 px`, Motion Blur `Strength <= 0.05 px` at the start/end of a `ramp-peak-ramp` envelope, Colour Grading at neutral `EV=0, Contrast=1, Sat=1, Temp=0, Tint=0, Sepia=0`, Chromatic Aberration `Offset <= 0.02 px`, or Bloom `Intensity <= 0.005`), the `filter` attribute is removed from `#opt-filter-root` so Chromium skips offscreen raster filter allocation on those frames.

---

## 4. Verification Results (Checkpoints A–E on Kiwiberry `192.168.100.40:8088`)

Automated verification harness [`scripts/cmd/verify-stage18-m1/main.go`](../scripts/cmd/verify-stage18-m1/main.go) and Go unit tests [`pkg/engine/scene/optics_test.go`](../pkg/engine/scene/optics_test.go) were executed against the live studio server on Kiwiberry (`192.168.100.40:8088`).

### 4.1 Go Unit Tests & Panel Layout Stability
- **`go test ./...`:** `100% PASS` across `pkg/engine/scene`, `pkg/engine/protocol`, `pkg/engine/timeline`, `pkg/engine/sva`, `internal/web`, `internal/generator`, `internal/rasterizer`, and `internal/db`.
- **`#acc-optics` Panel Horizontal Overflow Check:**
  - At **`1440 × 900`:** `clientWidth = 305 px`, `scrollWidth = 305 px`, `maxOverflowPx = 0 px` across all 7 effects and both `Start State` and `End State` tabs (`passed: true`).
  - At **`1280 × 800`:** `clientWidth = 304 px`, `scrollWidth = 304 px`, `maxOverflowPx = 0 px` across all 7 effects and both `Start State` and `End State` tabs (`passed: true`).

### 4.2 Browser Checkpoints A, B & C
| Checkpoint | Test Name | Result | Detail |
| :--- | :--- | :---: | :--- |
| **Checkpoint A** | Full-Scene `#scene-world` hierarchy & single-pass regional filter (`0` `<use>` shadow clocks) | **PASS** | `optRoot=true, containsWorld=true, containsLayers=true, frameOutside=true, useCount=0` |
| **Checkpoint B** | Set Start Delay from Playhead (`#btnOptDelayPlayhead`) | **PASS** | `delayAfterClick=0.75` |
| **Checkpoint C.1** | Animated Tilt-Shift forward/backward scrub & mask rotation | **PASS** | `blurMid=10, maskChanged=true, revMatch=true` |
| **Checkpoint C.2** | Directional Motion Blur rotated sandwich, `ramp-peak-ramp` & zero-strength bypass | **PASS** | `bypass0=true, stdMid=22.00 0, outer=rotate(80.00, 160.00, 160.00), bypassEnd=true` |
| **Checkpoint C.3** | Extended Focus Pull radial spot transition & zero-blur bypass | **PASS** | `fpBlur0=20, fpBlurMid=10, fpBypassEnd=true` |
| **Checkpoint C.4** | Animated Vignette intensity, radius, centre & linear-sRGB colour | **PASS** | `vigOp0=0.2, vigOpEnd=0.85, vigColEnd=#1e1b4b` |
| **Checkpoint C.5** | Animated Colour Grading neutral bypass & warm slope evaluation | **PASS** | `cgBypass0=true, slopeR=2.154, slopeB=1.356` |
| **Checkpoint C.6** | Animated Chromatic Aberration zero bypass & RGB offset | **PASS** | `caBypass0=true, dx=12.12, dy=7` |
| **Checkpoint C.7** | Bounded Animated Bloom zero-intensity bypass & highlight radius | **PASS** | `blBypass0=true, blRadEnd=18` |
| **Checkpoint C.8** | Still-image static SVG baking at mid-transition timestamp (`t=1.5s`) | **PASS** | `hasOptBloom=true` |
| **Checkpoint C.9** | Project save and reload round-trip for animated optical settings | **PASS** | `restoredEff=bloom, restoredEndRad=18` |

### 4.3 Checkpoint D — Decoded WebP, APNG & MP4 Export Audit
Every exported file was decoded back into individual PNG frames via FFmpeg and compared across pre-transition, mid-transition, and post-transition timestamps:

| Export Bundle | Resolution & FPS | Frames (WebP / APNG / MP4) | File Sizes (WebP / APNG / MP4) | Elapsed Time | Frame Diff Checks |
| :--- | :--- | :---: | :---: | :---: | :---: |
| **`01_tilt_shift`** | `180×180 @ 10 FPS` (`2.6s`) | `26 / 26 / 26` | `19.5 KB / 86.4 KB / 6.7 KB` | `2.38 s` | **PASS** (`f1 vs f13`, `f6 vs f19`) |
| **`02_motion_blur`** | `180×180 @ 10 FPS` (`2.6s`) | `26 / 26 / 26` | `17.3 KB / 87.3 KB / 6.1 KB` | `2.65 s` | **PASS** (`f1 vs f13`, `f13 vs f25`) |
| **`03_focus_pull`** | `180×180 @ 10 FPS` (`2.6s`) | `26 / 26 / 26` | `18.3 KB / 78.6 KB / 7.1 KB` | `2.46 s` | **PASS** (`f1 vs f13`, `f13 vs f25`) |
| **`04_vignette`** | `180×180 @ 10 FPS` (`2.6s`) | `26 / 26 / 26` | `22.9 KB / 99.1 KB / 6.6 KB` | `2.57 s` | **PASS** (`f1 vs f13`, `f13 vs f25`) |
| **`05_color_grade`** | `180×180 @ 10 FPS` (`2.6s`) | `26 / 26 / 26` | `22.1 KB / 97.6 KB / 6.9 KB` | `2.58 s` | **PASS** (`f1 vs f13`, `f13 vs f25`) |
| **`06_chromatic`** | `180×180 @ 10 FPS` (`2.6s`) | `26 / 26 / 26` | `21.6 KB / 82.9 KB / 6.6 KB` | `2.62 s` | **PASS** (`f1 vs f13`, `f13 vs f25`) |
| **`07_bloom`** | `180×180 @ 10 FPS` (`2.6s`) | `26 / 26 / 26` | `24.1 KB / 117.7 KB / 7.1 KB` | `2.62 s` | **PASS** (`f1 vs f13`, `f13 vs f25`) |
| **`mixed_1280x1280_30fps`** | **`1280×1280 @ 30 FPS`** (`2.0s`) | **`60 / 60 / 60`** | **`428.5 KB / 4.21 MB / 85.4 KB`** | **`26.68 s`** (`~445 ms/frame` across 3 formats) | **PASS** (`f1 vs f26`, `f16 vs f46`) |

### 4.4 Checkpoint E — Regression & Process Hygiene Verification
- **Stage 17-M2 Timeline Scrubbing & Frame Stepping Suite (`verify-stage17-m2`):** `100% PASS` (all 14 browser checks + Go unit tests).
- **Stage 17-M3 Creative Animation Sequencing & Timing Suite (`verify-stage17-m3`):** `100% PASS` (all browser & export checks).
- **Leftover Process Check (`pgrep -af "svg-chrome-profile|ffmpeg.*image2pipe"`):** `0` leftover headless Chromium or FFmpeg processes (`zeroLeftoverProcesses: true`).

---

## 5. Visual Acceptance Corrections (Vignette Banding & Chromatic Aberration / 7-Effect Audit)

### 5.1 Defect 1 — Vignette Gradient Banding: Root Cause & Resolution
- **Confirmed Root Causes:**
  1. **Piecewise-Linear 3-Stop Ramp with $C^1$ Derivative Discontinuities (Mach Bands):** `#opt-vignette-grad` previously emitted only 3 stops (`#opt-vig-stop-inner` at `inner = vigRadius - 0.65 * vigSoftness` with `opacity = 0`, `#opt-vig-stop-outer` at `outer = vigRadius + 0.35 * vigSoftness` with `opacity = vigIntensity`, and `#opt-vig-stop-edge` at `100%` with `opacity = vigIntensity`). The abrupt slope jump $\frac{d\alpha}{dr}$ at `inner` and abrupt flattening at `outer` (`~77%` of the corner radius, well inside the canvas corners) created two prominent concentric Mach-band rings (`slopeKink = 0.2917`).
  2. **2-Stop Background Radial Gradient (`#bgRadialGrad`):** When the canvas background type was set to `Studio Radial Vignette` (`dark-radial`), `#bgRadialGrad` also used a 2-stop linear gradient capped at `r="70%"`, adding a third concentric boundary ring inside the canvas.
- **Implemented Correction:**
  - Replaced the 3-stop piecewise-linear vignette ramp with a **16-stop $C^2$-continuous Perlin Quintic Smoothstep optical falloff curve** ($s(t) = 6t^5 - 15t^4 + 10t^3$, where $s'(0)=s''(0)=s'(1)=s''(1)=0$) across `inner = max(0, min(88, vigRadius - 0.85 * vigSoftness))` to `outer = max(inner + 10, min(100, vigRadius + 0.65 * vigSoftness))` with 4-decimal opacity precision (`data-vig-stop="0".."15"`), updated deterministically across `effects.js`, `timeline.js`, `rasterizer.go`, and `optics.go`.
  - Upgraded `#bgRadialGrad` (`dark-radial` canvas pattern) to a 13-stop $C^2$ quintic linear-sRGB radial curve (`r="75%"`).
- **Before / After Pixel Evidence (`1280 × 1280` Canvas Scanline):**
  - **Before (3-stop linear):** `slopeKink = 0.2917`, visible concentric Mach-band inflection rings at `42.25%` (`382 px`) and `77.25%` (`699 px`).
  - **After (16-stop $C^2$ quintic):** `maxAdjacentStep = 1` (Out of 255 levels across 640px horizontal half-scanline on mid-grey `#404550`, dark `#161b22`, light `#d0d7de`, and coloured `#2563eb` canvases), `slopeKink = 0.0833` (3.5× reduction down to the 1-LSB quantization floor).

### 5.2 Defect 2 — Chromatic Aberration & 7-Effect Animation Audit: Root Causes & Resolution
- **Confirmed Root Causes:**
  1. **Pure-Red (`1 0 0 0 0`) and Pure-Blue (`0 0 1 0 0`) Isolation Matrices on Saturated Single/Dual-Channel Vector Artwork:** In SVG Animator Studio, diagram nodes, data flows, and low-load effects frequently use saturated cyan (`#00ffcc`, where $R = 0$), green (`#22c55e`, where $R \approx 0, B \approx 0$), or red (`#ff0044`, where $G = 0, B \approx 0$). Pure-channel isolation produced zero Red fringe on cyan/green objects and zero Blue fringe on red/green objects.
  2. **Weak Default Start/End Separation & Zero Angular Rotation (`6px @ 0° -> 0px @ 0°`) + `20px` Cap + Missing CA Ramp Ratio Slider:** Chromatic Aberration defaulted to `6px -> 0px` (`2.7` screen pixels on a scaled `1280 × 1280` viewport) with `0° -> 0°` angle (zero directional rotation), was capped at `20px` instead of the planned `40px`, and lacked its own Ramp In/Out Ratio slider in `#panel-opt-chromatic` when `Dispersion Envelope` was set to `Ramp-Up -> Peak -> Ramp-Down`.
  3. **7-Effect Default Audit (`Start == End` in `index.html` and `engine-bridge.js`):** Auditing all 7 optical effects revealed that `tilt-shift` (`50,50,0,20,15,12 -> 50,50,0,20,15,12`) and `color-grade` (`1,1,1,0 -> 1,1,1,0`) had identical Start and End defaults in `index.html`, and `engine-bridge.js:normalizeSceneSnapshot` fell back omitted `End` fields to `Start` values (`caEndOffset = caOffset`), causing out-of-the-box `Animated Over Timeline` mode to evaluate `Start == End` unless the user opened the `● End State` tab and manually changed the End sliders.
  4. **Hidden Timeline Transport While `#acc-optics` Drawer Is Open:** Because `WorkspaceController.showToolPanel('acc-optics')` hides `#acc-playback` (`▶ Play Scene`) in the right drawer, switching `#optModeSelect` to `Animated Over Timeline` while `TimelinePlayer` was `stopped` (`t = 0.0s`) or `ended` (`t = 7.0s`) left the stage paused on a single static frame.
- **Implemented Corrections:**
  1. **Luminance-Assisted Prism Dispersion Filter (`#opt-chroma`):** Upgraded `#opt-chroma` in `optics.go` and `effects.js` to `filterUnits="userSpaceOnUse" x="-64" y="-64" width="${w+128}" height="${h+128}"` with luminance-assisted channel matrices (`R_fringe = 0.80R + 0.25G + 0.15B`, `G_anchor = 0.12R + 0.82G + 0.12B`, `B_fringe = 0.15R + 0.25G + 0.80B`) so every object colour (including pure green `#22c55e`, cyan `#00ffcc`, red `#ff0044`, and white/photos) casts vivid red and blue dispersion fringes.
  2. **Expanded `0..40 px` Range, Dedicated `#caRampRatioSlider`, and Envelope Support (`start-to-end`, `ramp-peak-ramp`, `ramp-in`, `ramp-out`):** Updated `model.go`, `optics.go`, `commands.go`, `effects.js`, `rasterizer.go`, `scene-state.js`, `history.js`, `index.html`, and `app.js`.
  3. **Distinct Out-of-the-Box Animated Start & End Defaults Across All 7 Effects:** Configured distinct, visually unmistakable Start and End defaults for all 7 effects (`chromatic-aberration`: `14px @ -35° -> 2px @ +145°`; `tilt-shift`: `Y=28%, -18°, 16px -> Y=72%, +18°, 8px`; `motion-blur`: `22px @ 0° -> 0px @ 90°`; `focus-pull`: `18px -> 0px`, regional `30%,35%,25%,-20° -> 70%,65%,45%,+20°`; `vignette`: `0.75 @ 55% -> 0.25 @ 82%`; `color-grade`: warm vibrant `1.12, 1.18, 1.35, +45` -> cool `0.92, 1.08, 0.65, -55`; `bloom`: `0.72, 0.35, 6px -> 0.48, 1.45, 20px`).
  4. **In-Panel `▶ Preview` / `⏸ Pause` + `⏮ Reset` Controls & Auto-Preview on Animated Mode Selection:** Added `#btnOptQuickPlay`, `#btnOptQuickReset`, and `#optQuickTimeBadge` directly inside `#panel-opt-timing` in `#acc-optics`, auto-starting playback when the user switches `#optModeSelect` to `Animated Over Timeline`, and seeking to Start/End state when the user clicks `● Start State` or `● End State` while paused.

### 5.3 Seven-Effect Rendered-Pixel Animation Audit Results (`640 × 640` Static Scene)
| Optical Effect | Static Mode (`0s vs 2s`) | Animated `0s → 2s` (Midpoint) | Animated `0s → 4s` (End) | Reverse Scrub (`4s → 0s`) | Result |
| :--- | :---: | :---: | :---: | :---: | :---: |
| **1. `focus-pull`** | `0 px` diff | `11,089 px` (`maxCh=6`) | `322,909 px` (`maxCh=30`) | `0 px` diff | **PASS** |
| **2. `tilt-shift`** | `0 px` diff | `4,909 px` (`maxCh=22`) | `11,373 px` (`maxCh=27`) | `0 px` diff | **PASS** |
| **3. `motion-blur`** | `0 px` diff | `32,111 px` (`maxCh=21`) | `323,170 px` (`maxCh=23`) | `0 px` diff | **PASS** |
| **4. `vignette`** | `0 px` diff | `239,834 px` (`maxCh=16`) | `252,696 px` (`maxCh=25`) | `0 px` diff | **PASS** |
| **5. `color-grade`** | `0 px` diff | `363,496 px` (`maxCh=6`) | `363,605 px` (`maxCh=10`) | `0 px` diff | **PASS** |
| **6. `chromatic-aberration`** | `0 px` diff | `49,747 px` (`maxCh=46`) | `52,741 px` (`maxCh=46`) | `0 px` diff | **PASS** |
| **7. `bloom`** | `0 px` diff | `3,591 px` (`maxCh=10`) | `3,591 px` (`maxCh=10`) | `0 px` diff | **PASS** |
| **CA `32px` `ramp-peak-ramp` + `+1f` step + `Reset`** | — | `+15f` step: `349,841 px` | Peak `1.5s`: `350,302 px` | Reset `0.0s`: `0 px` diff | **PASS** |

