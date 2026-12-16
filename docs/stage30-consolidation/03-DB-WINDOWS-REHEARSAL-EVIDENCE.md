# Stage 30 — Jobs 4, 5, 6 & 7: Database Compatibility, Windows/Linux Matrix, Upgrade Rehearsal & Isolated Remote AI Evidence

- **Date:** 2026-12-16
- **Branch / Candidate:** `stage30-release-readiness` (with `INT-001`–`INT-010` applied)
- **Production Safety:** Kiwiberry (`192.168.100.40:8088`, PID `1589027`, `v1.4.0-rc2`) remained completely untouched.

---

## 1. Job 4 — Database & Migration Compatibility (`studio_library.db` & `workflow.db`)

- **Real Production Fixture Source:** Read-only online SQLite `.backup()` of Kiwiberry's live `studio_library.db` (`42,110,976` bytes, SHA-256 `e9ceb616ac1a29438d58a6c69dc881b95f2dd65f18d91f7712e3abd5eea97cdf`, `PRAGMA integrity_check = ok`, 17 projects IDs `5..36`, 1 component, 1 component revision) copied to disposable `/tmp/s30-kiwiberry-snapshot/` on Blackgrape (temp copy deleted from Kiwiberry immediately; zero live mutations).
- **Schema Diff Analysis (`70aad1b` → Stage 30):**
  - Zero destructive DDL changes to `studio_library.db` (`projects`, `assets`, `components`, `component_revisions`, `recovery_drafts`) or `workflow.db` (`workflow_projects`, `workflow_script_revisions`, `workflow_runs`, `workflow_task_executions`, `workflow_checkpoints`).
  - Both stores enforce `appruntime.BuildSQLiteDSN` (`_pragma=busy_timeout(5000)`, `_pragma=journal_mode(WAL)`, `_pragma=foreign_keys(1)`), `SetMaxOpenConns(1)`, mutex serialization, transactional `DeleteComponent`, and closed-DB guards.
- **Verified Results:**
  - Opening real 42 MB snapshot on `70aad1b` baseline & Stage 30 candidate: **PASS** (17 → 18 projects with identical IDs `5..36` + seed `37`; Project 36 & component revision load intact).
  - Edit/save + process restart + reload persistence: **PASS**.
  - Corrupt DB header handling: **PASS** (clean non-zero exit code `1`, no panic, backup untouched).
  - Backward schema compatibility (`70aad1b` opening post-Stage 30 DB): **PASS** (reads updated project `37` cleanly).
  - Full matched rollback (matched binary + `config.json` + SHA-256 verified SQLite backup): **PASS** (restores exact pre-upgrade project `37` state + `PRAGMA integrity_check = ok`).

---

## 2. Job 5 — Cross-Platform Scripting & Media Compatibility Matrix

| Capability / Test Case | Windows 11 Pro (Physical Hazelnut `192.168.111.20`, stripped `PATH=C:\Windows\System32;C:\Windows`) | Linux (Blackgrape `192.168.100.47`) | macOS |
|---|---|---|---|
| 1. Graphical widget macro (`fleet-sanctum-widget`) | **PASS** (runtime, `fleet-sanctum-button.svg`, 3,084 bytes, animated) | **PASS** (Go/workflow tests + CLI) | **NOT TESTED** |
| 2. Reusable component workflow (`animated-gauge`) | **PASS** (runtime, `cpu-ring-gauge.svg`, 3,687 bytes) | **PASS** (runtime via MCP `5/5` tasks) | **NOT TESTED** |
| 3. Animated graphical output verification | **PASS** (runtime, CSS/SVG animation verified) | **PASS** (runtime + 122 Node scenarios) | **NOT TESTED** |
| 4. Network diagram workflow (`network-diagram`) | **PASS** (runtime, 8/8 tasks) | **PASS** (runtime via MCP, 8/8 tasks) | **NOT TESTED** |
| 5. Multi-step script with dependent tasks | **PASS** (runtime DAG) | **PASS** (runtime DAG) | **NOT TESTED** |
| 6. Workflow history persistence (`workflow.db`) | **PASS** (runtime, `activeTasks=8`) | **PASS** (runtime + `-race` tests) | **NOT TESTED** |
| 7. Selective rerun (version increment v1 → v2) | **PASS** (runtime, `versions=2`) | **PASS** (runtime via MCP) | **NOT TESTED** |
| 8. Interrupted workflow & checkpoint recovery | **PASS** (runtime, paused `2/8` → recover → resume `8/8`) | **PASS** (runtime + `stage29_robustness_test.go`) | **NOT TESTED** |
| 9. Native slideshow SVG slides (pure Go, zero ImageMagick) | **PASS** (runtime, 3 framed SVGs) | **PASS** (runtime, 3 framed SVGs) | **NOT TESTED** |
| 10. FFmpeg-based MP4 rendering (`slideshow.build`) | **PASS** (runtime, WinGet `Gyan.FFmpeg` 8.x, `kenburns-gallery.mp4`, 1,024,715 bytes) | **PASS** (runtime, Debian FFmpeg 5.1.9, `kenburns-gallery.mp4`, 1,029,756 bytes, `ffprobe` H.264/AAC 12.0s) | **NOT TESTED** |
| 11. Output paths containing spaces (`C:\Temp\s30 win11 test\My Space Workspace\...`) | **PASS** (runtime) | **PASS** (workflow unit tests) | **NOT TESTED** |
| 12. Server restart, reload & dependency diagnostics | **PASS** (runtime, `browserFound=True (chrome.exe)`, `ffmpegFound=True`, `mediaReady=True`, `sva-remote.exe` reload OK) | **PASS** (runtime rehearsal on `127.0.0.1:18101`; note Blackgrape has FFmpeg 5.1.9, no local Chrome — Kiwiberry Chrome 155 tested in Stage 27) | **NOT TESTED** |
| Zero Go/Python/Bash/WSL/Git Bash requirement | **PASS** (verified on stripped Windows `PATH`) | **PASS** (`CGO_ENABLED=0` single binaries) | **NOT TESTED** |

---

## 3. Job 6 — Isolated Server Upgrade & Rollback Rehearsal

Executed on disposable Blackgrape loopback (`127.0.0.1:18101`) using compiled baseline `70aad1b` + Stage 30 candidate (`INT-010` fixed):
- **Defect Caught & Fixed During Rehearsal (`INT-010`):** `-workflow-token-create` previously hard-coded `ResolvePaths("desktop", "", "")` and ignored `-config` / `-datadir`, which would have written `workflow_tokens.json` to `~/.config/svg-animator/` instead of `/home/nigel/workflow_tokens.json` on Kiwiberry's legacy CWD server deployment! Fixed in `cmd/svg-animator/workflow_cli.go` & `main.go` (`resolveWorkflowTokenStoreDir`) with regression test `TestResolveWorkflowTokenStoreDir_INT010` and `tokenStorePath` printed in CLI JSON output.
- **Full 5-Phase Rehearsal Result:** **PASS** (Baseline `70aad1b` → Online Python `sqlite3.Connection.backup()` + SHA-256 → Corrupt-DB safe failure → Upgrade to Stage 30 candidate with `cidr_allowlist` & `output_storage` → `-workflow-token-create` token-store match → Edit + restart persistence → Isolated remote AI acceptance + Linux FFmpeg MP4 → Backward schema compatibility → Full matched rollback restoring pre-upgrade state & `PRAGMA integrity_check = ok`).

---

## 4. Job 7 — Isolated Remote AI Acceptance (`sva-remote-linux`, Zero Repo Access)

Executed from isolated `/tmp/s30-isolated-client/` containing only the compiled `sva-remote-linux` binary and `0600` token file:
- `discover` (`1.4.0-s30`, 42 skills, 19 MCP tools, `cidr_allowlist`, skill SHA-256 `4f6694586f38...`): **PASS**
- `GET /api/agent/v1/openapi.json` (`3.1.0`): **PASS**
- `fetch-skill --dest ...` (21 files extracted, SHA-256 match): **PASS**
- `mcp --method tools/list` (19/19 tools): **PASS**
- `mcp` `workflow_init_project` + `workflow_execute_project` (network diagram 8/8 tasks + animated gauge component 5/5 tasks): **PASS**
- `mcp` `workflow_rerun_target` selective rerun: **PASS**
- `mcp` `workflow_read_artifact` blocking `workflow.db`: **PASS**
- Streamed SVG export (`X-Artifact-SHA256`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox`) + `sva-remote verify`: **PASS**
- Temp export download (`200`) + TTL expiry (`410 Gone` after 2.5s): **PASS**
- Named destination export (`200` valid `.svg`, `400` bad extension `.sh`, `400` traversal `../escape.svg`): **PASS**
- Client disconnect resilience (mid-request socket close, server stays healthy): **PASS**
- *Honest Boundary:* This proves isolated client/server behavior; physical **Elderberry (`192.168.100.77`) → Upgraded Kiwiberry (`192.168.100.40:8088`)** acceptance remains **BLOCKED** pending owner rollout approval and Elderberry execution.
