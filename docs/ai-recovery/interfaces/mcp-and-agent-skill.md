# MCP Server & Portable External Agent Skill Contract

## 1. Authoritative MCP Server (`internal/workflow/mcp.go`)

One Go implementation (`MCPServer`) backs **both** transports:
- **Stdio Transport:** `svg-animator -workflow-mcp -workflow-root <dir>` (`ServeStdio`).
- **HTTP JSON-RPC 2.0 Transport:** `POST /api/agent/v1/mcp` (`HandleJSONRPCBytes` + `ParseMCPCallMetadata` in `internal/web/agent_api.go`).

### All 22 MCP Tools, Resources & HTTP Bearer Scope Mapping (6 Scopes — Stage 29 Hardened + Stage 33 Applets)

| Required Scope (`enginewf.PermissionScope`) | MCP Tools / Resources |
|---|---|
| `workflow:discover` | `workflow_discover_capabilities`, `workflow_list_skills`, `workflow_get_schemas`, `workflow_list_projects`, `workflow_get_history`, `workflow_compare_versions`, `workflow_list_libraries`, `applet_list`, `applet_get` |
| `workflow:validate` | `workflow_validate_project`, `workflow_plan_project`, `workflow_plan_impact` |
| `workflow:modify` | `workflow_init_project`, `workflow_batch_update_scripts`, `workflow_publish_library_component` |
| `workflow:execute` | `workflow_execute_project`, `workflow_rerun_target`, `workflow_recover_runs`, `workflow_resume_run`, `applet_invoke` |
| `workflow:restore` | `workflow_restore_version` (tightened in Stage 29 from `workflow:execute`) |
| `workflow:artifacts:read` | `workflow_read_artifact`, `resources/read` for workspace artifacts (blocks `workflow.db*`, enforces 2 MiB size cap) |

## 2. Portable External Agent Skill (`skills/svg-animator/`)

- **Canonical Source:** `skills/svg-animator/` (`SKILL.md`, `manifest.json`, 10 `references/*.md`, 5 `examples/`, `skills/svg-animator/scripts/README.md`).
- **Go Embedding:** `skills/embed.go` (`//go:embed all:svg-animator`) compiles into `cmd/svg-animator` and serves a deterministic fixed-timestamp ZIP at `GET /api/agent/v1/skill/bundle.zip`.
- **Target Installation Paths:**
  - Antigravity global: `~/.gemini/config/skills/svg-animator/`
  - Antigravity workspace: `.agents/skills/svg-animator/`
  - Claude Code: `~/.claude/skills/svg-animator/`
  - Gemini CLI: `~/.gemini/skills/svg-animator/`
- **Automated Parity Gate (`skills/skill_test.go` + `internal/web/stage27_remote_ai_test.go`):** Validates YAML frontmatter, deterministic SHA-256, zero broken links, all 5 YAML example recipes against `pkg/engine/workflow`, and 22/22 MCP tools documented in `references/api.md`.
- **Strict Separation:** `docs/ai-recovery/` is internal developer documentation and is **never** embedded inside `skills/embed.go` or served by `/api/agent/v1/skill/bundle.zip`.
