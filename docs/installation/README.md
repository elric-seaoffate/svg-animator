# SVG Animator Studio — Installation Manual

Welcome to **SVG Animator Studio**, a self-hosted vector animation, diagram, widget, and presentation studio powered by a single native Go executable with an embedded WebAssembly scene engine and pure-Go SQLite project storage.

You do **not** need Go, Node.js, Python, Git, Bash on Windows, WSL, Electron, or an external database server to install and operate SVG Animator Studio.

---

## 1. Choose Your Installation Path (Current Release: `v1.4.1`)

SVG Animator Studio runs in two operating modes from the same core binary. Choose the guide that matches how you plan to use it:

| How You Want to Run Studio | Official `v1.4.1` Package (`<version>` = `1.4.1`) | Administrator Privileges? | Installation Guide |
|---|---|---|---|
| **Linux Server (always-on `systemd` service)** | `svg-animator_1.4.1_linux_amd64.tar.gz` or `svg-animator_1.4.1_amd64.deb` | Yes (`sudo`) | [Linux Server Installation](./LINUX-SERVER.md) |
| **Linux Desktop (local personal app)** | `svg-animator_1.4.1_linux_desktop_amd64.tar.gz` | **No** (non-root XDG user install) | [Linux Desktop Installation](./LINUX-DESKTOP.md) |
| **Windows 10/11 Desktop (standard installer)** | `SVG-Animator-Studio-1.4.1-setup-x64.exe` | **No** (per-user installer by default) | [Windows Installer Guide](./WINDOWS-INSTALLER.md) |
| **Windows 10/11 Portable (no installer)** | `svg-animator_1.4.1_windows_amd64.zip` | **No** | [Windows Portable ZIP Guide](./WINDOWS-PORTABLE.md) |

---

## 2. Manual Contents

| Guide | What It Covers |
|---|---|
| [LINUX-SERVER.md](./LINUX-SERVER.md) | Dedicated service account, `systemd` hardening, container compatibility, enabling on boot, logs, and browser access |
| [LINUX-DESKTOP.md](./LINUX-DESKTOP.md) | Non-root `~/.local` installation, application menu launcher, `.sva` file association, and XDG user directories |
| [WINDOWS-INSTALLER.md](./WINDOWS-INSTALLER.md) | Per-user Inno Setup 6 wizard, optional FFmpeg/Browser consent pages, SmartScreen, Start Menu shortcuts, and `.sva` files |
| [WINDOWS-PORTABLE.md](./WINDOWS-PORTABLE.md) | Extracting the portable ZIP, data/config directory rules, self-contained folder mode, and clean removal |
| [FIRST-RUN.md](./FIRST-RUN.md) | `-init-config`, `-print-config`, `-smoke-test`, opening Studio, creating/saving your first project, and clean shutdown |
| [CONFIGURATION-AND-SECURITY.md](./CONFIGURATION-AND-SECURITY.md) | Complete JSON schema, `localhost_only`, `cidr_allowlist`, `authenticated` mode, HTTPS reverse proxies, Bearer tokens, and optional AI |
| [UPGRADE-AND-BACKUP.md](./UPGRADE-AND-BACKUP.md) | WAL-safe SQLite backups and non-destructive upgrades across all four installation paths |
| [UNINSTALL.md](./UNINSTALL.md) | Removing program files cleanly while preserving your project database and configuration by default |
| [TROUBLESHOOTING.md](./TROUBLESHOOTING.md) | Solving port conflicts, `226/NAMESPACE` in unprivileged LXC containers, Snap Chromium, SmartScreen, and missing export tools |
| [PACKAGE-MANIFEST.md](./PACKAGE-MANIFEST.md) | Complete inventory of distributed files, archive directory layouts, checksum verification, and third-party licences |
| [INSTALLATION-TEST-REPORT.md](./INSTALLATION-TEST-REPORT.md) | Reproducible documentation-driven installation verification results and recorded checksums |

---

## 3. Supported Platforms & Verification Status (`v1.4.1`)

| Platform & Architecture | Distribution Format | Support & Verification Status |
|---|---|---|
| **Linux `amd64`** (Debian, Ubuntu, and `systemd`-based distributions) | `.tar.gz` (Server & Desktop), `.deb` | **Officially Supported & Verified** (clean `systemd` server, `.deb`, and non-root XDG desktop install tested) |
| **Windows 10 / 11 `x64`** | Inno Setup 6 `.exe` installer, Portable `.zip` | **Officially Supported & Verified** (clean per-user install, upgrade, uninstall & portable ZIP tested on Windows 11 Pro; executables are unsigned) |
| **Linux `arm64`** | Development CI cross-build only | **Not officially supported in `v1.4.1`** (cross-built only; native ARM64 runtime not verified and omitted from official `v1.4.1` release downloads) |
| **macOS** | Source build only | **Not supported / NOT TESTED** |

---

## 4. Required vs. Optional Dependencies

- **Required to install and run Studio:** None beyond a standard 64-bit Linux or Windows operating system and a modern web browser (Chrome, Edge, Firefox, or Safari) to interact with the Studio web interface.
- **What works with zero extra tools:** Full vector authoring, Low-Load animations, compiled Go Applets (`cpu-server-status`, `network-link-status`, `server-rack-status`), reusable components, `.sva` projects, standalone SVG export, Standalone HTML, Interactive Presentation HTML, Stage 16C Widget Packages, native YAML/JSON macro workflows, and MCP automation.
- **Optional third-party media export dependencies (not bundled):**
  - **Headless Chromium-based browser** (Google Chrome, Microsoft Edge, Brave, or non-Snap Chromium) — required only for server-side PNG/JPEG/WebP still rasterization and video/animated-bitmap frame rendering.
  - **FFmpeg** — required only for encoding **MP4/MPEG**, **Animated WebP**, **APNG**, **Draft Preview video**, and audio inspection.
- **Optional AI Assistant:** Disabled and completely offline by default. No cloud account, telemetry, or external API key is ever required.

See [PACKAGE-MANIFEST.md](./PACKAGE-MANIFEST.md) and `THIRD_PARTY_NOTICES.md` for full licensing details.
