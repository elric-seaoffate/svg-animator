# Uninstallation & Data Retention Guide

Every SVG Animator Studio uninstaller is **data-preserving by default**: removing the application deletes executables, shortcuts, and service definitions while keeping your saved project database (`studio_library.db`) and configuration (`config.json`) safe on disk.

Independently installed third-party tools (FFmpeg, Google Chrome, Chromium, or Microsoft Edge) are **never** removed when you uninstall SVG Animator Studio.

---

## 1. Linux Server (`systemd` Installed via `install-linux-server.sh`)

### Standard Uninstall (Preserves Projects & Configuration)

Run from inside the extracted `svg-animator-<version>-linux-amd64/` release archive directory:

```bash
sudo ./install-linux-server.sh --uninstall
```

**What is removed:**

- Stops and disables `svg-animator.service`
- Deletes `/etc/systemd/system/svg-animator.service` and runs `systemctl daemon-reload`
- Deletes `/usr/local/bin/svg-animator`, `/usr/local/bin/sva-remote`, and `/usr/local/share/svg-animator/`

**What is preserved by default:**

- `/var/lib/svg-animator/` (`studio_library.db` and workflows)
- `/etc/svg-animator/` (`config.json`, `studio_users.json`, `workflow_tokens.json`)
- `/var/cache/svg-animator/`

### Complete Purge (Optional — Permanently Deletes All Projects & Config)

Only pass `--purge-data` if you are certain you no longer need saved projects or configuration:

```bash
sudo ./install-linux-server.sh --uninstall --purge-data
```

Optionally remove the dedicated system account afterwards:

```bash
sudo userdel svg-animator 2>/dev/null || true
sudo groupdel svg-animator 2>/dev/null || true
```

---

## 2. Debian / Ubuntu Package (`.deb`)

```bash
sudo systemctl stop svg-animator.service 2>/dev/null || true
sudo systemctl disable svg-animator.service 2>/dev/null || true
sudo apt remove svg-animator
```

Your project data in `/var/lib/svg-animator`, `/etc/svg-animator`, and `~/.local/share/svg-animator` is **not** deleted automatically. Remove those directories manually only if you wish to erase all projects.

---

## 3. Linux Desktop (Non-Root User Install)

Quit Studio cleanly first, then run from inside the extracted `svg-animator-desktop-<version>-linux-amd64/` release archive directory:

```bash
./uninstall-linux-desktop.sh
```

**What is removed:** `~/.local/bin/svg-animator`, `~/.local/bin/sva-remote`, `~/.local/share/applications/svg-animator.desktop`, icon, `.sva` MIME XML, and `~/.local/share/svg-animator-docs/`.

**What is preserved by default:** `~/.local/share/svg-animator/` (`studio_library.db`), `~/.config/svg-animator/` (`config.json`), and `~/.cache/svg-animator/`.

To permanently erase your personal Studio data as well (optional):

```bash
./uninstall-linux-desktop.sh --purge-data
```

---

## 4. Windows Installer (`.exe`)

1. Quit SVG Animator Studio cleanly.
2. Open **Windows Settings → Apps → Installed apps → SVG Animator Studio → Uninstall** (or run `%LOCALAPPDATA%\Programs\SVG Animator Studio\unins000.exe`).
3. **Interactive uninstall:** Removes program files, Start Menu/Desktop shortcuts, and `.sva` file associations, then displays an explicit confirmation prompt asking whether to also delete `%LOCALAPPDATA%\SVG Animator Studio` and `%APPDATA%\SVG Animator Studio` with **No (recommended)** selected by default.
4. **Silent uninstall (`/VERYSILENT`):** Always removes only program files and shortcuts, and **always preserves** your saved project database and settings.

---

## 5. Windows Portable ZIP

1. Click **Quit** in Studio to stop the local process cleanly.
2. Delete the folder where you extracted the ZIP archive.
3. Unless you manually delete `%LOCALAPPDATA%\SVG Animator Studio` and `%APPDATA%\SVG Animator Studio`, your saved projects remain safely preserved if you reinstall later.
