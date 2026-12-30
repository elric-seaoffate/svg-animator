# SVG Animator Studio — Master Project Context & Continuity Snapshot (`2026-12-30`)

**Document Purpose:** Authoritative, dated cumulative project context for owners and future AI sessions resuming SVG Animator Studio after **v1.4.1 Public GA** and **Stage 36A Maintainability Audit**.

---

## 1. Current Repository & Release Baseline (`2026-12-30`)

| Item | Verified Value |
|---|---|
| **Repository** | `elric-seaoffate/svg-animator` (GitHub) / `blackgrape.seaoffate.net/nigel/svg-animator.git` (Gitea) |
| **Public GA Release** | **`v1.4.1`** (`2d95af9` tag, `main` HEAD `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af`) — 17/17 downloadable Linux AMD64 & Windows AMD64 assets + BookStack PDF guides verified on GitHub (`id=503519615`, `immutable=true`, `latest`) and Gitea (`id=16`). *(Note: `v1.4.0` tag `34809bf` remains preserved as an immutable empty GitHub release.)* |
| **Active Audit Branch** | `stage36a-maintainability-audit` (branched from `main` `c80dee4`; NOT merged into `main`) |
| **Toolchain & Versions** | Go `1.26.0`, Protocol `1.0.0`, SVA Format `1.0.0`, Project Schema `1.2.0`, Widget Runtime `1.2.1`, Macro Schema `1.0.0` (`43` skills, `22` MCP tools, `3` compiled Go applets) |
| **Live Managed Test Hosts (Untouched)** | **Kiwiberry** (`192.168.100.40:8088`, `PID 2352304`, `v1.4.0-rc3`, 18 projects preserved); **Hazelnut** (Windows 11 Pro `192.168.111.20`, `C:\SVGAnimator\`, `PID 324`, `v1.4.0-rc3`, 4 projects preserved). |
| **Documentation (BookStack)** | **Book `478`** (*SVG Animator User Guide* — updated for `v1.4.1`, exported as complete PDF & Installation/Admin PDF); **Book `353`** (*Engineering Log* — updated through Stage 35F Page `696` + Stage 36A audit page). |

---

## 2. Implemented Platform Capabilities (Stages 1–35F + Stage 36A Hardening)

- **Authoritative Go Engine (`pkg/engine/`) + Embedded WASM (`cmd/wasm/`):** Scene state, geometry, parametric primitives, 2D Booleans, clip/mask, nested components, layout anchors, themes, deterministic timeline evaluation, `.sva` self-contained archives, Stage 16C–16F widgets, and Digital Twin `0.5.0-rc1` `.dtpack` export.
- **Browser Studio (`internal/web/static/`):** Dual-rail Blender-inspired workspace, 37 ordered JS modules (now including `js/svg-widget.js`), Visual Applet Studio, Component/Widget Builder, Floating Context Editor, Presentation Storyboard & Presenter Mode, Still & Animated Export Studios, Workflow Studio, AI Assistant, and Stage 32 Reverse-Proxy/Studio Login Auth.
- **Compiled Go Applets (`pkg/engine/applets/`):** `cpu-server-status`, `network-link-status`, `server-rack-status` with non-mutating `Applet.Preview`, atomic `Scene.RunAtomic`, and DT metric bindings.
- **Declarative Workflows, Slideshows & Remote AI (`internal/workflow/`, `internal/web/agent_api.go`, `cmd/sva-remote/`, `skills/svg-animator/`):** 43 skills (including native Go `slideshow.build` with all 9 frame styles), durable per-task checkpoints, versioned task history, shared libraries, `/api/agent/v1/*`, OpenAPI 3.1, HTTP & stdio MCP (`22` tools), and portable `sva-remote` client.
- **Self-Hosted Distribution (`packaging/`, `scripts/`, `docs/installation/`):** Linux Server (`systemd` + LXC auto-compat + `.deb`), non-root Linux Desktop (XDG), Windows Inno Setup 6 `.exe` (with opt-in FFmpeg/browser consent & third-party licensing) & Portable ZIP, `-smoke-test`, and 12-document installation manual bundled inside every package.

---

## 3. Stage 36A Key Outcomes & Next Decisions for Owner

1. **Completed in Stage 36A:** Remediated `2` Critical (`S36-C01` `<style>` XSS, `S36-C02` Widget Export group blocker) and `26` High defects, added `11` new Go test files + `5` new Node scenarios (`138/138` PASS), achieved `0` cross-OS `go vet` errors and `0` `shellcheck` warnings, verified live isolated Linux Chrome 155 and Windows 11 Pro E2E, and produced the complete Future Roadmap (`docs/roadmap/`).
2. **Owner Decisions Pending:**
   - Whether to merge `stage36a-maintainability-audit` into `main` (and optionally publish `v1.4.2` maintenance release).
   - Whether to authorise **Stage 36B** (monolith decomposition & CI browser E2E) next per [`docs/roadmap/SVG-ANIMATOR-FEATURE-ROADMAP.md`](../../roadmap/SVG-ANIMATOR-FEATURE-ROADMAP.md).
   - Whether to authorise upgrading Kiwiberry and Hazelnut from `v1.4.0-rc3` to `v1.4.1+` and closing physical Elderberry `TODO-S27-002`.
