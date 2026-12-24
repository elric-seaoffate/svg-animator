# REST API, OpenAPI & MCP over HTTP Reference

All endpoints are served by the single authoritative Go engine in SVG Animator Studio.
Fetch the live machine-readable OpenAPI 3.1 document at `GET /api/agent/v1/openapi.json`.

## 1. Agent Discovery, Skill Bundle & Storage Endpoints

| Method & Path | Auth | Purpose |
|---|---|---|
| `GET /api/agent/v1/discovery` | Public | Live version, build info, capability matrix, skill URL/SHA-256, output storage config, MCP HTTP/stdio metadata, and applet extension point |
| `GET /api/agent/v1/openapi.json` | Public | Machine-readable OpenAPI 3.1.0 specification |
| `GET /api/agent/v1/skill/manifest.json` | Public | Skill metadata, compatible engine versions, and SHA-256 |
| `GET /api/agent/v1/skill/bundle.zip` | Public | Deterministic portable `svg-animator` skill archive (`X-Content-SHA256`) |
| `GET /api/agent/v1/storage/status` | Public | Read-only temp storage limits/usage and configured named destination keys (never exposes host paths) |
| `POST /api/agent/v1/export` | Same-origin / Bearer (`workflow:artifacts:read` required for workflow sources and `delivery: "destination"`; enforced under `access_policy: "authenticated"`) | Render & deliver `svg`, `png`, `webp`, `apng`, `mp4`, `sva`, `html`, `widget-package`, or `dtpack` via `stream`, `temp`, or `destination` |
| `GET /api/agent/v1/temp/{id}` | Bearer `workflow:artifacts:read` under `authenticated` policy; public within `cidr_allowlist` / `public_unauthenticated` (unguessable 128-bit ID) | Download unexpired temporary artifact (`X-Artifact-SHA256`, `X-Artifact-Expires-At`) |
| `POST /api/agent/v1/mcp` | Bearer token (per-tool & per-resource scope) | JSON-RPC 2.0 Model Context Protocol over HTTP backed directly by `internal/workflow/mcp.go` |
| `GET /api/agent/v1/applets` | Public | List installed compiled Go applets and parameter/output/metric schemas |
| `GET /api/agent/v1/applets/{id}` | Public | Inspect manifest schema for one compiled Go applet |
| `POST /api/agent/v1/applets/{id}/validate` | Same-origin + Bearer `workflow:validate` (or Studio session) | Statelessly validate and normalize compiled Go applet parameters |
| `POST /api/agent/v1/applets/{id}/preview` | Same-origin + Bearer `workflow:validate` (or Studio session) | Render an isolated, non-mutating Go SVG preview and placement bounds check |
| `POST /api/agent/v1/applets/{id}/invoke` | Same-origin + Bearer `workflow:execute` (or Studio session) | Create or update an applet-managed component in a Go Scene and return outputs, snapshot, DT telemetry manifest, and compiled SVG |

## 2. System, SQLite Project Library & Component Library Endpoints

> **Access Policy & Reverse-Proxy Note:** Under the default `access_policy.mode: "authenticated"`, non-loopback calls to `/api/projects*`, `/api/components*`, and `/api/export*` require either a Bearer token (`workflow:discover` for reads, `workflow:modify` for writes, `workflow:artifacts:read` for exports) or an authenticated browser Studio session (`/api/auth/login`, protected by `HttpOnly` cookie + `X-CSRF-Token`, or verified `trusted_proxy_auth` behind `trusted_proxies`). Under `cidr_allowlist`, direct non-proxied LAN peers in `allowed_cidrs` can use Studio editing without credentials, while proxied requests (via `trusted_proxies` or carrying `X-Forwarded-For`/`X-Real-IP`/`Forwarded`) **never** inherit LAN CIDR or loopback trust and must present Bearer auth (agents) or a browser session (Studio UI). Public discovery, OpenAPI, skill ZIP, and static assets remain reachable (`200 OK`) behind proxies. Streamed/temp downloads emit `Cache-Control: no-store` and `X-Accel-Buffering: no`.

| Method & Path | Purpose |
|---|---|
| `GET /api/system/health` | Liveness, app version, mode, PID |
| `GET /api/system/diagnostics` | FFmpeg & Chrome/Edge availability and media encoder readiness |
| `GET /api/system/notices` | Third-party licensing notices |
| `GET /api/auth/session` | Inspect browser Studio session status, `loginRequired`, and active CSRF token metadata |
| `POST /api/auth/login` | Sign in as a provisioned Studio user (`-studio-user-create`) and receive `HttpOnly`/`SameSite=Lax` cookie + `X-CSRF-Token` |
| `POST /api/auth/logout` | Sign out and revoke active browser Studio session (`X-CSRF-Token` required) |
| `GET /api/projects` | List saved SQLite Studio projects |
| `GET /api/projects/get?id=<N>` | Fetch full project record including `schemaJson` |
| `POST /api/projects/save` | Create or update a SQLite Studio project |
| `POST /api/projects/delete?id=<N>` | Delete a SQLite Studio project |
| `GET /api/projects/export-sva?id=<N>` | Download native `.sva` ZIP package for project `N` |
| `POST /api/projects/import-sva` | Import `.sva` package into Studio JSON |
| `GET /api/export/widget-package?id=<N>` | Download Stage 16C self-contained widget package ZIP (compiles authoritative Go SVG automatically) |
| `GET /api/components` | List reusable Studio component definitions |
| `GET /api/components/get?id=<id>` | Fetch component definition |
| `POST /api/components/save` | Save component definition |
| `GET /api/components/revisions?id=<id>` | List component revisions |

## 3. Workflow Engine Endpoints (`/api/workflow/v1/*`)

| Method & Path | Auth Scope | Purpose |
|---|---|---|
| `GET /api/workflow/v1/capabilities` | Public | Workflow engine version, 43 built-in skills, schema versions, MCP tool count |
| `GET /api/workflow/v1/schemas` | Public | JSON Schemas for `sva-macro` master & child scripts |
| `GET /api/workflow/v1/skills` | Public | Full parameter schemas, defaults, constraints, and examples for all 43 built-in skills |
| `GET /api/workflow/v1/skills/{skillId}` | Public | Detailed schema for one skill |
| `GET /api/workflow/v1/examples` | Public | Runnable master & child script examples |
| `POST /api/workflow/v1/validate` | `workflow:validate` (or direct loopback Studio GUI) | Stateless dry-run validation of master + child YAML/JSON |
| `GET /api/workflow/v1/projects` | `workflow:discover` | List sandboxed workflow workspaces |
| `POST /api/workflow/v1/projects` | `workflow:modify` | Create or update workflow workspace (`masterScript`, `childScripts`, `assets`) |
| `GET /api/workflow/v1/projects/{id}` | `workflow:discover` | Inspect workspace manifest, components, and active tasks |
| `POST /api/workflow/v1/projects/{id}/scripts` | `workflow:modify` | Write single script file inside workspace |
| `POST /api/workflow/v1/projects/{id}/scripts/batch` | `workflow:modify` | Atomic validate-before-swap multi-file script update |
| `POST /api/workflow/v1/projects/{id}/plan` | `workflow:validate` | Validate workspace and return topological DAG order |
| `POST /api/workflow/v1/projects/{id}/impact` | `workflow:validate` | Dry-run impact analysis before rerun |
| `POST /api/workflow/v1/projects/{id}/execute` | `workflow:execute` | Execute validated workflow (`scope`, `approved: true`, optional `async: true`) |
| `POST /api/workflow/v1/projects/{id}/rerun` | `workflow:execute` | Selective regeneration of a task, stage, subproject, or component family |
| `GET /api/workflow/v1/projects/{id}/history` | `workflow:artifacts:read` | Versioned task history, active versions, and output SHA-256 hashes |
| `GET /api/workflow/v1/projects/{id}/artifact?path=<rel>` | `workflow:artifacts:read` | Download generated artifact bytes from workspace |
| `POST /api/workflow/v1/projects/{id}/dt-export` | `workflow:execute` | Build Digital Twin `.dtpack` archive from workspace SVG |
| `GET /api/workflow/v1/runs/{runId}` | `workflow:discover` | Poll async or durable run status & checkpoints |
| `GET /api/workflow/v1/libraries` | `workflow:discover` | List shared versioned component & theme libraries |

## 4. Authenticated MCP over HTTP (`POST /api/agent/v1/mcp`)

Send standard JSON-RPC 2.0 MCP requests with `Authorization: Bearer <token>`:

```json
{"jsonrpc":"2.0","id":1,"method":"tools/list"}
```

All 22 MCP tools are shared with `-workflow-mcp` (stdio):
`workflow_discover_capabilities`, `workflow_list_skills`, `workflow_get_schemas`,
`workflow_list_projects`, `workflow_init_project`, `workflow_validate_project`,
`workflow_plan_project`, `workflow_execute_project`, `workflow_get_history`,
`workflow_rerun_target`, `workflow_compare_versions`, `workflow_restore_version`,
`workflow_plan_impact`, `workflow_recover_runs`, `workflow_resume_run`,
`workflow_batch_update_scripts`, `workflow_list_libraries`,
`workflow_publish_library_component`, `workflow_read_artifact`,
`applet_list`, `applet_get`, `applet_invoke`.

## 5. Browser/WASM-Only Capabilities (Not Remote REST)

Interactive canvas mouse drag/drop, marquee selection, visual Bézier handle
dragging, live browser timeline scrubber playback, and interactive Studio modals
run in the browser WASM adapter. External AIs achieve equivalent scene authoring
through the Go workflow engine, SQLite project JSON, and server-side export.
