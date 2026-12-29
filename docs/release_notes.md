# SVG Animator Studio — Release Notes

## Release Candidate v1.4.0-rc3 (Integrated on `main` — Stage 35D; Pending Owner Deployment & Public Release Approval)

- **Main-Branch Integration (`7a17cd8` / build `167c42f`):** Non-fast-forward merge of the complete Stage 35 audit, Stage 35B self-hosted distribution, and Stage 35C installation documentation lineage onto `main`, rebuilt and verified across Linux (`amd64` + cross-built `arm64`) and Windows (`amd64`) CI (Runs `52457584373` & `52457584390` `success`) with bit-for-bit identical embedded `engine.wasm` (`12520936...`) and portable Agent Skill ZIP (`7d6628ac...`).
- **Platform Audit & Stabilisation (Stage 35):** Remediated 49 engineering, security, rasterizer, UI, and cross-platform findings, including Chrome 155 tiny-viewport multi-frame export & exact odd-dimension preservation (`120×25`), 5-variant `gauge-lite` Go/JS parity, non-overlapping compact-canvas floating inspector, Windows UTF-8 BOM config/workflow support, canonical SVG sanitization, Studio auth anti-enumeration & live session revocation, zero-DOM `engine-bridge.js`, read-only server policy summary card, and Windows `sva-remote.exe` + `-export-skill-bundle` packaging.
- **Self-Hosted Distribution & Packaging (Stage 35B / 35D):** Hardened Linux Server `systemd` installer with automatic LXC container compatibility, Debian/Ubuntu `.deb` packages (`Version: 1.4.0~rc3` sorting strictly `< 1.4.0`, `0640` config mode, data-preserving remove/purge), non-root Linux Desktop XDG launcher, Windows Inno Setup 6 per-user `.exe` installer (unsigned community/RC build; independent unchecked-by-default FFmpeg & headless browser opt-in with licensing notices) & portable `.zip`, `-init-config`, built-in `-smoke-test`, busy-port fallback, and `scripts/verify-distribution.sh`.
- **Complete 12-Document Installation Manual (Stage 35C):** Bundled `docs/installation/` across all Linux `.tar.gz`/`.deb` and Windows `.exe`/`.zip` packages covering Linux Server, Linux Desktop, Windows Installer, Windows Portable, First Run, Configuration & Security, Upgrade & Backup, Uninstall, Troubleshooting, Package Manifest, and Verification Reports.
- **Visual Applet Studio & Compiled Go Applets (Stages 33–34A):** Schema-driven Visual Applet Studio (`cpu-server-status`, `network-link-status`, `server-rack-status`), isolated Go `Applet.Preview`, AI `applet.invoke`, 43 workflow skills, and 22 MCP tools.
- **Reverse-Proxy Compatibility & Studio Authentication (Stage 32):** `trusted_proxies`, canonical `external_origins`, PBKDF2-SHA256 `studio_users.json` + CSRF browser Studio sessions, and strict `localhost_only` first-run defaults with AI disabled/offline by default.

> **Release Boundary Note:** `v1.4.0-rc3` is an integrated `main` release candidate — **no `v1.4.0` release tag or public GitHub Release has been published yet**, and existing managed deployments remain on Stage 34A pending explicit owner deployment and release approvals.

---

## Stage 30 / 30.5 Unreleased Candidate (`stage30-release-readiness` / `stage30-5-config-user-guide`, Pending Merge & Rollout Approval)

- **Native Cross-Platform Scripting & Slideshows (Stage 26 Addendum):** Added 42nd workflow skill `slideshow.build` (pure-Go mitered frames, Ken Burns SVG slides, FFmpeg 5–8 MP4 encoding with complete audio loops), persisted `history/run-*.log` & `outputs/last-run.log`, and verified 12/12 native Windows 11 Pro scripting checks with stripped `PATH` (zero Go/Python/Bash/WSL).
- **Remote AI Integration (Stage 27):** Added `/api/agent/v1/{discovery,openapi.json,skill/manifest.json,skill/bundle.zip,storage/status,export,temp/{id},mcp}`, embedded portable `skills/svg-animator/` Agent Skill, bounded `output_storage` (stream/temp-TTL/named-destination), HTTP MCP, and standalone `sva-remote` CLI.
- **Permanent AI Recovery KB (Stage 28):** Added `docs/ai-recovery/` and pure-Go CI validator (`internal/recoverycheck`).
- **Engineering Audit, Security & Service Config Hardening (Stages 29–30.5):** Enforced `access_policy` middleware (`authenticated` default, `localhost_only`, `cidr_allowlist` rejecting reverse-proxy forwarding headers & protecting `POST /api/ai/config` unless `allow_lan_ai_config: true`, `public_unauthenticated`), XML-token SVG/HTML sanitizer, IP-first bounded rate limiting, `TokenManager` live disk hot-reload, `-print-config` non-secret diagnostic flag, unified `SVG_ANIMATOR_CONFIG` & relative `data_dir` anchoring, and updated BookStack Book `478` (*SVG Animator User Guide*).

---

## Release Candidate v1.4.0-rc2 (Stages 21–25 + Stage 26 Part 1 — Deployed on Kiwiberry `70aad1b`)

- **Optional In-App AI Assistant (Stage 21 + Stage 26 Part 1):** Local Ollama & OpenAI-compatible provider support, OS Credential Manager storage (no plaintext Windows fallback), explicit remote consent, atomic undoable Scene & Presentation proposals, and `▶ Apply & Run`.
- **Parametric Primitives, 2D Booleans, Nested Components & Workflows (Stages 22–24):** Parametric primitive/Bézier builder, 2D Boolean shape operations, clip/mask, layout constraints, nested reusable components & theme tokens, hierarchical `sva-macro` workflows (41 skills), durable checkpoints/resume, dry-run impact planning, shared component libraries, stdio MCP (19 tools), and Digital Twin `0.5.0-rc1` `.dtpack` export.
- **Reliability & Scale Hardening (Stage 25):** Security hardening, 500-object endurance tests, and blind AI website widget demonstration.

---

## Release v1.3.0 (Stages 17–20 — Accepted)

- **Timeline, Optical Effects, Camera Rig & Presentations (Stages 17–19):** Deterministic timeline scrubbing, animated optical effects, Camera Rig, Draft Preview, crash-recovery drafts, and multi-slide animated presentations with Live Presenter Mode.
- **Cross-Platform Desktop/Server & Windows Installer (Stage 20):** Desktop vs Server mode, Linux `.deb`/portable tarballs, and per-user Windows Inno Setup installer (`SVG-Animator-Studio-1.3.0-setup-x64.exe`) with independent optional FFmpeg & Chrome/Edge consent and licensing notices (`THIRD_PARTY_NOTICES.md`).

---

## Release v1.2.0 (Stable Release & Architecture Consolidation)

**SVG Animator Studio v1.2.0** represents a major architectural milestone, completing the transition from a JavaScript-heavy browser studio to an authoritative **Go-first application powered by an embedded WebAssembly execution engine**.

### What's New in v1.2.0

1. **Go-First WebAssembly Architecture (`pkg/engine/` & `cmd/wasm/`):**
   - The Go engine is now authoritative for scene data models, object mutations, geometry math, flow path routing, grid snapping, preset application, and deterministic timeline evaluation.
   - Compiled to WebAssembly (`internal/web/static/wasm/engine.wasm`), running seamlessly in the browser with transparent JavaScript fallbacks.
   - Stable, versioned command dispatch protocol (`pkg/engine/protocol`, version `1.0.0`).

2. **Native `.sva` Project Format (`pkg/engine/sva/`):**
   - Self-contained, portable ZIP-based archive format (`format: sva`, version `1.0.0`).
   - Manifest with SHA-256 asset checksums, canonical scene data (`scene.json`), and bundled binary image assets (`assets/`).
   - Transactional import/export with Zip-Slip path traversal defense and resource limit enforcement.
   - Fully repaired and verified background image asset packaging and restoration.

3. **Go-Owned Scene State, History, Selection & Naming:**
   - Canonical selection identity and validation in Go.
   - Authoritative 50-step undo/redo command stack with discrete immediate capture and continuous slider debouncing.
   - User-editable object names for Nodes, Flows, Glows, and Ripples, cleanly separated from visual diagram labels and badge text.

4. **Responsive Blender-Style Workspace:**
   - Dual vertical icon rails (`.icon-rail-left`, `.icon-rail-right`) for rapid drawer navigation.
   - Collapsible sliding drawers (`#leftDrawer`, `#rightDrawer`) with memory and maximized canvas mode.
   - Context-sensitive floating property inspector (`#floatingContextEditor`) with draggable header and live synchronization.
   - User-approved interaction patterns: right-click properties, blank canvas click deselect, escape priority, and 35/65 inspector proportions.

5. **Operational Shape Registry:**
   - Single source of truth for 12 parametric SVG node shapes implemented in Go (`pkg/engine/geometry/shapes.go`) and JS (`shape-registry.js`).
   - Dynamic shape dropdown population and centralized SVG builder functions.

6. **Animation Architecture Separation:**
   - **Independent Object Animations:** Connectors (Flows), Hotspots (Glows), and Liquid Ripples animate continuously and independently of the global transport.
   - **Global Scene Playback:** Camera motion (Ken Burns, Perspective Tilt, Handheld Drift) and Optical effects (Focus Pull, Tilt-Shift, Motion Blur) follow the transport controls (`Play`, `Pause`, `Stop`, `Seek`).
   - Standalone SVG exports remain 100% self-contained using declarative SMIL and CSS `@keyframes` with zero runtime dependencies.

7. **Binary Self-Containment & Version Reporting:**
   - Embedded HTML, CSS, JavaScript, and WebAssembly engine compiled directly into the binary via `//go:embed`.
   - New `-version` CLI flag reporting application version, Git commit, build date, protocol version, and SVA format version.

---

## Release v1.1.0

SVG Animator Studio is a powerful, self-hosted web application and CLI tool designed for creating interactive vector diagrams, animated network topologies, and dynamic photo effects. It combines a Go-based backend rasterization engine with a pure HTML/JS/CSS frontend, allowing users to build complex, animated architectures that can be exported as lightweight standalone HTML/SVG files or fully rendered Animated WebP/APNG bitmaps.

## Core Modules

* **Canvas & Background:** Start with a blank procedural canvas (Blueprint, Dot Matrix, Graph Paper) configured to standard Print/Screen aspect ratios (A4, 1080p, 4K), or upload a photo with full crop, pan, and stretch fitting controls.
* **Diagram Shapes & Text (Nodes):** A unified freestyle shape editor supporting rectangles, cylinders, clouds, decision diamonds, and more. Shapes support custom fill, strokes, drop shadows, and multi-line text. The **Shape Preset & Snap** system allows you to define global theme attributes (e.g., width, colors, font size) and apply them selectively to multiple shapes for rapid, uniform diagramming.
* **Connectors & Data Flows:** Draw relationships between nodes using Direct Bezier curves or 90-degree Orthogonal (Z-step, L-step) routing. Connectors support animated "marching ants" lines, directional arrowheads, midpoint text badges, and traveling payloads (e.g., data packets, glowing orbs, server icons, envelopes) with adjustable speed, delays, and cubic-bezier easing.
* **Hotspots & Glows:** Highlight specific areas with pulsating glows, square blocks, custom graphics, or expanding multi-ring radar pings.
* **Liquid Ripples:** Add refractive, distorting water ripple effects to background images.
* **Camera Rig & Motion:** Wrap the entire canvas in a 3D hardware-accelerated camera rig. Choose from a static locked-off shot, Ken Burns (pan and zoom), Perspective Tilt (3D space rotation), or an organic harmonic Handheld Drift.
* **Optical Effects & Framing:** Apply cinematic optical shaders including depth-of-field Focus Pulls, Tilt-Shift miniature focal bands, and Directional Motion Blur.
* **Dual Export Studio:**clear
  * **Interactive Vector:** Export directly to standalone `.svg` or fully responsive `.html` files that retain infinite resolution and small file sizes.
  * **Still Image & Print:** Rasterize flat snapshots (PNG, WebP, JPEG) at up to 600 DPI for high-resolution print workflows.
  * **Animated Bitmap:** Leverage headless Chromium and FFmpeg to rasterize multi-frame animations into Animated WebP or APNG formats at up to 60fps.

## System Prerequisites

To build and run SVG Animator Studio, your system requires:
1. **Go (1.20+)**: To compile the web server and CLI tool.
2. **Chrome / Chromium**: Required by the headless rasterization engine (`chromedp`) to capture bitmap frames.
3. **FFmpeg**: Required to encode the captured frame sequences into Animated WebP and APNG files.

---

## Installation & Compilation

SVG Animator Studio is written in Go, meaning the frontend assets (HTML, CSS, JS) are securely embedded directly into the final binary via `//go:embed`. You only need to compile a single executable file.

### Linux / macOS
1. Clone the repository and navigate to the project root.
2. Make the script executable: `chmod +x build_and_run.sh`
3. Run the script:
   ```bash
   ./build_and_run.sh
   ```

### Windows
1. Open PowerShell or Command Prompt in the project root.
2. Run the batch script:
   ```cmd
   build_and_run.bat
   ```

Access the studio by opening your web browser to `http://localhost:8088`.

---

## Cross-Compiling for Release Distribution
You can easily build binaries for both operating systems from a single machine using Go's cross-compilation environment variables.

To compile the **Windows** release from a Linux machine:
```bash
GOOS=windows GOARCH=amd64 go build -o release/svg-animator-windows-amd64.exe ./cmd/svg-animator/main.go
```

To compile the **Linux** release from a Windows or Linux machine:
```bash
GOOS=linux GOARCH=amd64 go build -o release/svg-animator-linux-amd64 ./cmd/svg-animator/main.go
```