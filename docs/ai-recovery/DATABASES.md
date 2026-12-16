# SVG Animator Studio — Complete Data & Persistence Architecture

Source-grounded inventory of every persistent database, JSON/file store, OS credential store, and bounded temporary storage area owned by SVG Animator Studio.

> **Key Architectural Fact:** SVG Animator Studio does **NOT** put everything in one SQLite file. It maintains **two distinct SQLite schemas** (`studio_library.db` for Studio projects/components AND per-workspace `<workspace>/workflow.db` for macro execution/checkpoints) plus separate file/OS credential stores. There is **no cross-database SQL transaction** between `studio_library.db` and `workflow.db`.

## 1. Persistent Store Inventory

| Store | Path / Location | Engine / Format | Owner Package | Purpose |
|---|---|---|---|---|
| **Studio Library DB** | `<DataDir>/studio_library.db` | SQLite (`modernc.org/sqlite`, WAL, FK=1) | `internal/db` | Saved Studio projects, assets, reusable components, component revisions, crash recovery drafts |
| **Workflow Workspace DB** (1 per project workspace) | `<DataDir>/workflows/<projectId>/workflow.db` (or CLI workspace) | SQLite (`modernc.org/sqlite`, WAL, FK=1) | `internal/workflow` (`store.go`) | Hierarchical project metadata, immutable script revisions, runs, versioned task executions, durable checkpoints |
| **App Config** | `<ConfigDir>/config.json` (or legacy CWD) | JSON | `cmd/svg-animator/main.go` | Listen host/port, `data_dir`, optional `browser_path`/`ffmpeg_path`, `output_storage`, `access_policy` |
| **AI Provider Config** | `<ConfigDir>/ai_config.json` | JSON (no API keys!) | `internal/ai/config.go` | Optional Ollama/OpenAI endpoint, model, remote consent flags, timeout |
| **AI API Keystore** | Windows Credential Manager (`CredWriteW`) / Linux `libsecret` or `0600` per-user file | OS Keystore / `0600` file | `internal/ai/keystore_*.go` | API keys stored strictly outside SQLite, `.sva`, and project dirs |
| **Workflow Bearer Tokens** | `<ConfigDir>/workflow_tokens.json` (`0600`) | JSON (SHA-256 digests only!) | `internal/workflow/auth.go` | Least-privilege scoped Bearer token hashes, TTLs, rotation/revocation |
| **Shared Component & Theme Libraries** | `<DataDir>/workflows/_libraries/<lib>/` | JSON manifests + versioned files | `internal/workflow/library.go` | Cross-project versioned components & themes with SHA-256 provenance |
| **Workspace Files & Run Logs** | `<workspace>/{master.yaml,scripts/,assets/,outputs/,history/}` | YAML/JSON/SVG/MP4/logs | `internal/workflow/workspace.go` | Immutable script snapshots, versioned task outputs, `output-manifest.json`, `history/run-*.log`, `outputs/last-run.log` |
| **Bounded Temp & Scratch Storage** | `output_storage.temp_dir` (e.g. `tmpfs`), `scratch_dir`, `named_destinations` | Filesystem | `internal/web/output_storage.go` | TTL-bounded temp downloads (`temp_max_bytes`, HTTP 507 on full), isolated tool scratch, admin-approved persistent folders |

## 2. Entity & Relationship Diagram (Actual Implemented Schema)

```mermaid
erDiagram
  %% Database 1: studio_library.db (internal/db/sqlite.go)
  components ||--o{ component_revisions : "FK component_id ON DELETE CASCADE"
  projects ||--o| recovery_drafts : "logical source_project_id (Go-enforced)"
  projects {
    int id PK
    text name
    int canvas_width
    int canvas_height
    text schema_json
    text updated_at
  }
  assets {
    int id PK
    text name
    text mime_type
    text data_b64
  }
  components {
    text component_id PK
    text latest_version
    text definition_json
    text content_sha256
  }
  component_revisions {
    text component_id PK_FK
    text version PK
    text definition_json
  }
  recovery_drafts {
    text draft_key PK
    int source_project_id
    text schema_json
  }

  %% Database 2: <workspace>/workflow.db (internal/workflow/store.go)
  workflow_projects ||--o{ workflow_script_revisions : "logical project_id"
  workflow_projects ||--o{ workflow_runs : "logical project_id"
  workflow_runs ||--o{ workflow_task_executions : "logical run_id"
  workflow_runs ||--o{ workflow_checkpoints : "logical run_id"
  workflow_projects {
    text project_id PK
    text master_sha256
    text active_run_id
  }
  workflow_script_revisions {
    text project_id PK
    text script_id PK
    text content_sha256 PK
  }
  workflow_runs {
    text run_id PK
    text project_id
    text scope
    text status
  }
  workflow_task_executions {
    text execution_id PK
    text run_id
    text task_key
    int version
    int active
    int stale
  }
  workflow_checkpoints {
    text run_id PK
    text task_key PK
    text status
    text artifact_sha256
  }
```

## 3. Master Entity Ownership Table

| Store | Entity | Owner | Key | Relationships | Mutators | Readers | Migration Source |
|---|---|---|---|---|---|---|---|
| `studio_library.db` | `projects` | `internal/db` | `id INTEGER PK` | Logical ref from `recovery_drafts.source_project_id` | `db.SaveProject`, `db.DeleteProject` | `db.ListProjects`, `db.GetProject`, `agent_api.go` | `internal/db/sqlite.go` |
| `studio_library.db` | `assets` | `internal/db` | `id INTEGER PK` | Standalone binary/base64 asset catalog | `internal/db/sqlite.go` | `internal/db/sqlite.go` | `internal/db/sqlite.go` |
| `studio_library.db` | `components` | `internal/db` | `component_id TEXT PK` | Parent of `component_revisions` (physical FK CASCADE) | `db.SaveComponent`, `db.DeleteComponent` | `db.ListComponents`, `db.GetComponent`, `db.FindComponentUsage` | `internal/db/sqlite.go`, `internal/db/components.go` |
| `studio_library.db` | `component_revisions` | `internal/db` | `(component_id, version) PK` | **Physical FK** → `components(component_id) ON DELETE CASCADE` | `db.SaveComponent` | `db.ListComponentRevisions` | `internal/db/sqlite.go`, `internal/db/components.go` |
| `studio_library.db` | `recovery_drafts` | `internal/db` | `draft_key TEXT PK` | Logical ref `source_project_id` → `projects.id` (no SQL FK) | `db.SaveRecoveryDraft`, `db.DeleteRecoveryDraft` | `db.GetRecoveryDraft` | `internal/db/sqlite.go` |
| `workflow.db` | `workflow_projects` | `internal/workflow` | `project_id TEXT PK` | Logical parent of revisions, runs, task executions, checkpoints | `Store.UpsertProject` | `Store.GetProject` | `internal/workflow/store.go` |
| `workflow.db` | `workflow_script_revisions` | `internal/workflow` | `(project_id, script_id, content_sha256) PK` | Logical ref → `workflow_projects.project_id` + `history/` file | `Store.RecordScriptRevision` | `Store.ListScriptRevisions` | `internal/workflow/store.go` |
| `workflow.db` | `workflow_runs` | `internal/workflow` | `run_id TEXT PK` | Logical ref → `workflow_projects.project_id` | `Store.CreateRun`, `Store.UpdateRun` | `Store.GetRun`, `Store.ListRuns` | `internal/workflow/store.go` |
| `workflow.db` | `workflow_task_executions` | `internal/workflow` | `execution_id TEXT PK`, `UNIQUE(project_id, task_key, version)` | Logical refs → `run_id`, `project_id`; JSON refs to `outputs/` files | `Store.RecordTaskExecution`, `Store.RestoreTaskVersion`, `Store.MarkDownstreamStale` | `Store.ListTaskHistory`, `Store.ListAllActiveExecutions`, `Store.GetActiveExecution` | `internal/workflow/store.go` |
| `workflow.db` | `workflow_checkpoints` | `internal/workflow` | `(run_id, task_key) PK` | Logical refs → `workflow_runs.run_id` & on-disk `artifact_path` | `Store.UpsertCheckpoint` | `Store.ListRunCheckpoints`, `checkpoints.go` | `internal/workflow/store.go` |
| `workflow_tokens.json` | `WorkflowTokenRecord` | `internal/workflow` | `tokenId` / `sha256` | Referenced by HTTP Bearer middleware (`workflow_handlers.go`, `agent_api.go`) | `TokenManager.CreateToken*`, `RotateToken`, `Revoke` | `TokenManager.Verify`, `List` | `internal/workflow/auth.go` |
| `_libraries/` | `LibraryComponentEntry` / `LibraryThemeEntry` | `internal/workflow` | `(library, qualifiedName, version)` | Logical provenance ref `sourceProject` | `SharedLibraryStore.PublishComponent`, `PublishTheme` | `ListLibraries`, `GetLibrary` | `internal/workflow/library.go` |

## 4. Relationship Categories & Concurrency Rules

1. **Physical SQLite FK:** Only `component_revisions.component_id → components.component_id ON DELETE CASCADE` (active because `BuildSQLiteDSN` sets `_pragma=foreign_keys(1)`).
2. **Logical Go-Enforced Relationships:** `recovery_drafts.source_project_id → projects.id`; all `workflow.db` cross-table `project_id`/`run_id` links; `workflow_task_executions.outputs_json` paths → workspace `outputs/` files; `projects.schema_json` component references → `components.component_id`.
3. **Cross-Database Boundaries:** `studio_library.db` and `<workspace>/workflow.db` are completely separate SQLite files with independent connections and no distributed transactions.
4. **External Service Data:** Digital Twin (`0.5.0-rc1`) has its own external database; SVG Animator NEVER connects to Digital Twin's database—exchange occurs exclusively via `.dtpack` archives or DT-safe SVG files.
5. **SQLite Concurrency & Locking (Stage 29 Hardened):** Both `internal/db` and `internal/workflow/store.go` open connections via `appruntime.BuildSQLiteDSN` (resolving relative paths via `filepath.Abs` while preserving Windows drive paths, `_pragma=busy_timeout(5000)`, `_pragma=journal_mode(WAL)`, `_pragma=foreign_keys(1)`), enforce `SetMaxOpenConns(1)` + `SetMaxIdleConns(1)`, and serialize DB writes with `db.mu` / `Store.mu` (every `Store` method guards against closed `s.db == nil`). `db.DeleteComponent` runs inside an explicit SQLite transaction with `rows.Err()` checks in `getComponentUsageLocked`. Mutating workflow and shared-library filesystem operations (`ExecuteWorkspace`, `ResumeRun`, `RecoverAndReconcileRuns`, `RestoreTaskVersion`, `ApplyAtomicScriptBatch`, `SharedLibraryStore`) serialize per canonical directory via `lockCanonicalDir`, write versioned artifacts with `O_CREATE|O_EXCL`, use unique `os.CreateTemp` atomic renames, and back up/roll back live files on mid-batch swap errors.

## 5. Detailed Database Sub-Documents

- [databases/INDEX.md](./databases/INDEX.md)
- [databases/studio-library-sqlite.md](./databases/studio-library-sqlite.md)
- [databases/workflow-sqlite.md](./databases/workflow-sqlite.md)
- [databases/file-and-credential-stores.md](./databases/file-and-credential-stores.md)
- Read-only inspection & backup commands: [procedures/sqlite-backup-and-inspect.md](./procedures/sqlite-backup-and-inspect.md)
