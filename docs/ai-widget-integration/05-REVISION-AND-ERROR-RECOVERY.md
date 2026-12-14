# 05 — Revision, Selective Regeneration, Crash Recovery & Structured Errors

## 1. Safe Iterative Revision Loop

1. **Edit atomically:** Submit updated `masterScript` and/or `childScripts` via `POST /api/workflow/v1/projects/{id}/scripts/batch`.
   - Validation runs in an isolated staging copy first. If ANY script has a schema, parameter, DAG, or security error, Studio returns `HTTP 422` and leaves the live workspace **100% untouched**.
2. **Dry-run impact analysis:** Call `POST /api/workflow/v1/projects/{id}/impact` with the target `scope`:
   - Global theme update: `{"scope":"full"}`
   - Component family update (e.g. only routers): `{"scope":"component:network.router-widget"}` or `{"scope":"stage:instances/routers"}`
   - Single-instance update: `{"scope":"task:instances/gauges/export-cpu-gauge"}` or `{"scope":"stage:instances/cpu-gauge"}`
3. **Explicit approval & selective rerun:**
   - For selective scopes (`subproject:`, `stage:`, `task:`, `component:`), call `POST /api/workflow/v1/projects/{id}/rerun` with `{"scope":"...","approved":true,"supersedeApproved":true}`.
   - For full-project global theme updates (`scope: "full"`), call `POST /api/workflow/v1/projects/{id}/execute` with `{"scope":"full","approved":true,"supersedeApproved":true}`.
   - Unaffected tasks are **never executed** and retain their exact active version and SHA-256 hash.
4. **Compare & restore historical versions:**
   - Compare: `GET /api/workflow/v1/projects/{id}/compare?taskKey=<sub/stg/tsk>&versionA=1&versionB=2`
   - Restore task version: `POST /api/workflow/v1/projects/{id}/restore` (`{"taskKey":"...","version":1}`)
   - Restore shared library component version: `POST /api/workflow/v1/libraries/components/restore` (`{"library":"...","component":"...","version":"1.0.0"}`)

## 2. Durable Mid-Run Crash Recovery

If a server process terminates mid-run:
1. `POST /api/workflow/v1/projects/{id}/recover` reconciles interrupted `running` tasks and verifies on-disk checkpoint SHA-256 hashes.
2. `POST /api/workflow/v1/projects/{id}/resume` (`{"runId":"...","approved":true,"maxRetries":2}`) restores verified stage scene checkpoints and skips already-completed tasks (`skippedVerifiedTasks > 0`).

## 3. Common Structured Errors & Remediation

| HTTP | Code | Cause & Fix |
|---|---|---|
| `401` | `UNAUTHORIZED` / `TOKEN_EXPIRED` | Missing, revoked, or expired Bearer token. Mint or rotate via Studio GUI / CLI. |
| `403` | `INSUFFICIENT_SCOPE` | Token lacks required scope (e.g. `workflow:modify` or `workflow:execute`). |
| `422` | `BATCH_VALIDATION_FAILED` | Schema/parameter/security error in proposed scripts (live files untouched). Inspect `result.validation.errors[]` (`scriptPath`, `taskId`, `field`, `expected`, `suggestion`). |
| `428` | `APPROVAL_REQUIRED` | Master script declares `approvalRequired: true`; confirm impact report and pass `"approved": true`. |
| `429` | `RATE_LIMITED` | Burst ceiling exceeded; wait `Retry-After` seconds before retrying. |
| `409` | `INCOMPATIBLE_UPGRADE` | Publishing a component version that removes or changes existing parameters; preserve backwards-compatible parameters or explicitly pass `"force": true` on major bumps. |
