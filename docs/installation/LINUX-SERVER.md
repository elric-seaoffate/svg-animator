# Linux Server Installation Guide (`systemd`)

This guide walks a Linux system administrator through installing, configuring, verifying, upgrading, and uninstalling **SVG Animator Studio** as a persistent, unprivileged `systemd` service on a self-hosted Linux server.

> **Desktop users:** You do **not** need `systemd` or `sudo` to run SVG Animator Studio on a personal Linux desktop. Follow [Linux Desktop Installation](./LINUX-DESKTOP.md) instead.

---

## 1. Requirements & Supported Environments

- **Operating System:** 64-bit Linux (`amd64` verified; `arm64` cross-built and archive-verified) with `systemd` (Debian 11/12/13, Ubuntu 22.04/24.04 LTS, or compatible distributions).
- **Hardware:** 2 CPU cores and 1 GB RAM minimum (2 GB+ RAM recommended if using optional headless Chrome/FFmpeg video exports).
- **Privileges:** Commands prefixed with `sudo` require administrator privileges. Commands without `sudo` run as an ordinary user.
- **External Runtimes Required:** None (no Go, Node.js, Python, or external database server required).
- **Optional Export Tools (Not Bundled):** Native non-Snap `chromium` or `google-chrome-stable` and `ffmpeg` if you plan to render MP4, Animated WebP, APNG, or server-side PNG exports.

---

## 2. Download & Verify Checksums

Download the server archive and `SHA256SUMS.txt` into a temporary working folder, then verify the SHA-256 digest before extracting:

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
```

**Expected result:**

```text
svg-animator_<version>_linux_amd64.tar.gz: OK
```

Do not continue if checksum verification reports `FAILED`.

---

## 3. Extract the Server Archive

```bash
tar -xzf svg-animator_<version>_linux_amd64.tar.gz
cd svg-animator-<version>-linux-amd64
ls -la
```

**Expected files inside the extracted directory:**

- `svg-animator` — Main Studio server, CLI, workflow, and MCP executable
- `bin/sva-remote` — Optional standalone remote client CLI
- `install-linux-server.sh` — Non-destructive server install/upgrade/uninstall helper
- `packaging/linux/svg-animator.service` & `svg-animator@.service` — Hardened `systemd` unit files
- `packaging/linux/config.server.example.json` & `config.lan-example.json` — Validated configuration templates
- `svg-animator-skill-<version>.zip` — Matching portable Agent Skill bundle
- `LICENSE`, `THIRD_PARTY_NOTICES.md`, `Linux_Binary_Deployment_Guide.md`, and `docs/installation/`

---

## 4. Install as a Hardened `systemd` Service

### Step 4.1 — Preview the Installation (Dry Run)

Run `--dry-run` first to inspect every directory, file, and service action without making any changes:

```bash
sudo ./install-linux-server.sh --install --dry-run
```

### Step 4.2 — Execute the Installation

Install the binaries, dedicated unprivileged `svg-animator` system account, conservative first-run configuration, and hardened `systemd` unit, then enable on boot and start immediately:

```bash
sudo ./install-linux-server.sh --install --enable --start
```

**What this installer creates:**

| Component | Default Location | Purpose |
|---|---|---|
| Main executable | `/usr/local/bin/svg-animator` | Studio HTTP server, Go/WASM engine, CLI & MCP |
| Remote CLI | `/usr/local/bin/sva-remote` | Optional remote client |
| Shared docs & examples | `/usr/local/share/svg-animator/` | Example configs, Skill ZIP, licence notices |
| Service account | `svg-animator:svg-animator` | Dedicated unprivileged system user (`HOME=/nonexistent`, nologin shell) |
| Configuration file | `/etc/svg-animator/config.json` | Generated via `-init-config` (`127.0.0.1:8088`, `localhost_only`, mode `0640`); existing configs are never overwritten |
| Persistent data directory | `/var/lib/svg-animator/` | Stores `studio_library.db` (SQLite WAL) and workflow workspaces |
| Cache & render workspace | `/var/cache/svg-animator/` | Passed via `CACHE_DIRECTORY` so `HOME=/nonexistent` never causes write errors |
| `systemd` unit | `/etc/systemd/system/svg-animator.service` | Hardened unit (`NoNewPrivileges=true`, `CapabilityBoundingSet=`, `UMask=0027`, `KillSignal=SIGTERM`) |

> **Unprivileged Container Compatibility (LXC/Proxmox):** On bare-metal and VM hosts, `install-linux-server.sh` enables full mount-namespace sandboxing (`ProtectSystem=strict`, `ProtectHome=true`, `PrivateTmp=true`, `ReadWritePaths=...`). When running inside an unprivileged container (detected automatically via `systemd-detect-virt --container`), it omits mount-namespace directives so `systemd` starts cleanly without `226/NAMESPACE` errors while keeping dedicated-user execution, `NoNewPrivileges=true`, empty capabilities, and `UMask=0027`.

### Alternative: Debian / Ubuntu `.deb` Package

On Debian or Ubuntu systems you may install the `.deb` package instead of the `.tar.gz` archive:

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
sudo apt install ./svg-animator_<version>_amd64.deb
```

The `.deb` package installs binaries to `/usr/bin/svg-animator` and `/usr/bin/sva-remote`, seeds `/etc/svg-animator/config.json` if absent, creates the `svg-animator` system user, installs `/lib/systemd/system/svg-animator.service` (disabled by default), and automatically adds a container-compatibility drop-in under `/etc/systemd/system/svg-animator.service.d/container-compat.conf` if installed inside a container. Enable and start the service with:

```bash
sudo systemctl enable --now svg-animator.service
```

---

## 5. Verify Service Health, Logs & Boot Enablement

### 5.1 Check `systemd` Status & Boot State

```bash
sudo systemctl status svg-animator.service --no-pager
systemctl is-active svg-animator.service
systemctl is-enabled svg-animator.service
```

**Expected result:** `active` and `enabled`, with the process running as user `svg-animator` (not `root`).

### 5.2 Inspect Journal Logs

```bash
sudo journalctl -u svg-animator.service -n 30 --no-pager
```

**Expected result:** A clear startup banner displaying the version, `server` mode, Studio URL (`http://127.0.0.1:8088/`), config/data/database paths, `localhost_only` access policy, and shutdown instructions.

### 5.3 Verify HTTP Health & Built-In Smoke Test

```bash
curl -sS http://127.0.0.1:8088/api/system/health
curl -sS http://127.0.0.1:8088/api/system/diagnostics
```

**Expected result:** `{"app":"svg-animator","mode":"server","pid":...,"status":"ok","version":"..."}` and a JSON diagnostics report listing optional Chrome/FFmpeg availability.

Run the built-in zero-dependency self-test (uses an isolated temporary directory and does not affect your running service):

```bash
/usr/local/bin/svg-animator -smoke-test
```

**Expected result:** `SMOKE TEST PASSED` (note: `optional_raster_png` reports `SKIP` if no headless browser is installed, which is expected on minimal servers).

---

## 6. Service Control (Start, Stop, Restart)

```bash
# Restart the service cleanly
sudo systemctl restart svg-animator.service

# Stop the service cleanly (sends SIGTERM; Studio drains requests and closes SQLite WAL)
sudo systemctl stop svg-animator.service

# Start the service again
sudo systemctl start svg-animator.service
```

---

## 7. Opening Studio & Authorising Network Access

By default, Server Mode listens strictly on **`127.0.0.1:8088`** (`access_policy.mode: "localhost_only"`):

- **Local SSH tunnel (zero firewall exposure):**
  ```bash
  ssh -L 8088:127.0.0.1:8088 admin@your-server.example.com
  ```
  Then open `http://127.0.0.1:8088/` in your local browser.
- **Trusted private LAN or HTTPS reverse proxy:** Never disable authentication on an untrusted network. Follow [Configuration & Security](./CONFIGURATION-AND-SECURITY.md) to provision Studio accounts (`-studio-user-create`), configure `authenticated` mode with `trusted_proxies` and `external_origins`, or enable `cidr_allowlist` for a closed private subnet, and always validate changes with `-print-config` before restarting:
  ```bash
  sudo -u svg-animator /usr/local/bin/svg-animator --mode server -config /etc/svg-animator/config.json -print-config
  sudo systemctl restart svg-animator.service
  ```

---

## 8. Optional Export Dependencies (Chromium & FFmpeg)

To enable server-side PNG/JPEG/WebP still rasterization and MP4/Animated WebP/APNG exports, install FFmpeg and a native non-Snap Chromium/Chrome package independently from your OS repositories:

```bash
sudo apt update
sudo apt install -y ffmpeg chromium
sudo systemctl restart svg-animator.service
```

Verify detection via `curl -sS http://127.0.0.1:8088/api/system/diagnostics`.

---

## 9. Backup, Upgrade & Uninstallation

- **Back up & upgrade without losing projects:** See [Upgrade & Backup Guide](./UPGRADE-AND-BACKUP.md) (`sudo ./install-linux-server.sh --upgrade --start`).
- **Uninstall safely while preserving user data:** See [Uninstall Guide](./UNINSTALL.md) (`sudo ./install-linux-server.sh --uninstall`).
- **Troubleshooting (`226/NAMESPACE`, port conflicts, permissions):** See [Troubleshooting Guide](./TROUBLESHOOTING.md).
