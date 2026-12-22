# SVG Animator Studio — Future Plans & Unauthorised Proposals

This document records long-term requirements and architectural ideas. **Presence here does NOT authorise implementation.** Every item is explicitly classified.

## Status Taxonomy

- `AGREED REQUIREMENT` — Owner-endorsed architectural requirement for a future stage.
- `APPROVED STAGE` — Explicitly authorised for active implementation (none pending beyond current stage).
- `PROPOSED` — Concrete technical design awaiting owner approval.
- `EXPLORATORY` — Early-stage concept requiring design & approval before work.
- `DEFERRED` — Intentionally postponed to preserve stability or phase boundaries.

## 1. Custom Parameter-Driven Compiled Go Applets

| Item | Classification | Notes / Extension Point |
|---|---|---|
| Custom compiled Go applets (`pkg/engine/applets/`, `cpu-server-status` reference applet) | `IMPLEMENTED (Stage 33 branch stage33-compiled-go-applets)` | Registered compiled-in Go registry backing WASM (`Applet.*`), `applet.invoke` skill, REST `/api/agent/v1/applets*`, MCP `applet_{list,get,invoke}`, and CLI (`-applet-list`, `-applet-invoke`) |
| Self-describing applet catalogue & automatic AI discovery | `IMPLEMENTED (Stage 33 branch stage33-compiled-go-applets)` | `/api/agent/v1/discovery` publishes `applets.supported: true`, `installed[]`, parameter constraints, outputs, and metric bindings dynamically |
| Script / GUI / REST / MCP invocation parity for applets | `IMPLEMENTED (Stage 33 branch stage33-compiled-go-applets)` | Single Go `pkg/engine/applets` registry backing WASM/JS bridge, `sva-macro`, REST, MCP, and CLI |
| Generated Studio parameter forms for installed applets | `PROPOSED` | Dynamic Studio UI modal form auto-generated from `AppletManifest.Parameters` |
| Additional domain applets & live DT telemetry ingestion | `PROPOSED` | Rack/cluster/storage applets & optional live telemetry subscriber feeding `MetricBindingSpec` |
| Applet provenance, content hashing & versioned outputs | `PROPOSED` | Integrate compiled applet outputs more deeply with Stage 24 shared library provenance |

## 2. Bespoke Go/SVG WebGUI Construction & Responsive Graphics

| Item | Classification | Notes |
|---|---|---|
| Bespoke Go/SVG WebGUI builder workflows | `EXPLORATORY` | Distinct from rejected generic template-driven website builder (see [DECISIONS.md](./DECISIONS.md)) |
| Responsive graphical composition (multi-breakpoint layout rules, not naive scaling) | `PROPOSED` | Acknowledges that complex SVG dashboards cannot adapt to phones via simple uniform scaling |

## 3. Remote & Cloud AI Integration / Access Hardening

| Item | Classification | Notes |
|---|---|---|
| Enforce `access_policy` middleware (`authenticated` default, `localhost_only`, `cidr_allowlist`, `public_unauthenticated`) on SQLite project/component writes and `/api/ai/*` | `IMPLEMENTED (Stage 29, awaiting merge)` | Implemented in `internal/web/access_policy.go` on `stage29-engineering-audit` (`TODO-SEC-001` resolved); configure `access_policy` explicitly before upgrading Kiwiberry |
| Public internet / Cloudflare / Raisin reverse-proxy authentication & hosted-chat integration | `DEFERRED` | Explicitly out of scope for Stages 27–28; requires dedicated security design and owner approval |
| Studio GUI Settings panel for `output_storage` (temp dir/TTL/quota, named destinations) & `access_policy` | `PROPOSED` | Currently configured via `config.json` and readable at `/api/agent/v1/storage/status` |

## 4. Platform & Maintenance Improvements

| Item | Classification | Notes |
|---|---|---|
| macOS native build, signing, and physical runtime verification | `DEFERRED` | No macOS test machine currently available; macOS remains explicitly unverified |
| Release packaging automation bundling `sva-remote` binaries + `svg-animator-skill-<ver>.zip` alongside Studio installers | `PROPOSED` | Aligns with `AGENTS.md` §21 release checklist |
| Formal `v1.4.0` release tag & GitHub/Gitea publication | `DEFERRED` | Awaiting owner merge and release approval |
