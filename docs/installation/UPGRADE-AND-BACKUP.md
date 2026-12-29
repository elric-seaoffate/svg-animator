# Upgrade & Backup Guide

SVG Animator Studio stores your projects and auto-recovery drafts in a SQLite WAL database (`studio_library.db`) and your server/user settings in `config.json`, `studio_users.json`, and `workflow_tokens.json`. All official upgrade procedures replace only program binaries and documentation while leaving your data intact.

---

## 1. Backing Up Before Upgrading

Because SQLite runs in **WAL (Write-Ahead Logging)** mode, always take a consistent backup (do not copy a live `.db` file while omitting `.db-wal`/`.db-shm`).

### Linux Server Backup (Safe Online Backup via SQLite API or Cold Copy)

**Option A — Cold backup (recommended during a brief maintenance window, zero extra tools):**

```bash
sudo systemctl stop svg-animator.service
BACKUP_DIR="/var/backups/svg-animator/$(date -u +%Y%m%dT%H%M%SZ)"
sudo mkdir -p "${BACKUP_DIR}"
sudo chmod 0700 "${BACKUP_DIR}"
sudo cp -a /var/lib/svg-animator/studio_library.db* "${BACKUP_DIR}/"
sudo cp -a /etc/svg-animator/ "${BACKUP_DIR}/etc-svg-animator/"
sudo systemctl start svg-animator.service
```

**Option B — Online WAL-safe backup (if `python3` or `sqlite3` is installed):**

```bash
sudo python3 -c "
import sqlite3
src = sqlite3.connect('/var/lib/svg-animator/studio_library.db')
dst = sqlite3.connect('/tmp/studio_library_backup.db')
src.backup(dst)
dst.close(); src.close()
"
```

### Linux Desktop Backup

Quit Studio cleanly first, then copy your XDG data and config folders:

```bash
mkdir -p ~/svg-animator-backups
cp -a ~/.local/share/svg-animator ~/svg-animator-backups/data-$(date -u +%Y%m%d)
cp -a ~/.config/svg-animator ~/svg-animator-backups/config-$(date -u +%Y%m%d)
```

### Windows Backup (PowerShell)

Click **Quit** in Studio first, then copy your user-profile data and config directories:

```powershell
$Stamp = (Get-Date).ToUniversalTime().ToString("yyyyMMdd-HHmmss")
$Backup = "$env:USERPROFILE\Documents\SVG-Animator-Backup-$Stamp"
New-Item -ItemType Directory -Force -Path $Backup | Out-Null
Copy-Item -Recurse "$env:LOCALAPPDATA\SVG Animator Studio" (Join-Path $Backup "LocalAppData")
Copy-Item -Recurse "$env:APPDATA\SVG Animator Studio" (Join-Path $Backup "RoamingAppData")
```

*(You can also export individual projects as portable `.sva` files via **Projects → Export .sva**, which open identically on Linux and Windows.)*

---

## 2. Upgrading Each Installation Type

### 2.1 Linux Server (`systemd` from `.tar.gz`)

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
tar -xzf svg-animator_<new-version>_linux_amd64.tar.gz
cd svg-animator-<new-version>-linux-amd64
sudo ./install-linux-server.sh --upgrade --start
```

**What happens:**

1. Atomically replaces `/usr/local/bin/svg-animator` and `/usr/local/bin/sva-remote` via temporary file + `mv -f`.
2. Preserves `/etc/svg-animator/config.json`, `studio_users.json`, `workflow_tokens.json`, and `/var/lib/svg-animator/studio_library.db`.
3. Validates your existing `config.json` with `-print-config` before restarting `svg-animator.service`.
4. Verify the new version is active:
   ```bash
   sudo systemctl status svg-animator.service --no-pager
   curl -sS http://127.0.0.1:8088/api/system/health
   ```

### 2.2 Debian / Ubuntu `.deb` Package

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
sudo apt install ./svg-animator_<new-version>_amd64.deb
sudo systemctl restart svg-animator.service   # Only if running Server Mode
```

### 2.3 Linux Desktop (Non-Root)

Quit Studio cleanly, then extract the newer desktop archive and re-run the installer:

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
tar -xzf svg-animator_<new-version>_linux_desktop_amd64.tar.gz
cd svg-animator-desktop-<new-version>-linux-amd64
./install-linux-desktop.sh
```

`~/.local/share/svg-animator/studio_library.db` and `~/.config/svg-animator/config.json` are preserved untouched.

### 2.4 Windows Installer (`.exe`)

1. Verify `SVG-Animator-Studio-<new-version>-setup-x64.exe` against `SHA256SUMS.txt`.
2. Quit any running SVG Animator Studio instance.
3. Run the new installer. It installs cleanly over `%LOCALAPPDATA%\Programs\SVG Animator Studio` without touching `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db` or `%APPDATA%\SVG Animator Studio\config.json`.

### 2.5 Windows Portable ZIP

1. Quit any running SVG Animator Studio instance.
2. Verify `svg-animator_<new-version>_windows_amd64.zip` against `SHA256SUMS.txt`.
3. Extract into a fresh folder or overwrite only program binaries (`svg-animator.exe`, `svg-animator-console.exe`, `bin\sva-remote.exe`, docs) — never delete your `data\` folder or `%LOCALAPPDATA%\SVG Animator Studio`.

---

## 3. Verifying After Upgrade

1. Confirm version: `svg-animator -version` (Linux) or `svg-animator-console.exe -version` (Windows).
2. Run the built-in smoke test: `svg-animator -smoke-test`.
3. Open Studio in your browser and confirm your previously saved projects appear in **Projects** and open cleanly.
