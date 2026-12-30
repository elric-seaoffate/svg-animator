# SVG Animator Studio — Cumulative Feature Status Register

**Last Reconciled:** `2026-12-30` (Stage 36A Maintainability Audit)  
**Verified Release Baseline:** `v1.4.1` (`2d95af9` / `c80dee4`) + Stage 36A Audit Branch (`stage36a-maintainability-audit`)

| Status | Meaning |
|---|---|
| `COMPLETE` | Implemented, automated-tested, verified across supported platforms, and documented. |
| `PARTIAL` | Core capability implemented and verified, with specific gaps or GUI/platform parity items remaining. |
| `NOT STARTED` | Documented/approved direction in roadmap history; no production implementation yet. |
| `EXPLORATORY` | Vision/research concept requiring an explicit design spike before implementation. |
| `BLOCKED` | Requires external prerequisite (certificate, hardware runner, or separate owner approval). |
| `DEFERRED` | Intentionally postponed to a later stage (`Stage 36B+`) to preserve release stability. |

---

## Complete Feature Reconciliation Matrix

| ID | Feature / Capability | Origin Stage | Status | Evidence / Location | Remaining Gap / Next Action |
|---|---|---|---|---|---|
| `FEAT-01` | Three-Layer Frontend Architecture & Blender-Inspired Workspace | Phases 1–4 | `COMPLETE` | `internal/web/static/js/{workspace,coordinator,stage,context-editor}.js` | Decompose `app.js` (8,409 LOC) in Stage 36B (`DEBT-01`). |
| `FEAT-02` | Go-Authoritative Scene Engine & WebAssembly Protocol (`v1.0.0`) | Stages 1–9 | `COMPLETE` | `pkg/engine/{scene,geometry,timeline,protocol,sva}/`, `cmd/wasm/` | Split `commands.go` (5,383 LOC) in Stage 36B (`DEBT-02`). |
| `FEAT-03` | Native `.sva` Self-Contained Project Format & SQLite Library | Stages 9–15 | `COMPLETE` | `pkg/engine/sva/`, `internal/db/sqlite.go`, `js/projects.js` | Stage 36A hardened ZIP bounds & overflow checks (`S36-H06`). |
| `FEAT-04` | Multi-Selection, Alignment, Distribution, Persistent Groups & Unified Layers | Stages 12–15 | `COMPLETE` | `pkg/engine/scene/{selection,group,layer}.go`, `js/layers-ui.js` | Complete and verified under `-race` and 138 Node scenarios. |
| `FEAT-05` | Independent Images, Non-Destructive Crop/Snip, Extraction & Baking | Stages 14–15 | `COMPLETE` | `pkg/engine/scene/image.go`, `js/stage.js`, `js/app.js` | Complete; `widget_raster.go` image-bomb guard added in Stage 36A. |
| `FEAT-06` | Reusable Externally Controllable Widgets (`SVGWidget` Runtime & Packages) | Stages 16A–16C | `COMPLETE` | `internal/web/static/js/svg-widget.js`, `pkg/engine/scene/widget*.go` | Stage 36A fixed `S36-C02` group export blocker, `REV-B-06` XSS escaping/sanitization, and `REV-B-07` in-Studio loading. |
| `FEAT-07` | Low-Load Effects (All 8 Kinds: Tracer, Pulse, Flash, Flow, Radar, Gauge, Scope, Text) | Stages 16D-A..C | `COMPLETE` | `pkg/engine/scene/lite_effect.go`, `js/lite-effects.js`, `pkg/animlab/` | Complete with 4-threshold gauges, curved/ticker/typewriter text, and universal `play` toggle. |
| `FEAT-08` | Permanent SVG Animation Test Lab (`cmd/anim-test-lab/`, `pkg/animlab/`) | Stage 16D-A | `COMPLETE` | `cmd/anim-test-lab/`, `pkg/animlab/`, `docs/architecture/svg-animation-engineering-guidance.md` | Stage 36A added non-Linux build stubs (`E-BUILD-01`) and env-gated live SSH test (`E-TEST-01`). |
| `FEAT-09` | Semantic Group Mappings, Reusable Composites & Compact Canvas (`>=20×20`) | Stage 16E | `COMPLETE` | `pkg/engine/scene/{group,composite}.go`, `js/widget-export-modal.js` | Verified live on Chrome 155 + `120×25` PNG/APNG/WebP. |
| `FEAT-10` | Component/Widget Builder, Multi-Action State Mappings & `1×/2×/3×` Rasterization | Stage 16F | `COMPLETE` | `pkg/engine/scene/component_builder.go`, `js/component-builder.js` | Stage 36A fixed `REV-B-03` group listing in Component Builder. |
| `FEAT-11` | Deterministic Timeline Scrubbing & Animated Export (PNG, WebP, APNG, MP4) | Stage 17 | `COMPLETE` | `pkg/engine/timeline/`, `internal/rasterizer/rasterizer.go` | Stage 36A fixed fan-out deadlock/race (`S36-H10`), bounded stderr (`S36-H11`), and `waitForImagesJS` timeout (`D-07`). |
| `FEAT-12` | Animated Optical Shaders (7 Shaders), Extended Camera Rig & Draft Preview | Stage 18 | `COMPLETE` | `pkg/engine/scene/model.go`, `internal/effects/`, `js/effects.js` | Stage 36A synced missing paired-numeric snapshot controls (`REV-B-05`) and fixed `window.Effects` camera targeting (`REV-B-08`). |
| `FEAT-13` | Presentation Storyboard Decks, Presenter Mode & Auto-Recovery Drafts | Stage 19 | `COMPLETE` | `pkg/engine/scene/presentation.go`, `js/presentation.js` | Stage 36A wired `camera` param in `presentation.slide.add` (`C-02`) and fixed `syncFromEngine()` (`REV-B-10`). |
| `FEAT-14` | Desktop/Server Runtime Modes & Windows Inno Setup Installer w/ Dependency Consent | Stage 20 | `COMPLETE` | `internal/runtime/`, `packaging/windows/svg-animator.iss` | Verified on physical Windows 11 Pro and GitHub Actions `windows-latest`. |
| `FEAT-15` | Optional Local/OpenAI-Compatible AI Assistant, OS Keystore & Atomic Undoable Plans | Stage 21 | `COMPLETE` | `internal/ai/`, `pkg/engine/ai/`, `internal/web/ai_handlers.go`, `js/ai-assistant.js` | Stage 36A added `secret-tool` timeout (`C-18`), pre-delete validation (`C-19`), presentation actions in prompt (`C-20`), and Undo sidecar sync (`REV-B-05`). |
| `FEAT-16` | Parametric Primitives, 2D Booleans, Clip/Mask, Nested Components & Layout Anchors | Stages 22–23 | `COMPLETE` | `pkg/engine/geometry/`, `pkg/engine/scene/stage23_authoring.go`, `js/stage23-authoring.js` | Stage 36A added multi-node clip/mask cycle guard (`A-14`) and exponential override clamp (`A-06`). |
| `FEAT-17` | Declarative Hierarchical Macro Workflows (`43` Skills), Checkpoints, History & Shared Libraries | Stages 22 & 24 | `COMPLETE` | `pkg/engine/workflow/`, `internal/workflow/`, `internal/web/workflow_handlers.go` | Stage 36A wired `group.create` (`C-01`), `flow.create from/to` + `optics.configure` (`C-02`), per-task checkpoints (`C-03`), retry rollback (`C-04`), and post-auth library store (`C-24`). |
| `FEAT-18` | Native Cross-Platform Go Slideshow Builder (`slideshow.build`) | Stage 26 Add. | `PARTIAL` | `internal/workflow/slideshow.go` | CLI/Workflow/API/MCP complete across Linux & Windows (Stage 36A added all 9 frame styles `C-11`); **Studio GUI Slideshow Builder** is `NOT STARTED` (Roadmap Topic D). |
| `FEAT-19` | Remote AI Discovery (`/api/agent/v1/*`), OpenAPI 3.1, HTTP MCP (`22` Tools), Portable Skill & `sva-remote` | Stage 27 | `COMPLETE` | `internal/web/agent_api.go`, `internal/workflow/mcp.go`, `skills/`, `cmd/sva-remote/` | Stage 36A reconciled embedded skill reference drift (`C-28`), added automated parity tests, and fixed `sva-remote` MCP error exit codes (`C-26`). |
| `FEAT-20` | Permanent AI Recovery Knowledge Base & Automated Validator | Stage 28 | `COMPLETE` | `docs/ai-recovery/`, `internal/recoverycheck/` | Extended in Stage 36A with runtime-manifest, notices, and `wasm_exec.js` parity tests. |
| `FEAT-21` | Reverse-Proxy Compatibility (`trusted_proxies`, `external_origins`) & Studio Browser Auth/CSRF | Stage 32 | `COMPLETE` | `internal/web/{proxy_trust,studio_auth}.go`, `js/studio-auth.js` | Stage 36A fixed `refreshProjectsList()`, idempotent fetch wrapper (`REV-B-04/22`), `:443/:80` normalization (`D-21`), and auth cache lock (`D-19`). |
| `FEAT-22` | Compiled Go Applet Architecture & Visual Applet Studio (`3` Applets) | Stages 33–34A | `COMPLETE` | `pkg/engine/applets/`, `js/applet-studio.js` | 3 production applets shipped (`cpu-server-status`, `network-link-status`, `server-rack-status`); expanded library in Roadmap Topic C. |
| `FEAT-23` | Self-Hosted Linux (`systemd`/`.deb`/Desktop) & Windows (Inno Setup/Portable) Distribution + 12-Doc Manual | Stages 35B–35F | `COMPLETE` | `scripts/build-release.sh`, `packaging/`, `docs/installation/` | Public `v1.4.1` GA published on GitHub & Gitea (`17/17` verified assets + BookStack PDFs). |
| `FEAT-24` | Digital Twin `0.5.0-rc1` Safe-SVG & `.dtpack` Export | Stages 22–35 | `COMPLETE` | `internal/workflow/dt_telemetry.go`, `pkg/engine/scene/dt_compat.go` | Stage 36A fixed `"group-group-1"` double-prefix (`C-12`), `.dtpack` sceneKey normalization (`C-13`), and ZIP entry bounds (`A-07`). |
| `FEAT-25` | Live Digital Twin Telemetry Subscribers (WS / SSE / MQTT) | Historical Plan | `NOT STARTED` | Roadmap Topic E | Planned for Stage 38 after Stage 36B modularisation. |
| `FEAT-26` | Responsive Multi-Breakpoint SVG UIs & Container Queries | Historical Plan | `NOT STARTED` | Roadmap Topic B | Planned for Stage 37; builds on Stage 23 layout anchors. |
| `FEAT-27` | Keyframe Timeline, Exit Animations & Parent-Attached Optical Shaders | Historical Plan | `NOT STARTED` | Roadmap Topic G | Planned for Stage 37–38. |
| `FEAT-28` | Warm Headless Chromium Pool & Static-Frame Render Caching | Historical Plan | `NOT STARTED` | Roadmap Topic F | Planned for Stage 38 to cut cold-start latency on batch/video renders. |
| `FEAT-29` | Editable Server `access_policy` / `output_storage` Admin GUI & Multi-User RBAC | Stage 35 (`TODO-S27-005`) | `PARTIAL` | Read-only `#aiServerPolicySummaryCard` in `js/ai-assistant.js` | Admin editing UI & multi-user RBAC planned for Stage 39 (Topic H). |
| `FEAT-30` | Linux `arm64` Native Runtime Verification | Stage 35B | `BLOCKED` | Cross-built `.tar.gz`/`.deb` verified in CI | Requires native ARM64 Linux host/runner (Topic I). |
| `FEAT-31` | Windows Authenticode Code Signing | Stage 20 / 35F | `BLOCKED` | Unsigned `v1.4.1` binaries verified via `SHA256SUMS.txt` | Requires owner code-signing certificate / Trusted Signing setup (Topic I). |
| `FEAT-32` | macOS Universal / Signed Distribution | Stage 35B | `DEFERRED` | `GOOS=darwin go vet` passes (Stage 36A `E-BUILD-01`) | Not supported or tested; requires macOS runner + Apple signing (Topic I). |
| `FEAT-33` | Physical Elderberry Remote AI Verification Against Upgraded Server (`TODO-S27-002`) | Stage 27 / 31C | `BLOCKED` | Verified on Stage 31C; pending owner deployment of `v1.4.1+` | Re-run after owner authorises Kiwiberry upgrade to `v1.4.1+`. |
| `FEAT-34` | Bespoke Go Applications / Standalone Animated Micro-App Publishing | Owner Direction | `EXPLORATORY` | Roadmap Programme 6 (Topic A) | Requires Stage 39+ design & security spike before implementation. |
