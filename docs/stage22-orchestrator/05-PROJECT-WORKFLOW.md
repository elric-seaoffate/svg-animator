# 05 — Hierarchical Project Workspace, Versioned History & Selective Regeneration (WS-4)

## Objective
Extend the Stage 22-M1 persistent workspace and SQLite history store with full component library storage, output manifest generation, interrupted-run recovery, selective task/stage/subproject/component reruns, version diffing, and safe historical version restoration.

## Existing Implementation Reused
- `pkg/engine/workflow/` (`MasterScript`, `ChildScript`, `ExecutionGraph`, `DownstreamTasks`, `TaskExecutionRecord`).
- `internal/workflow/workspace.go`, `internal/workflow/store.go` (`workflow.db` via `appruntime.BuildSQLiteDSN`).

## Required Functionality
1. Workspace component storage under `components/<qualifiedName>@<version>.json` synced with SQLite & dynamically projected into `Workspace.ListEffectiveSkills()` as `component.use:<qualifiedName>`.
2. `outputs/output-manifest.json` mapping every active task and component to its version, relative path, SHA-256 hash, skill version, and `stale` flag.
3. `internal/workflow/rerun.go`: `ReviseAndRerun` (`task:`, `stage:`, `subproject:`, `component:`), `CompareTaskVersions`, `RestoreTaskVersion`, and `RecoverInterruptedRuns`.

## Interfaces & Data Structures
- `RerunOptions{Scope, SupersedeApproved, ParamOverrides}`, `VersionDiffReport`, `OutputManifest`.

## Files Likely to Change
`internal/workflow/workspace.go`, `store.go`, `rerun.go`, `pkg/engine/workflow/validate.go`.

## Constraints & Security Considerations
- Never overwrite historical `outputs/.../v<N>/` files or silently supersede `Approved: true` versions (`SEC-08`).
- Reject symlinks (`os.Lstat`) and workspace path escapes (`SEC-03`).

## Tests & Completion Criteria
- `internal/workflow/rerun_test.go` verifying selective rerun isolation, stale downstream marking, version diff, restore `v1`, approved protection, and restart recovery.
- Dependencies: Requires WS-3; feeds WS-5 & WS-6.
