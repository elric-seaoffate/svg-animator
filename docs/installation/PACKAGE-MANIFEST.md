# Distribution Package Manifest & Integrity Guide

This manifest lists every distribution file produced by SVG Animator Studio's reproducible build scripts (`scripts/build-release.sh`, `scripts/build-windows-installer.ps1`, and `.github/workflows/build-distributions.yml`), its exact contents, and how to verify integrity before installation.

Current general-availability release version: **`1.4.1`** (replacing `<version>` in the templates below with `1.4.1`, e.g. `svg-animator_1.4.1_linux_amd64.tar.gz`, `svg-animator_1.4.1_linux_desktop_amd64.tar.gz`, `svg-animator_1.4.1_amd64.deb`, `SVG-Animator-Studio-1.4.1-setup-x64.exe`, `svg-animator_1.4.1_windows_amd64.zip`, and `svg-animator-skill-1.4.1.zip`). Official `v1.4.1` release downloads cover **Linux `amd64`** and **Windows `amd64`** only; Linux `arm64` remains an unofficial development CI cross-build and macOS is not supported. *(Note: `v1.4.0` was an immutable GitHub release attempt containing zero downloadable binary assets; users should download `v1.4.1`.)*

---

## 1. Distribution File Inventory

| Filename | Platform / Arch | Format | Primary Audience | Verification Status |
|---|---|---|---|---|
| `svg-animator_<version>_linux_amd64.tar.gz` | Linux `amd64` | `tar.gz` | Linux Server (`systemd`) & portable Linux users | **Built & clean-install verified** |
| `svg-animator_<version>_linux_desktop_amd64.tar.gz` | Linux `amd64` | `tar.gz` | Non-root Linux Desktop users (XDG) | **Built & clean-install verified** |
| `svg-animator_<version>_amd64.deb` | Debian / Ubuntu `amd64` | `.deb` | Debian/Ubuntu Desktop & `systemd` Server users | **Built & package/metadata verified** |
| `svg-animator_<version>_linux_arm64.tar.gz` | Linux `arm64` | `tar.gz` | ARM64 Linux servers & SBCs | **Cross-built & hygiene-verified (runtime NOT TESTED)** |
| `svg-animator_<version>_linux_desktop_arm64.tar.gz` | Linux `arm64` | `tar.gz` | ARM64 Linux desktops | **Cross-built & hygiene-verified (runtime NOT TESTED)** |
| `svg-animator_<version>_arm64.deb` | Debian / Ubuntu `arm64` | `.deb` | ARM64 Debian/Ubuntu systems | **Cross-built & package-verified (runtime NOT TESTED)** |
| `SVG-Animator-Studio-<version>-setup-x64.exe` | Windows 10/11 `x64` | Inno Setup 6 `.exe` | Windows Desktop users (recommended) | **Built on `windows-latest` CI & clean-install verified on Windows 11 Pro** |
| `svg-animator_<version>_windows_amd64.zip` | Windows 10/11 `x64` | `.zip` | Windows portable / CLI users | **Built & clean-extracted/verified on Windows 11 Pro** |
| `sva-remote.exe` | Windows 10/11 `x64` | Standalone `.exe` | Standalone remote AI/MCP client (also bundled inside installer & ZIP) | **Built & verified on Windows 11 Pro** |
| `svg-animator-skill-<version>.zip` | Cross-platform | `.zip` | Portable AI Agent Skill bundle (`SKILL.md`, `manifest.json`, schemas, examples) | **Built, verified & hygiene-checked** |
| `BUILD-METADATA.json` | All | UTF-8 JSON (no BOM) | Machine-readable version, Git commit, Go version, embedded WASM & Skill SHA-256, artifact list | **Generated & verified** |
| `BUILD_MANIFEST.txt` | Linux release bundle | Plain text | Human-readable build provenance summary | **Generated & verified** |
| `RELEASE_NOTES.md` | Linux release bundle | Markdown | Release artefact summary | **Generated & verified** |
| `SHA256SUMS.txt` | All | LF UTF-8 text | SHA-256 verification checksums for every artifact | **Generated & verified** |

---

## 2. Exact Contents of Each Package

### 2.1 Linux Server Archive (`svg-animator_<version>_linux_<arch>.tar.gz`)

```text
svg-animator-<version>-linux-<arch>/
├── svg-animator
├── bin/sva-remote
├── install-linux-server.sh
├── install-linux-desktop.sh
├── uninstall-linux-desktop.sh
├── svg-animator-skill-<version>.zip
├── LICENSE
├── THIRD_PARTY_NOTICES.md
├── Linux_Binary_Deployment_Guide.md
├── docs/installation/                (complete 12-document installation manual)
└── packaging/linux/
    ├── svg-animator.service
    ├── svg-animator@.service
    ├── config.server.example.json
    ├── config.lan-example.json
    ├── svg-animator.desktop
    ├── svg-animator-desktop.desktop
    ├── svg-animator.svg
    └── svg-animator.xml
```

### 2.2 Linux Desktop Archive (`svg-animator_<version>_linux_desktop_<arch>.tar.gz`)

```text
svg-animator-desktop-<version>-linux-<arch>/
├── svg-animator
├── bin/sva-remote
├── install-linux-desktop.sh
├── uninstall-linux-desktop.sh
├── LICENSE
├── THIRD_PARTY_NOTICES.md
├── Linux_Binary_Deployment_Guide.md
├── docs/installation/                (complete 12-document installation manual)
└── packaging/linux/
    ├── svg-animator-desktop.desktop
    ├── svg-animator.svg
    └── svg-animator.xml
```

### 2.3 Debian / Ubuntu Package (`svg-animator_<version>_<arch>.deb`)

```text
/usr/bin/svg-animator
/usr/bin/sva-remote
/lib/systemd/system/svg-animator.service
/lib/systemd/system/svg-animator@.service
/usr/share/applications/svg-animator.desktop
/usr/share/icons/hicolor/scalable/apps/svg-animator.svg
/usr/share/mime/packages/svg-animator.xml
/usr/share/svg-animator/svg-animator-skill-<version>.zip
/usr/share/svg-animator/config.server.example.json
/usr/share/svg-animator/config.lan-example.json
/usr/share/doc/svg-animator/LICENSE
/usr/share/doc/svg-animator/THIRD_PARTY_NOTICES.md
/usr/share/doc/svg-animator/Linux_Binary_Deployment_Guide.md
/usr/share/doc/svg-animator/installation/   (complete installation manual)
```

### 2.4 Windows Installer (`SVG-Animator-Studio-<version>-setup-x64.exe`)

Installs to `%LOCALAPPDATA%\Programs\SVG Animator Studio\` by default:

```text
%LOCALAPPDATA%\Programs\SVG Animator Studio\
├── svg-animator.exe
├── svg-animator-console.exe
├── bin\sva-remote.exe
├── bin\README-FFMPEG.txt
├── svg-animator.ico
├── LICENSE
├── THIRD_PARTY_NOTICES.md
├── Windows_Binary_Deployment_Guide.md
├── docs\installation\                (complete installation manual)
└── unins000.exe
```

### 2.5 Windows Portable Archive (`svg-animator_<version>_windows_amd64.zip`)

```text
├── svg-animator.exe
├── svg-animator-console.exe
├── bin/sva-remote.exe
├── bin/README-FFMPEG.txt
├── svg-animator.ico
├── svg-animator-skill-<version>.zip
├── LICENSE
├── THIRD_PARTY_NOTICES.md
├── Windows_Binary_Deployment_Guide.md
└── docs/installation/                (complete installation manual)
```

---

## 3. Verifying Package Checksums & Hygiene

### Linux

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing
```

### Windows (PowerShell)

```powershell
Get-FileHash -Algorithm SHA256 SVG-Animator-Studio-<version>-setup-x64.exe
Get-FileHash -Algorithm SHA256 svg-animator_<version>_windows_amd64.zip
Get-Content SHA256SUMS.txt
```

### Guaranteed Archive Hygiene

Every release build is verified by `scripts/verify-distribution.sh` to guarantee:

- **Zero runtime/secret files:** No `.db`, `.db-wal`, `.db-shm`, `.env`, `config.json`, `workflow_tokens.json`, `studio_users.json`, `ai_config.json`, `instance.lock`, `.key`, `.pem`, or `render_workspace/` files.
- **Zero bundled third-party binaries:** Neither FFmpeg nor any Chrome/Chromium/Edge binary is included.
- **Complete licence notices:** `LICENSE` (MIT) and `THIRD_PARTY_NOTICES.md` (covering 100% of bundled Go modules) are included in every installable package.
- **Zero private development hostnames:** All packaged documentation, scripts, configs, and Agent Skill files are scanned to ensure no private development hostnames or IPs appear.
