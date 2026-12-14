# 01 — Skill, Schema & Library Discovery

External AI agents should **always discover live capabilities first** rather than hard-coding skill lists or parameter names.

## 1. REST Discovery Endpoints

| Endpoint | Scope | Returns |
|---|---|---|
| `GET /api/workflow/v1/capabilities` | Public (read-only) | Engine version, `skillCount` (41 built-in), `mcpAdapter` (`toolCount: 19`, `resourcesSupported: true`), runtime export capabilities (`svg`, `sva`, `html`, `dtpack`, `ffmpeg`, `headless_browser`), and exact `restRequestSchemas`. |
| `GET /api/workflow/v1/schemas?kind=all\|master\|child` | Public | Machine-readable JSON Schemas for `master.yaml` and child `scripts/*.yaml`. |
| `GET /api/workflow/v1/skills` | Public | Complete built-in skill catalogue (ID, version, category, parameter types/min/max/enum/defaults, outputs, error codes, and runnable `examples`). |
| `GET /api/workflow/v1/skills?projectId={id}` | `workflow:discover` | Built-in skills **plus** project-scoped `component.use:<qualifiedName>` dynamic skills with component parameter schemas. |
| `GET /api/workflow/v1/libraries` | `workflow:discover` | Cross-project shared versioned component and theme libraries (`<WorkflowsRoot>/_libraries/`), active versions, dependency lists, and SHA-256 hashes. |

## 2. MCP Stdio Discovery (`-workflow-mcp`)

Send newline-delimited JSON-RPC 2.0 requests:

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}
{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
{"jsonrpc":"2.0","id":3,"method":"resources/list","params":{}}
{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"workflow://libraries"}}
```

### Exposed MCP Tools (19)
- **Discovery & Validation:** `workflow_discover_capabilities`, `workflow_list_skills`, `workflow_get_schemas`, `workflow_list_projects`, `workflow_validate_project`, `workflow_plan_project`, `workflow_plan_impact`
- **Authoring & Libraries:** `workflow_init_project`, `workflow_batch_update_scripts`, `workflow_list_libraries`, `workflow_publish_library_component`
- **Execution & Recovery:** `workflow_execute_project`, `workflow_rerun_target`, `workflow_recover_runs`, `workflow_resume_run`
- **History, Inspection & Restore:** `workflow_get_history`, `workflow_read_artifact`, `workflow_compare_versions`, `workflow_restore_version`

## 3. CLI Discovery

```bash
svg-animator -workflow-discover capabilities
svg-animator -workflow-discover skills
svg-animator -workflow-discover schemas
svg-animator -workflow-discover primitive.create
svg-animator -workflow-lib-list -workflow-root /path/to/workflows
```
