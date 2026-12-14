# Stage 24 Architecture Decision Records (DECISIONS.md)

## ADR-S24-01 — Dual-Layer Durable Checkpointing (SQLite Metadata + Atomic Stage Scene Snapshots)
- **Date:** 2026-12-14
- **Decision:** Persist task checkpoint state in SQLite (`workflow_checkpoints`: `run_id`, `project_id`, `task_key`, `stage_key`, `status`, `attempt`, `artifact_sha256`, `scene_checkpoint_path`, `updated_at`) AND write atomic per-stage scene state snapshots (`checkpoints/<runId>/<safeStageKey>.json` containing `scene.Snapshot`, `slots`, `groupsByName`) after each completed task.
- **Rationale:** On process kill or restart, `RecoverAndReconcileRuns()` verifies each in-flight or completed checkpoint against actual on-disk artifact SHA-256 hashes (marking intact outputs `verified` and incomplete/missing outputs `needs_retry`). On `ResumeRunID`, `ExecuteWorkspace` reloads the last verified stage scene snapshot, skips all already-verified completed tasks with zero unnecessary regeneration, and completes only remaining/failed tasks deterministically.

## ADR-S24-02 — Sandboxed Cross-Project Shared Component & Theme Libraries (`_libraries/`)
- **Date:** 2026-12-14
- **Decision:** Store shared libraries under `<WorkflowsRoot>/_libraries/<libraryName>/` with immutable versioned JSON artifacts (`components/<qualifiedName>@<semver>.json`, `themes/<name>@<semver>.json`) and a deterministic `index.json` tracking active version, SHA-256 content hash, source project provenance, dependencies, and prior version history (supporting restore without deleting newer versions).
- **Rationale:** Allows multiple projects to `library.import` pinned or latest compatible components/themes without duplicating primitive authoring scripts, while strictly respecting the existing filesystem sandbox and symlink guards.

## ADR-S24-03 — Validate-Before-Swap Atomic Multi-Script Transactions (`POST /scripts/batch`)
- **Date:** 2026-12-14
- **Decision:** Stage all batch script modifications in a temporary sibling workspace overlay, run full `LoadAndValidate()` (YAML/JSON parsing, skill schemas, Kahn DAG acyclicity, security limits), and only commit file swaps to the live workspace when validation passes with zero errors; on failure, discard staging cleanly leaving the workspace untouched.
- **Rationale:** Prevents partially updated project states when external AIs refactor master and child scripts together.

## ADR-S24-04 — Additive Digital Twin Telemetry-Binding Manifest (`export.dt_telemetry_manifest`)
- **Date:** 2026-12-14
- **Decision:** Emit a versioned JSON manifest (`dt-telemetry-bindings-v1`) mapping scene semantic object IDs and exposed component parameters to Digital Twin telemetry tags, alongside unmodified `dt-pack-v1` `.dtpack` and `dt-scene-v1` Safe-SVGs.
- **Rationale:** Preserves 100% zero-modification compatibility with `nigel/digital-twin` `0.5.0-rc1` (`68a0e4a`) while giving DT consumers structured machine-readable binding metadata.
