# Hierarchical Scripting & Workflows (`sva-macro`)

- **Purpose:** Declarative YAML/JSON master & child script engine (`sva-macro` v1.0.0) with 42 built-in visual-generation skills, DAG planning, versioned SQLite history, crash checkpoints, selective regeneration, and authenticated REST/MCP/CLI execution.
- **Status:** `VERIFIED` (Stage 22–25 on `main`; Stage 26 42nd skill `slideshow.build` & run logs on `stage26-native-scripting`+; Stage 27 HTTP MCP on `stage27-remote-ai-integration`).
- **Ownership:** `pkg/engine/workflow/` (schema, catalogue, DAG validator) and `internal/workflow/` (executor, workspace, SQLite store, checkpoints, impact planner, auth, MCP).
- **Entrypoints:** `internal/workflow/executor.go` (`ExecuteWorkspace`), `internal/workflow/rerun.go` (`ReviseAndRerun`), `internal/workflow/mcp.go` (`ServeStdio`, `HandleJSONRPCBytes`), `internal/web/workflow_handlers.go`, `cmd/svg-animator/workflow_cli.go`.
- **Primary source files:** `pkg/engine/workflow/schema.go`, `pkg/engine/workflow/catalogue.go`, `pkg/engine/workflow/validate.go`, `pkg/engine/workflow/graph.go`, `internal/workflow/executor.go`, `internal/workflow/workspace.go`, `internal/workflow/store.go`, `internal/workflow/checkpoints.go`, `internal/workflow/impact.go`, `internal/workflow/batch_update.go`, `internal/workflow/auth.go`, `internal/workflow/mcp.go`.
- **Important types/interfaces:** `enginewf.MasterScript`, `enginewf.ChildScript`, `enginewf.SkillSpec`, `enginewf.PermissionScope`, `workflow.Workspace`, `workflow.Store`, `workflow.ExecuteOptions`, `workflow.ExecuteResult`, `workflow.MCPServer`.
- **Inputs:** Workspace `master.yaml`/`master.json`, `scripts/*.yaml`, `assets/`, `ExecuteOptions` (`Scope`, `Approved`, `SupersedeApproved`, `ParamOverrides`).
- **Outputs:** Versioned files under `outputs/<subproject>/<stage>/<task>/v<N>/`, `outputs/output-manifest.json`, `history/run-<id>.log`, `outputs/last-run.log`, SQLite history & checkpoints.
- **State/persistence:** Per-workspace `<workspace>/workflow.db` + `history/` snapshots + `workflow_tokens.json` (`0600`).
- **Dependencies:** `pkg/engine/scene`, `gopkg.in/yaml.v3`, `modernc.org/sqlite`.
- **Called by:** `cmd/svg-animator` CLI (`-workflow-*`), `internal/web/workflow_handlers.go`, `internal/web/agent_api.go` (`POST /api/agent/v1/mcp`), Studio Workflow tab (`js/workflow-studio.js`).
- **Calls:** `pkg/engine/scene`, `pkg/engine/sva`, `internal/workflow/slideshow.go`, `internal/workflow/dtpack_export.go`.
- **Failure modes:** Unapproved run when `approvalRequired: true`, stale/superseded approved artifact without `supersedeApproved: true`, unknown task parameter, path traversal rejected by `ResolveSandboxedSubpath`.
- **Security boundaries:** No arbitrary OS shell commands in macro schema; strict workspace slug & subpath sandboxing (blocking `workflow.db*`, `outputs/`, `history/`, `checkpoints/`, `components/` from unsafe writes); per-directory locking (`lockCanonicalDir`); Bearer token with 6 scopes (`discover`, `validate`, `modify`, `execute`, `restore`, `artifact`); IP-first/opaque-token-ID rate limiter (`600 req/min`, bounded buckets).
- **Tests:** `go test -count=1 ./pkg/engine/workflow/... ./internal/workflow/...`, `go test -race ./internal/workflow/...`, `internal/web/stage24_workflow_api_test.go`, `internal/web/stage25_security_api_test.go`.
- **Known limitations:** Remote execution on Kiwiberry requires a provisioned Bearer token; 42nd skill (`slideshow.build`) is not yet deployed on Kiwiberry (`70aad1b` has 41 skills).
- **Change impact:** Adding/modifying any skill in `pkg/engine/workflow/catalogue.go` MUST update `skills/svg-animator/`, `internal/web/stage24_workflow_api_test.go` skill count, and pass `go test ./skills/... ./internal/web/... ./internal/recoverycheck/...`.
- **Related documents:** [../databases/workflow-sqlite.md](../databases/workflow-sqlite.md), [../interfaces/mcp-and-agent-skill.md](../interfaces/mcp-and-agent-skill.md), [media-slideshows.md](./media-slideshows.md).
