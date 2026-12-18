# Studio Library SQLite Database (`studio_library.db`)

- **Owner:** `internal/db` (`internal/db/sqlite.go`, `internal/db/components.go`)
- **File Path:** `<DataDir>/studio_library.db` (legacy server CWD on Kiwiberry: `/home/nigel/studio_library.db`; desktop mode: OS user local data dir via `internal/runtime/paths.go`).
- **Connection / PRAGMAs (`internal/runtime/paths.go:BuildSQLiteDSN`):** `busy_timeout(5000)`, `journal_mode(WAL)`, `foreign_keys(1)`, `SetMaxOpenConns(1)`, `SetMaxIdleConns(1)`, guarded by `sync.RWMutex`.
- **Migrations:** Idempotent `CREATE TABLE IF NOT EXISTS` and `CREATE INDEX IF NOT EXISTS` executed in `db.InitDB`.

## Tables

1. **`projects`:**
   - Columns: `id INTEGER PRIMARY KEY AUTOINCREMENT`, `name`, `description`, `canvas_width` (default 1280), `canvas_height` (default 720), `schema_json` (Studio `v1.2.0` JSON scene snapshot), `created_at`, `updated_at`.
   - Index: `idx_projects_updated_at(updated_at DESC)`.
   - Note on `schema_json`: Externally saved projects may contain legacy `"overlays": []` alongside `"frame": {}`. `GET /api/projects/get` (`internal/web/server.go`) returns raw `schema_json` verbatim for the browser Studio UI, while `parseStudioSnapshot` (`internal/web/agent_api.go`) normalizes `"overlays": []` during server-side `POST /api/agent/v1/export` and `GET /api/export/widget-package` (`internal/web/server.go`).
2. **`assets`:**
   - Columns: `id INTEGER PRIMARY KEY AUTOINCREMENT`, `name`, `category`, `mime_type`, `width`, `height`, `data_b64`, `created_at`.
3. **`components`:**
   - Columns: `component_id TEXT PRIMARY KEY`, `name`, `description`, `category`, `tags_json`, `latest_version`, `thumbnail_svg`, `definition_json`, `content_sha256`, `created_at`, `updated_at`.
   - Indexes: `idx_components_updated_at(updated_at DESC)`, `idx_components_category(category)`.
4. **`component_revisions`:**
   - Columns: `component_id`, `version`, `definition_json`, `changelog`, `content_sha256`, `created_at`.
   - Keys: `PRIMARY KEY (component_id, version)`, **Physical FK** `FOREIGN KEY (component_id) REFERENCES components(component_id) ON DELETE CASCADE`.
5. **`recovery_drafts`:**
   - Columns: `draft_key TEXT PRIMARY KEY`, `source_project_id`, `source_project_name`, `source_saved_at`, `draft_saved_at`, `schema_json`.
   - Completely isolated from ordinary `projects` so crash auto-recovery never overwrites saved projects.

## Lifecycle & Retention

- Deleting a `components` row cascades to `component_revisions`.
- Deleting a `projects` row removes only that project row; temporary export cleanup NEVER touches `studio_library.db`.
- Desktop uninstallers (Windows Inno Setup) preserve `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db`.
