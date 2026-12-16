# SVG Animator Studio — Interfaces Overview

Authoritative map of all external and internal interfaces. Never duplicate large JSON Schemas here—query the live discovery/OpenAPI endpoints or read the authoritative Go struct definitions directly.

## Interface Surface Summary

| Surface | Transport | Auth Boundary | Authoritative Source | Detailed Reference |
|---|---|---|---|---|
| **Agent Discovery & Skill Distribution** (`/api/agent/v1/{discovery,openapi.json,skill/*,storage/status}`) | HTTP REST (`GET`) | Public read-only | `internal/web/agent_api.go`, `skills/embed.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **Remote Render & Output Delivery** (`POST /api/agent/v1/export`, `GET /api/agent/v1/temp/{id}`) | HTTP REST | Same-origin; Bearer (`workflow:artifact`) for workflow files | `internal/web/agent_api.go`, `internal/web/output_storage.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **Studio Projects, Components & Legacy Export** (`/api/projects*`, `/api/components*`, `/api/export*`, `/api/system/*`) | HTTP REST | Read public; writes `checkSameOrigin` (see security note) | `internal/web/server.go`, `internal/web/components_api.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **In-App AI Assistant** (`/api/ai/*`) | HTTP REST | `checkSameOrigin`; remote LLM requires explicit consent | `internal/web/ai_handlers.go`, `internal/ai/` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **Workflow Engine API** (`/api/workflow/v1/*`) | HTTP REST | Discovery public; projects/runs/libraries require **Bearer token** (or loopback GUI) | `internal/web/workflow_handlers.go` | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **MCP Server (19 Tools)** | Stdio (`-workflow-mcp`) & HTTP (`POST /api/agent/v1/mcp`) | Stdio local; HTTP requires **Bearer token** with per-tool scope | `internal/workflow/mcp.go`, `internal/web/agent_api.go` | [interfaces/mcp-and-agent-skill.md](./interfaces/mcp-and-agent-skill.md) |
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
