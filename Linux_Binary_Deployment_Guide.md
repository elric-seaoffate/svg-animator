# Deployment & Installation Guide: SVG Animator Studio (Linux)

SVG Animator Studio runs on Linux as a single self-contained native binary (`amd64` or `arm64`) with all web assets and the Go/WASM engine embedded and pure-Go SQLite persistence (`modernc.org/sqlite`).

It supports two operating modes from the same executable:

- **Desktop Mode (`--mode desktop`, default on desktop launch):** Binds strictly to localhost (`127.0.0.1:0`), opens your system browser (or Chromium `--app=` window if configured), enforces single-instance reuse, stores user data in XDG directories (`~/.config/svg-animator`, `~/.local/share/svg-animator`, `~/.cache/svg-animator`), and provides a **Quit** button in the Studio header for clean shutdown.
- **Server Mode (`--mode server`, automatic when `-serve`, `-host`, or `-port` is passed):** Headless server operation for Kiwiberry, home labs, or `systemd` services.

---

## 1. Optional Media Export Dependencies (Chromium & FFmpeg)

Ordinary SVG authoring, Low-Load animations, Still Canvas exports, Standalone HTML, Interactive Presentation HTML, `.sva` projects, and Live Presenter Mode work **without** Chromium or FFmpeg.

For rasterized video and animation exports (**MP4**, **Animated WebP**, **APNG**, **Draft Preview**, and audio inspection), install **FFmpeg** and **Google Chrome** (or native non-Snap **Chromium**):

```bash
sudo apt update
sudo apt install -y ffmpeg wget gnupg ca-certificates

wget -q -O - https://dl.google.com/linux/linux_signing_key.pub | sudo gpg --dearmor -o /usr/share/keyrings/google-chrome.gpg
echo "deb [arch=amd64 signed-by=/usr/share/keyrings/google-chrome.gpg] https://dl.google.com/linux/chrome/deb/ stable main" | sudo tee /etc/apt/sources.list.d/google-chrome.list
sudo apt update
sudo apt install -y google-chrome-stable
```

Avoid Snap-confined Chromium (`/snap/bin/chromium`) where possible, as Snap sandboxing restricts access to temporary render directories. Studio detects Snap Chromium and displays a notice in the Export modal.

You can also place an `ffmpeg` binary side-by-side in `<binary-dir>/bin/ffmpeg`, or configure explicit paths via `config.json` (`browser_path`, `ffmpeg_path`), environment variables (`SVG_ANIMATOR_BROWSER`, `SVG_ANIMATOR_FFMPEG`), or CLI flags (`-browser`, `-ffmpeg`).

---

## 2. Option A: Debian / Ubuntu Package (`.deb`) — Recommended for Desktop

### Install

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
sudo apt install ./svg-animator_1.3.0_amd64.deb
```

Launch **SVG Animator Studio** from your desktop application menu, or run:

```bash
svg-animator
```

### Upgrade

Install the newer `.deb` package over the existing installation:

```bash
sudo apt install ./svg-animator_<new-version>_amd64.deb
```

Your SQLite project library (`~/.local/share/svg-animator/studio_library.db`), configuration (`~/.config/svg-animator/config.json`), and recovery drafts are preserved untouched.

### Uninstall

```bash
sudo apt remove svg-animator
```

Uninstalling removes only program files and desktop shortcuts — **your projects and user data are never deleted automatically**. To remove user data manually afterwards (optional):

```bash
rm -rf ~/.local/share/svg-animator ~/.config/svg-animator ~/.cache/svg-animator ~/.local/state/svg-animator
```

---

## 3. Option B: Portable Linux Archive (`.tar.gz`)

```bash
tar -xzf svg-animator_1.3.0_linux_amd64.tar.gz
cd svg-animator-1.3.0-linux-amd64
./svg-animator
```

To run in headless Server Mode on port `8088`:

```bash
./svg-animator -serve :8088
```

---

## 4. Option C: Linux Server & Kiwiberry Upgrade

Existing working-directory server deployments (such as `/home/nigel/svg-animator -serve :8088`) are preserved automatically: when `-serve` is used and `studio_library.db` or `config.json` exists in the working directory, SVG Animator Studio continues using that directory without migrating or modifying user data.

Use the non-destructive upgrade script included in the portable archive:

```bash
./install-linux-server.sh --binary ./svg-animator --target /home/nigel/svg-animator
```

### Optional `systemd` Service

The `.deb` package installs `/lib/systemd/system/svg-animator.service` and `/lib/systemd/system/svg-animator@.service` (disabled by default):

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now svg-animator@8088
sudo systemctl status svg-animator@8088
sudo journalctl -u svg-animator@8088 -f
```

---

## 5. Verification & Diagnostics

Check version and embedded build metadata:

```bash
svg-animator -version
```

Inspect runtime health and detected Chromium/FFmpeg dependencies while running:

```bash
curl -s http://127.0.0.1:8088/api/system/health
curl -s http://127.0.0.1:8088/api/system/diagnostics
```

---

## 6. Deployed Configuration & Security Features (`access_policy`, `output_storage`, `-print-config` & Remote AI)

> **Availability:** Deployed on Kiwiberry (`v1.4.0-main`, Stage 34A `6b59ef0`) from merged `main`. Stage 35 candidate branch (`stage35-comprehensive-platform-audit`, pending owner merge/deployment approval) additionally adds `-export-skill-bundle <path>`, Chrome 155 small-viewport multi-frame export fixes (`TODO-RAST-001`), and the in-app **Server Access Policy & Output Storage** summary card (`TODO-S27-005`).

- **Inspect Effective Configuration Before Starting:**
  ```bash
  ./svg-animator -mode server -config /path/to/config.json -print-config
  ```
  Prints non-secret resolved paths (`config.file`, `sqliteDb`, `workflowsRoot`, `tokenStoreFile`, `aiConfigFile`), validates `access_policy`, and exits `0` (or `1` on invalid config/CIDR).
- **Trusted-LAN `access_policy`:** Non-loopback requests default to `"authenticated"` when `access_policy.mode` is unset. For trusted LAN Studio browsers, explicitly configure `"mode": "cidr_allowlist"` with `"allowed_cidrs": ["192.168.100.0/24"]` and `"allow_lan_ai_config": false`. Proxied requests carrying `X-Forwarded-For` / `X-Real-IP` / `Forwarded` never inherit unauthenticated CIDR trust.
- **Scoped Bearer Tokens (Hot-Reloading):**
  ```bash
  ./svg-animator -config /path/to/config.json -workflow-token-create "remote-agent" \
    -workflow-scopes "workflow:discover,workflow:validate,workflow:modify,workflow:execute,workflow:artifacts:read"
  ```
  `TokenManager` automatically reloads `workflow_tokens.json` on disk change with zero restart required.
- **WAL-Safe SQLite Backups (No `sqlite3` CLI Required):** Use `python3` `sqlite3.Connection.backup()` before upgrading. See [docs/stage30-consolidation/KIWIBERRY-ROLLOUT-PACKAGE.md](docs/stage30-consolidation/KIWIBERRY-ROLLOUT-PACKAGE.md) for the complete preflight, backup, upgrade, and rollback runbook.

---

## 7. Reverse-Proxy Support, Browser Studio Auth & Visual Applet Studio (Stages 32–34A)

> **Availability:** Merged into `main` (`6b59ef0`) and deployed on Kiwiberry (`192.168.100.40:8088`, fronted by Raisin `192.168.100.9` at canonical `https://echo4svg.seaoffate.net`).

When placing SVG Animator behind an Nginx, Apache, Caddy, or Cloudflare TLS reverse proxy:

1. **Configure Explicit Proxy Trust (`access_policy.trusted_proxies`):**
   - Never rely on forwarding headers from arbitrary peers. List only the exact proxy IP(s)/CIDR(s) connecting to SVG Animator (e.g., `"trusted_proxies": ["192.168.100.9/32"]`) and list allowed public origin(s) in `"external_origins": ["https://svg.example.net"]`.
   - Under `cidr_allowlist`, requests arriving from `trusted_proxies` (or carrying `X-Forwarded-For` / `X-Real-IP` / `Forwarded`) **never** inherit unauthenticated LAN or loopback privileges (`403` on `/api/projects*` until signed in or authenticated with Bearer), while public discovery (`/api/agent/v1/discovery`, `/openapi.json`, `/skill/*`, `/api/system/health`) and static Studio assets load cleanly (`200 OK`).
   - Conflicting or malformed `X-Forwarded-For`, `X-Real-IP`, `Forwarded`, `X-Forwarded-Proto`, or `X-Forwarded-Host` headers from a trusted proxy fail closed (`400 INVALID_PROXY_HEADERS`).

2. **Provision Browser Studio Users (Human UI):**
   ```bash
   # Pass password via stdin or env var (never as a CLI argument):
   svg-animator -config /path/to/config.json -studio-user-create "alice" -studio-user-role "editor" -studio-password-stdin
   svg-animator -config /path/to/config.json -studio-user-list
   ```
   - Human users sign in through `/api/auth/login` using PBKDF2-SHA256 (`600,000` iterations), receiving an `HttpOnly`, `SameSite=Lax` session cookie (with `Secure` automatically enabled when `X-Forwarded-Proto: https` arrives from `trusted_proxies`) and an in-memory per-session `X-CSRF-Token`.
   - Only `role: "admin"` Studio sessions can modify `POST /api/ai/config`, while `/api/workflow/v1/*`, `/api/agent/v1/mcp`, and `/api/workflow/v1/tokens*` remain strictly blocked for browser cookies (Bearer/loopback only).
   - Optional upstream proxy identity (`trusted_proxy_auth`) can validate `Remote-User` + `shared_secret_header`/`shared_secret_env` ONLY from `trusted_proxies`.

3. **Nginx Reverse-Proxy Recommendations:**
   - Set `proxy_buffering off;`, `proxy_request_buffering off;`, `proxy_read_timeout 300s;`, `client_max_body_size 50M;`, and pass `Host`, `X-Real-IP`, `X-Forwarded-For`, `X-Forwarded-Proto`, `X-Forwarded-Host`. See [docs/stage32-reverse-proxy/KIWIBERRY-STAGE32-ROLLOUT.md](docs/stage32-reverse-proxy/KIWIBERRY-STAGE32-ROLLOUT.md) for full configuration and rollback instructions.

4. **Visual Applet Studio & Compiled Go Applets (Stages 33–34A):**
   - Click **`🧩 Applets`** in the Studio header (or **`🧩 Edit Applet Parameters...`** on a selected applet group) to browse `cpu-server-status`, `network-link-status`, and `server-rack-status`, preview non-mutating Go SVG renders (`Applet.Preview`), create/update instances in place with single-step Undo/Redo, and export DT-safe SVG/Widget/`.sva` packages.
   - List installed applets or invoke them directly from the Linux CLI:
     ```bash
     /home/nigel/svg-animator -applet-list
     /home/nigel/svg-animator -applet-invoke cpu-server-status -applet-instance srv-01 \
       -applet-params '{"cpuPercent":78,"serverName":"KIWIBERRY-01"}' \
       -applet-out srv.svg -applet-sva srv.sva -applet-dt-safe
     ```
   - Over HTTP/HTTPS, `GET /api/agent/v1/applets` and `GET /api/agent/v1/applets/{id}` are public read-only discovery endpoints, while `POST .../validate` & `POST .../preview` (`workflow:validate`), `POST .../invoke` (`workflow:execute`), MCP tools (`applet_list`, `applet_get`, `applet_invoke`), and native workflow / AI skill `applet.invoke` obey trailing-slash-normalized `access_policy` and Studio CSRF protections.
