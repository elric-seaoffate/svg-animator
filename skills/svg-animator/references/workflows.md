# Hierarchical Workflows, History & Selective Regeneration

SVG Animator Studio's Go workflow engine (`sva-macro` v1.0.0) executes repeatable
hierarchical projects (`root project → subprojects → stages → tasks`) with
SQLite-backed versioned history, SHA-256 artifact tracking, checkpoints, and
selective regeneration.

## Remote Execution Sequence (REST or MCP over HTTP)

1. **Create or update a sandboxed workspace:**
   `POST /api/workflow/v1/projects` with `projectId`, `masterScript` (YAML/JSON),
   `childScripts` (`{"scripts/foo.yaml": "..."}`), and optional `assets`.
2. **Validate & inspect dry-run plan (or impact report):**
   - `POST /api/workflow/v1/projects/{id}/plan`
   - `POST /api/workflow/v1/projects/{id}/impact`
3. **Execute with explicit approval:**
   `POST /api/workflow/v1/projects/{id}/execute`
   ```json
   {"scope": "full", "approved": true}
   ```
   Use `"async": true` for long-running media/slideshow workflows and poll
   `GET /api/workflow/v1/runs/{runId}` until `"done": true`.
4. **Inspect versioned history & run logs:**
   - `GET /api/workflow/v1/projects/{id}/history`
   - `GET /api/workflow/v1/projects/{id}/artifact?path=outputs/output-manifest.json`
   - `GET /api/workflow/v1/projects/{id}/artifact?path=outputs/last-run.log`
5. **Selectively revise without regenerating unrelated outputs:**
   - Atomically update changed script(s) via `POST /api/workflow/v1/projects/{id}/scripts/batch`.
   - Call `POST /api/workflow/v1/projects/{id}/rerun` with:
     ```json
     {"scope": "stage:widgets/menu-button", "approved": true, "supersedeApproved": true}
     ```
   - Supported scope forms: `full`, `subproject:<id>`, `stage:<sub/stage>`,
     `task:<sub/stage/task>`, `component:<name>`.

## Recovery & Version Rollback

- Interrupted runs can be reconciled via `POST /api/workflow/v1/projects/{id}/recover`
  and resumed from verified checkpoints via `POST /api/workflow/v1/projects/{id}/resume`.
- Prior task versions remain immutable in `outputs/<subproject>/<stage>/<task>/v<N>/`
  and can be compared or restored via MCP (`workflow_compare_versions`,
  `workflow_restore_version`) or REST.
