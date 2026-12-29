# Troubleshooting Guide

Common installation, startup, networking, and media-export issues and their verified fixes.

---

## 1. Linux Server Issues

### `status=226/NAMESPACE` When Starting Under `systemd` (Unprivileged LXC / Containers)

- **Symptom:** `journalctl -u svg-animator.service` shows `Failed to set up mount namespacing: /run/systemd/unit-root/proc: Permission denied` and `status=226/NAMESPACE`.
- **Cause:** Inside unprivileged containers (such as Proxmox LXC without nesting), `systemd` mount-namespace directives (`ProtectSystem=strict`, `PrivateTmp=true`, `ReadWritePaths=...`) cannot remount `/proc`.
- **Fix:**
  - If installing from `.tar.gz`, use `install-linux-server.sh --install` (which auto-detects containers via `systemd-detect-virt --container`) or pass `--container-compat`.
  - If installing from `.deb` or custom units, create a drop-in at `/etc/systemd/system/svg-animator.service.d/container-compat.conf` containing:
    ```ini
    [Service]
    ReadWritePaths=
    ProtectSystem=no
    ProtectHome=no
    PrivateTmp=no
    PrivateDevices=no
    ProtectKernelTunables=no
    ProtectKernelModules=no
    ProtectKernelLogs=no
    ProtectControlGroups=no
    ProtectClock=no
    ProtectHostname=no
    ```
    Then run `sudo systemctl daemon-reload && sudo systemctl restart svg-animator.service`.

### Port `8088` Already in Use

- **Symptom:** Server Mode exits immediately reporting that `127.0.0.1:8088` is already in use.
- **Fix:** Identify the conflicting service (`ss -tlnp | grep 8088`), or change `"port"` in `/etc/svg-animator/config.json` (e.g. `8089`), verify with `svg-animator --mode server -config /etc/svg-animator/config.json -print-config`, and restart.

### Cannot Reach Server From Another Computer on the LAN

- **Cause:** By default, SVG Animator Studio binds safely to `127.0.0.1` (`localhost_only`).
- **Fix:** Do not disable authentication on untrusted networks. Follow [Configuration & Security](./CONFIGURATION-AND-SECURITY.md) to set `"host": "0.0.0.0"`, provision Studio accounts (`-studio-user-create`) or configure a trusted reverse proxy (`trusted_proxies` + `external_origins`) / closed-subnet `cidr_allowlist`, validate with `-print-config`, and check host firewall rules (`ufw` / `nftables`).

### Permission Denied Writing SQLite or Cache Under `systemd`

- **Cause:** Directories are owned by `root` instead of `svg-animator`, or `HOME=/nonexistent` was used without `CACHE_DIRECTORY`.
- **Fix:** Ensure ownership matches the service account:
  ```bash
  sudo chown -R svg-animator:svg-animator /var/lib/svg-animator /var/cache/svg-animator /etc/svg-animator
  sudo chmod 0750 /var/lib/svg-animator /var/cache/svg-animator /etc/svg-animator
  ```

---

## 2. Linux Desktop Issues

### Desktop Launcher Does Not Appear Immediately in the Menu

- **Fix:** Refresh the user desktop database and log out/in if your desktop environment caches `.desktop` files aggressively:
  ```bash
  update-desktop-database ~/.local/share/applications 2>/dev/null || true
  update-mime-database ~/.local/share/mime 2>/dev/null || true
  ```
- You can always launch directly via `~/.local/bin/svg-animator --mode desktop`.

### Second Launch Says "Already Running" but Browser Did Not Focus

- **Cause:** Single-instance lock (`~/.cache/svg-animator/instance.lock`) detected an active local Studio server.
- **Fix:** Open the printed `http://127.0.0.1:<port>/` URL in your browser. If a previous crash left a stale lock file whose PID no longer exists, Studio automatically recovers and removes it on the next launch.

### Snap-Confined Chromium Fails During Raster Export

- **Symptom:** Export modal shows a Snap Chromium notice or fails to read temporary render HTML files.
- **Fix:** Install native (non-Snap) `google-chrome-stable` or Debian `chromium`, or point `"browser_path"` in `~/.config/svg-animator/config.json` (or `SVG_ANIMATOR_BROWSER`) to a non-Snap Chromium binary.

---

## 3. Windows Issues

### Windows Defender SmartScreen Shows "Windows protected your PC"

- **Cause:** Pre-release/community installers are unsigned.
- **Fix:** First verify the SHA-256 hash against `SHA256SUMS.txt` (`Get-FileHash -Algorithm SHA256 ...`). Once verified, click **More info → Run anyway**. Do not disable SmartScreen globally.

### MP4, Animated WebP, or APNG Export Buttons Are Disabled

- **Cause:** FFmpeg (and/or a Chromium-based browser) was not detected.
- **Fix:**
  1. Install FFmpeg via PowerShell:
     ```powershell
     winget install --exact --id Gyan.FFmpeg --source winget
     ```
     Or place `ffmpeg.exe` in `<install-dir>\bin\ffmpeg.exe`.
  2. Click **Recheck dependencies** inside Studio's Export modal (no Windows reboot required).

### PowerShell `config.json` Edited with UTF-8 BOM

- **Note:** SVG Animator Studio natively strips UTF-8 BOMs (`0xEF 0xBB 0xBF`) written by Windows PowerShell 5.1 / Notepad when reading `config.json` and workflow `.json`/`.yaml` files. If Studio still reports a configuration error, run:
  ```powershell
  & "$env:LOCALAPPDATA\Programs\SVG Animator Studio\svg-animator-console.exe" -config "$env:APPDATA\SVG Animator Studio\config.json" -print-config
  ```
  to see the exact line/field causing the error.

### Extracting Portable ZIP Into `C:\Program Files` Fails

- **Fix:** Extract the portable ZIP into a normal user-writable directory such as `%USERPROFILE%\Apps\SVG Animator Studio` (see [Windows Portable Guide](./WINDOWS-PORTABLE.md)).

---

## 4. Diagnostic Commands Summary

```bash
# Check binary version and build metadata
svg-animator -version

# Validate effective non-secret config and paths
svg-animator --mode server -config /etc/svg-animator/config.json -print-config

# Run zero-dependency end-to-end functional smoke test
svg-animator -smoke-test

# Inspect live server health and optional Chrome/FFmpeg detection
curl -sS http://127.0.0.1:8088/api/system/health
curl -sS http://127.0.0.1:8088/api/system/diagnostics
```
