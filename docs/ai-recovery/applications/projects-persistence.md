# Projects, `.sva` Packaging & SQLite Persistence

- **Purpose:** Persistent SQLite storage of Studio projects, assets, and crash-recovery drafts, plus portable `.sva` v1.0.0 ZIP project encoding/decoding/validation.
- **Status:** `VERIFIED / DEPLOYED` (Stage 27 `parseStudioSnapshot` & `GET /api/export/widget-package` fix tested on `stage27-remote-ai-integration`).
- **Ownership:** `internal/db/`, `pkg/engine/sva/`, `internal/web/server.go`.
- **Entrypoints:** `db.InitDB`, `db.SaveProject`, `db.GetProject`, `db.ListProjects`, `sva.BuildProjectFromStudioState`, `sva.Encode`, `sva.Decode`, `sva.ExtractStudioState`.
- **Primary source files:** `internal/db/sqlite.go`, `internal/db/components.go`, `pkg/engine/sva/encoder.go`, `pkg/engine/sva/decoder.go`, `pkg/engine/sva/limits.go`, `internal/runtime/paths.go`, `internal/web/server.go`, `internal/web/static/js/projects.js`.
- **Important types/interfaces:** `db.ProjectSummary`, `db.ProjectRecord`, `db.RecoveryDraftRecord`, `sva.ProjectPackage`, `sva.CurrentFormatVersion` (`1.0.0`).
- **Inputs:** Studio v1.2.0 `schemaJson`, project metadata, uploaded `.sva` ZIP bytes.
- **Outputs:** SQLite rows in `studio_library.db`, `.sva` ZIP archives, restored Studio state JSON.
- **State/persistence:** `<DataDir>/studio_library.db` (WAL mode, `busy_timeout=5000`, `foreign_keys=1`, `SetMaxOpenConns(1)`).
- **Dependencies:** `modernc.org/sqlite`, `internal/runtime`.
- **Called by:** Studio UI (`js/projects.js`), `internal/web/server.go`, `internal/web/agent_api.go`, `internal/workflow/executor.go` (`project.save_sva`).
- **Calls:** `modernc.org/sqlite`, `pkg/engine/scene`.
- **Failure modes:** Corrupt/zip-bomb `.sva` rejected by `sva/limits.go`, empty `schemaJson` rejected (`400`), external JSON containing `"overlays": []` (normalized by `parseStudioSnapshot`).
- **Security boundaries:** `MaxBytesReader` (`100 MB`), zip-slip & size caps in `sva.Decode`, `checkSameOrigin`, and Stage 29 `access_policy` middleware (`internal/web/access_policy.go`, default `authenticated` on non-loopback; `TODO-SEC-001` resolved on `stage29-engineering-audit`).
- **Tests:** `go test ./internal/db/... ./pkg/engine/sva/...`, `internal/web/server_test.go`, Node Scenarios `29–34`, `105`.
- **Known limitations:** `.sva` archives embed export timestamps so byte hashes differ across runs even for identical scenes (same byte length).
- **Change impact:** Schema changes to `studio_library.db` or `sva` MUST update [../DATABASES.md](../DATABASES.md), [../databases/studio-library-sqlite.md](../databases/studio-library-sqlite.md), and preserve backward loading of existing Kiwiberry SQLite projects.
- **Related documents:** [../DATABASES.md](../DATABASES.md), [../procedures/sqlite-backup-and-inspect.md](../procedures/sqlite-backup-and-inspect.md).
