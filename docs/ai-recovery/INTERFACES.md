# SVG Animator Studio — Interfaces Overview

Authoritative map of all external and internal interfaces. Never duplicate large JSON Schemas here—query the live discovery/OpenAPI endpoints or read the authoritative Go struct definitions directly.

## Interface Surface Summary

| Surface | Transport | Auth Boundary | Authoritative Source | Detailed Reference |
|---|---|---|---|---|
| **Agent Discovery & Skill Distribution** (`/api/agent/v1/{discovery,openapi.json,skill/*,storage/status,applets*}`) | HTTP REST (`GET`/`POST`) | Public read-only (`GET`); `POST /applets/{id}/{validate,preview,invoke}` gated by trailing-slash-normalized `access_policy` (`ScopeValidate`/`ScopeExecute`) + `checkSameOrigin` | `internal/web/agent_api.go`, `pkg/engine/applets/`, `skills/embed.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **Remote Render & Output Delivery** (`POST /api/agent/v1/export`, `GET /api/agent/v1/temp/{id}`) | HTTP REST | Same-origin + IP rate-limited; Bearer (`workflow:artifact`) required for workflow artifacts AND `delivery: "destination"` (with extension matching); enforced under `access_policy: "authenticated"` | `internal/web/agent_api.go`, `internal/web/output_storage.go`, `internal/web/access_policy.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **Studio Projects, Components & Legacy Export** (`/api/projects*`, `/api/components*`, `/api/export*`, `/api/system/*`, `/api/auth/*`) | HTTP REST | `checkSameOrigin` (proxy host/HTTPS-scheme aware) on mutations; `wrapAccessPolicyWithAuth` (`authenticated` default, `localhost_only`, `cidr_allowlist` blocking proxy LAN/loopback inheritance while permitting public discovery/assets, or `public_unauthenticated`); PBKDF2-SHA256 browser Studio sessions (`/api/auth/login` + `HttpOnly` cookie + `X-CSRF-Token`) & optional `trusted_proxy_auth` behind `trusted_proxies`; `Cache-Control: no-store` & `X-Accel-Buffering: no` | `internal/web/server.go`, `internal/web/components_api.go`, `internal/web/access_policy.go`, `internal/web/proxy_trust.go`, `internal/web/studio_auth.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **In-App AI Assistant** (`/api/ai/*`) | HTTP REST | `checkSameOrigin` + rate-limited + `access_policy` (`POST /api/ai/config` requires Bearer `workflow:modify` or loopback under `cidr_allowlist` unless `allow_lan_ai_config: true`); remote LLM requires explicit consent; stored API key auto-cleared on endpoint host change; SSRF/redirect blocked | `internal/web/ai_handlers.go`, `internal/ai/` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **Workflow Engine API** (`/api/workflow/v1/*`) | HTTP REST | Public discovery (`/capabilities`, `/schemas`, `/skills`, `/skills/{id}`, `/examples`); `/validate` (remote), projects/runs/libraries require **Bearer token** (`TokenManager` hot-reloads `workflow_tokens.json` on disk change) or direct non-proxied loopback Studio GUI; IP-first rate-limited | `internal/web/workflow_handlers.go`, `internal/workflow/auth.go`, `internal/web/rate_limit.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **MCP Server (22 Tools + Resources)** | Stdio (`-workflow-mcp`) & HTTP (`POST /api/agent/v1/mcp`) | Stdio local; HTTP requires **Bearer token** with per-tool & per-resource scope (`resources/read` artifacts → `workflow:artifact`, `workflow_restore_version` → `workflow:restore`, `applet_invoke` → `workflow:execute`, `workflow.db*` blocked, 2 MiB cap) | `internal/workflow/mcp.go`, `internal/web/agent_api.go` | [interfaces/mcp-and-agent-skill.md](./interfaces/mcp-and-agent-skill.md) |
| **Portable External Agent Skill** (`svg-animator`) | Embedded ZIP (`GET /api/agent/v1/skill/bundle.zip`) | Public read-only (zero code execution) | `skills/svg-animator/`, `skills/embed.go` | [interfaces/mcp-and-agent-skill.md](./interfaces/mcp-and-agent-skill.md) |
| **Primary Binary CLI** (`svg-animator` / `svg-animator-console.exe`) | Local OS CLI | Local user / filesystem | `cmd/svg-animator/main.go`, `cmd/svg-animator/workflow_cli.go` | [interfaces/cli-and-wasm.md](./interfaces/cli-and-wasm.md) |
| **Standalone Remote Client** (`sva-remote`) | Local OS CLI → HTTP | Configurable `--url` + `SVA_REMOTE_TOKEN` / `--token-file` | `cmd/sva-remote/main.go` | [interfaces/cli-and-wasm.md](./interfaces/cli-and-wasm.md) |
| **Browser/WASM Bridge** (`protocol 1.0.0`) | In-browser `syscall/js` | Same-tab in-memory | `cmd/wasm/main.go`, `pkg/engine/protocol/`, `internal/web/static/js/engine-bridge.js` | [interfaces/cli-and-wasm.md](./interfaces/cli-and-wasm.md) |
| **Digital Twin Exchange** | `.dtpack` ZIP / DT-safe SVG | File / Bearer on `POST .../dt-export` | `pkg/engine/scene/dt_compat.go`, `internal/workflow/dtpack_export.go` | [applications/digital-twin-integration.md](./applications/digital-twin-integration.md) |

## Sub-Documents

- [interfaces/INDEX.md](./interfaces/INDEX.md)
- [interfaces/rest-api.md](./interfaces/rest-api.md)
- [interfaces/mcp-and-agent-skill.md](./interfaces/mcp-and-agent-skill.md)
- [interfaces/cli-and-wasm.md](./interfaces/cli-and-wasm.md)
