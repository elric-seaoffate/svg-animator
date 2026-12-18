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

### Option A: Pre-Compiled Releases

#### 🪟 Windows 11 Installation (Recommended)
1. Download **`SVG-Animator-Studio-<version>-setup-x64.exe`** (per-user Inno Setup installer) or the portable ZIP **`svg-animator_<version>_windows_amd64.zip`** from Releases.
2. During interactive setup, the installer detects existing FFmpeg and Edge/Chrome installations and presents **independent, opt-in third-party dependency & licensing consent pages** (WinGet `Gyan.FFmpeg` and browser detection; neither is bundled).
3. Launch **SVG Animator Studio** from the Start Menu (desktop mode binds strictly to loopback `127.0.0.1` and opens your browser automatically).
4. Optional standalone remote CLI client: **`sva-remote.exe`** (no Go/Python/Bash required).

#### 🐧 Linux Server / Desktop Installation
1. Download **`svg-animator`** (and optionally **`sva-remote`**) from Releases and mark executable (`chmod +x svg-animator`).
2. Start in desktop mode (`./svg-animator`) or server mode:
   ```bash
   ./svg-animator -mode server -host 0.0.0.0 -port 8088 -datadir ./data
   ```
   Open `http://localhost:8088`. By default, non-loopback server mode enforces `access_policy.mode: "authenticated"` (configurable via `config.json`: `authenticated`, `localhost_only`, `cidr_allowlist`, or `public_unauthenticated`).
3. *(Optional, for raster/video exports only)* Install **FFmpeg** (`sudo apt install ffmpeg`) and an unconfined **Google Chrome** `.deb` package (Ubuntu Snap Chromium's sandbox blocks `/tmp` frame writes).

---

### Option B: Compile From Source (For Developers)

#### Prerequisites
* **Go 1.24+** (tested on Go `1.26.0`)
* **Node.js** (for running `scripts/regression-harness.js`)
* *(Optional)* **FFmpeg** & **Google Chrome / Edge** for raster/video export tests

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

