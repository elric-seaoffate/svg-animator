# Kiwiberry Stage 32 Deployment & Rollback Record (`https://echo4svg.seaoffate.net`)

> **Status:** Stage 32 merged into `main` (`9f01ee5`) and **deployed on Kiwiberry (`192.168.100.40:8088`, PID `1979605`, binary SHA-256 `5c66a468...`)**, fronted by **`raisin` (`192.168.100.9`, Nginx `/etc/nginx/sites-enabled/16-kiwiberry-svg.conf`)** at canonical external URL **`https://echo4svg.seaoffate.net`**. Pre-upgrade WAL-consistent backup saved at `/home/nigel/backups/pre-stage32-20261222T061144Z/` (6/6 SHA-256 OK).

### Remaining Owner Actions After Deployment
1. **Provision Studio admin account on Kiwiberry (zero restart required — `studio_users.json` hot-reloads):**
   ```bash
   ssh nigel@192.168.100.40 '/home/nigel/svg-animator -config /home/nigel/config.json -studio-user-create nigel -studio-user-role admin -studio-password-stdin'
   ```
   (Enter password >= 10 characters cleanly on stdin; `/home/nigel/studio_users.json` is written atomically with `0600` permissions.)
2. **Optional Raisin Nginx additions (`/etc/nginx/sites-enabled/16-kiwiberry-svg.conf`):** Add inside `location /` (preserving existing TLS, bot-blocker, error-handler, `Host`, `X-Real-IP`, `X-Forwarded-For`, `X-Forwarded-Proto`, and 300s timeouts):
   ```nginx
   proxy_set_header X-Forwarded-Host $host;
   proxy_buffering off;
   proxy_request_buffering off;
   ```
3. **Secondary hostname `e3animator.seaoffate.net`:** Kiwiberry's `external_origins: ["https://echo4svg.seaoffate.net"]` strictly rejects login and cross-origin mutations targeting `e3animator.seaoffate.net` (`403` at backend; `405` when Raisin `error_page` intercepts `POST`). On `raisin`, either redirect `e3animator.seaoffate.net` (`return 301 https://echo4svg.seaoffate.net$request_uri;`) or remove it from `server_name` if no longer needed.

---

## 1. Preserved Invariants

During any Stage 32 upgrade on Kiwiberry:
- Preserve SQLite library `/home/nigel/studio_library.db` (all `17` historical projects `[5..20, 36]` and reusable component definitions).
- Preserve `access_policy.mode: "cidr_allowlist"` (`192.168.100.0/24`, `allow_lan_ai_config: false`) for existing LAN Studio users.
- Preserve `/home/nigel/workflow_tokens.json` (including scoped Elderberry token) and `/home/nigel/workflows/`.
- Preserve `ai_config.json` and Kiwiberry Chrome/FFmpeg detection.
- Never alter `raisin` DNS, firewall, or Cloudflare routing from this host without explicit owner approval.

---

## 2. Step-by-Step Deployment Procedure

### Step 1 — Confirm External Proxy Hostname & Prepare `config.json`
Confirm the exact external HTTPS hostname configured on `raisin` (`192.168.100.9`, e.g., `https://<svg-host>.seaoffate.net`). Add `trusted_proxies` and `external_origins` to a staged copy of `/home/nigel/config.json`:

```json
{
  "host": "0.0.0.0",
  "port": 8088,
  "data_dir": ".",
  "access_policy": {
    "mode": "cidr_allowlist",
    "allowed_cidrs": ["192.168.100.0/24"],
    "allow_lan_ai_config": false,
    "trusted_proxies": ["192.168.100.9/32"],
    "external_origins": ["https://<CONFIRMED-HOST>.seaoffate.net"],
    "session_ttl_hours": 8,
    "session_idle_minutes": 120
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

### Step 2 — Review Existing Proxy Trust & Nginx Settings on `raisin` (Owner/Admin)
Verify the Nginx vhost on `raisin` forwards standard proxy headers and disables response buffering for streaming exports:

```nginx
location / {
    proxy_pass http://192.168.100.40:8088;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Host $host;
    proxy_buffering off;
    proxy_request_buffering off;
    proxy_read_timeout 300s;
    proxy_send_timeout 300s;
    client_max_body_size 50M;
}
```
> If traffic arrives through Cloudflare before hitting `raisin`, either configure Nginx `set_real_ip_from` / `real_ip_header CF-Connecting-IP` on `raisin`, or include the exact trusted upstream proxy CIDRs alongside `192.168.100.9/32` so right-to-left peeling resolves the real client IP without false `X-Real-IP` vs `X-Forwarded-For` conflicts.

### Step 3 — Configuration Preflight (Zero Downtime)
Upload candidate binary to `/home/nigel/svg-animator.new` (`chmod 755`) and validate the staged config **before** touching the running server:

```bash
/home/nigel/svg-animator.new -mode server -config /home/nigel/config.json.stage32 -print-config
```
Verify exit status `0`, `"sqliteDb": "/home/nigel/studio_library.db"`, `"trustedProxies": ["192.168.100.9/32"]`, and `"studioUsersFile": "/home/nigel/studio_users.json"`.

### Step 4 — SQLite WAL-Consistent Backup & Step 5 — Binary/Config Backup
```bash
TS=$(date -u +%Y%m%dT%H%M%SZ)
BDIR="/home/nigel/backups/pre-stage32-${TS}"
mkdir -p "$BDIR" && chmod 700 "$BDIR"

python3 - <<PY
import sqlite3
src = sqlite3.connect('/home/nigel/studio_library.db', timeout=30.0)
dst = sqlite3.connect('${BDIR}/studio_library.db')
src.backup(dst)
src.close()
assert dst.execute('PRAGMA integrity_check;').fetchall() == [('ok',)]
dst.close()
PY

cp -a /home/nigel/svg-animator "$BDIR/svg-animator"
cp -a /home/nigel/config.json "$BDIR/config.json"
cp -a /home/nigel/ai_config.json "$BDIR/ai_config.json" 2>/dev/null || true
cp -a /home/nigel/workflow_tokens.json "$BDIR/workflow_tokens.json" 2>/dev/null || true
cp -a /home/nigel/studio_users.json "$BDIR/studio_users.json" 2>/dev/null || true
tar -czf "$BDIR/workflows-backup.tar.gz" -C /home/nigel workflows
(cd "$BDIR" && sha256sum * > SHA256SUMS.txt && sha256sum -c SHA256SUMS.txt)
```

### Step 6 — Provision Browser Studio User(s) & Swap Candidate
```bash
# Provision browser login account safely via stdin (password never enters argv or shell history)
read -rs -p "Studio password (>=10 chars): " SVA_PW && echo
printf '%s\n' "$SVA_PW" | /home/nigel/svg-animator.new -config /home/nigel/config.json.stage32 \
  -studio-user-create "nigel" -studio-user-role "admin" -studio-password-stdin
unset SVA_PW

pkill -TERM -f '/home/nigel/svg-animator -mode server' || true
sleep 2
mv /home/nigel/config.json.stage32 /home/nigel/config.json
mv /home/nigel/svg-animator.new /home/nigel/svg-animator
cd /home/nigel && nohup /home/nigel/svg-animator -mode server -config /home/nigel/config.json -serve :8088 </dev/null > /home/nigel/svg-animator.log 2>&1 &
```

### Step 7 — Direct LAN Smoke Tests (From Trusted LAN Host)
1. `curl -sf http://192.168.100.40:8088/api/system/health` -> `200`, `status: "ok"`.
2. `curl -sf http://192.168.100.40:8088/api/projects` -> all `17` historical projects intact.
3. `curl -s http://192.168.100.40:8088/api/auth/session` -> `"authMethod":"lan","loginRequired":false`.
4. Open `http://192.168.100.40:8088/` in a LAN browser and confirm Studio loads and saves with zero login prompt.

### Step 8 — Proxied Authenticated Browser Tests (Via Confirmed HTTPS Hostname)
1. Open `https://<CONFIRMED-HOST>.seaoffate.net/` externally (outside LAN / through `raisin`) -> verify **200 OK** HTML/JS load and automatic Studio Sign-In modal appears (`GET /api/projects` returns `403` before login).
2. Sign in with provisioned Studio account -> verify `Set-Cookie: sva_studio_session=...; HttpOnly; SameSite=Lax; Secure`, edit/save test project, reload, and sign out (`POST /api/auth/logout` -> subsequent `GET /api/projects` returns `403`).

### Step 9 — Proxied External AI Agent Tests (`sva-remote`)
```bash
sva-remote --url "https://<CONFIRMED-HOST>.seaoffate.net" discover
sva-remote --url "https://<CONFIRMED-HOST>.seaoffate.net" fetch-skill --dest /tmp/s32-skill-check
sva-remote --url "https://<CONFIRMED-HOST>.seaoffate.net" mcp --method tools/list
```
Verify `trustedProxiesConfigured: true`, skill SHA-256 verification succeeds, MCP `tools/list` returns all 19 tools with valid Bearer token, and `/api/workflow/v1/tokens` remains `403` from outside loopback.

### Step 10 — Proxy-Spoofing Negative Tests
From an untrusted external host or forged header probe against Kiwiberry:
- Send `GET http://192.168.100.40:8088/api/projects` with `X-Forwarded-For: 127.0.0.1` -> expect `403 ACCESS_POLICY_DENIED`.
- Send conflicting `X-Forwarded-For` + `Forwarded` headers -> expect `400 INVALID_PROXY_HEADERS`.
- Verify Bearer cookie cannot call `POST /api/agent/v1/mcp` (`401 UNAUTHORIZED`).

### Step 11 — Streaming Output Verification & Rollback Procedure
- Stream an SVG export via `sva-remote --url "https://<CONFIRMED-HOST>.seaoffate.net" export --format svg --delivery stream ...` and confirm `X-Accel-Buffering: no`, `Cache-Control: no-store`, `Content-Security-Policy: sandbox`, and `X-Artifact-SHA256` verification.
- **Rollback (if any check fails):**
  ```bash
  pkill -TERM -f '/home/nigel/svg-animator -mode server' || true
  sleep 2
  BDIR="/home/nigel/backups/pre-stage32-<TIMESTAMP>"
  (cd "$BDIR" && sha256sum -c SHA256SUMS.txt)
  cp -a "$BDIR/svg-animator" /home/nigel/svg-animator
  cp -a "$BDIR/config.json" /home/nigel/config.json
  rm -f /home/nigel/studio_library.db-wal /home/nigel/studio_library.db-shm
  cp -a "$BDIR/studio_library.db" /home/nigel/studio_library.db
  cd /home/nigel && nohup /home/nigel/svg-animator -mode server -config /home/nigel/config.json -serve :8088 </dev/null > /home/nigel/svg-animator.log 2>&1 &
  ```
