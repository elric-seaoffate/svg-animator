# Workflow Workspace SQLite Database (`workflow.db`)

- **Owner:** `internal/workflow` (`internal/workflow/store.go`, `internal/workflow/checkpoints.go`, `internal/workflow/workspace.go`)
- **File Path:** `<workspace>/workflow.db` (one isolated SQLite database per workflow project under `<DataDir>/workflows/<projectId>/workflow.db` or CLI workspace path).
- **Connection / PRAGMAs:** `appruntime.BuildSQLiteDSN` (`busy_timeout(5000)`, `journal_mode(WAL)`, `foreign_keys(1)`), `SetMaxOpenConns(1)`, serialized by `Store.mu`.

## Tables

1. **`workflow_projects`:** `project_id PK`, `name`, `description`, `workspace_path`, `macro_schema_version` (`1.0.0`), `master_version`, `master_sha256`, `theme_name`, `theme_version`, `active_run_id`, `created_at`, `updated_at`.
2. **`workflow_script_revisions`:** `PRIMARY KEY (project_id, script_id, content_sha256)`, `script_kind`, `macro_schema_version`, `version`, `snapshot_path` (points to immutable copy in `<workspace>/history/`), `created_at`.
3. **`workflow_runs`:** `run_id PK`, `project_id`, `macro_schema_version`, `master_sha256`, `engine_version`, `scope`, `status` (`running`/`completed`/`failed`/`cancelled`/`interrupted`), `total_tasks`, `completed_tasks`, `failed_tasks`, `started_at`, `completed_at`, `error_summary`. Used for durable `GET /api/workflow/v1/runs/{runId}` lookups even after server restart.
4. **`workflow_task_executions`:** `execution_id PK`, `UNIQUE (project_id, task_key, version)`, `run_id`, `subproject_id`, `stage_id`, `task_id`, `skill`, `skill_version`, `script_version`, `script_sha256`, `resolved_params_json`, `theme_version`, `asset_versions_json`, `input_artifact_hashes_json`, `engine_version`, `started_at`, `completed_at`, `status`, `outputs_json`, `validation_outcomes_json`, `error_details`, `approved`, `active`, `stale`, `stale_reason`.
   - Indexes: `idx_wf_task_key(project_id, task_key, version DESC)`, `idx_wf_task_active(project_id, task_key, active)`.
   - **Immutability invariant:** Reruns increment `version` (`v1 → v2`) and flip `active=1` without deleting historical rows or `outputs/.../v<N>/` files. Restoring a prior version marks downstream dependents `stale=1`.
5. **`workflow_checkpoints`:** `PRIMARY KEY (run_id, task_key)`, `project_id`, `stage_key`, `status`, `attempt`, `version`, `artifact_path`, `artifact_sha256`, `scene_checkpoint_path`, `duration_ms`, `error_details`, `updated_at`.
   - Index: `idx_wf_cp_run(run_id, status)`.
   - **Crash reconciliation (`internal/workflow/checkpoints.go`):** After SIGKILL/restart, `RecoverWorkspace` verifies on-disk `artifact_path` SHA-256 against `artifact_sha256` before permitting checkpoint resume so already-verified outputs are not needlessly regenerated.
