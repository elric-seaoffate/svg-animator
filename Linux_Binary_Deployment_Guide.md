# Self-Hosted Installation & Deployment Guide: SVG Animator Studio (Linux)

> **Complete Installation Manual:** For step-by-step guides covering Linux Server, Linux Desktop, First-Run Verification, Configuration & Security, Upgrades, Backups, Uninstallation, Troubleshooting, and the full Package Manifest, see [`docs/installation/README.md`](docs/installation/README.md).

SVG Animator Studio runs on Linux as a self-contained native Go binary (`amd64` or `arm64`) with all web assets, the authoritative Go/WASM scene engine, and pure-Go SQLite persistence (`modernc.org/sqlite`) compiled into one executable. No Go toolchain, Node.js, Python, or external database server is required.

The same executable supports two operating modes:

1. **Linux Server Mode (`--mode server`):** A long-running background `systemd` service bound safely to `127.0.0.1:8088` by default, with optional authenticated LAN or TLS reverse-proxy access.
2. **Linux Desktop Mode (`--mode desktop`):** A non-root local desktop application launched from your application menu or terminal that binds strictly to an ephemeral loopback port (`127.0.0.1:0`), opens Studio in your browser, enforces single-instance reuse, and stores user data in standard XDG directories.

---

## 1. Download & Verify Integrity

Download the archive for your architecture (`amd64` or `arm64`) along with `SHA256SUMS.txt`, and verify checksums before installing:

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
```

Available Linux distribution packages:

| Package | Intended Use |
|---|---|
| `svg-animator_<version>_linux_amd64.tar.gz` | Linux Server Mode & portable install (`svg-animator`, `bin/sva-remote`, `install-linux-server.sh`, hardened `systemd` units, example configs, Agent Skill ZIP) |
| `svg-animator_<version>_linux_desktop_amd64.tar.gz` | Non-root Linux Desktop Mode launcher (`install-linux-desktop.sh`, `.desktop` file, icon, `.sva` MIME type) |
| `svg-animator_<version>_amd64.deb` | Debian / Ubuntu system package (Desktop menu integration + hardened `systemd` unit, disabled by default) |

---

## 2. Linux Server Mode (Administrator `systemd` Installation)

### 2.1 Fresh Installation from `.tar.gz`

Extract the archive and run the included administrator installation helper:

```bash
tar -xzf svg-animator_<version>_linux_amd64.tar.gz
cd svg-animator-<version>-linux-amd64

# Preview planned changes without modifying the host
sudo ./install-linux-server.sh --install --dry-run

# Install binaries, dedicated unprivileged svg-animator user, first-run localhost_only config, and hardened systemd unit
sudo ./install-linux-server.sh --install --enable --start
```

What this installs by default:

- **Binaries:** `/usr/local/bin/svg-animator` and `/usr/local/bin/sva-remote`
- **Service Account:** Dedicated unprivileged system user `svg-animator` (`HOME=/nonexistent`, nologin shell)
- **Configuration:** `/etc/svg-animator/config.json` (generated automatically via `-init-config` with conservative `"host": "127.0.0.1"`, `"port": 8088`, `"access_policy": {"mode": "localhost_only"}`)
- **Persistent Data:** `/var/lib/svg-animator/studio_library.db` and workflow workspaces
- **Cache & Render Workspace:** `/var/cache/svg-animator` (automatically honored via `CACHE_DIRECTORY`)
- **Hardened Unit:** `/etc/systemd/system/svg-animator.service` (`NoNewPrivileges=true`, `ProtectSystem=strict`, `ProtectHome=true`, `PrivateTmp=true`, `CapabilityBoundingSet=`, `KillSignal=SIGTERM`). When installing inside an unprivileged LXC container (detected automatically via `systemd-detect-virt --container`), `install-linux-server.sh` automatically switches to container-compatible hardening so `systemd` starts cleanly without `226/NAMESPACE` errors while keeping dedicated-user execution, `NoNewPrivileges=true`, empty capabilities, and `UMask=0027`.

### 2.2 Alternative: Debian / Ubuntu `.deb` Package

```bash
sudo apt install ./svg-animator_<version>_amd64.deb
```

The `.deb` package installs `/usr/bin/svg-animator`, `/usr/bin/sva-remote`, desktop shortcuts, and `/lib/systemd/system/svg-animator.service` (disabled by default). When installed inside an unprivileged container (such as LXC), the package's `postinst` script automatically adds `/etc/systemd/system/svg-animator.service.d/container-compat.conf` to avoid `226/NAMESPACE` errors. To enable the background server:

```bash
sudo systemctl enable --now svg-animator.service
```

### 2.3 Verify Service Health & Logs

```bash
sudo systemctl status svg-animator.service
sudo journalctl -u svg-animator.service -n 50 --no-pager
curl -s http://127.0.0.1:8088/api/system/health
curl -s http://127.0.0.1:8088/api/system/diagnostics
```

You can also run the built-in zero-dependency functional self-test before exposing the service:

```bash
svg-animator -smoke-test
```

### 2.4 Accessing Studio Safely Over a LAN or Behind a Reverse Proxy

By default, Server Mode listens only on `127.0.0.1:8088` (`localhost_only`) with AI disabled and no preconfigured accounts or tokens.

#### Option A: Behind an HTTPS Reverse Proxy (Recommended for Remote/Team Access)

1. Provision at least one Studio administrator account (password is read via stdin, never passed on the command line):
   ```bash
   sudo -u svg-animator svg-animator -config /etc/svg-animator/config.json \
     -studio-user-create "admin" -studio-user-role "admin" -studio-password-stdin
   ```
2. Update `/etc/svg-animator/config.json` using `/usr/local/share/svg-animator/config.lan-example.json` (or `/usr/share/svg-animator/config.lan-example.json` for `.deb`) as a template:
   - Set `"access_policy.mode": "authenticated"`.
   - Set `"access_policy.trusted_proxies"` to the exact IP/CIDR of your reverse proxy (for example `["127.0.0.1/32"]` or `["10.0.0.10/32"]`).
   - Set `"access_policy.external_origins"` to your public HTTPS URL (for example `["https://svg-animator.example.com"]`).
3. Validate the configuration before restarting:
   ```bash
   sudo -u svg-animator svg-animator --mode server -config /etc/svg-animator/config.json -print-config
   sudo systemctl restart svg-animator.service
   ```
4. In Nginx, disable response buffering for streaming exports and forward standard headers:
   ```nginx
   proxy_buffering off;
   proxy_request_buffering off;
   proxy_read_timeout 300s;
   client_max_body_size 50M;
   proxy_set_header Host $host;
   proxy_set_header X-Real-IP $remote_addr;
   proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
   proxy_set_header X-Forwarded-Proto $scheme;
   proxy_set_header X-Forwarded-Host $host;
   ```

#### Option B: Trusted Private LAN (`cidr_allowlist`)

For a closed home or lab subnet without browser login, set `"host": "0.0.0.0"`, `"access_policy.mode": "cidr_allowlist"`, `"allowed_cidrs": ["192.168.1.0/24"]`, and `"allow_lan_ai_config": false`. Proxied requests carrying `X-Forwarded-For` / `X-Real-IP` / `Forwarded` never inherit unauthenticated CIDR trust.

#### Optional Remote AI / MCP Scoped Bearer Tokens

External AI agents and `sva-remote` authenticate with least-privilege scoped Bearer tokens (`workflow_tokens.json` hot-reloads automatically):

```bash
sudo -u svg-animator svg-animator -config /etc/svg-animator/config.json \
  -workflow-token-create "ci-agent" \
  -workflow-scopes "workflow:discover,workflow:validate,workflow:modify,workflow:execute,workflow:artifacts:read"
```

### 2.5 Backup, Non-Destructive Upgrade & Uninstall

#### WAL-Safe SQLite Backup (No `sqlite3` CLI Required)

```bash
sudo python3 -c "
import sqlite3
src = sqlite3.connect('/var/lib/svg-animator/studio_library.db')
dst = sqlite3.connect('/tmp/studio_library_backup.db')
src.backup(dst)
dst.close(); src.close()
"
```

#### Upgrade (Preserves Database, Config & Tokens)

```bash
tar -xzf svg-animator_<new-version>_linux_amd64.tar.gz
cd svg-animator-<new-version>-linux-amd64
sudo ./install-linux-server.sh --upgrade --start
```

The helper replaces binaries atomically, validates your existing `/etc/svg-animator/config.json` with `-print-config`, restarts the service, and never overwrites `studio_library.db`, `config.json`, `studio_users.json`, or `workflow_tokens.json`.

#### Uninstall (Data-Preserving by Default)

```bash
sudo ./install-linux-server.sh --uninstall
```

This stops/disables the service and removes installed binaries and the unit file while keeping `/var/lib/svg-animator` and `/etc/svg-animator` intact. Pass `--purge-data` only if you intentionally want to erase all saved projects and configuration.

---

## 3. Linux Desktop Mode (Non-Root User Installation)

Linux Desktop Mode requires **no root privileges** and **no Electron runtime**.

### 3.1 Install

```bash
tar -xzf svg-animator_<version>_linux_desktop_amd64.tar.gz
cd svg-animator-desktop-<version>-linux-amd64
./install-linux-desktop.sh
```

This installs:

- `~/.local/bin/svg-animator` and `~/.local/bin/sva-remote`
- `~/.local/share/applications/svg-animator.desktop` (application menu entry)
- `~/.local/share/icons/hicolor/scalable/apps/svg-animator.svg`
- `~/.local/share/mime/packages/svg-animator.xml` (`.sva` project file association)

Launch **SVG Animator Studio** from your desktop application menu, or run:

```bash
~/.local/bin/svg-animator --mode desktop
```

- Binds strictly to `127.0.0.1` on an available local port (falls back automatically if a pinned port is busy).
- Repeated launches reuse the running Studio instance via `instance.lock` instead of spawning duplicates.
- Click **Quit** in the Studio header (or press `Ctrl+C` in terminal) to shut down cleanly.
- Stores projects in `~/.local/share/svg-animator/studio_library.db`, settings in `~/.config/svg-animator/config.json`, and temporary render files in `~/.cache/svg-animator/`.

### 3.2 Upgrade & Uninstall (Desktop Mode)

- **Upgrade:** Extract the newer desktop archive and re-run `./install-linux-desktop.sh`. Your XDG project database and settings are preserved untouched.
- **Uninstall:** Run `./uninstall-linux-desktop.sh`. Binaries and launcher files are removed while `~/.local/share/svg-animator` and `~/.config/svg-animator` are kept intact (pass `--purge-data` only to erase user data).

---

## 4. Optional Third-Party Dependencies (Browser & FFmpeg)

SVG authoring, Low-Load animations, compiled Go Applets, `.sva` projects, Standalone HTML, Interactive Presentations, Widget packages, native YAML/JSON workflows, and MCP work **without** Chrome/Chromium or FFmpeg.

For rasterized media exports (**MP4**, **Animated WebP**, **APNG**, **PNG/JPEG/WebP**, **Draft Preview**, and audio tracks), install **FFmpeg** and **Google Chrome** (or native non-Snap **Chromium**) independently from your OS repositories:

```bash
sudo apt update
sudo apt install -y ffmpeg chromium
```

Avoid Snap-confined Chromium (`/snap/bin/chromium`) where possible, as Snap confinement restricts access to temporary render workspaces. You can configure explicit paths via `config.json` (`browser_path`, `ffmpeg_path`), environment variables (`SVG_ANIMATOR_BROWSER`, `SVG_ANIMATOR_FFMPEG`), or CLI flags (`-browser`, `-ffmpeg`).

Neither FFmpeg nor any browser binary is bundled with SVG Animator Studio. See `LICENSE` and `THIRD_PARTY_NOTICES.md` for full licensing details.

---

## 5. Built-In Visual Applet Studio & AI Assistant Notes

- **Visual Applet Studio:** Click **Applets** in the Studio header to browse, preview, place, and edit compiled Go applets (`cpu-server-status`, `network-link-status`, `server-rack-status`), or run them from the CLI:
  ```bash
  svg-animator -applet-list
  svg-animator -applet-invoke cpu-server-status -applet-instance srv-01 \
    -applet-params '{"cpuPercent":74,"serverName":"APP-01"}' \
    -applet-out srv-01.svg -applet-sva srv-01.sva
  ```
- **Optional AI Assistant:** Disabled and completely offline by default. You may optionally connect a local OpenAI-compatible/Ollama provider or a remote API in **AI Settings**; no cloud account or telemetry is ever required.
