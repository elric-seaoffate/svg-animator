# Windows Installer Guide (Windows 10 / 11 x64)

This guide explains how to download, verify, install, operate, upgrade, and uninstall **SVG Animator Studio** on 64-bit Windows 10 and Windows 11 using the standard per-user Windows installer (`SVG-Animator-Studio-<version>-setup-x64.exe`).

No Go compiler, Node.js, Python, Git, Bash, MSYS2, WSL, or Administrator privileges are required.

---

## 1. Download & Verify SHA-256 Checksum

Download `SVG-Animator-Studio-<version>-setup-x64.exe` and `SHA256SUMS.txt` into your `Downloads` folder, then open PowerShell and verify the checksum:

```powershell
cd "$env:USERPROFILE\Downloads"
Get-FileHash -Algorithm SHA256 "SVG-Animator-Studio-<version>-setup-x64.exe"
Get-Content SHA256SUMS.txt | Select-String "setup-x64.exe"
```

**Expected result:** The hexadecimal SHA-256 hash printed by `Get-FileHash` matches the hash in `SHA256SUMS.txt` (case-insensitive).

---

## 2. Windows Defender SmartScreen Notice (Unsigned Builds)

Pre-release and community Windows installers are currently **unsigned** (no Authenticode certificate is provisioned). On first launch, Windows Defender SmartScreen may display *"Windows protected your PC"*:

1. Confirm the SHA-256 checksum matched `SHA256SUMS.txt` in Step 1.
2. Click **More info** → **Run anyway**.
3. Do **not** disable Windows Defender or SmartScreen globally.

---

## 3. Running the Setup Wizard

Double-click `SVG-Animator-Studio-<version>-setup-x64.exe` to start Setup:

1. **Install Mode:** Installs **per-user by default** (`%LOCALAPPDATA%\Programs\SVG Animator Studio`) with **no UAC / Administrator prompt**. You can optionally choose another user-writable folder.
2. **License Agreement:** Displays the MIT `LICENSE` for SVG Animator Studio.
3. **Additional Tasks:**
   - **Create a desktop shortcut** (unchecked by default).
   - **Associate `.sva` project files with SVG Animator Studio** (checked by default; registers per-user file association so double-clicking a `.sva` file opens it in Studio).
4. **Optional Component: FFmpeg (Independent Third-Party Software):**
   - Automatically checks whether FFmpeg is already installed on your PC and displays any detected path for reuse.
   - Discloses that the optional WinGet package **`Gyan.FFmpeg`** is independent third-party software licensed under **GNU GPL v3.0** (full build including `libx264`), with clickable links to `https://ffmpeg.org/legal.html`, `https://ffmpeg.org/`, and `https://www.gyan.dev/ffmpeg/builds/`.
   - **Download and install FFmpeg** is **unchecked by default**. Leave it unchecked if you already have FFmpeg or do not need MP4/Animated WebP/APNG video encoding.
5. **Optional Component: Headless Browser (Independent Third-Party Software):**
   - Automatically detects existing compatible browsers (**Microsoft Edge**, **Google Chrome**, **Brave**, or **Chromium**) for reuse. Most Windows 10/11 PCs already have Microsoft Edge pre-installed and require no download.
   - Discloses that optional WinGet package **`Google.Chrome.EXE`** is governed by the **Google Chrome Terms of Service** (`https://www.google.com/chrome/terms`).
   - **Download and install the required headless browser** is **unchecked by default**.
6. **Finish:** Setup installs the files and offers to launch **SVG Animator Studio** immediately.

> **Silent / Unattended Installs:** Administrators running `/VERYSILENT /CURRENTUSER` install SVG Animator Studio with **zero third-party downloads** by default. Only pass `/INSTALL_FFMPEG` and/or `/INSTALL_BROWSER` if explicitly opting in to WinGet downloads.

### Installed Files

| Installed Path | Purpose |
|---|---|
| `%LOCALAPPDATA%\Programs\SVG Animator Studio\svg-animator.exe` | Windows GUI launcher (no flashing console window) |
| `%LOCALAPPDATA%\Programs\SVG Animator Studio\svg-animator-console.exe` | Diagnostic console & CLI executable (for PowerShell scripts, `-smoke-test`, workflows, applets) |
| `%LOCALAPPDATA%\Programs\SVG Animator Studio\bin\sva-remote.exe` | Optional remote client CLI |
| `%LOCALAPPDATA%\Programs\SVG Animator Studio\LICENSE` & `THIRD_PARTY_NOTICES.md` | MIT licence and third-party dependency notices |
| `%LOCALAPPDATA%\Programs\SVG Animator Studio\Windows_Binary_Deployment_Guide.md` & `docs\installation\` | Offline installation documentation |
| Start Menu shortcuts | **SVG Animator Studio** and **SVG Animator Studio (Diagnostic Console)** |

---

## 4. Launching Studio & Verifying Installation

### 4.1 Start Studio Graphically

Open **SVG Animator Studio** from the Start Menu (or Desktop shortcut if selected):

- Studio starts a local server bound strictly to **`127.0.0.1`** on an available ephemeral port (never exposed to the network).
- Your default browser opens the Studio web interface automatically.
- Launching **SVG Animator Studio** a second time (or double-clicking a `.sva` file) reuses your active Studio instance rather than spawning duplicate processes.

### 4.2 Run the Built-In Smoke Test (Optional Verification)

Open PowerShell and run:

```powershell
& "$env:LOCALAPPDATA\Programs\SVG Animator Studio\svg-animator-console.exe" -smoke-test
```

**Expected result:** `SMOKE TEST PASSED` (including `optional_raster_png` `120x25` PNG verification when Microsoft Edge or Google Chrome is installed).

---

## 5. First-Run Configuration, Project Storage & Clean Shutdown

| Item | Default Windows Location |
|---|---|
| SQLite Project Library & Auto-Recovery Drafts | `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db` |
| Configuration File (`config.json`, UTF-8 and UTF-8 BOM supported) | `%APPDATA%\SVG Animator Studio\config.json` |
| Cache, Temporary Render Workspace & `instance.lock` | `%LOCALAPPDATA%\SVG Animator Studio\cache\` |

- **Saving & Reopening Projects:** Use **Projects → Save Project** in Studio. Projects persist in `studio_library.db` across restarts and upgrades.
- **Clean Shutdown:** Click **Quit** in the Studio header bar. SVG Animator Studio uses a Windows **Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`)** so any application-owned headless rendering or FFmpeg subprocesses terminate automatically without closing your personal browser tabs.

---

## 6. Upgrading & Uninstalling

### Upgrading

Run the newer `SVG-Animator-Studio-<new-version>-setup-x64.exe` over your existing installation. Close any running Studio instance first (Setup also closes running instances cleanly). Your project database (`studio_library.db`) and `config.json` are preserved untouched. See [Upgrade & Backup Guide](./UPGRADE-AND-BACKUP.md).

### Uninstalling (Data-Preserving by Default)

Open **Windows Settings → Apps → Installed apps → SVG Animator Studio → Uninstall** (or run `unins000.exe` inside the install folder):

- Removes program files, Start Menu/Desktop shortcuts, and `.sva` registry associations.
- **Preserves your saved projects and settings by default:** During interactive uninstall, a confirmation dialog asks whether you also want to delete `%LOCALAPPDATA%\SVG Animator Studio` and `%APPDATA%\SVG Animator Studio` with **No** selected as the safe default. Silent uninstalls (`/VERYSILENT`) **never** delete user data. See [Uninstall Guide](./UNINSTALL.md).

---

## 7. Troubleshooting

See [Troubleshooting Guide](./TROUBLESHOOTING.md) for SmartScreen guidance, missing FFmpeg/Edge/Chrome detection, port conflicts, and antivirus exclusions.
