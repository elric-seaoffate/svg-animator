# SVG Animator Studio — Future Plans & Unauthorised Proposals

This document records long-term requirements and architectural ideas. **Presence here does NOT authorise implementation.** Every item is explicitly classified.

> **Authoritative Roadmap (2026-12-30):** See [`docs/roadmap/SVG-ANIMATOR-FEATURE-ROADMAP.md`](../roadmap/SVG-ANIMATOR-FEATURE-ROADMAP.md) (Programmes 1–6, Topics A–I, and Stage 36B recommendation), [`docs/roadmap/FEATURE-STATUS-REGISTER.md`](../roadmap/FEATURE-STATUS-REGISTER.md), and [`docs/roadmap/TECHNICAL-DEBT-REGISTER.md`](../roadmap/TECHNICAL-DEBT-REGISTER.md).

## Status Taxonomy

- `AGREED REQUIREMENT` — Owner-endorsed architectural requirement for a future stage.
- `APPROVED STAGE` — Explicitly authorised for active implementation (none pending beyond current stage).
- `PROPOSED` — Concrete technical design awaiting owner approval.
- `EXPLORATORY` — Early-stage concept requiring design & approval before work.
- `DEFERRED` — Intentionally postponed to preserve stability or phase boundaries.

## 1. Custom Parameter-Driven Compiled Go Applets

| Item | Classification | Notes / Extension Point |
|---|---|---|
| Custom compiled Go applets (`pkg/engine/applets/`, `cpu-server-status` reference applet) | `IMPLEMENTED (Merged main 97a3dce, Deployed Stage 33B)` | Registered compiled-in Go registry backing WASM (`Applet.*`), `applet.invoke` skill, REST `/api/agent/v1/applets*`, MCP `applet_{list,get,invoke}`, and CLI (`-applet-list`, `-applet-invoke`) |
| Self-describing applet catalogue & automatic AI discovery | `IMPLEMENTED (Merged main 97a3dce, Deployed Stage 33B)` | `/api/agent/v1/discovery` publishes `applets.supported: true`, `installed[]`, parameter constraints, outputs, and metric bindings dynamically |
| Script / GUI / REST / MCP invocation parity for applets | `IMPLEMENTED (Merged main 97a3dce, Deployed Stage 33B)` | Single Go `pkg/engine/applets` registry backing WASM/JS bridge, `sva-macro`, REST, MCP, and CLI |
| Generated Studio parameter forms for installed applets | `IMPLEMENTED (Merged main de0098b/6b59ef0, Deployed Stage 34A)` | Dynamic Visual Applet Studio modal (`#appletStudioModal`, `js/applet-studio.js`) auto-generated from `AppletManifest.Parameters` + isolated `Applet.Preview`; deployed & accepted on Kiwiberry & Hazelnut |
| Additional domain applets (`network-link-status`, `server-rack-status`) | `IMPLEMENTED (Merged main de0098b/6b59ef0, Deployed Stage 34A)` | Compiled Go `network-link-status` & `server-rack-status` registered in `DefaultRegistry()`; live DT telemetry subscribers remain `PROPOSED` |
| Applet provenance, content hashing & versioned outputs | `PROPOSED` | Integrate compiled applet outputs more deeply with Stage 24 shared library provenance |

## 2. Bespoke Go/SVG WebGUI Construction & Responsive Graphics

| Item | Classification | Notes |
|---|---|---|
| Bespoke Go/SVG WebGUI builder workflows | `EXPLORATORY` | Distinct from rejected generic template-driven website builder (see [DECISIONS.md](./DECISIONS.md)) |
| Responsive graphical composition (multi-breakpoint layout rules, not naive scaling) | `PROPOSED` | Acknowledges that complex SVG dashboards cannot adapt to phones via simple uniform scaling |

## 3. Remote & Cloud AI Integration / Access Hardening

| Item | Classification | Notes |
|---|---|---|
| Enforce `access_policy` middleware (`authenticated` default, `localhost_only`, `cidr_allowlist`, `public_unauthenticated`) on SQLite project/component writes and `/api/ai/*` | `IMPLEMENTED (Merged & Deployed Stages 31C–33B)` | Implemented in `internal/web/access_policy.go` and live on Kiwiberry (`cidr_allowlist` + `trusted_proxies`) |
| Public internet / Cloudflare / Raisin reverse-proxy authentication & hosted-chat integration | `DEFERRED` | Explicitly out of scope for Stages 27–28; requires dedicated security design and owner approval |
| Studio GUI Settings panel for `output_storage` (temp dir/TTL/quota, named destinations) & `access_policy` | `PROPOSED` | Currently configured via `config.json` and readable at `/api/agent/v1/storage/status` |

## 4. Platform & Maintenance Improvements

| Item | Classification | Notes |
|---|---|---|
| macOS native build, signing, and physical runtime verification | `DEFERRED` | No macOS test machine currently available; macOS remains explicitly unverified |
| Release packaging automation bundling `sva-remote` binaries + `svg-animator-skill-<ver>.zip` alongside Studio installers | `IMPLEMENTED (v1.4.1)` | Shipped in `v1.4.1` Linux & Windows release pipelines (`TODO-S27-004` DONE) |
| Formal `v1.4.x` public release tag & GitHub/Gitea publication | `IMPLEMENTED (v1.4.1)` | Publicly released as `v1.4.1` (`2d95af9`, GitHub `id=503519615` & Gitea `id=16`, 17/17 verified assets) |
| Stage 36B Structural Decomposition & CI Real-Browser E2E (`DEBT-01..14`) | `PROPOSED (Recommended Next Stage)` | Modularize top 9 god files + automate Chrome CDP E2E in CI (`docs/roadmap/SVG-ANIMATOR-FEATURE-ROADMAP.md` Programme 1) |
