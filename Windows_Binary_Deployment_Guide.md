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
- **Optional FFmpeg Setup (Option A — Informed Consent):** During installation, Setup checks whether a working `ffmpeg.exe` is already installed. If FFmpeg is absent, Setup displays an optional page explaining that FFmpeg is independent third-party software (WinGet package **`Gyan.FFmpeg`**, GPL-3.0 build; see `https://ffmpeg.org/legal.html` and `https://www.gyan.dev/ffmpeg/builds/`), requires an internet connection, and is not required for ordinary SVG/HTML/Still/Presentation authoring. If you affirmatively check **"Install FFmpeg for video and animated image exports"**, Setup invokes `winget install --exact --id Gyan.FFmpeg --source winget` visibly and verifies `ffmpeg.exe -version` before reporting readiness (no reboot required). If `winget` is unavailable, cancelled, or fails, SVG Animator Studio still installs cleanly.
- Includes `LICENSE` (MIT) and `THIRD_PARTY_NOTICES.md`. FFmpeg is **not** bundled with the installer or portable ZIP.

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

1. **Installer Checkbox (Recommended):** Tick **"Install FFmpeg for video and animated image exports"** during installation. Studio automatically discovers WinGet's `Gyan.FFmpeg` package immediately (both per-user and machine-scope WinGet locations) without requiring a reboot.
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
