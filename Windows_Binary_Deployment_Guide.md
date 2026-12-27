# Installation & Deployment Guide: SVG Animator Studio (Windows 10/11 x64)

SVG Animator Studio runs on 64-bit Windows 10 and Windows 11 as a native desktop application built from a single pure-Go executable with embedded web assets, Go/WASM engine, and pure-Go SQLite storage.

No Go toolchain, Node.js, Git, or permanent Windows service is required.

---

## 1. Installation Options

### Option A: Per-User Windows Installer (Recommended)

Run `SVG-Animator-Studio-1.3.0-setup-x64.exe` (built automatically via GitHub Actions `.github/workflows/build-windows-installer.yml` or locally on Windows with Inno Setup 6 using `packaging\windows\svg-animator.iss` and `scripts\build-windows-installer.ps1`):

- Installs by default into `%LOCALAPPDATA%\Programs\SVG Animator Studio` (**no Administrator / UAC elevation required**).
- Creates Start Menu shortcuts (**SVG Animator Studio** and **SVG Animator Studio (Diagnostic Console)**) and an optional Desktop shortcut.
- Associates `.sva` project files with SVG Animator Studio so double-clicking a `.sva` file opens it directly in Studio.
- **Two Independent Optional Dependency Pages (Stage 20-M3 — Informed Consent):** During interactive installation, Setup always displays two distinct optional component pages (even when existing dependencies are already installed, so you can see detected versions and reuse them without downloading duplicates):
  1. **Page A — Optional Component: FFmpeg:** Shows any detected FFmpeg version/path, explains licensing for WinGet package **`Gyan.FFmpeg`** (GNU GPL v3.0 full build including `libx264`; NOT LGPL-only; links to `https://ffmpeg.org/legal.html`, `https://ffmpeg.org/`, and `https://www.gyan.dev/ffmpeg/builds/`), and offers an initially unchecked **`Download and install FFmpeg`** option.
  2. **Page B — Optional Component: Headless Browser:** Shows any detected compatible browser (Microsoft Edge, Google Chrome, Brave, or Chromium) version/path for automatic reuse, explains terms for WinGet package **`Google.Chrome.EXE`** (per-user scope, published by Google LLC, governed by Google Chrome Terms of Service at `https://www.google.com/chrome/terms`; built on Chromium `https://www.chromium.org/`), and offers an initially unchecked **`Download and install the required headless browser`** option.
  - Both downloads are optional and require explicit opt-in. Unattended/silent installs (`/VERYSILENT`) download **no** third-party software by default unless `/INSTALL_FFMPEG` and/or `/INSTALL_BROWSER` are explicitly passed.
  - Actual runtime capabilities (not installer checkboxes) determine export availability inside Studio: when a required dependency is absent, MP4/MPEG, Animated WebP, APNG, Draft Preview video, and Presentation video exports are disabled with clear in-app diagnostics and a **Recheck dependencies** button (no reboot required).
- Includes `LICENSE` (MIT) and `THIRD_PARTY_NOTICES.md` (also viewable in-app via **View third-party licences**). Neither FFmpeg nor any browser binary is bundled with the installer or portable ZIP.

### Option B: Portable Windows Archive (`.zip`)

1. Verify the checksum against `SHA256SUMS.txt`:
   ```powershell
   Get-FileHash -Algorithm SHA256 svg-animator_1.3.0_windows_amd64.zip
   ```
2. Extract `svg-animator_1.3.0_windows_amd64.zip` to any writable folder (for example `%USERPROFILE%\Apps\SVG Animator Studio`).
3. Double-click `svg-animator.exe` to launch in Desktop Mode (no console window), or run `svg-animator-console.exe` from PowerShell to view live diagnostic logs.

**Portable vs Installed differences:** Both use the same `%LOCALAPPDATA%\SVG Animator Studio` data directory and `%APPDATA%\SVG Animator Studio\config.json` by default (unless overridden with `-datadir`). The installer additionally manages Start Menu shortcuts, `.sva` file associations, and Windows Add/Remove Programs entries.

---

## 2. Windows Defender SmartScreen Notice (Unsigned Initial Releases)

Initial v1.3.0 Windows test builds are **unsigned** (no Authenticode code-signing certificate is currently provisioned). When launching the installer or executable for the first time, Windows Defender SmartScreen may display *"Windows protected your PC"*.

- Verify the file SHA-256 against the official `SHA256SUMS.txt` first.
- Click **More info** → **Run anyway** to proceed.
- **Do not disable** Windows Defender or SmartScreen system-wide. Future public Windows releases can eliminate this prompt once an Authenticode / Azure Trusted Signing certificate is added to the release pipeline.

---

## 3. Startup, Shutdown & Single-Instance Behaviour

- Launching **SVG Animator Studio** binds strictly to **`127.0.0.1` on an ephemeral local port** (never exposed to your local network).
- Your default browser (or Edge/Chrome in `--app=` window mode when `"app_window": true` is set in `config.json`) opens automatically.
- Launching a second time (or double-clicking another `.sva` file) reuses the active local instance rather than starting duplicate servers, and stale `instance.lock` files left by an unexpected crash are recovered automatically.
- Click **⏻ Quit** in the Studio header to stop the local server cleanly. On Windows, SVG Animator Studio uses a **Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`)** so any application-owned headless browser or FFmpeg subprocesses are automatically cleaned up if the app exits unexpectedly, without affecting your personal browser windows.

---

## 4. Optional Media Export Dependencies (Browser & FFmpeg)

Ordinary SVG drawing, Low-Load animations, Still Canvas exports (**PNG, JPEG, Still WebP**), **SVG**, **Standalone HTML**, **Interactive Presentation HTML**, **Widget Packages**, and **`.sva`** projects work **without FFmpeg**.

For rasterized video and animated bitmap exports (**MP4**, **Animated WebP**, **APNG**, **Draft Preview**, and audio inspection):

### Headless Browser (Edge or Chrome)
SVG Animator Studio automatically discovers installed **Google Chrome** or Windows 10/11's pre-installed **Microsoft Edge (`msedge.exe`)**. You can override the path via `SVG_ANIMATOR_BROWSER`, `-browser`, or `"browser_path"` in `config.json`.

### FFmpeg Setup (Not Bundled — Third-Party Software)
FFmpeg is independent third-party open-source software (licensing information: `https://ffmpeg.org/legal.html`; WinGet `Gyan.FFmpeg` GPL-3.0 builds: `https://www.gyan.dev/ffmpeg/builds/`). Choose any one of these supported options:

1. **Installer Checkbox (Recommended):** Tick **"Download and install FFmpeg"** on Page A during installation. Studio automatically discovers WinGet's `Gyan.FFmpeg` package immediately (both per-user and machine-scope WinGet locations) without requiring a reboot.
2. **Manual WinGet Install:**
   ```powershell
   winget install --exact --id Gyan.FFmpeg
   ```
3. **Side-by-Side Portable Drop-In:**
   Place `ffmpeg.exe` inside `<install-dir>\bin\ffmpeg.exe`.
4. **Explicit Path:**
   Set `SVG_ANIMATOR_FFMPEG` or `"ffmpeg_path"` in `%APPDATA%\SVG Animator Studio\config.json`.

If FFmpeg or a Chromium browser is missing, Studio still starts normally and displays actionable diagnostics in the Export modal and at `GET /api/system/diagnostics`.

---

## 5. User Data, Upgrading & Uninstalling

- **Project Database & Auto-Recovery Drafts:** `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db`
- **Configuration:** `%APPDATA%\SVG Animator Studio\config.json`
- **Temporary Render Workspace & Lock:** `%LOCALAPPDATA%\SVG Animator Studio\cache\`
- **Portable `.sva` Projects:** 100% compatible across Windows, Linux Desktop, and Kiwiberry.

### Upgrading
Run the newer installer (or replace the binaries in your portable folder). Your database, saved projects, recovery drafts, and `config.json` are preserved untouched.

### Uninstalling
Uninstall via **Windows Settings → Apps → Installed apps → SVG Animator Studio**. Program files, shortcuts, and `.sva` registry keys are removed; your project data in `%LOCALAPPDATA%\SVG Animator Studio` and `%APPDATA%\SVG Animator Studio` is **preserved by default** unless you explicitly confirm **Yes** on the opt-in prompt.

---

## 6. Real-Windows Verification Checklist (Before Final Release Sign-Off)

On a Windows 10/11 x64 machine, run:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build-windows-installer.ps1 -Version 1.3.0
powershell -ExecutionPolicy Bypass -File scripts\verify-windows-m2.ps1 -ExePath "$env:LOCALAPPDATA\Programs\SVG Animator Studio\svg-animator.exe"
```

And visually verify:
1. Fresh per-user Inno Setup install (no UAC prompt) + Start Menu launch with no flashing console window.
2. Create scene, animate, save, close via **⏻ Quit**, reopen, and double-click an associated `.sva` file.
3. Export SVG, PNG, JPEG, Still WebP, Standalone HTML, Interactive Presentation HTML, MP4, Animated WebP, APNG, Draft Preview, and Complete Presentation Export (confirming decoded frames change over time and `tasklist` shows zero orphan `chrome.exe`/`msedge.exe`/`ffmpeg.exe` processes).
4. Upgrade over existing version and uninstall (confirming user DB is preserved when selecting **No**).

---

## 7. Native Scripting, Slideshows & Remote Client (Stages 22–30.5)

> **Availability:** Core `sva-macro` workflows (41 skills) are in `v1.4.0-rc2`; `slideshow.build` (42nd skill), `-print-config`, and `sva-remote.exe` are in the **Stage 30 / 30.5 Unreleased Candidate** (not in the earlier `v1.3.0` installer).

- **Zero External Scripting Toolchains:** Ordinary `sva-macro` workflows (`-workflow-run`, `-workflow-rerun`, `-workflow-recover`, `-workflow-resume`, `-workflow-history`), `slideshow.build` framed SVG slides, and `-print-config` run natively inside `svg-animator.exe` / `svg-animator-console.exe` with **zero Go compiler, Python, Bash, Git Bash, MSYS2, or WSL required** (verified on physical Windows 11 Pro with stripped `PATH=C:\Windows\System32;C:\Windows` and paths containing spaces).
- **FFmpeg MP4 Slideshows:** When `exportMp4: true` is used in `slideshow.build`, Studio automatically discovers WinGet `Gyan.FFmpeg` (including FFmpeg 8.x) and encodes H.264/AAC MP4 videos natively.
- **Optional Remote Client (`sva-remote.exe`):** Standalone zero-dependency CLI for discovering capabilities, fetching the portable `svg-animator` Agent Skill, invoking HTTP MCP, and streaming rendered exports from a remote Linux/Windows Studio server.
- **macOS Note:** macOS native desktop and CLI runtime remain **NOT TESTED** (best-effort only).

---

## 8. Persistent User-Owned Folder Installation & Visual Applet Studio (Stages 33B–34A)

Verified on physical **Windows 11 Pro (`NT 10.0.26300.0`)** without Administrator elevation or any external scripting runtime (`PATH=C:\Windows\System32;C:\Windows`):

- **Install Location:** `C:\SVGAnimator\` (or `%USERPROFILE%\SVGAnimator\` if `C:\` is read-only) containing `svg-animator.exe`, `sva-remote.exe`, `config.json`, `data\` (`studio_library.db`), `demos\`, `Start-SVGAnimator.ps1`, `Stop-SVGAnimator.ps1`, `Run-CPUAppletDemo.ps1`, and an optional non-privileged Desktop shortcut (`SVG Animator Studio.lnk`).
- **Localhost Binding & UTF-8 BOM Support:** `config.json` sets `"host": "127.0.0.1"`, `"port": 8088`, `"data_dir": "./data"`, and `"access_policy": { "mode": "localhost_only", "remote_agent_enabled": true, "allow_insecure_http_mcp": true }`. On the Stage 35 candidate (`stage35-comprehensive-platform-audit`, pending merge/deploy), `config.json` and JSON/YAML workflow files saved with a Windows PowerShell 5.1 / Notepad UTF-8 BOM (`0xEF 0xBB 0xBF`) are also parsed natively, `-export-skill-bundle <zip>` exports the embedded Agent Skill ZIP directly, and the Inno Setup installer includes `{app}\bin\sva-remote.exe`.
- **Starting / Stopping:** Double-click the Desktop shortcut or run `C:\SVGAnimator\Start-SVGAnimator.ps1` (opens `http://127.0.0.1:8088/`). Stop cleanly via `C:\SVGAnimator\Stop-SVGAnimator.ps1`. Projects persist in `C:\SVGAnimator\data\studio_library.db` across restarts.
- **Visual Applet Studio & Compiled Go Applets (`cpu-server-status`, `network-link-status`, `server-rack-status`):** Click **`🧩 Applets`** in the Studio header to browse applets, preview non-mutating Go renders, create/edit instances in place with Undo/Redo, and save/export SVG/`.sva`/Widget packages natively. CLI scripts such as `C:\SVGAnimator\Run-CPUAppletDemo.ps1` or `svg-animator.exe -applet-invoke ...` also produce `.svg` and `.sva` files directly openable via **Projects → Import .sva**.
