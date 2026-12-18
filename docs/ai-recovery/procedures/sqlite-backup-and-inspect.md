# SQLite Read-Only Inspection & Safe Backup Procedures

## 1. Read-Only Schema & Integrity Checks (Safe, Non-Mutating)

Never include private database contents, credentials, or tokens in logs or documentation.

```bash
# Inspect studio_library.db schema & row counts read-only (using Go/Python sqlite3 URI mode=ro)
python3 -c '
import sqlite3, sys
con = sqlite3.connect(f"file:{sys.argv[1]}?mode=ro", uri=True)
for (name, sql) in con.execute("SELECT name, sql FROM sqlite_master WHERE type=\"table\" ORDER BY name"):
    cnt = con.execute(f"SELECT COUNT(*) FROM \"{name}\"").fetchone()[0]
    print(f"{name}: {cnt} rows")
print("integrity:", con.execute("PRAGMA quick_check").fetchone()[0])
' /path/to/studio_library.db

# Inspect workflow.db tables & recent run statuses read-only
python3 -c '
import sqlite3, sys
con = sqlite3.connect(f"file:{sys.argv[1]}?mode=ro", uri=True)
for (name,) in con.execute("SELECT name FROM sqlite_master WHERE type=\"table\" ORDER BY name"):
    cnt = con.execute(f"SELECT COUNT(*) FROM \"{name}\"").fetchone()[0]
    print(f"{name}: {cnt} rows")
' /path/to/workspace/workflow.db
```

## 2. Safe Online Backup (WAL-Safe)

Because `studio_library.db` and `workflow.db` run in `journal_mode(WAL)`, use SQLite's online backup API rather than copying an active DB file without its `-wal`/`-shm` companion files:

```bash
python3 -c '
import sqlite3, sys
src = sqlite3.connect(f"file:{sys.argv[1]}?mode=ro", uri=True)
dst = sqlite3.connect(sys.argv[2])
with dst:
    src.backup(dst)
dst.close(); src.close()
print("BACKUP_OK:", sys.argv[2])
' /path/to/studio_library.db /path/to/studio_library.db.bak
```

## 3. Recovery Rules

- **Studio crash recovery:** Uncommitted edits are isolated in `recovery_drafts` and never overwrite saved rows in `projects`.
- **Workflow crash recovery:** Run `svg-animator -workflow-recover <workspace>` (or `POST /api/workflow/v1/projects/{id}/recover`) to reconcile `workflow_checkpoints` against on-disk SHA-256 hashes before resuming via `-workflow-resume <runId>`.
- **Production protection:** Never restore or overwrite Kiwiberry's `studio_library.db` without explicit owner approval and a verified backup.
