# Windows Portable ZIP Guide (Windows 10 / 11 x64)

Use the portable archive (`svg-animator_<version>_windows_amd64.zip`) if you prefer not to run an installer, want to keep program binaries in a custom user folder, or need quick CLI access to `svg-animator-console.exe` and `sva-remote.exe`.

No Go compiler, Node.js, Python, Git, Bash, WSL, or Administrator privileges are required.

---

## 1. Download & Verify SHA-256 Checksum

In PowerShell, verify the downloaded ZIP against `SHA256SUMS.txt`:

```powershell
cd "$env:USERPROFILE\Downloads"
Get-FileHash -Algorithm SHA256 "svg-animator_<version>_windows_amd64.zip"
Get-Content SHA256SUMS.txt | Select-String "windows_amd64.zip"
```

**Expected result:** Both SHA-256 hashes match exactly.

> **Windows Defender SmartScreen Notice (Unsigned Builds):** Pre-release and community Windows builds are currently **unsigned** (no Authenticode certificate is provisioned). Because files extracted from an internet-downloaded ZIP carry Windows' Mark of the Web, Windows Defender SmartScreen may display *"Windows protected your PC"* on first launch. Verify the SHA-256 checksum above, then click **More info → Run anyway** (or right-click the downloaded ZIP → **Properties** → **Unblock** before extracting). Do **not** disable Windows Defender or SmartScreen globally.

---

## 2. Extract to a User-Writable Directory

Choose a normal, user-writable folder such as `%USERPROFILE%\Apps\SVG Animator Studio`:

```powershell
$Dest = "$env:USERPROFILE\Apps\SVG Animator Studio"
Expand-Archive -Path "$env:USERPROFILE\Downloads\svg-animator_<version>_windows_amd64.zip" -DestinationPath $Dest -Force
Get-ChildItem $Dest
```

> **Avoid protected directories:** Do **not** extract the portable ZIP into `C:\Program Files`, `C:\Program Files (x86)`, or `C:\Windows`, where non-elevated writes fail.

**Expected contents inside the extracted folder:**

- `svg-animator.exe` — Windows GUI executable (launches silently without a console window)
- `svg-animator-console.exe` — Diagnostic console and CLI executable
- `bin\sva-remote.exe` — Optional standalone remote client CLI
- `bin\README-FFMPEG.txt` — Optional side-by-side FFmpeg drop-in instructions
- `svg-animator.ico` — Application icon
- `svg-animator-skill-<version>.zip` — Matching portable Agent Skill bundle
- `LICENSE`, `THIRD_PARTY_NOTICES.md`, `Windows_Binary_Deployment_Guide.md`, and `docs\installation\`

*(Note: When built via the Linux cross-build script, files sit inside a versioned subfolder `svg-animator-<version>-windows-amd64\`; when built via the Windows release script / CI, files sit directly at the ZIP root. Adjust `$Dest` accordingly if a single top-level folder is present.)*

---

## 3. Starting SVG Animator Studio

### Option A: Graphical Desktop Launch (Recommended)

Double-click `svg-animator.exe` in File Explorer (or run it from PowerShell):

```powershell
Start-Process "$Dest\svg-animator.exe" -ArgumentList "--mode desktop"
```

**Expected result:** Studio binds strictly to `127.0.0.1` on an available local port and opens your default browser automatically. Click **Quit** in the Studio header to stop cleanly.

### Option B: Diagnostic Console & Built-In Smoke Test

Run `svg-animator-console.exe` from PowerShell to inspect live logs or run the built-in self-test:

```powershell
& "$Dest\svg-animator-console.exe" -version
& "$Dest\svg-animator-console.exe" -smoke-test
```

**Expected result:** Version metadata prints cleanly and `-smoke-test` finishes with `SMOKE TEST PASSED`.

---

## 4. Important: Where Portable ZIP Stores Data & Configuration

> **Read carefully — do not assume data is stored beside `svg-animator.exe` by default.**

By default, running `svg-animator.exe` in Desktop Mode uses your **standard Windows user-profile folders** (identical to the Windows Installer), so your projects are preserved automatically when you replace the portable folder:

- **Project Database:** `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db`
- **Configuration:** `%APPDATA%\SVG Animator Studio\config.json`
- **Cache & Lock:** `%LOCALAPPDATA%\SVG Animator Studio\cache\`

### Keeping Data Self-Contained Beside the Portable Folder (Optional)

If you explicitly want configuration and saved project data stored beside the extracted executables (for example on a secondary drive or dedicated project folder), pass `-config` and `-datadir` explicitly (note: in Desktop Mode, temporary render cache and `instance.lock` remain in `%LOCALAPPDATA%\SVG Animator Studio\cache\` unless you also set the `CACHE_DIRECTORY` environment variable; `-print-config` displays every exact resolved path):

```powershell
# 1. Create a conservative localhost-only config.json inside the portable folder
& "$Dest\svg-animator-console.exe" -init-config -config "$Dest\config.json" -datadir "$Dest\data"

# 2. Verify resolved paths before starting
& "$Dest\svg-animator-console.exe" --mode desktop -config "$Dest\config.json" -datadir "$Dest\data" -print-config

# 3. Launch using those exact local paths
Start-Process "$Dest\svg-animator.exe" -ArgumentList "--mode desktop -config `"$Dest\config.json`" -datadir `"$Dest\data`""
```

---

## 5. Optional Side-by-Side FFmpeg

For MP4, Animated WebP, and APNG video exports, Studio automatically detects FFmpeg installed via WinGet (`winget install --exact --id Gyan.FFmpeg --source winget`) or on `PATH`. You may also place an independently obtained `ffmpeg.exe` directly in `$Dest\bin\ffmpeg.exe` (see `bin\README-FFMPEG.txt` and `THIRD_PARTY_NOTICES.md`).

---

## 6. Upgrading & Removing a Portable Installation

### Upgrading

1. Stop any running SVG Animator Studio instance (click **Quit** in the Studio header).
2. Back up your `studio_library.db` (see [Upgrade & Backup Guide](./UPGRADE-AND-BACKUP.md)).
3. Extract the newer portable ZIP over `$Dest` (or into a new folder). If you used default user-profile storage, your projects open automatically. If you used self-contained `-datadir "$Dest\data"`, copy only the updated `.exe` and documentation files without overwriting `data\` or `config.json`.

### Removing

1. Stop SVG Animator Studio cleanly.
2. Delete the extracted program folder (`$Dest`).
3. Your saved projects in `%LOCALAPPDATA%\SVG Animator Studio` and settings in `%APPDATA%\SVG Animator Studio` remain intact unless you intentionally delete them (see [Uninstall Guide](./UNINSTALL.md)).
