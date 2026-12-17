# Stage 30 / 31A — Kiwiberry Production Rollout & Rollback Package

> **DO NOT EXECUTE WITHOUT EXPLICIT OWNER APPROVAL.**
> Prepared during Stage 30 and updated in Stage 31A (`stage31a-preflight-candidate`) to incorporate Stage 30.5 `-print-config` preflight validation, explicit `-config /home/nigel/config.json` startup, and the rebuilt `release/stage31a-rc/` candidate binaries. Kiwiberry (`192.168.100.40:8088`, currently `v1.4.0-rc2` commit `70aad1b`, PID `1589027`) was **not** modified.

---

## 1. Preflight Checklist (Read-Only)

Run on Blackgrape before touching Kiwiberry:

```bash
# 1. Confirm live service identity, version, PID, Chrome & FFmpeg readiness
curl -fsS http://192.168.100.40:8088/api/system/health && echo ""
curl -fsS http://192.168.100.40:8088/api/system/diagnostics && echo ""

# 2. Confirm running process, paths, config, disk & RAM on Kiwiberry
ssh nigel@192.168.100.40 '
  ps -ef | grep svg-animator | grep -v grep
  ls -la ~/svg-animator ~/studio_library.db* ~/config.json ~/ai_config.json
  cat ~/config.json
  df -h ~ /tmp /run
  free -h
  python3 --version
'
```

Expected preflight baseline:
- Process: `/home/nigel/svg-animator -serve :8088` (launched via `nohup` under user `nigel` with `CWD=/home/nigel` — **not** systemd; only `anim-test-lab-viewer.service` on `:8093` is a systemd unit).
- Existing config: `/home/nigel/config.json` (`{"host": "0.0.0.0", "port": 8088, "data_dir": "."}` — preserve all three existing fields when adding `access_policy` and `output_storage`).
- SQLite DB: `/home/nigel/studio_library.db` (~42 MB, WAL mode, 17 projects IDs `5..36`, 1 component).
- Media deps: Google Chrome `155.0.8059.84` + FFmpeg `6.1.1` (`mediaReady: true`).
- Note: `sqlite3` CLI is NOT installed on Kiwiberry; use `python3` (`sqlite3.Connection.backup()`) for WAL-consistent backups.
- Confirm owner approval covers: (a) merging `stage31a-preflight-candidate` into `main`, (b) deploying the rebuilt `release/stage31a-rc/` binary + updated `config.json` to Kiwiberry, and (c) provisioning an Elderberry Bearer token.

---

## 2. Consistent Backup (Binary, Config, SQLite DB & AI Config)

```bash
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
ssh nigel@192.168.100.40 "mkdir -p ~/backups/pre-stage30-$STAMP && chmod 700 ~/backups/pre-stage30-$STAMP"

# WAL-consistent SQLite backup via Python sqlite3.backup() + binary + config + ai_config
ssh nigel@192.168.100.40 "
  set -e
  BDIR=~/backups/pre-stage30-$STAMP
  python3 - <<PY
import sqlite3
src = sqlite3.connect('file:/home/nigel/studio_library.db?mode=ro', uri=True)
dst = sqlite3.connect('\$BDIR/studio_library.db')
with dst:
    src.backup(dst)
dst.close()
src.close()
c = sqlite3.connect('\$BDIR/studio_library.db')
assert c.execute('PRAGMA integrity_check').fetchall() == [('ok',)]
c.close()
print('SQLITE_BACKUP_INTEGRITY_OK')
PY
  cp -a ~/svg-animator \"\$BDIR/svg-animator\"
  cp -a ~/config.json \"\$BDIR/config.json\"
  cp -a ~/ai_config.json \"\$BDIR/ai_config.json\" 2>/dev/null || true
  cp -a ~/workflow_tokens.json \"\$BDIR/workflow_tokens.json\" 2>/dev/null || true
  (cd \"\$BDIR\" && sha256sum * > SHA256SUMS.txt && cat SHA256SUMS.txt)
"
```

Retention: Keep `~/backups/pre-stage30-<STAMP>/` until at least 14 days of clean production operation.

---

## 3. Candidate Installation & Approved `config.json`

### 3.1 Verify & Upload Candidate Binary
From Blackgrape (using the verified Stage 31A candidate artifact in `release/stage31a-rc/`):

```bash
(cd release/stage31a-rc && sha256sum -c SHA256SUMS.txt)
scp release/stage31a-rc/svg-animator-linux-amd64 nigel@192.168.100.40:~/svg-animator.new
ssh nigel@192.168.100.40 'chmod 0755 ~/svg-animator.new && sha256sum ~/svg-animator.new'
# Confirm SHA-256 matches release/stage31a-rc/SHA256SUMS.txt before proceeding!
```

### 3.2 Update `/home/nigel/config.json` & Validate with `-print-config` (Zero Downtime Check)
Because Stage 29/30 defaults unset `access_policy.mode` to `"authenticated"`, preserve the existing `host`, `port`, and `data_dir` fields while adding explicit trusted-LAN `cidr_allowlist` and `output_storage` BEFORE stopping the old service:

```json
{
  "host": "0.0.0.0",
  "port": 8088,
  "data_dir": ".",
  "access_policy": {
    "mode": "cidr_allowlist",
    "allowed_cidrs": ["192.168.100.0/24"],
    "allow_lan_ai_config": false
  },
  "output_storage": {
    "temp_dir": "/tmp/svg-animator-temp",
    "temp_max_bytes": 268435456,
    "temp_ttl_seconds": 900,
    "scratch_dir": "/tmp/svg-animator-scratch",
    "max_concurrent_exports": 2
  }
}
```

Validate the new `config.json` with the uploaded candidate binary **before** stopping the running service (non-secret JSON output; fails fast with exit code `1` on syntax or CIDR errors):

```bash
ssh nigel@192.168.100.40 '
  /home/nigel/svg-animator.new -mode server -config /home/nigel/config.json -print-config
'
# Confirm: config.file == /home/nigel/config.json, resolvedPaths.sqliteDb == /home/nigel/studio_library.db,
#          resolvedPaths.tokenStoreFile == /home/nigel/workflow_tokens.json, accessPolicy.mode == cidr_allowlist
```

> **Note:** `/tmp/svg-animator-temp` (`chmod 0700`) is aligned with Step 3.3 below (or substitute a dedicated `tmpfs` mountpoint if desired).
> Set `"allow_lan_ai_config": true` ONLY if the owner explicitly wants LAN browsers (without Bearer auth) to edit `/api/ai/config` remotely; otherwise `GET /api/ai/config` and `POST /api/ai/propose` still work from LAN while `POST /api/ai/config` requires direct loopback or Bearer `workflow:modify`.

### 3.3 Stop Old Service, Swap, Mint Token & Start (Explicit `-config` via `nohup`)

```bash
ssh nigel@192.168.100.40 '
  set -e
  chmod 0755 ~/svg-animator.new
  mkdir -p /tmp/svg-animator-scratch /tmp/svg-animator-temp
  chmod 0700 /tmp/svg-animator-scratch /tmp/svg-animator-temp

  # Cleanly stop existing nohup server
  pkill -TERM -f "^/home/nigel/svg-animator" || true
  sleep 2
  if pgrep -af "^/home/nigel/svg-animator"; then echo "ERROR: process still running"; exit 1; fi

  # Atomic swap
  mv ~/svg-animator.new ~/svg-animator
  cd /home/nigel

  # Provision scoped Bearer token for Elderberry BEFORE starting (TokenManager also hot-reloads on disk changes)
  # Copy the printed token securely to Elderberry (~/.config/sva-remote/kiwiberry.token, chmod 0600); never commit or log it.
  /home/nigel/svg-animator -config /home/nigel/config.json -workflow-token-create "elderberry-antigrav" \
    -workflow-scopes "workflow:discover,workflow:validate,workflow:modify,workflow:execute,workflow:artifacts:read"

  # Start candidate explicitly passing -config /home/nigel/config.json (</dev/null prevents SSH hang)
  nohup /home/nigel/svg-animator -mode server -config /home/nigel/config.json -serve :8088 </dev/null > /home/nigel/svg-animator.log 2>&1 &
  sleep 2

  # Verify health, version & startup banner
  curl -fsS http://127.0.0.1:8088/api/system/health && echo ""
  head -n 15 /home/nigel/svg-animator.log
'
```

---

## 4. Post-Upgrade Functional Validation

1. **Local & Trusted LAN Studio (`http://192.168.100.40:8088/`):**
   - Load Studio UI from an owner LAN browser (`192.168.100.x`), confirm all 17 existing projects load (including Project 36, "Fleet Sanctum Test Button"), open/save a test project, verify components load, verify AI Assistant connects to Quince Ollama (`POST /api/ai/propose`), and verify `GET /api/workflow/v1/tokens` returns `403` from LAN.
2. **Remote Discovery & Diagnostics:**
   - `curl -fsS http://192.168.100.40:8088/api/agent/v1/discovery` → verify `workflowEngine.skillCount: 42`, `mcp.toolCount: 19`, `authentication.accessPolicy.mode: "cidr_allowlist"`, `runtimeCapabilities.browserFound: true`, `runtimeCapabilities.ffmpegFound: true`.
   - `curl -fsS http://192.168.100.40:8088/api/system/diagnostics` → verify `mediaReady: true` (Chrome 155 + FFmpeg 6.1.1).
   - `curl -fsS http://192.168.100.40:8088/api/agent/v1/openapi.json` → `200`, OpenAPI `3.1.0`.
3. **Media Export & Storage:**
   - Verify PNG/MP4/WebP/APNG export works with Chrome 155 + FFmpeg 6.1.1.
   - Verify `GET /api/agent/v1/storage/status` reports bounded temp ceiling without host paths.

---

## 5. Physical Elderberry Acceptance Checklist (Post-Kiwiberry Upgrade)

Execute on Elderberry (`192.168.100.77`, zero source repo access):

```bash
export SVA_REMOTE_URL="http://192.168.100.40:8088"
export SVA_REMOTE_TOKEN_FILE="$HOME/.config/sva-remote/kiwiberry.token"

# 1. Discover & fetch matching portable Agent Skill
sva-remote discover
sva-remote fetch-skill --dest "$HOME/.gemini/config/skills/svg-animator"

# 2. Verify authenticated MCP & workflow execution
sva-remote mcp --method tools/list
sva-remote mcp --tool workflow_init_project --args ... # using skill example
sva-remote mcp --tool workflow_execute_project --args '{"projectId":"elderberry-s30-test","approved":true}'

# 3. Stream rendered SVG & PNG artifact directly to Elderberry and verify
sva-remote export --workflow-project elderberry-s30-test --artifact-path <svg-rel> --format svg --out /tmp/elderberry-out.svg
sva-remote verify /tmp/elderberry-out.svg
sva-remote export --project-id 36 --format png --out /tmp/project36.png

# 4. Selective revision rerun & confirm Project 36 and unrelated projects remain unchanged
sva-remote mcp --tool workflow_rerun_target --args '{"projectId":"elderberry-s30-test","scope":"task:<taskKey>","approved":true,"supersedeApproved":true}'
sva-remote projects get --id 36
```

---

## 6. Tested Rollback Procedure

### Decision Thresholds for Immediate Rollback
Roll back immediately if ANY of the following occur:
- Service fails to start or `/api/system/health` fails.
- Any existing SQLite project (`5..36`) or component fails to load or loses data.
- Trusted LAN browser editing returns unexpected `401`/`403` errors after verifying `config.json`.
- Media export (`Chrome`/`FFmpeg`) regresses on Kiwiberry.

### Matched Restore Commands (Binary + Config + Optional DB Snapshot)
> **Note:** Stage 30 verified backward schema compatibility (`70aad1b` reads post-Stage 30 `studio_library.db` cleanly). Restore the SQLite backup if any unexpected DB mutation occurred; preserve any newly created post-rollout outputs in `~/failed-rollout-evidence/` for incident analysis.

```bash
STAMP="<BACKUP_UTC_STAMP>"
ssh nigel@192.168.100.40 "
  set -e
  BDIR=\"\$HOME/backups/pre-stage30-$STAMP\"
  cd \"\$BDIR\" && sha256sum -c SHA256SUMS.txt

  # Stop candidate service and confirm clean exit before restoring binary
  pkill -TERM -f '^/home/nigel/svg-animator' || true
  sleep 2
  if pgrep -af '^/home/nigel/svg-animator'; then echo 'ERROR: candidate still running'; exit 1; fi

  # Archive failed-rollout logs/evidence before restoring
  mkdir -p ~/failed-rollout-evidence
  cp -a ~/svg-animator.log ~/failed-rollout-evidence/ 2>/dev/null || true

  # Atomically restore matched binary & config (avoids ETXTBSY)
  cp -a \"\$BDIR/svg-animator\" ~/svg-animator.rollback && mv -f ~/svg-animator.rollback ~/svg-animator
  cp -a \"\$BDIR/config.json\" ~/config.json

  # If database rollback is required, clear WAL/SHM and restore verified SQLite backup:
  # rm -f ~/studio_library.db ~/studio_library.db-wal ~/studio_library.db-shm
  # cp -a \"\$BDIR/studio_library.db\" ~/studio_library.db

  cd ~
  nohup /home/nigel/svg-animator -serve :8088 </dev/null > ~/svg-animator.log 2>&1 &
  sleep 2
  curl -fsS http://127.0.0.1:8088/api/system/health && echo ''
  curl -fsS http://127.0.0.1:8088/api/projects | python3 -c 'import sys,json; p=json.load(sys.stdin); print(\"RESTORED_PROJECTS:\", len(p))'
"
```
