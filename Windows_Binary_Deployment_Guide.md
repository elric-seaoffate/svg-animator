# Self-Hosted Installation & Deployment Guide: SVG Animator Studio (Windows 10/11 x64)

> **Complete Installation Manual:** For dedicated step-by-step guides covering the Windows Installer, Windows Portable ZIP, First-Run Verification, Configuration & Security, Upgrades, Backups, Uninstallation, Troubleshooting, and the full Package Manifest, see [`docs/installation/README.md`](docs/installation/README.md).

SVG Animator Studio runs on 64-bit Windows 10 and Windows 11 as a native desktop application compiled into a single pure-Go executable with embedded Studio web assets, the authoritative Go/WASM scene engine, and pure-Go SQLite storage.

**No Go compiler, Node.js, Python, Bash, Git Bash, MSYS2, WSL, or permanent Windows service is required.**

---

## 1. Download & Verify Integrity

Before running any installer or executable, verify its SHA-256 checksum against `SHA256SUMS.txt`:

```powershell
Get-FileHash -Algorithm SHA256 SVG-Animator-Studio-<version>-setup-x64.exe
Get-FileHash -Algorithm SHA256 svg-animator_<version>_windows_amd64.zip
```

Available Windows 64-bit packages:

| Package | Intended Use |
|---|---|
| `SVG-Animator-Studio-<version>-setup-x64.exe` | **Recommended:** Per-user Windows Installer (no Administrator/UAC required; creates Start Menu & optional Desktop shortcuts, associates `.sva` files, provides informed-consent optional dependency pages) |
| `svg-animator_<version>_windows_amd64.zip` | Portable ZIP archive (`svg-animator.exe`, `svg-animator-console.exe`, `bin\sva-remote.exe`, matching Agent Skill ZIP, docs & notices) |

---

## 2. Installation Options

### Option A: Per-User Windows Installer (Recommended)

Run `SVG-Animator-Studio-<version>-setup-x64.exe`:

- Installs by default into `%LOCALAPPDATA%\Programs\SVG Animator Studio` (**no Administrator / UAC prompt required**).
- Creates Start Menu shortcuts (**SVG Animator Studio** and **SVG Animator Studio (Diagnostic Console)**) and an optional Desktop shortcut.
- Associates `.sva` project files with SVG Animator Studio so double-clicking a `.sva` file opens it directly in Studio.
- Includes `bin\sva-remote.exe`, `LICENSE` (MIT), `THIRD_PARTY_NOTICES.md`, and this guide.
- **Two Independent Optional Dependency Pages (Informed Consent):** During interactive setup, the installer displays two separate optional pages (never pre-selected; requires explicit user opt-in):
  1. **Optional Component: FFmpeg:** Detects any existing FFmpeg installation for automatic reuse, discloses licensing for WinGet package **`Gyan.FFmpeg`** (GNU GPL v3.0 full build including `libx264`; links to `https://ffmpeg.org/legal.html`, `https://ffmpeg.org/`, and `https://www.gyan.dev/ffmpeg/builds/`), and offers an unchecked **Download and install FFmpeg** option.
  2. **Optional Component: Headless Browser:** Detects existing compatible browsers (Microsoft Edge, Google Chrome, Brave, or Chromium) for automatic reuse, discloses terms for WinGet package **`Google.Chrome.EXE`** (per-user scope, governed by Google Chrome Terms of Service at `https://www.google.com/chrome/terms`), and offers an unchecked **Download and install the required headless browser** option.
- **Silent / Unattended Installs:** Passing `/VERYSILENT /CURRENTUSER` installs SVG Animator Studio with **zero third-party downloads** by default. Only pass `/INSTALL_FFMPEG` or `/INSTALL_BROWSER` if you explicitly opt in to WinGet downloads.
- Neither FFmpeg nor any browser binary is bundled inside the installer or portable ZIP.

### Option B: Portable Windows Archive (`.zip`)

1. Extract `svg-animator_<version>_windows_amd64.zip` to any user-writable folder (for example `%USERPROFILE%\Apps\SVG Animator Studio`).
2. Double-click `svg-animator.exe` to start Studio in Desktop Mode (no flashing console window).
3. For live terminal diagnostics or CLI automation, run `svg-animator-console.exe` from PowerShell.

---

## 3. Windows Defender SmartScreen Notice (Unsigned Builds)

Community and pre-release Windows builds may be unsigned (no Authenticode code-signing certificate). On first launch, Windows Defender SmartScreen may display *"Windows protected your PC"*:

1. Verify the file SHA-256 hash against `SHA256SUMS.txt` first.
2. Click **More info** -> **Run anyway** to continue.
3. **Do not disable** Windows Defender or SmartScreen globally.

---

## 4. Startup, Single-Instance Reuse & Clean Shutdown

- Launching **SVG Animator Studio** binds strictly to **`127.0.0.1` on an ephemeral local port** (never exposed to your local network). If a manually configured local port is already busy, Desktop Mode automatically selects another available loopback port.
- Your default browser (or Edge/Chrome in `--app=` window mode when `"app_window": true` is set in `config.json`) opens automatically.
- Launching Studio a second time (or double-clicking another `.sva` file) reuses the active local instance via `instance.lock` instead of starting duplicate servers.
- Click **Quit** in the Studio header to stop the local server cleanly. On Windows, a **Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`)** ensures application-owned headless rendering or FFmpeg subprocesses terminate cleanly if the app exits unexpectedly, without affecting your personal browser windows.

### Quick Verification Command

From PowerShell, run the built-in zero-dependency smoke test against an isolated temporary directory:

```powershell
& "$env:LOCALAPPDATA\Programs\SVG Animator Studio\svg-animator-console.exe" -smoke-test
```

---

## 5. Optional Media Export Dependencies (Browser & FFmpeg)

Core authoring, Low-Load animations, compiled Go Applets, Still Canvas exports (**SVG**, **Standalone HTML**, **Interactive Presentation HTML**, **Widget Packages**), native YAML/JSON workflows, and **`.sva`** projects work **without FFmpeg**.

For rasterized video and animated bitmap exports (**MP4**, **Animated WebP**, **APNG**, **Draft Preview**, and audio tracks):

- **Headless Browser:** Automatically discovers pre-installed **Microsoft Edge (`msedge.exe`)** or **Google Chrome (`chrome.exe`)**. Override via `SVG_ANIMATOR_BROWSER`, `-browser`, or `"browser_path"` in `config.json`.
- **FFmpeg (Independent Third-Party Software, GPL-3.0):**
  1. Tick **Download and install FFmpeg** during setup, **or**
  2. Install later via WinGet:
     ```powershell
     winget install --exact --id Gyan.FFmpeg --source winget
     ```
  3. Or drop `ffmpeg.exe` into `<install-dir>\bin\ffmpeg.exe`, or set `SVG_ANIMATOR_FFMPEG` / `"ffmpeg_path"` in `config.json`.

When FFmpeg or a compatible browser is absent, Studio continues to operate normally and clearly disables only the affected export formats with an in-app **Recheck dependencies** button (no reboot required).

---

## 6. User Data Locations, Upgrading & Uninstalling

| Purpose | Default Windows Location |
|---|---|
| SQLite Project Library & Auto-Recovery Drafts | `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db` |
| Configuration File (`config.json`, UTF-8 / UTF-8 BOM supported) | `%APPDATA%\SVG Animator Studio\config.json` |
| Cache, Temporary Render Workspace & Lock | `%LOCALAPPDATA%\SVG Animator Studio\cache\` |

### Upgrading

Run the newer `SVG-Animator-Studio-<new-version>-setup-x64.exe` over the existing installation (or extract the newer portable ZIP). Your saved projects, recovery drafts, and `config.json` are preserved untouched.

### Uninstalling

Uninstall via **Windows Settings -> Apps -> Installed apps -> SVG Animator Studio** (or run `unins000.exe` in the install folder). Program files, shortcuts, and `.sva` registry keys are removed cleanly; your user data in `%LOCALAPPDATA%\SVG Animator Studio` and `%APPDATA%\SVG Animator Studio` is **preserved by default** unless you explicitly confirm **Yes** on the interactive confirmation dialog (silent uninstalls always preserve user data).

---

## 7. Built-In Applets, Native Scripting, Optional AI & Remote CLI

- **Visual Applet Studio:** Click **Applets** in the Studio header to browse, preview, create, and edit compiled Go applets (`cpu-server-status`, `network-link-status`, `server-rack-status`), or run them directly via `svg-animator-console.exe -applet-invoke ...`.
- **Native Workflows & Slideshows:** Run `.yaml` / `.json` macro workflows (`-workflow-run`, `-workflow-rerun`, `-workflow-resume`, `-workflow-history`) and `slideshow.build` natively inside `svg-animator-console.exe` with zero Python, Bash, or WSL required.
- **Optional AI Assistant:** Disabled and completely offline by default. When enabled in **AI Settings**, API credentials are stored in Windows Credential Manager rather than inside `.sva` project files or `config.json`.
- **Optional Remote Client (`bin\sva-remote.exe`):** Connects to any self-hosted Linux or Windows SVG Animator server using scoped Bearer tokens for discovery, Agent Skill download, HTTP MCP, and streaming exports.
- **Portable `.sva` Format:** Projects saved on Windows open identically on Linux Desktop and Linux Server installations.
