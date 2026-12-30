# SVG Animator Studio

SVG Animator Studio is a self-hosted, **Go-authoritative** graphical engineering platform, Web Studio, CLI, and remote AI visual-generation service (`//go:embed`). It supports interactive vector diagrams, parametric primitives, Boolean geometry, reusable nested components, low-load animated widgets, camera/optical photo animation, animated presentations, declarative YAML/JSON macro workflows, portable framed Ken Burns slideshows, Digital Twin `.dtpack` exchange, and authenticated REST/MCP/Agent-Skill remote authoring.

> **AI & Developer Architecture Map:** See [`docs/ai-recovery/README.md`](docs/ai-recovery/README.md) (permanent AI recovery knowledge base), [`AGENTS.md`](AGENTS.md) (project rules), and [`AI_GUIDE.md`](AI_GUIDE.md) (architecture guide).

---

## Choose Your Installation Method

You can install via the **Windows Inno Setup installer** (or portable ZIP), download a **pre-compiled Linux binary**, or **compile from source**.

- **Zero external dependencies for core vector/SVG/widget/workflow use:** Ordinary SVG authoring, `.sva` projects, Stage 16C widgets, declarative workflows, and standalone animated Ken Burns SVG slideshows require **no** Go toolchain, Python, Bash, WSL, FFmpeg, or Chromium/Edge.
- **Optional media dependencies (never bundled):**
  - **FFmpeg** (optional, e.g. WinGet `Gyan.FFmpeg` on Windows or `apt install ffmpeg` on Linux) enables MP4, Animated WebP, and APNG encoding (and `slideshow.build` MP4 compilation using pure-Go frame rendering).
  - **Chromium / Google Chrome / Microsoft Edge** (optional, auto-discovered on Windows 11) enables headless browser rasterization for Studio PNG/JPEG/WebP/APNG/MP4 exports.

---

### Option A: Pre-Compiled Releases (`v1.4.1` — Linux AMD64 & Windows AMD64)

> **Download `v1.4.1`:** **`v1.4.1`** is the first complete public release with downloadable Linux AMD64 and Windows AMD64 packages (superseding the empty immutable `v1.4.0` GitHub release).  
> **Complete Self-Hosted Installation Manual:** See [`docs/installation/README.md`](docs/installation/README.md) for step-by-step installation, verification, security, backup, upgrade, uninstall, and troubleshooting guides (bundled inside every release archive).

#### 🪟 Windows 10/11 AMD64 Installation (Recommended)
1. Download **`SVG-Animator-Studio-1.4.1-setup-x64.exe`** (per-user Inno Setup installer; unsigned — verify against `SHA256SUMS.txt`) or the portable ZIP **`svg-animator_1.4.1_windows_amd64.zip`** from Releases.
2. During interactive setup, the installer detects existing FFmpeg and Edge/Chrome installations and presents **independent, opt-in third-party dependency & licensing consent pages** (WinGet `Gyan.FFmpeg` and browser detection; neither is bundled).
3. Launch **SVG Animator Studio** from the Start Menu (desktop mode binds strictly to loopback `127.0.0.1` and opens your browser automatically).
4. Optional standalone remote CLI client: **`bin\sva-remote.exe`** (bundled in installer and portable ZIP; no Go/Python/Bash required).

#### 🐧 Linux AMD64 Server / Desktop Installation
1. Download **`svg-animator_1.4.1_linux_amd64.tar.gz`** (Server `systemd` / portable), **`svg-animator_1.4.1_amd64.deb`** (Debian/Ubuntu), or **`svg-animator_1.4.1_linux_desktop_amd64.tar.gz`** (non-root XDG Desktop launcher) from Releases and verify against `SHA256SUMS.txt`.
2. Follow [`docs/installation/LINUX-SERVER.md`](docs/installation/LINUX-SERVER.md) (`sudo ./install-linux-server.sh --install --enable --start`) or [`docs/installation/LINUX-DESKTOP.md`](docs/installation/LINUX-DESKTOP.md) (`./install-linux-desktop.sh`).
3. First-run server configuration binds safely to `127.0.0.1:8088` (`localhost_only`) with AI disabled by default; see [`docs/installation/CONFIGURATION-AND-SECURITY.md`](docs/installation/CONFIGURATION-AND-SECURITY.md) for LAN or HTTPS reverse-proxy authentication.
4. *(Optional, for raster/video exports only)* Install **FFmpeg** (`sudo apt install ffmpeg`) and an unconfined **Google Chrome** `.deb` package (Ubuntu Snap Chromium's sandbox blocks `/tmp` frame writes).

---

### Option B: Compile From Source (For Developers)

#### Prerequisites
* **Go 1.26.0+** (matches `go.mod` toolchain requirement)
* **Node.js** (for running `scripts/regression-harness.js`)
* *(Optional)* **FFmpeg** & **Google Chrome / Edge** for raster/video export tests

> **Windows Developers:** When building from source on Windows, compile the embedded WebAssembly engine first (`$env:GOOS="js"; $env:GOARCH="wasm"; go build -trimpath -buildvcs=false -ldflags="-s -w" -o internal\web\static\wasm\engine.wasm .\cmd\wasm`) or run `scripts\build-windows-installer.ps1`.

#### Build Studio, WASM & Remote Client
```bash
GOOS=js GOARCH=wasm go build -o internal/web/static/wasm/engine.wasm ./cmd/wasm
go build -o bin/svg-animator ./cmd/svg-animator
go build -o bin/sva-remote ./cmd/sva-remote
./bin/svg-animator -mode server -host 127.0.0.1 -port 8088
```

#### Building on Windows (PowerShell)
```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"
go build -o bin\svg-animator-windows.exe .\cmd\svg-animator
go build -o bin\sva-remote-windows.exe .\cmd\sva-remote
.\bin\svg-animator-windows.exe -mode server -host 127.0.0.1 -port 8088
```

---

