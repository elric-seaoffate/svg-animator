# 07 — External AI Integration: Auth REST API, Batch CLI & MCP Adapter (WS-5)

## Objective
Expose the single authoritative Go workflow engine to Antigrav, Claude, DT, and other authorised AI agents via an authenticated local REST API, full batch CLI, and tested MCP JSON-RPC 2.0 stdio adapter.

## Existing Implementation Reused
- `internal/web/workflow_handlers.go`, `internal/web/server.go` (`checkSameOrigin`), `cmd/svg-animator/workflow_cli.go`, `internal/workflow/`.

## Required Functionality
1. `internal/workflow/auth.go`: scoped Bearer token manager (`workflow_tokens.json` `0600`, SHA-256 hashes only) + sandboxed `AllowedWorkspacesRoot` + symlink guard.
2. Full `/api/workflow/v1/*` endpoints: discovery (`/capabilities`, `/schemas`, `/skills`, `/skills/{id}`, `/components`, `/examples`), workspace CRUD & asset upload (`/projects`, `/projects/{id}/assets`, `/scripts`), dry-run & async execution (`/validate`, `/plan`, `/execute`, `/runs/{runId}`, `/pause`, `/resume`, `/cancel`), history/rerun/diff/restore/artifacts (`/history`, `/rerun`, `/compare`, `/restore`, `/artifacts`, `/artifact`, `/dt-export`).
3. CLI flags: `-workflow-discover`, `-workflow-validate`, `-workflow-init`, `-workflow-run`, `-workflow-approve`, `-workflow-rerun`, `-workflow-target`, `-workflow-history`, `-workflow-compare`, `-workflow-restore`, `-workflow-dt-export`, `-workflow-token-create`, `-workflow-mcp -workflow-root <dir>`.
4. `internal/workflow/mcp.go`: JSON-RPC 2.0 stdio MCP server exposing 12 sandboxed tools routed through the exact Go executor & validator.

## Files Likely to Change
`internal/workflow/auth.go`, `mcp.go`, `mcp_test.go`, `internal/web/workflow_handlers.go`, `workflow_handlers_test.go`, `cmd/svg-animator/workflow_cli.go`, `main.go`, `docs/stage22-ai-integration-guide.md`.

## Constraints & Security Considerations
- Loopback-only default; `401` on missing/invalid external Bearer token; `403` on missing scope; approval gate enforced on execution/supersede; zero raw tokens in workspaces or logs (`SEC-01`, `SEC-03`, `SEC-06`, `SEC-07`).

## Tests & Completion Criteria
- `workflow_handlers_test.go` (auth 401/403, approval enforcement, full API lifecycle) and `mcp_test.go` (real stdio JSON-RPC initialize + `tools/list` + `tools/call` end-to-end).
- Dependencies: Requires WS-4; feeds WS-6.
