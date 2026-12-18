# Stage 27 — Remote AI Capability Matrix (Pre-Implementation Audit vs Target State)

**Audited Baseline:** Kiwiberry (`192.168.100.40:8088`, `v1.4.0-rc2`, commit `70aad1b`) and Blackgrape repository (`stage26-native-scripting`, commit `887eabb`).

| Capability Area | Pre-Stage 27 Status on Kiwiberry (`70aad1b`) | Stage 27 Status (`stage27-remote-ai-integration`) | Auth / Notes |
|---|---|---|---|
| System health & media diagnostics (`/api/system/health`, `/api/system/diagnostics`, `/api/system/notices`) | **Already remotely usable** | **Already remotely usable** | Public read-only |
| Unified Agent Discovery (`/api/agent/v1/discovery`) & OpenAPI 3.1 (`/api/agent/v1/openapi.json`) | **Missing** | **Implemented (remotely usable)** | Public read-only; generated from live Go engine |
| Portable Agent Skill distribution (`/api/agent/v1/skill/manifest.json`, `/api/agent/v1/skill/bundle.zip`) | **Missing** | **Implemented (remotely usable)** | Public read-only; deterministic SHA-256 ZIP embedded in binary |
| SQLite Project CRUD (`/api/projects`, `/get`, `/save`, `/delete`, `/export-sva`, `/import-sva`) | **Already remotely usable** | **Already remotely usable** | Same-origin check only on writes (documented in Security Review!) |
| Reusable Component Library (`/api/components`, `/get`, `/save`, `/delete`, `/revisions`, `/usage`) | **Already remotely usable** | **Already remotely usable** | Same-origin check only on writes (documented in Security Review!) |
| Server-side Project SVG compilation & Widget Package (`GET /api/export/widget-package?id=N`) | **Defect (0-byte SVG on GET)** | **Fixed & remotely usable** | Now compiles authoritative `Scene.CompileSVG` when `rawSVG == ""` |
| Unified Remote Render & Export (`POST /api/agent/v1/export`: `svg`, `png`, `webp`, `apng`, `mp4`, `sva`, `html`, `widget-package`, `dtpack`) | **Missing** (`POST /api/export` required pre-rendered `svgMarkup` from browser WASM) | **Implemented (remotely usable)** | Direct HTTP streaming default; optional temp-TTL & admin named destinations |
| Temporary Artifact Storage with `tmpfs`/quota/TTL (`GET /api/agent/v1/temp/{id}`) | **Missing** | **Implemented (remotely usable)** | Strict `temp_max_bytes` ceiling, HTTP 507 on full, zero persistent disk fallback, separate scratch dir |
| Named Local/Shared Output Destinations | **Missing** | **Implemented (remotely usable)** | Admin-configured `output_storage.named_destinations`; sandboxed relative paths only |
| Workflow Engine Discovery (`/api/workflow/v1/capabilities`, `/schemas`, `/skills`, `/examples`) | **Already remotely usable** (41 skills on `70aad1b`, 42 incl. `slideshow.build` on `887eabb`) | **Remotely usable** (42 built-in skills incl. `slideshow.build`) | Public read-only discovery |
| Workflow Execution, History, Selective Rerun, Impact Planning, Checkpoints, Shared Libraries (`/api/workflow/v1/projects/*`, `/runs/*`, `/libraries/*`) | **Requires authentication** (HTTP 401 without Bearer token) | **Requires authentication** (Bearer token with scoped permissions) | Provision token via `-workflow-token-create` or loopback Studio GUI |
| MCP Server (`internal/workflow/mcp.go`, 19 tools) | **Local stdio only** (`-workflow-mcp`) | **Local stdio + Remote HTTP JSON-RPC 2.0 (`POST /api/agent/v1/mcp`)** | Requires Bearer token with per-tool scope enforcement |
| Browser Studio Interactive Canvas, WASM Bridge, Live Timeline Scrubbing, Drag/Drop, Undo Stack UI | **Available only locally or in WASM** | **Available only locally or in WASM** | Browser presentation adapter; remote AI uses REST/MCP/Go engine |
| AI Assistant Config & Proposal Endpoints (`/api/ai/config`, `/propose`, `/propose-presentation`) | **Remotely reachable** (same-origin check only) | **Remotely reachable + Security Risk Documented** | See Security Review for hardening recommendations prior to wider exposure |
| Custom Compiled Go Applets | **Missing** | **Extension point reserved only** (`/api/agent/v1/discovery` `applets` field) | Explicitly deferred to a future stage |
