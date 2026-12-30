# SVG Animator Studio — Master Technical Identity

Stable architectural reference. Transient branch status, live test runs, and pending approvals live in [CURRENT-STATE.md](./CURRENT-STATE.md).

## 1. Purpose & Core Capabilities

**SVG Animator Studio** is a self-hosted Go desktop/server application and CLI/workflow engine for authoring, animating, packaging, and exporting:

1. Interactive vector diagrams, network topologies, and filter-free Low-Load telemetry widgets.
2. Parametric primitives, 2D Boolean compositions, clipped/masked shapes, and nested reusable components with theme tokens.
3. Photo/canvas animations with Camera Rig motion (Ken Burns, drift, tilt), Optical Effects, mitered picture frames, and multi-slide editable presentations.
4. Declarative hierarchical YAML/JSON visual-generation workflows (`sva-macro` v1.0.0) with SQLite-backed versioned history, checkpoints, and selective regeneration.
5. Portable cross-platform framed Ken Burns slideshows (`slideshow.build`) and Digital Twin `0.5.0-rc1` compliant `.dtpack`/SVG assets.
6. Remote AI agent integration via self-describing discovery (`/api/agent/v1/discovery`), embedded portable Agent Skill distribution (`skills/svg-animator/`), streaming/bounded-temp/named-destination export, and authenticated HTTP/stdio MCP.

## 2. Fundamental Architectural Invariant

```text
Go Engine (Authoritative) ──► WASM Bridge / REST / MCP / CLI ──► Thin JS Browser Adapter ──► Browser SVG Engine
```

- **Go (`pkg/engine/`, `internal/`)** is the single authoritative owner of scene state, geometry, SVG compilation, timeline evaluation, history, `.sva` packaging, workflow execution, validation, and export orchestration.
- **Browser JavaScript (`internal/web/static/js/`)** is a thin DOM/SVG presentation adapter. Layer 3 operational modules (`coordinator.js`, `effects.js`, `shape-registry.js`) must never call `document.getElementById(` (enforced by `TestPhase1ArchitecturalInvariants`).
- **Standalone Export Invariant:** Exported `.svg` and Stage 16C widget packages run natively in browsers via declarative SVG/CSS (plus optional `svg-widget.js` for external parameter binding) and NEVER require Go/WASM at runtime.
- **Single-Binary Cross-Platform Operation:** Ordinary SVG, widget, component, macro, and slideshow-SVG workflows run natively inside the compiled Go executable on Linux and Windows with **zero Go compiler, Python, Bash, Git Bash, MSYS2, or WSL required**.

## 3. Core Data & Exchange Formats

| Format | Version | Authoritative Owner | Purpose |
|---|---|---|---|
| Studio Project JSON (`schema_json`) | `1.2.0` | `pkg/engine/scene`, `internal/db` | SQLite project scene state (`projects.schema_json`) |
| Native `.sva` Package | `1.0.0` | `pkg/engine/sva` | Portable ZIP project archive (manifest + scene + embedded assets) |
| Engine Protocol | `1.0.0` | `pkg/engine/protocol` | Typed JSON command/event dispatch across Go/WASM |
| Macro Workflow Schema (`sva-macro`) | `1.0.0` | `pkg/engine/workflow` | Master & child YAML/JSON scripts for hierarchical execution |
| Stage 16C Widget Package | `schemaVersion: 1` | `pkg/engine/scene/widget.go` | Collision-free isolated SVG + `widget-manifest.json` + `svg-widget.js` |
| Digital Twin `.dtpack` | `0.5.0-rc1` | `pkg/engine/scene/dt_compat.go`, `internal/workflow/dtpack_export.go` | Deterministic sanitized DT-safe SVG + manifest ZIP |
| MCP Protocol | `2024-11-05` | `internal/workflow/mcp.go` | 22 sandboxed workflow + applet tools over stdio and authenticated HTTP |
| Agent API & Portable Skill | `1.0.0` / `1.4.0` | `internal/web/agent_api.go`, `skills/embed.go` | Discovery, OpenAPI 3.1, deterministic skill ZIP, streaming export |
| Compiled Go Applets | `1.0.0` | `pkg/engine/applets/` | In-process registered Go applets (`cpu-server-status`, `network-link-status`, `server-rack-status`), isolated `Applet.Preview`, atomic mutations & DT metadata |

## 4. Major Subsystem Inventory

All primary Studio server, desktop, CLI, workflow, and MCP functionality compiles into one primary binary (`cmd/svg-animator`), complemented by `cmd/wasm` (embedded inside `internal/web/static/wasm/engine.wasm`), `cmd/sva-remote` (optional zero-dependency remote client), and specialized test tools (`cmd/anim-test-lab`, `cmd/ai-endurance-lab`, `cmd/stage22-e2e-verify`).

See [applications/INDEX.md](./applications/INDEX.md) for per-subsystem specifications and [SYSTEM-MAP.md](./SYSTEM-MAP.md) for exact executable and package boundaries.

## 5. External AI, Documentation & Compatibility Rules

1. **Permanent External AI Compatibility Gate (`AGENTS.md` §21):** Any change to externally usable capabilities MUST update `skills/svg-animator/`, `/api/agent/v1/discovery`, `/api/agent/v1/openapi.json`, and pass `go test ./skills/... ./internal/web/...`.
2. **Permanent AI Recovery Maintenance Gate (`AGENTS.md` §22):** Architectural, schema, API, or stage changes MUST update affected files in `docs/ai-recovery/` and pass `go test ./internal/recoverycheck/...`.
3. **Strict Separation of Audiences:** `docs/ai-recovery/` is internal developer-agent orientation and MUST NOT be exposed through public skill distribution (`/api/agent/v1/skill/bundle.zip`).
4. **Optional Media Dependencies Only:** FFmpeg and Chrome/Edge are optional dependencies for encoded raster/video exports; never bundle third-party binaries or suppress Windows installer consent/licensing notices (`THIRD_PARTY_NOTICES.md`).

## 6. Security & Approval Boundaries

- Never embed API keys, Bearer tokens, or credentials in project files, `.sva`, workflow workspaces, or documentation.
- AI provider features remain strictly optional, offline-by-default, with explicit consent before sending scene context to non-loopback endpoints.
- Production deployments (Kiwiberry), `main` merges, release tags, and public internet/Cloudflare routing changes require explicit owner approval.

## 7. Major Historical Engineering Milestones

- **Phases 1–4 & Stages 1–15 (v1.2.0):** Layered frontend separation, Go/WASM authoritative engine migration, `.sva` format, groups, layers, independent images, cropping.
- **Stages 16A–16F:** Self-contained external widgets, visibility-aware Low-Load Effects (8 kinds), Animation Test Lab, semantic group mappings, composite templates, compact `20px` canvases, Component Builder (feature-frozen).
- **Stages 17–19:** Deterministic animation timeline/scrubbing, animated optical effects & Camera Rig, Draft Preview, recovery drafts, multi-slide editable presentations.
- **Stage 20 (M1–M3, v1.3.0):** Linux & Windows desktop packaging, Inno Setup installer with independent FFmpeg & Chromium consent/licensing pages.
- **Stages 21–25 (v1.4.0-rc2):** Optional AI authoring & atomic proposal apply, hierarchical `sva-macro` workflows & 41 skills, parametric primitives/2D Booleans/nested components, crash-resilient checkpoints/shared libraries/MCP, security & scale hardening, blind AI website showcase.
- **Stage 26:** AI Assistant `▶ Apply & Run` UX (on `main`) + native cross-platform `slideshow.build` (42nd skill), persisted run logs, and Hazelnut Win11/Linux parity (`stage26-native-scripting`).
- **Stage 27:** Remote AI discovery, OpenAPI 3.1, embedded `svg-animator` Agent Skill, streaming/temp-TTL/named-destination export, authenticated HTTP MCP, and `sva-remote` client (`stage27-remote-ai-integration`).
- **Stage 28:** Permanent repository-local AI recovery knowledge base & automated Go validator (`stage28-ai-recovery-kb`).
- **Stage 29:** Comprehensive autonomous engineering audit, security hardening (`access_policy` middleware, XML-token SVG/HTML sanitizer, rate limits, MCP/export auth tightening), SQLite/workspace/slideshow reliability fixes, Job H independent review, and documentation reconciliation (`stage29-engineering-audit`).
- **Stage 30:** Cumulative Stages 26–30 consolidation, cross-stage integration & LAN/proxy access-policy hardening (`INT-001`–`INT-010`, `RB-1` `TokenManager` hot-reload, `RB-2` rollback fix), 12/12 Hazelnut Win11 native scripting, 5-phase real Kiwiberry DB snapshot upgrade/rollback rehearsal, unreleased `release/stage30-rc/` candidate, and executable Kiwiberry rollout package (`stage30-release-readiness`).
- **Stage 30.5–31E:** Service config unification (`SVG_ANIMATOR_CONFIG`, `-print-config`, BookStack Book `478` User Guide), Stage 31B/31C `main` merge (`803b760`) & Kiwiberry rollout (`29b8778`), and Stage 31D–31E built-in AI Assistant `Apply & Run` `lite.create`/node fixes deployed to Kiwiberry (`803a45d`).
- **Stage 32:** Reverse-proxy compatibility & browser Studio authentication (`trusted_proxies`, canonical `external_origins`, PBKDF2-SHA256 `studio_users.json` + CSRF, preserving Raisin `echo4svg.seaoffate.net` & `e3animator.seaoffate.net`), merged to `main` (`9f01ee5`) and operationally verified on Kiwiberry.
- **Stages 33–33B (Applet Foundation & Deployment Phase Closed):** Implemented in-process Compiled Go Applet foundation (`pkg/engine/applets/`, `cpu-server-status` v1.0.0, `Scene.RunAtomic`, Revision-insensitive `HistoryManager.Record`, `applet.invoke` 43rd skill, 22 MCP tools, `/api/agent/v1/applets*`, CLI `-applet-list`/`-applet-invoke`), verified in Chrome 155 & Windows 11, merged into `main` (`97a3dce`), and deployed to Kiwiberry (`:8088`) and persistent Hazelnut Windows 11 (`C:\SVGAnimator\`).
- **Stages 34–34A (Visual Applet Studio Merged & Deployed):** Implemented Visual Applet Studio (`#appletStudioModal`, `internal/web/static/js/applet-studio.js`, `#fctx-appletBanner`), non-mutating Go `Applet.Preview` (`POST /api/agent/v1/applets/{id}/preview`), `network-link-status` & `server-rack-status` applets, dynamic rack slot expansion (`Scene.AddGroupMembers`), and built-in AI `applet.invoke`. Merged into `main` via `--no-ff` (`de0098b` / WASM `6b59ef0` / doc sync `513fb7f`), deployed to Kiwiberry (`192.168.100.40:8088`, PID `2117217`, Raisin HTTPS `echo4svg.seaoffate.net` & `e3animator.seaoffate.net` intact) and persistent Hazelnut Windows 11 (`C:\SVGAnimator\`, PID `1420`, stripped `PATH` & `Stop`/`Start` verified), passed real Chrome GUI acceptance on both platforms + Quince Ollama/REST/MCP/workflow/HTTPS checks + independent deployment review (`5f3850c8`), and synced BookStack Pages `646` & `648`.
- **Stage 35 (Comprehensive Platform Audit & Stabilisation — Merged in `7a17cd8`, Deployed in Stage 35E & Released in `v1.4.1`):** Remediated 49 platform-wide findings across Go scene/applet deep-copy & float safety, Chrome 155 small-viewport multi-frame exports & exact odd dimensions (`TODO-RAST-001`), 5-variant `gauge-lite` & `CompileSVG`/`SVGWidget` parity (`UI-001`), non-overlapping compact-canvas floating inspector (`UI-002`), canonical XML/HTML5-aligned SVG sanitization & Studio auth anti-enumeration/revocation (`REV-B-01..05`), Windows UTF-8 BOM config/workflow support (`WIN-01`), zero-DOM `engine-bridge.js` (`TODO-ARCH-001`), `#aiServerPolicySummaryCard` (`TODO-S27-005`), and Windows `-export-skill-bundle` + `bin\sva-remote.exe` packaging (`TODO-S27-004`). Verified across 18/18 Go, 16/16 `-race`, 133/133 Node scenarios, isolated Linux & Windows 11 Chrome E2E (`:18095`), and 4 independent domain reviewers (`docs/audits/stage35/`).
- **Stage 35B (Self-Hosted Distribution, Linux Service Installation & Desktop Packaging — Candidate Verified on `stage35b-self-hosted-distribution`, `df2f5a2`):** Delivered hardened Linux `systemd` packaging (bare-metal + automatic LXC container-compat), non-root Linux Desktop XDG packaging, Windows Inno Setup 6 `.exe` + portable ZIP, unified runtime (`-init-config`, `CACHE_DIRECTORY`/`data_dir/cache`, busy-port fallback, built-in `-smoke-test`), `scripts/verify-distribution.sh`, multi-OS `.github/workflows/build-distributions.yml`, clean public deployment guides, BookStack Book `478` hygiene, and 2/2 `APPROVED` independent reviews (`docs/distribution/stage35b-distribution-engineering-report.md`).
- **Stage 35C Part 1 (Complete Installation Manual & Documentation-Driven Installation Acceptance — Complete on `stage35c-installation-documentation`, `66f5228`):** Authored the complete 12-document self-hosted installation manual under `docs/installation/`, bundled it into all Linux `.tar.gz`/`.deb` and Windows `.exe`/`.zip` distribution packages, added automated Go documentation/CLI/schema/manifest verification (`internal/recoverycheck/installation_docs_test.go`, `TestStage35C_InstallationManualJSONExamplesParseStrictly`), executed fresh documentation-driven installation/upgrade/uninstall tests across all four routes, verified GitHub Actions Runs `52359201332` & `52361884789` (`success`), synced BookStack Book `478` & Book `353`, and passed independent review (`APPROVED`).
- **Stage 35C Part 2 & Stage 35D (Final `main` Integration & Self-Hosted Distribution Readiness — `v1.4.0-rc3`, `main` `--no-ff` Merge `7a17cd8`, Build `167c42f`):** Integrated audited Stage 35 code (`64fb976`), Stage 35B distribution engineering (`df2f5a2`), and Stage 35C installation manual (`66f5228` / `5f47e8b`) into `main` via `--no-ff` (`7a17cd8`), fixed Debian pre-release `~rc` version sorting (`1.4.0~rc3 < 1.4.0`), `.deb` `postinst` `0640` config mode, and PowerShell `go build` exit checks (`167c42f`), verified bit-for-bit cross-runner WASM (`12520936...`) & Agent Skill ZIP (`7d6628ac...`) parity on `main` CI Runs `52457584373` & `52457584390` (`success`), verified Linux `systemd`/`.deb`/Desktop+Chrome 155 + physical Windows 11 Pro Inno Setup 6 & Portable ZIP + 19/19 Go + 13/13 `-race` + 133/133 Node, and published `docs/distribution/RELEASE-CANDIDATE-MANIFEST-v1.4.0-rc3.{md,json}`.
- **Stage 35E (Controlled Kiwiberry & Hazelnut Upgrade & Live Dual-Platform Verification — `v1.4.0-rc3`, Build `167c42f`; Owner Accepted):** Upgraded both managed installations (Kiwiberry `192.168.100.40:8088` PID `2352304` and persistent Hazelnut Windows 11 `C:\SVGAnimator\` PID `324`) from Stage 34A (`6b59ef0`) to verified Run `52457584373` `v1.4.0-rc3` (`167c42f`) binaries without creating new backups (relying on existing VM snapshots), preserving `18/18` Kiwiberry & `4/4` Hazelnut historical projects and verifying live Chrome Studio rendering, all 3 applets, native workflows, `120×25` PNG/APNG/WebP & `240×64` MP4 exports, auth/AI retention, restart persistence, and bit-for-bit cross-OS WASM/Skill/workflow/applet SVG parity.
- **Stage 35F Recovery & Addendum (`v1.4.1` Public Release on GitHub & Gitea — Tag `v1.4.1` at `2d95af9`):** Recovered cleanly from the empty immutable GitHub `v1.4.0` release (`id=503426563`, tag `34809bf`, preserved untouched) by cutting annotated tag `v1.4.1` (`2d95af9`), passing multi-OS CI Runs `52693209323` & `52693209386` (`success`) with 3-runner bit-for-bit WASM (`12520936...`) & Agent Skill ZIP (`e0be0b49...`) parity, completing fresh Linux AMD64 & physical Windows 11 Pro package verification, updating BookStack Book `478` (32 pages, 9 screenshots, `0` leaks) and exporting two verified PDF release assets (`SVG-Animator-Studio-v1.4.1-User-Guide.pdf` 93p, `SVG-Animator-Studio-v1.4.1-Installation-and-Administration.pdf` 33p), publishing all 17 verified assets via the mandatory draft-first procedure on GitHub (`id=503519615`, `immutable=True`, `latest`) and Gitea (`id=16`), and verifying 17/17 unauthenticated GitHub & 17/17 Gitea downloads byte-for-byte against `SHA256SUMS.txt` (`docs/distribution/RELEASE-MANIFEST-v1.4.1.{md,json}`). **Permanent Rule:** Because GitHub Immutable Releases is enabled, all future releases MUST be created with `draft: true`, have every asset uploaded and verified first, and only then be published (`PATCH draft: false`).
