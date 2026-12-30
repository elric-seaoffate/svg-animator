# SVG Animator Studio — Future Feature & Engineering Roadmap

**Status:** Owner Review Draft (Produced in Stage 36A — `2026-12-30`)  
**Baseline:** SVG Animator Studio `v1.4.1` Public GA (`2d95af9` / `c80dee4`) + Stage 36A Maintainability Audit (`stage36a-maintainability-audit`)  
**Authoritative Architectural Invariants:** Go-authoritative scene engine (`pkg/engine/`), WebAssembly bridge (`cmd/wasm/`), thin presentation JS adapters (`internal/web/static/`), deterministic `.sva` / SVG / `.dtpack` interchange, zero mandatory cloud AI, zero third-party GPL/browser redistribution inside MIT packages, and zero untrusted dynamic plugin execution.

---

## 1. Classification Legend

| Classification | Meaning |
|---|---|
| **COMMITTED** | Approved project direction or directly required by established architecture, security, or operational commitments; ready for scheduling once owner authorises the target stage. |
| **PROPOSED** | High-value capability grounded in existing user feedback, repository history, or ecosystem demand; requires explicit owner scope approval before implementation. |
| **EXPLORATORY** | Architectural research or forward-looking vision requiring an explicit design spike and security/feasibility review before committing engineering stages. |
| **EXPLICITLY REJECTED** | Architectural anti-patterns permanently barred by `AGENTS.md` and owner decisions. |

---

## 2. Executive Programme Structure (Programmes 1–6)

```mermaid
flowchart LR
  P1["Programme 1 (Stage 36B)<br/>Maintainability &<br/>Structural Decomposition"] --> P2["Programme 2 (Stage 37)<br/>Core Graphics, Responsive<br/>SVG & Animation Depth"]
  P1 --> P3["Programme 3 (Stage 37–38)<br/>Compiled Applets &<br/>Widget Ecosystem"]
  P2 --> P4["Programme 4 (Stage 38)<br/>Workflows, Live DT<br/>Telemetry & AI Ops"]
  P3 --> P4
  P1 --> P5["Programme 5 (Stage 37–39)<br/>Distribution, Signing<br/>& Multi-User Ops"]
  P3 --> P6["Programme 6 (Exploratory)<br/>Bespoke Go Micro-Apps<br/>& Standalone App Publishing"]
```

---

## 3. Detailed Programmes & Mandatory Roadmap Topics (A–I)

### Programme 1 — Maintainability, Architectural Decomposition & Quality (**COMMITTED — Recommended Next Stage: `Stage 36B`**)

Stage 36A confirmed that while SVG Animator Studio's functional core is remarkably strong (zero Go race failures, 138/138 Node/WASM regression scenarios, verified Linux & Windows distributions), nine monolithic "god files" now exceed 1,200–8,400 LOC (`app.js` 8,409 LOC, `engine-bridge.js` 5,702 LOC, `commands.go` 5,383 LOC, `svg-widget.js` 4,140 LOC, `stage.js` 3,477 LOC, `server.go` 2,520 LOC, `executor.go` 2,448 LOC, `workflow_handlers.go` 1,787 LOC, `widget.go` 1,897 LOC) and account for the majority of defect density discovered in Stage 36A (stale global references, partial snapshot sync, duplicate modal/inspector logic, and high-friction review boundaries).

- **1.1 Browser Studio Modular Decomposition (`Stage 36B` — COMMITTED):**
  - Split `app.js` (8,409 LOC) into focused presentation modules (`canvas-controls.js`, `camera-panel.js`, `optics-panel.js`, `diagnostics-ui.js`, `widget-panel.js`, `bootstrap.js`) with explicit dependency contracts and strict-mode ESM/IIFE boundaries.
  - Extract a shared browser SVG sanitization helper (`js/svg-sanitize.js`) consumed uniformly by `svg-widget.js`, `applet-studio.js`, `component-library.js`, and inline previews.
  - Modularize `svg-widget.js` (4,140 LOC) into logical build/source slices (`isolation`, `manifest`, `text-lite-controller`, `gauge-oscilloscope-runtime`, `lifecycle-actions`) compiled or concatenated deterministically into the single-file embeddable `js/svg-widget.js` widget runtime artifact.
  - Decompose `engine-bridge.js` (5,702 LOC) by domain (`scene`, `objects`, `widgets`, `timeline`, `applets`, `ai`) while keeping the single `window.EngineBridge` facade and zero-DOM invariant.
- **1.2 Go Backend & Protocol Decomposition (`Stage 36B` — COMMITTED):**
  - Split `pkg/engine/protocol/commands.go` (5,383 LOC) into per-domain dispatch files (`cmd_scene.go`, `cmd_objects.go`, `cmd_groups.go`, `cmd_widgets.go`, `cmd_timeline.go`, `cmd_applets.go`, `cmd_ai.go`).
  - Split `internal/web/server.go` (2,520 LOC) into `server_projects.go`, `server_export.go`, `server_assets.go`, `server_system.go`, and `server_routes.go`.
  - Split `internal/workflow/executor.go` (2,448 LOC) into `exec_dag.go`, `exec_skills_scene.go`, `exec_skills_components.go`, and `exec_skills_export.go`.
- **1.3 Test Coverage & Verification Hardening (`Stage 36B` — COMMITTED):**
  - Raise unit test coverage on low-coverage packages (`internal/effects`, `internal/generator`, `cmd/sva-remote`, `internal/web` handlers) and add automated browser Playwright/CDP smoke checks to CI alongside `scripts/regression-harness.js`.
  - Close remaining Stage 36A deferred Medium/Low maintainability debt tracked in [`TECHNICAL-DEBT-REGISTER.md`](./TECHNICAL-DEBT-REGISTER.md).

---

### Programme 2 — Core Graphics, Responsive SVG UIs, Animation Depth & Studio UX (**PROPOSED — `Stage 37`**)

#### Topic B: Responsive & Multi-Breakpoint SVG UIs / Widgets (**PROPOSED**)
- **Breakpoint-Aware Layout Constraints:** Extend Stage 23 layout anchors (`PinLeft/Right/Top/Bottom`, `Stretch`, `AspectLock`) with named responsive breakpoints (e.g., `compact <= 240px`, `medium <= 640px`, `wide > 640px`) evaluated deterministically in Go and compiled to CSS `@container` / `@media` rules inside standalone widgets.
- **Fluid Auto-Fit Typography & Container Queries:** Enable `text-lite` and `gauge-lite` widgets to adapt font sizes, label truncation, and compact-mode chrome cleanly when embedded inside narrow dashboard tiles (`120×25` banners up to `1920×1080` control walls).
- **Interactive Viewport Breakpoint Previewer:** Add live responsive width/height preset toggles inside Component Builder and Widget Export preview modals.

#### Topic G: Animation Depth, Optical Attachment & Typography (**PROPOSED**)
- **Keyframe Timeline & Multi-Track Easing Curves:** Upgrade Stage 17 deterministic timeline scrubbing from per-object cycle parameters to an optional Go-authoritative keyframe track model (position, opacity, scale, rotation, fill/stroke colour, cubic-Bézier easing curves) with deterministic `EvaluateSceneAtTime(t)` parity across live SVG, draft preview, and FFmpeg raster export.
- **Exit / Outro Animations & State Transitions:** Add first-class entry, hold, and exit animation phases (`fade-out`, `slide-out`, `scale-out`, `blur-out`) for nodes, groups, components, and presentation slides.
- **Parent-Attached / Object-Scoped Optical Effects:** Extend Stage 18 scene-wide optical shaders (`bloom`, `vignette`, `focus-pull`, `chromatic-aberration`, `tilt-shift`) so bounded optical filters can target individual nodes, groups, or applets without re-filtering the entire viewport.
- **Bundled Offline `.woff2` Curated Fonts (Optional Subset):** Provide an optional MIT/OFL-licensed self-hosted subset of curated technical/display fonts (e.g. Inter, JetBrains Mono, Space Grotesk — verified license-compatible) embedded or selectable for pixel-identical Linux/Windows/headless-Chrome text metrics without external Google Fonts requests.

#### Topic D: Studio GUI Slideshow Authoring & Rich Presentation Exports (**PROPOSED**)
- **Visual Slideshow Builder Modal:** Expose the native Go `slideshow.build` engine (currently workflow/CLI/API-only) inside Browser Studio with drag-and-drop image folder/asset ordering, per-slide Ken Burns focal-point editors, all 9 beveled picture frame previews (`walnut`, `gold`, `matte`, `obsidian`, `oak`, `mahogany`, `gallery`, `dark-wood`, `none`), audio track picker with exact-loop duration preview, and 1-click SVG/MP4 export.
- **Presentation Export Enhancements:** Add speaker-notes export, chapter markers in MP4 presentations, and interactive keyboard/touch presenter deck navigation themes.

---

### Programme 3 — Compiled Go Applets, Component Libraries & Widget Ecosystem (**COMMITTED / PROPOSED — `Stage 37–38`**)

#### Topic C: Compiled Go Applet Ecosystem & Authoring Tooling (**COMMITTED**)
- **Expanded Built-In Engineering Applet Library:** Build additional compiled Go applets under `pkg/engine/applets/` following the Stage 33–34 contract (`network-topology-map`, `storage-pool-gauge`, `power-thermal-strip`, `service-sla-ribbon`, `alert-ticker-banner`, `process-pipeline-flow`), each with full DT metric bindings, compact-canvas layouts, and isolated non-mutating previews.
- **Declarative Applet Packaging & SDK Documentation:** Provide a documented Go Applet Authoring SDK guide + `go test` conformance harness (`AppletConformanceSuite`) so contributors can compile and register domain-specific applets cleanly at build time while preserving the strict **no dynamic runtime code loading** security boundary.
- **Visual Applet Studio Enhancements:** Live interactive parameter scrubbing, preset theme swatches, side-by-side state previews (`normal` / `warning` / `critical`), and direct "Export Applet as Widget Package / `.dtpack`" workflow.

---

### Programme 4 — Native Workflows, Live Digital Twin Telemetry & AI Operations (**PROPOSED — `Stage 38`**)

#### Topic E: Live Digital Twin Telemetry Subscribers & Bidirectional Binding (**PROPOSED**)
- **Live Telemetry Preview Bridge (Opt-In):** Allow exported Stage 16C widgets and Studio live previews to subscribe to WebSocket / Server-Sent Events (SSE) / MQTT-over-WS telemetry streams mapped directly from `telemetry-manifest.json` (`suggestedTopic` → `SVGWidget.setParameters()`), with strict origin allowlists, schema validation, and rate-limited DOM batching.
- **Digital Twin `0.5.x+` Continuous Conformance:** Maintain automated round-trip `.dtpack` verification against live Digital Twin ingestion schemas, including multi-instance semantic target disambiguation and bidirectional alert/state acknowledgement hooks.

#### Topic F: Warm Chromium Pool & High-Throughput Raster/Video Rendering (**PROPOSED**)
- **Persistent Warm Headless Browser Pool (`internal/rasterizer/`):** Replace cold per-export Chromium launches (~600–1200ms startup overhead) with an opt-in bounded warm browser/tab pool with automatic crash recovery, idle eviction, memory ceiling enforcement, and strict per-job temporary profile isolation.
- **Deterministic Frame Diff / Smart Caching & Parallel Segment Encoding:** Cache identical static hold frames during slideshow and presentation MP4 renders to cut CPU time by 40–70% on long decks while preserving bit-exact output.

#### AI Authoring & Remote Automation Maturity (**PROPOSED**)
- **Structured Multi-Turn AI Authoring & Proposal Visual Diff:** Show side-by-side before/after SVG thumbnails inside the AI Assistant proposal preview before the user clicks **Apply** or **Apply & Run**.
- **Physical Elderberry Remote Client Verification Closure (`TODO-S27-002` — COMMITTED):** Complete final physical Elderberry (`sva-remote` + installed Agent Skill v1.4.1) verification against an owner-approved upgraded server once v1.4.1+ is deployed.

---

### Programme 5 — Self-Hosted Distribution, Platforms, Security & Operations (**COMMITTED / PROPOSED — `Stage 37–39`**)

#### Topic H: Editable Server Storage, Access-Policy GUI & Multi-User Operations (**PROPOSED**)
- **Browser Admin Policy & Storage Editor (Admin-Only):** Upgrade the Stage 35 read-only `#aiServerPolicySummaryCard` into an optional admin-authenticated Settings drawer for inspecting/editing `access_policy` CIDRs, `output_storage` quotas/TTL/named destinations, and Bearer token issuance/revocation (with strict loopback/admin-session + CSRF enforcement and atomic `config.json` writes).
- **Multi-User Roles & Optional OIDC / Forward-Auth Group Mapping:** Extend Stage 32 Studio authentication (`studio_users.json` + reverse-proxy headers) with read-only `viewer` vs `editor` vs `admin` project permissions, audit log export, and optional OIDC/OAuth2 SSO for team deployments.

#### Topic I: Distribution Expansion, Code Signing & Cross-Platform Parity (**PROPOSED / COMMITTED**)
- **Windows Authenticode Code Signing:** Integrate EV/OV or Azure Trusted Signing into `.github/workflows/build-distributions.yml` so `SVG-Animator-Studio-*-setup-x64.exe`, `svg-animator.exe`, `svg-animator-console.exe`, and `sva-remote.exe` eliminate Windows Defender SmartScreen warnings.
- **Native Linux ARM64 Runtime Verification:** Run automated native ARM64 testing (Raspberry Pi / Graviton / GitHub `ubuntu-24.04-arm` runner) to promote the already cross-built `linux_arm64` archives & `.deb` packages from cross-build-only to officially runtime-verified.
- **macOS Universal / Apple Silicon Distribution (Proposed):** Add signed & notarized macOS `.dmg` / Homebrew formula builds only when a macOS CI runner and Apple Developer signing certificate are explicitly approved.
- **Container Image (`OCI / Docker`):** Publish an official distroless/Debian-slim multi-arch container image (`linux/amd64`, `linux/arm64`) with explicit rootless UID, volume mounts (`/data`, `/config`), and optional headless Chromium/FFmpeg variant tag.

---

### Programme 6 — Exploratory: Bespoke Go Applications & Standalone Micro-App Publishing (**EXPLORATORY — `Stage 39+`**)

#### Topic A: Bespoke Go Applications / Self-Contained Animated Visual Micro-Apps (**EXPLORATORY**)
- **Concept:** Beyond exporting passive SVG widgets or video files, allow users and external AI agents to package a configured SVG Animator Studio scene + compiled Go applets + typed telemetry/state bindings into a **bespoke, self-contained Go micro-application** (or static PWA bundle + lightweight Go telemetry server binary) tailored to a specific operational dashboard, kiosk display, or interactive documentation portal.
- **Proposed Architecture (Requires Dedicated Design Spike):**
  - Strictly declarative **App Manifest (`sva-app.json`)** defining routes/views, mounted SVG widget scenes, data-source adapters (HTTP poll, WebSocket, Prometheus/JSON path, static demo data), refresh cadence, and theme overrides.
  - Built from a **pre-compiled, audited Go runtime template** (zero arbitrary user-generated Go code compilation on a server; optional source-export mode for developers who want a clean standalone Go project skeleton they can `go build` locally).
- **Security Boundaries:** Must never compile or execute untrusted AI-generated Go code inside a running Studio server; runtime data bindings must remain declarative, SSRF-protected, and allowlist-constrained.

---

## 4. Explicitly Rejected Directions (Permanent Architectural Guardrails)

| Rejected Direction | Rationale |
|---|---|
| **Independent JavaScript Drawing / Geometry Engine** | Violates Go-authoritative engine invariant; causes browser-vs-server/CLI export divergence. |
| **Dynamic Untrusted Runtime Plugins (`.so`, JS eval, arbitrary shell hooks)** | Violates self-hosted security boundary; all applets must remain compiled in-process Go or declarative YAML/JSON workflows. |
| **Mandatory Cloud AI or Hard-Coded Commercial LLM Providers** | Studio must always work 100% offline with zero AI configured, supporting local Ollama/LM Studio and any OpenAI-compatible provider. |
| **Bundling GPL FFmpeg or Chromium Binaries in MIT Release Packages** | Violates Stage 20 licensing separation and bloats distribution archives; third-party media dependencies must remain independent and user-consented. |
| **Destructive Default Uninstalls or Implicit Public `0.0.0.0` Binding** | First-run defaults must remain `localhost_only` (`127.0.0.1`), and upgrades/uninstalls must preserve `studio_library.db` and user config unless explicitly purged. |

---

## 5. Recommended Next Stage (`Stage 36B`) & Sequencing Rationale

### Recommendation: **Execute `Stage 36B — Architectural Modularisation, Structural Decomposition & Verification Hardening` BEFORE Major Stage 37 Features**

1. **Why `Stage 36B` first:** Stage 36A fixed 2 Critical and 26 High defects surgically without risky structural rewrites, leaving the codebase clean and stable on `v1.4.1+`. However, the nine monolithic files (`app.js`, `engine-bridge.js`, `commands.go`, `svg-widget.js`, `stage.js`, `server.go`, `executor.go`, `workflow_handlers.go`, `widget.go`) remain the single biggest drag on review speed, contributor onboarding, and regression safety.
2. **Concrete scope of `Stage 36B`:**
   - Purely structural decomposition of the top 6 god files (zero user-visible regressions, 100% backward-compatible WASM/REST/MCP/`.sva` contracts).
   - Shared browser SVG sanitizer module + automated headless Chrome CDP browser test suite integrated into CI.
   - Package coverage uplift on `internal/effects`, `internal/generator`, `cmd/sva-remote`, and `internal/web`.
   - Resolution of deferred Medium/Low architectural debt from [`TECHNICAL-DEBT-REGISTER.md`](./TECHNICAL-DEBT-REGISTER.md).
3. **Follow-on cadence after `Stage 36B`:**
   - **`Stage 37`:** Responsive multi-breakpoint SVG widgets (Topic B) + expanded compiled Go applets (Topic C) + Visual Slideshow Studio GUI (Topic D).
   - **`Stage 38`:** Warm Chromium rasterizer pool (Topic F) + Live Digital Twin telemetry binding (Topic E) + Keyframe/exit animation & parent-attached optics (Topic G).
   - **`Stage 39`:** Admin Policy/Storage GUI & multi-user RBAC (Topic H) + Windows Authenticode signing / ARM64 native verification (Topic I) + Design Spike for Bespoke Go Micro-Apps (Topic A).
