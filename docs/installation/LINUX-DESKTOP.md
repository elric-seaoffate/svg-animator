# Linux Desktop Installation Guide (Non-Root)

This guide explains how an ordinary desktop user installs, launches, upgrades, and uninstalls **SVG Animator Studio** on Linux without administrator (`sudo`) privileges, without `systemd`, and without Electron or developer toolchains.

---

## 1. Requirements

- **Operating System:** 64-bit Linux desktop (`amd64` verified; `arm64` cross-built) with a standard web browser (Firefox, Google Chrome, Chromium, Brave, or Edge).
- **Privileges:** **No `sudo` or root access required.** Everything installs cleanly into your personal home directory (`~/.local/`).
- **Developer Tools Required:** None (no Go, Node.js, Python, or Git needed).

---

## 2. Download & Verify Checksums

Download `svg-animator_<version>_linux_desktop_amd64.tar.gz` and `SHA256SUMS.txt`, then verify integrity:

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
```

**Expected result:**

```text
svg-animator_<version>_linux_desktop_amd64.tar.gz: OK
```

---

## 3. Extract & Install (Non-Root)

```bash
tar -xzf svg-animator_<version>_linux_desktop_amd64.tar.gz
cd svg-animator-desktop-<version>-linux-amd64
./install-linux-desktop.sh
```

**What this script installs into your user profile (XDG Base Directory layout):**

| File / Directory | Purpose |
|---|---|
| `~/.local/bin/svg-animator` | Main Studio application binary |
| `~/.local/bin/sva-remote` | Optional remote client binary |
| `~/.local/share/applications/svg-animator.desktop` | Application menu launcher (`Exec="/home/<user>/.local/bin/svg-animator" --mode desktop %f`) |
| `~/.local/share/icons/hicolor/scalable/apps/svg-animator.svg` | Scalable application icon |
| `~/.local/share/mime/packages/svg-animator.xml` | `.sva` project file association (`application/x-svg-animator-sva`) |
| `~/.local/share/svg-animator-docs/` | Local copy of `LICENSE`, `THIRD_PARTY_NOTICES.md`, and guides |

> **Tip:** The desktop entry uses an absolute path to `~/.local/bin/svg-animator`, so launching from your graphical application menu works even if `~/.local/bin` is not in your shell `PATH`.

---

## 4. Verify Installation with the Built-In Smoke Test

```bash
~/.local/bin/svg-animator -smoke-test
```

**Expected result:** `SMOKE TEST PASSED`, confirming Studio UI, SQLite project persistence, compiled Go applets, `.sva` packaging, widget export, reusable components, AI offline-by-default, and clean shutdown all work on your machine.

---

## 5. Starting Studio, Reopening & File Associations

### Launch from Your Desktop Menu or Terminal

- Open **SVG Animator Studio** from your desktop application menu (under **Graphics**), **or** run:
  ```bash
  ~/.local/bin/svg-animator --mode desktop
  ```
- **What happens:**
  1. Studio starts a private local server bound strictly to **`127.0.0.1`** on a free local port (never exposed to your local network).
  2. Your default web browser opens Studio automatically.
  3. Studio creates a lock file at `~/.cache/svg-animator/instance.lock` recording the active local port and PID.

### Reopening a Running Instance

If you click the **SVG Animator Studio** launcher a second time while Studio is already running, it detects `instance.lock`, prints `SVG Animator Studio is already running at http://127.0.0.1:<port>/`, and reuses the existing browser session rather than launching duplicate servers.

### Opening `.sva` Project Files

Double-clicking a `.sva` project file in your file manager (or passing its path on the command line, `~/.local/bin/svg-animator --mode desktop /path/to/project.sva`) opens it directly in your active or newly launched Studio session.

---

## 6. Where Your Projects & Settings Are Stored

Desktop Mode follows the Linux XDG Base Directory Specification (`XDG_DATA_HOME`, `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`):

| Data Type | Default Location |
|---|---|
| Saved projects & auto-recovery drafts (SQLite) | `~/.local/share/svg-animator/studio_library.db` |
| User configuration (`config.json`) | `~/.config/svg-animator/config.json` |
| Temporary render workspace & `instance.lock` | `~/.cache/svg-animator/` |

To save a project, click **Projects → Save Project** inside Studio. When you quit and relaunch Studio, your saved projects remain available in **Projects**.

---

## 7. Stopping Studio Cleanly

- **Recommended:** Click the **Quit** button in the Studio top header bar. Studio closes SQLite cleanly, removes `~/.cache/svg-animator/instance.lock`, and stops the local background process.
- **From a terminal:** Press `Ctrl+C`.

---

## 8. Optional Media Export Dependencies

Drawing, Low-Load animations, compiled Go Applets, SVG export, Standalone HTML, Interactive Presentation HTML, Widget Packages, and `.sva` files work with **no extra tools**.

For **MP4**, **Animated WebP**, **APNG**, or server-side PNG exports, install FFmpeg and a native (non-Snap) Chromium/Chrome browser from your distribution:

```bash
sudo apt update && sudo apt install -y ffmpeg chromium
```

Studio detects newly installed tools immediately when you click **Recheck dependencies** in the Export modal.

---

## 9. Upgrading & Uninstalling

- **Upgrade:** Download and extract the newer `svg-animator_<new-version>_linux_desktop_amd64.tar.gz` and run `./install-linux-desktop.sh`. Your binaries and launcher are replaced atomically while `~/.local/share/svg-animator/studio_library.db` and `~/.config/svg-animator/config.json` remain untouched. See [Upgrade & Backup Guide](./UPGRADE-AND-BACKUP.md).
- **Uninstall:** Run `./uninstall-linux-desktop.sh` from the extracted folder. Program binaries, launcher, icon, and MIME registration are removed while your saved projects and settings are **preserved by default**. See [Uninstall Guide](./UNINSTALL.md).
