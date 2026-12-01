# Stage 20 — Desktop Distribution and Deployment Plan

**Project:** SVG Animator Studio  
**Programme:** Stage 20 — Desktop Distribution and Deployment  
**Authoring Role:** Gemini Neon — Planning and Architecture  
**Verified Baseline:** Branch `main`, commit `8b15f5b` (Stage 19-M2 user-accepted; Stage 19 closed)  
**Status:** APPROVED — STAGE 20-M1 IN PROGRESS  
**Milestones:**
- **Stage 20-M1:** Linux Distribution and Runtime Packaging
- **Stage 20-M2:** Windows Desktop Installation

---

## 1. Verified Source and Deployment Baseline

Every item below was verified directly against the current repository and a read-only inspection of the production Kiwiberry host on `2026-12-01`.

### 1.1 Repository & Toolchain State (Verified Facts)

- **Git state:** Branch `main`, HEAD `8b15f5b` (`Stage 19-M2: Stateful Storyboard Presentations, Presenter Mode & Production Exports`), working tree clean.
- **Configured remotes:** `origin` and `gitea` (`https://127.0.0.1:3000/nigel/svg-animator.git`), `github` (`https://github.com/elric-seaoffate/svg-animator.git`) — all synced to `8b15f5b`.
- **Go toolchain:** `go1.26.0 linux/amd64`.
- **Go module dependencies (`go.mod`):** Only **two** direct dependencies:
  - `github.com/chromedp/chromedp v0.21.0` (MIT)
  - `modernc.org/sqlite v1.61.0` (BSD-3-Clause; pure Go, **zero CGO required**)
- **Embedded frontend (`internal/web/server.go:35`):** `//go:embed static/*` embeds all HTML, CSS, JavaScript, and the compiled Go/WASM engine (`internal/web/static/wasm/engine.wasm`, currently `8.2 MB`) directly into the single executable (`~31 MB` unstripped, `~24–26 MB` stripped with `-s -w`).
- **Cross-compilation verification:** Both `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/svg-animator` and `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/svg-animator` compile cleanly with zero errors on Linux.
- **Local Linux packaging tools available:** `/usr/bin/dpkg-deb`, `/usr/bin/tar`, `/usr/bin/sha256sum`. (`makensis` and `iscc` are not installed in this Linux container.)
- **Licensing files:** Neither a root `LICENSE` file nor a `THIRD_PARTY_NOTICES.md` file currently exists in the repository.

### 1.2 Live Production Kiwiberry Deployment (Verified Read-Only)

- **Host:** `Kiwiberry`, Ubuntu 24.04 (`Linux 7.0.0-31-generic x86_64`), **2 vCPUs**, **7.7 GiB RAM**, 9 GiB swap.
- **Running process:** PID `855212` — `/home/nigel/svg-animator -serve :8088` (launched directly from `/home/nigel`; no `systemd` unit is currently installed).
- **Live user data:** `/home/nigel/studio_library.db` (`41 MB`, WAL mode), `/home/nigel/config.json` (`59 bytes`), `/home/nigel/svg-animator.log`.
- **Installed rasterization dependencies:**
  - `Google Chrome 155.0.8059.84`
  - `ffmpeg 6.1.1-3ubuntu5` (Ubuntu GPL build with `libx264`, `libwebp`, `libmp3lame`, `libopus`, `apng`).

### 1.3 Concrete Distribution Gaps Found in Current Source Code (Verified Facts)

Inspecting `cmd/svg-animator/main.go`, `internal/db/sqlite.go`, `internal/web/server.go`, and `internal/rasterizer/rasterizer.go` revealed six concrete issues that must be resolved during Stage 20:

1. **Working-directory write assumption (`cmd/svg-animator/main.go:39,59`):** `defaultAppConfig()` defaults `DataDir` to `"."` and `loadOrCreateConfig()` auto-writes `config.json` to the current working directory. In a system install (`/usr/bin/svg-animator` or `C:\Program Files\SVG Animator Studio\`), the binary directory is read-only for normal users.
2. **Hardcoded Windows-breaking `file://` URL in rasterizer (`internal/rasterizer/rasterizer.go:1966,1977`):**
   - Current code constructs `fileURL := "file://" + filepath.ToSlash(absPath)` and checks `if reqURL == fileURL` inside the `fetch.RequestPaused` SSRF interceptor.
   - On Windows, `filepath.ToSlash("C:\\Users\\Alice Smith\\...")` produces `file://C:/Users/Alice Smith/...` instead of RFC 8089 `file:///C:/Users/Alice%20Smith/...`. Chromium percent-encodes spaces and normalizes three slashes, causing `reqURL == fileURL` to fail and **block the main export document on Windows**.
3. **Unencoded SQLite file URI (`internal/db/sqlite.go:48`):** `fmt.Sprintf("file:%s?_pragma=...", dbPath)` does not convert Windows backslashes or escape `#`/`?` characters in user paths.
4. **Hardcoded `"ffmpeg"` & implicit Chromium discovery (`internal/rasterizer/rasterizer.go:50,101,110,125,1949`):** FFmpeg is invoked strictly as `"ffmpeg"` from `PATH` with no configurable path, no pre-flight diagnostics, and no Windows `SysProcAttr{HideWindow: true}` (which causes flashing console windows under a GUI Windows build). `chromedp` relies only on its built-in default search list without custom path overrides or Microsoft Edge fallback awareness.
5. **Unconditional `--no-sandbox` (`internal/rasterizer/rasterizer.go:1952`):** Currently always passed; on ordinary non-root Linux/Windows desktop sessions, Chromium sandboxing should be preferred where supported, with `--no-sandbox` applied only when required (root/container/explicit override).
6. **Stale build metadata defaults (`cmd/svg-animator/main.go:21-25`):** `Version = "1.2.0"`, `GitCommit = "63b4c91"`, `BuildDate = "2026-11-10"` are hardcoded fallback constants and are not injected by `build_and_run.sh` or `build_and_run.bat`.

---

## 2. Distribution Architecture Comparison & Recommendation

### 2.1 Candidate Approaches Evaluated

| Criterion | A. Local Go Server + System Browser (**Recommended**) | B. Local Go Server + Chromium `--app=` Window (Optional Mode) | C. Embedded WebView Shell (Wails / Tauri) | D. Packaged Chromium Runtime (Electron / CEF) |
|---|---|---|---|---|
| **Installation simplicity** | Single `~25 MB` native binary; no extra runtime frameworks | Same binary as A; opens chromeless window if Chrome/Edge exists | Requires WebKitGTK (Linux) / WebView2 (Windows) + CGO/Rust toolchain | Large `150–250 MB` installer bundling entire browser |
| **Application & SVG fidelity** | 100% identical to Kiwiberry Studio; full browser SVG/WASM engine | Identical to A, with dedicated app window chrome | **Risk:** WebKitGTK on Linux differs from Chromium on SVG filters/SMIL | High fidelity, but diverges from system browser updates |
| **Export correctness** | Reuses verified Chromium-to-FFmpeg streaming pipeline unchanged | Same as A | Still needs external Chromium + FFmpeg for rasterized exports | Bundles Chromium, still needs FFmpeg + H.264 codec licensing |
| **Resource consumption** | Minimal (`~20–40 MB` Go process + user's existing browser) | Same as A | Medium (separate WebView process) | High (dedicated full Chromium instance) |
| **Security & updates** | System browser self-updates CVEs; loopback-only server | Same as A | Tied to OS WebView patch cycle | **High burden:** project must ship urgent browser CVE rebuilds |
| **Linux & Windows parity** | Single pure-Go codebase; `CGO_ENABLED=0` cross-compiles cleanly | Same as A with small OS launcher helper | Platform-specific WebView bugs & native build matrices | Platform-specific Electron packaging & signing overhead |
| **Maintenance burden** | Lowest; zero frontend duplication | Very low (fallback to A if `--app=` unavailable) | High (new framework, IPC bridge, CGO build pipeline) | High (Node/Electron runtime + CVE maintenance) |

### 2.2 Recommended Primary Architecture

**Recommendation:** Adopt **Option A (Local Go Server + System Browser)** as the primary distribution architecture, with **Option B (optional Chromium/Edge `--app=` window launch)** supported as a clean user-configurable desktop launcher preference that falls back seamlessly to the default system browser.

**Why this fits SVG Animator Studio:**
- Preserves `AGENTS.md`'s fundamental rule (`Go Engine → WASM Bridge → JS Browser Adapter → Browser SVG Engine`) with **zero** frontend rewrite or duplicate SVG engine.
- Keeps `CGO_ENABLED=0` pure-Go builds for `linux/amd64`, `linux/arm64`, and `windows/amd64`.
- Reuses the verified Stage 17–19 Chromium-to-FFmpeg PNG-pipe export pipeline without building a second renderer.
- Avoids bundling `200+ MB` of browser binaries and inheriting Chrome's bi-weekly security patch burden.

---

## 3. Dual-Mode Single Binary: Server Mode vs Desktop Mode

A single `svg-animator` executable serves both deployments via an explicit `--mode` flag (`auto`, `desktop`, `server`):

- **Server Mode (`--mode server`, or automatically selected when `-serve`, `-host`, `-port`, or `SVG_ANIMATOR_MODE=server` is supplied):**
  - Headless operation suitable for Kiwiberry and Linux servers.
  - Binds to the configured address/port (preserving exact compatibility with `/home/nigel/svg-animator -serve :8088`).
  - Does **not** attempt to open a browser or create a desktop single-instance lock.
  - Handles `SIGINT` / `SIGTERM` cleanly for `systemd`.
- **Desktop Mode (`--mode desktop`, default when launched from a desktop shortcut / Start Menu / without `-serve`):**
  - Binds strictly to **`127.0.0.1:0`** (OS-assigned ephemeral loopback port) — never exposes the local Studio to the LAN and never collides with port `8088` or other local services.
  - Uses a per-user single-instance lock file (`instance.lock`) in the user runtime/cache directory.
  - Automatically opens `http://127.0.0.1:<port>/` in the user's browser (or Chromium/Edge `--app=` window if configured).
  - Supports opening a `.sva` project file passed on the command line (`svg-animator /path/to/diagram.sva`) either on cold start or by forwarding the open request to the running instance.

---

## 4. Stage 20-M1 — Linux Distribution Strategy

### 4.1 Supported Initial Formats & Boundaries

1. **Debian / Ubuntu `.deb` package (`svg-animator_<version>_amd64.deb` and `arm64.deb`):**
   - Built reproducibly with `dpkg-deb` (already available in the build environment).
   - **Installed files:**
     - `/usr/bin/svg-animator` (native binary with embedded static assets + WASM)
     - `/usr/share/applications/svg-animator.desktop` (Desktop Mode launcher, registers `application/x-svg-animator-sva` / `.sva`)
     - `/usr/share/icons/hicolor/scalable/apps/svg-animator.svg`
     - `/usr/share/mime/packages/svg-animator.xml` (`.sva` MIME association)
     - `/lib/systemd/system/svg-animator.service` and `/lib/systemd/system/svg-animator@.service` (disabled by default — opted in by server admins)
     - `/usr/share/doc/svg-animator/LICENSE` and `THIRD_PARTY_NOTICES.md`
   - **Debian dependencies:** `Recommends: ffmpeg` (not `Depends`, so Studio installs and runs for SVG/HTML/presentation authoring even without FFmpeg or Chrome).
2. **Portable Linux Archive (`svg-animator_<version>_linux_amd64.tar.gz` and `arm64.tar.gz`):**
   - Contains `svg-animator`, `LICENSE`, `THIRD_PARTY_NOTICES.md`, `README-INSTALL.txt`, and example `systemd` unit files.
   - Works on Fedora, Arch, Mint, Alpine (static `CGO_ENABLED=0`), and home-directory deployments.
3. **Non-Destructive Server Upgrade Script (`scripts/install-linux-server.sh`):**
   - Upgrades `/usr/local/bin/svg-animator` or a specified target path (such as Kiwiberry's `/home/nigel/svg-animator`) atomically (`install` + `mv`), **never** overwriting `studio_library.db` or `config.json`.
- **Explicitly deferred:** AppImage and Flatpak are deferred out of M1 to avoid FUSE/sandbox restrictions that conflict with system Chromium/FFmpeg discovery.

### 4.2 Kiwiberry Compatibility Guarantee

- Existing `/home/nigel/svg-animator -serve :8088` remains 100% compatible.
- Legacy working-directory detection: if `-datadir` is not passed AND `studio_library.db` or `config.json` already exists in the current working directory (as on Kiwiberry), Server Mode continues using that directory rather than silently moving to `~/.local/share/svg-animator`.

---

## 5. Stage 20-M2 — Windows Desktop Installation Strategy

### 5.1 Executable & Launch Experience

- **Build target:** `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`.
- **No console flash:** Built with `-ldflags="-s -w -H=windowsgui"` for the desktop binary (`svg-animator.exe`), with a separate optional CLI/server flag or console-attached diagnostic mode (`svg-animator-cli.exe` or log file in `%LOCALAPPDATA%\SVG Animator Studio\logs\studio.log`) so normal double-click launch never opens a blank black Command Prompt window.
- **Hidden child processes:** All `exec.CommandContext` invocations for FFmpeg and Chromium on Windows use `windows_proc_windows.go` (`SysProcAttr{HideWindow: true}`) so exports never flash console windows.

### 5.2 Installer Technology & User Experience

- **Primary Installer:** **Inno Setup** (`.exe` installer, `SVG-Animator-Studio-<version>-setup-x64.exe`).
  - **Default install scope:** Per-user (`{localappdata}\Programs\SVG Animator Studio`) — requires **no Administrator privileges / UAC prompt** for ordinary users. Optional "Install for all users" mode supported via `PrivilegesRequiredOverridesAllowed=dialog`.
  - **Shortcuts:** Start Menu entry (`SVG Animator Studio`), optional Desktop shortcut (checkbox, unchecked or user-selectable), and `Uninstall SVG Animator Studio`.
  - **File association:** Registers `.sva` with `SVG Animator Studio` so double-clicking a `.sva` file launches/reuses Studio and opens the project.
  - **Uninstaller:** Cleanly stops any running desktop instance, removes program files and shortcuts, and **preserves `%LOCALAPPDATA%\SVG Animator Studio` (user database, projects, recovery drafts, config)** by default. An explicit unchecked opt-in prompt allows removing user data only if the user consciously requests it.
- **Secondary Format:** **Portable Windows Archive** (`svg-animator_<version>_windows_amd64.zip`) for users who prefer no installer.

### 5.3 Initial Windows M2 Scope Boundaries

- **Supported:** Windows 10 (64-bit) and Windows 11 (64-bit) `amd64`, normal non-admin user accounts, spaces/Unicode in user profile paths, native Chrome or pre-installed Microsoft Edge for headless export, user-installed FFmpeg (or guided `winget install Gyan.FFmpeg`).
- **Not supported in initial M2:** 32-bit Windows (`386`), Windows ARM64 (deferred unless requested), automatic background silent updaters, or EV code signing unless a signing certificate is provided.

---

## 6. Chromium and FFmpeg Dependency Strategy

### 6.1 Discovery Order & Diagnostics

Create a shared `internal/runtime/deps.go` package used by both `internal/rasterizer` and a new `GET /api/system/diagnostics` endpoint:

1. **Chromium / Headless Browser Discovery Order:**
   - Explicit `SVG_ANIMATOR_BROWSER` env var or `browser_path` in `config.json`.
   - **Linux:** `google-chrome`, `google-chrome-stable`, `chromium`, `chromium-browser`, `brave-browser`, `/usr/bin/google-chrome`, `/usr/bin/chromium`. Detect and **warn** if the resolved binary is `/snap/bin/chromium` (Snap confinement blocks `/tmp` and custom render workspaces).
   - **Windows:** `chrome.exe` in `PATH`, `%ProgramFiles%\Google\Chrome\Application\chrome.exe`, `%ProgramFiles(x86)%\Google\Chrome\Application\chrome.exe`, `%LOCALAPPDATA%\Google\Chrome\Application\chrome.exe`, followed by **Microsoft Edge** (`%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe`, `%ProgramFiles%\Microsoft\Edge\Application\msedge.exe` — pre-installed on Windows 10/11!).
2. **FFmpeg Discovery Order:**
   - Explicit `SVG_ANIMATOR_FFMPEG` env var or `ffmpeg_path` in `config.json`.
   - Side-by-side `<exe-dir>/bin/ffmpeg(.exe)` (allows users or optional packages to drop FFmpeg beside the binary without touching system `PATH`).
   - System `PATH` (`exec.LookPath("ffmpeg")`).
   - **Windows common fallback locations:** `%LOCALAPPDATA%\Microsoft\WinGet\Links\ffmpeg.exe`, `C:\ffmpeg\bin\ffmpeg.exe`.
3. **Pre-Flight Diagnostics & Graceful Degradation:**
   - On startup and via `GET /api/system/diagnostics`, report `{ browserFound, browserPath, browserVersion, browserWarning, ffmpegFound, ffmpegPath, ffmpegVersion, encoders: { libx264, libwebp, apng } }`.
   - Studio editing, SVG export, Standalone HTML export, Widget export, `.sva` save/load, and Live Presenter Mode remain **100% functional** even if both Chromium and FFmpeg are absent.
   - Animated Export Studio displays a clear, non-technical status banner and copyable install command (`sudo apt install ffmpeg` / `winget install Gyan.FFmpeg`) when a dependency is missing.

### 6.2 Sandbox, Process Cleanup & Bundling Policy

- **Do NOT bundle Chromium:** Avoids `~250 MB` bloat, CVE liability, and proprietary codec redistribution issues. On Windows 10/11, pre-installed Microsoft Edge provides out-of-the-box Chromium CDP compatibility even when Google Chrome is not installed (to be verified on real Windows in M2).
- **FFmpeg bundling:** Recommend **system-installed / user-managed FFmpeg** as the default policy (cleanest licensing; zero GPL redistribution obligation on SVG Animator Studio). If the user later requests an all-in-one Windows bundle, it must use a documented GPL/LGPL-compliant FFmpeg build with matching license/source notice (see Section 12 & Section 16 Decision #2).
- **Process cleanup:** Preserve `cancelAllActiveJobs()`, `defer cancelAlloc()`, and `ffmpegPipeEncoder.abort()`, and on Windows assign child processes to a **Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`)** so even an abrupt crash cannot orphan Chromium or FFmpeg processes.

---

## 7. Desktop Runtime Startup and Shutdown Lifecycle

1. **Startup & Port Allocation:**
   - Desktop Mode checks `<cache_dir>/instance.lock` (JSON: `{ pid, port, token, startedAt }`).
   - If a lock exists, probe `GET http://127.0.0.1:<port>/api/system/health` with a 500 ms timeout:
     - **Alive:** Forward any CLI `.sva` file path to the running instance (or simply open `http://127.0.0.1:<port>/` in the browser) and exit cleanly (`0`).
     - **Unresponsive / Stale:** Remove the stale `instance.lock` file and continue cold startup.
   - Bind `net.Listen("tcp", "127.0.0.1:0")`, record actual port, write `instance.lock` atomically, initialize SQLite + clean stale `render_workspace`, then launch the browser pointing to `http://127.0.0.1:<port>/`.
2. **Multi-Tab & Shutdown Behaviour:**
   - Users may open multiple browser tabs against the local instance safely.
   - Because closing a browser tab does not send a signal to the Go server, Desktop Mode provides:
     - An explicit **"Quit Studio"** button in the Studio header (visible only in Desktop Mode) calling `POST /api/system/shutdown` (protected by `checkSameOrigin` + per-session loopback token).
     - Graceful `SIGINT`/`SIGTERM` (Linux) and `WM_CLOSE`/console-control (Windows) shutdown hooks.
   - Shutdown sequence: cancel all active Chromium/FFmpeg render jobs (`cancelAllActiveJobs()`), drain HTTP server (`10s` timeout), checkpoint & close SQLite WAL (`db.CloseDB()`), remove temporary `render_workspace` job dirs, delete `instance.lock`, and exit `0`.

---

## 8. User Data, Configuration and Project Portability

| Data Category | Linux Desktop (XDG) | Linux Server (Kiwiberry / systemd) | Windows Desktop |
|---|---|---|---|
| **Program Binary** | `/usr/bin/svg-animator` (or portable dir) | `/home/nigel/svg-animator` or `/usr/local/bin/svg-animator` | `%LOCALAPPDATA%\Programs\SVG Animator Studio\svg-animator.exe` |
| **Config (`config.json`)** | `~/.config/svg-animator/config.json` | `/home/nigel/config.json` or `/etc/svg-animator/config.json` | `%APPDATA%\SVG Animator Studio\config.json` |
| **SQLite DB & Recovery Drafts** | `~/.local/share/svg-animator/studio_library.db` | `/home/nigel/studio_library.db` or `/var/lib/svg-animator/studio_library.db` | `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db` |
| **Temp Render Workspace & Lock** | `~/.cache/svg-animator/render_workspace` | `<datadir>/render_workspace` | `%LOCALAPPDATA%\SVG Animator Studio\cache\render_workspace` |
| **Logs** | `~/.local/state/svg-animator/studio.log` | `journald` or `/home/nigel/svg-animator.log` | `%LOCALAPPDATA%\SVG Animator Studio\logs\studio.log` |
| **Portable `.sva` Projects** | User-chosen folder (e.g. `~/Documents`) | Downloaded/uploaded via Studio UI | User-chosen folder (e.g. `%USERPROFILE%\Documents`) |

- **Data protection on uninstall:** Neither `apt remove svg-animator` nor the Windows uninstaller deletes `~/.local/share/svg-animator` or `%LOCALAPPDATA%\SVG Animator Studio` automatically.
- **Cross-platform portability:** `.sva` files (ZIP + manifest + `project.json` + bundled assets) are 100% OS-independent and move freely between Linux Desktop, Windows Desktop, and hosted Kiwiberry with zero migration.

---

## 9. Export Compatibility Assessment

| Export Format | Requires Browser (Headless)? | Requires FFmpeg? | Works Without Optional Deps? | Windows-Specific Risk & Required Fix |
|---|---|---|---|---|
| **SVG (Standalone / Animated)** | No | No | **Yes** | None (browser download) |
| **Standalone HTML / Interactive Presentation HTML** | No | No | **Yes** | None (self-contained offline `.html`) |
| **Widget Package (`.zip`)** | No | No | **Yes** | None (Go ZIP encoder) |
| **PNG / JPEG / Still WebP (Canvas Still Export)** | No (client canvas) | No | **Yes** | None |
| **MP4 (H.264 + optional Audio)** | **Yes** | **Yes** (`libx264`, `aac`) | No | Fix `file:///` URI + spaces/Unicode, `HideWindow`, check `libx264` availability |
| **Animated WebP** | **Yes** | **Yes** (`libwebp`) | No | Fix `file:///` URI + spaces/Unicode, `HideWindow` |
| **APNG** | **Yes** | **Yes** (`apng`) | No | Fix `file:///` URI + spaces/Unicode, `HideWindow` |
| **Draft Preview (Fast WebP)** | **Yes** | **Yes** (`libwebp`) | No | Same as Animated WebP |
| **Complete Presentation Export (Video/WebP/APNG)** | **Yes** | **Yes** | No | Same as above + verify `evaluatePresentationAtTime` under Windows Chrome/Edge |

**Additional Windows edge cases to verify in M2:**
- Paths with spaces and non-ASCII Unicode characters (e.g. `C:\Users\José García\...`).
- Long paths (`>260` chars) — keep `render_workspace` job folder names short (`job-<8hex>`).
- Windows Defender / antivirus momentary file locks on newly written `.mp4`/`.png` files (short retry on temp cleanup).
- Explicit cancellation mid-export must terminate both Chromium and FFmpeg cleanly without leaving locked files.

---

## 10. Release, Versioning, Upgrade and Uninstall Strategy

- **Versioning:** Adopt semantic versioning injected at build time via `-ldflags`:
  `-X main.Version=<ver> -X main.GitCommit=<sha> -X main.BuildDate=<iso> -X main.GoVersion=<go>`
  *(Recommended first Stage 20 release tag: `v1.3.0`, or `v2.0.0` if marking desktop availability as a major release — see Section 16 Decision #4.)*
- **Reproducible Release Script (`scripts/build-release.sh`):**
  1. Verifies clean Git state (or stamps `-dirty`).
  2. Compiles `internal/web/static/wasm/engine.wasm` (`GOOS=js GOARCH=wasm -trimpath -ldflags="-s -w"`) and records its SHA-256.
  3. Builds `linux/amd64`, `linux/arm64`, and `windows/amd64` binaries with `CGO_ENABLED=0 -trimpath`.
  4. Packages `.deb`, `.tar.gz`, and `.zip` (plus Inno Setup `.iss` script for Windows installer build).
  5. Generates `SHA256SUMS.txt` and `RELEASE_NOTES.md`.
  6. Explicitly excludes `*.db*`, `config.json`, `*.env`, and `render_workspace/`.
- **Updates:** Simple, user-controlled upgrades — no background auto-updater daemon. Users download the new `.deb` / installer / archive and install over the existing version; program files are replaced atomically while user data (`studio_library.db`, `config.json`, recovery drafts) is untouched.

---

## 11. Security and Licensing Findings

### 11.1 Security
- **Loopback isolation:** Desktop Mode binds strictly to `127.0.0.1:0` (unreachable from the LAN).
- **CSRF / local-endpoint protection:** Keep `checkSameOrigin` on all mutating endpoints and require a per-launch random session token header on `POST /api/system/shutdown`.
- **No elevated privileges:** Desktop installs run as a standard user on both Linux and Windows.
- **Windows SmartScreen (Verified Risk):** An unsigned Windows `.exe` / Inno Setup installer will trigger a Windows Defender SmartScreen ("Windows protected your PC — More info → Run anyway") warning until it is signed with a trusted Authenticode certificate (OV/EV or Azure Trusted Signing). Document this clearly in M2 release notes unless signing infrastructure is provisioned.

### 11.2 Licensing (Verified Findings)
- **Action required in M1:** Add a root `LICENSE` file (user to confirm project license, e.g. MIT or Apache-2.0) and `THIRD_PARTY_NOTICES.md` covering:
  - `github.com/chromedp/chromedp` & `cdproto` (MIT)
  - `modernc.org/sqlite` & runtime libs (BSD-3-Clause)
  - Go standard library & `wasm_exec.js` (BSD-3-Clause)
- **Chromium & FFmpeg:** Because our recommended strategy uses **system-installed** Chromium/Edge and FFmpeg rather than bundling them, SVG Animator Studio does **not** redistribute GPL `libx264` or proprietary browser binaries. If FFmpeg is ever bundled in a future Windows installer, GPL v2/v3 compliance (including full license text and corresponding source offer for GPL builds containing `libx264`) is mandatory.

---

## 12. Preliminary System Requirements (Provisional)

*Note: Figures below are **provisional**, extrapolated from verified Kiwiberry measurements (2 vCPUs, 7.7 GiB RAM, `640×360` 3s exports in `2.2–3.1s`, `1280×1280 @ 30 FPS` 2.5s presentation MP4 in `6.50s`), and must be validated on representative Linux and Windows desktop hardware.*

| Tier | CPU | RAM | Free Disk Space | GPU | Intended Workload |
|---|---|---|---|---|---|
| **Minimum (Authoring & Still/HTML Export)** | 2-core x86_64 / ARM64 | 4 GB | 500 MB (app + projects) | Integrated (no dedicated GPU required) | Diagram authoring, Low-Load Effects, Live Presenter Mode, SVG/HTML/Still export |
| **Recommended (HD Video & Presentation Export)** | 4+ cores | 8–16 GB | 2+ GB (includes temp workspace & exports) | Integrated (headless Chromium runs CPU-only with `--disable-gpu`) | 1080p / 1280×1280 @ 30 FPS MP4/WebP/APNG exports, optical filters, large photo projects |

---

## 13. Linux and Windows Test Matrix

| Test Case | Linux (Automated on Kiwiberry / Container) | Windows (Requires Real Windows 10/11 Machine or VM) |
|---|---|---|
| Clean install (`.deb` / Inno Setup) | Automated in clean Debian/Ubuntu environment | **Manual / Real Windows VM required** |
| Standard non-admin user launch & browser auto-open | Automated + Desktop visual check | **Real Windows required** |
| Single-instance reuse & stale `instance.lock` recovery | Automated (Go + live process test) | **Real Windows required** |
| Clean shutdown (`Quit Studio` & signal) + 0 orphan Chromium/FFmpeg | Automated (`pgrep` verification) | **Real Windows required** (`tasklist` / Job Object verification) |
| Missing Chromium / Missing FFmpeg diagnostics & graceful editing | Automated (override empty path) | **Real Windows required** |
| Project save/reopen, `.sva` portability & Stage 19-M1 auto-recovery | Automated (Go + Chromium) | **Real Windows required** (incl. space & Unicode username path) |
| Presentation playback & offline `_presentation.html` | Automated (headless Chromium) | **Real Windows required** (Chrome & Edge) |
| Encoded MP4, Animated WebP, APNG, Draft Preview, 1280×1280 30 FPS | Automated (`ffprobe` + pixel-diff on Kiwiberry) | **Real Windows required** (`ffprobe` + decoded frame check; **do not claim pass from cross-compile alone**) |
| Upgrade preserving `studio_library.db` & `config.json` | Automated | **Real Windows required** |
| Uninstall preserving user data by default | Automated | **Real Windows required** |
| Kiwiberry existing `-serve :8088` deployment regression | Automated on Kiwiberry | N/A |

---

## 14. Stage 20-M1 — Implementation-Ready Hydrogen Assignment (Linux Distribution & Shared Architecture)

**Scope:** Build the shared cross-platform distribution foundation and complete Linux packaging/runtime support without modifying Kiwiberry's live data or adding unrelated Studio features.

### M1 Checkpoints
1. **Checkpoint 1 — Shared Distribution Core & Build Metadata:**
   - Add `internal/runtime/paths.go` (XDG / Windows user directories + legacy CWD detection for Server Mode), `internal/runtime/deps.go` (Chromium/Edge & FFmpeg discovery + version/encoder probing), and `internal/runtime/instance.go` (single-instance `instance.lock` + stale lock recovery).
   - Fix `internal/rasterizer/rasterizer.go` RFC 8089 `file:///` URI construction + percent-encoded `fetch.RequestPaused` matching, configurable browser/FFmpeg paths, and conditional `--no-sandbox`.
   - Fix `internal/db/sqlite.go` URI path encoding.
   - Inject `Version`, `GitCommit`, `BuildDate`, `GoVersion` via `-ldflags`.
2. **Checkpoint 2 — Dual-Mode Lifecycle & Diagnostics UI:**
   - Add `--mode auto|desktop|server` and `--open-browser` flags in `cmd/svg-animator/main.go`.
   - Add `GET /api/system/health`, `GET /api/system/diagnostics`, and token-protected `POST /api/system/shutdown` in `internal/web/server.go`.
   - Add Desktop Mode **Quit Studio** button and non-intrusive Export dependency status/guidance banner in the UI.
3. **Checkpoint 3 — Reproducible Linux Build & Packaging:**
   - Add `LICENSE` and `THIRD_PARTY_NOTICES.md`.
   - Create `scripts/build-release.sh` (WASM build + SHA-256 verification + `linux/amd64` & `linux/arm64` builds + `.deb` package via `dpkg-deb` + `.tar.gz` portable archive + `SHA256SUMS.txt`).
   - Include `.desktop` launcher, SVG icon, `.sva` MIME XML, and optional `systemd` unit files.
4. **Checkpoint 4 — Desktop & Server Lifecycle Verification:**
   - Verify Desktop Mode (`127.0.0.1:0`, single-instance reuse, stale lock recovery, clean `Quit Studio` shutdown) and Server Mode (`-serve :8088`, `SIGINT`/`SIGTERM`, zero orphan Chromium/FFmpeg processes).
5. **Checkpoint 5 — Upgrade, Uninstall & Kiwiberry Compatibility:**
   - Create `scripts/install-linux-server.sh` and verify clean `.deb` install → upgrade → uninstall preserves user data (`~/.local/share/svg-animator/studio_library.db`).
   - Verify Kiwiberry's `/home/nigel/svg-animator -serve :8088` works identically with its existing `studio_library.db` and `config.json`.
6. **Checkpoint 6 — Regression, Documentation & Release Verification:**
   - Run `go vet`, `go test ./...`, full Node regression harness (`106+` scenarios), and live Kiwiberry Chromium/FFmpeg verification.
   - Update BookStack Stage 20 page and User Guide, commit, and push to all remotes.
   - **Stop at:** `Stage 20-M1 — IMPLEMENTED, AWAITING USER ACCEPTANCE`.

### M1 Acceptance Criteria
- Clean `.deb` and `.tar.gz` packages install, launch, upgrade, and uninstall cleanly on Debian/Ubuntu without touching user data.
- Missing FFmpeg or Chromium produces clear actionable diagnostics while Studio editing/SVG/HTML/presentation authoring continues working.
- Existing Kiwiberry deployment passes full regression with zero data loss and zero orphan processes.

---

## 15. Stage 20-M2 — Implementation-Ready Hydrogen Assignment (Windows Desktop Installation)

**Prerequisite:** User acceptance of Stage 20-M1.

**Scope:** Deliver a normal, non-developer Windows 10/11 desktop installation experience reusing the M1 shared runtime architecture.

### M2 Checkpoints
1. **Checkpoint 1 — Windows Runtime, Hidden Child Processes & Job Object Cleanup:**
   - Add `internal/runtime/proc_windows.go` (`SysProcAttr{HideWindow: true}` for FFmpeg/Chromium subprocesses + Windows Job Object `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` for guaranteed orphan prevention) and `internal/runtime/browser_windows.go` (default browser / Edge `--app=` launch).
   - Build `windows/amd64` GUI executable (`-H=windowsgui`) with file logging to `%LOCALAPPDATA%\SVG Animator Studio\logs\studio.log`.
2. **Checkpoint 2 — Inno Setup Installer & Portable ZIP:**
   - Create `packaging/windows/svg-animator.iss` (per-user default install to `%LOCALAPPDATA%\Programs\SVG Animator Studio`, no UAC required, Start Menu + optional Desktop shortcut, `.sva` file association, clean uninstaller preserving `%LOCALAPPDATA%\SVG Animator Studio` by default with explicit opt-in checkbox to remove user data).
   - Extend `scripts/build-release.sh` (and add `scripts/build-windows-installer.ps1`) to produce `svg-animator_<ver>_windows_amd64.zip` and the Inno Setup installer + `SHA256SUMS.txt`.
3. **Checkpoint 3 — Windows Chromium/Edge & FFmpeg Integration:**
   - Verify discovery of Chrome, pre-installed Microsoft Edge (`msedge.exe`), and FFmpeg (side-by-side `bin\ffmpeg.exe`, `PATH`, `WinGet\Links`).
   - Verify missing-dependency UI messaging and `winget` install guidance.
4. **Checkpoint 4 — Persistence, `.sva` File Association & Presentation Playback:**
   - Verify SQLite DB + Stage 19-M1 auto-recovery + Stage 19-M2 presentation playback and offline `_presentation.html` under Windows paths containing spaces and Unicode characters.
5. **Checkpoint 5 — Full Real-Windows Media Export Verification (Mandatory Manual/VM Gate):**
   - On an actual Windows 10/11 machine/VM, verify decoded output for PNG, JPEG, Still WebP, SVG, Standalone HTML, MP4, Animated WebP, APNG, Draft Preview, and Complete Presentation Export, plus mid-export cancellation and zero leftover `chrome.exe`/`msedge.exe`/`ffmpeg.exe` processes.
6. **Checkpoint 6 — Upgrade/Uninstall, SmartScreen Docs & Release Sign-Off:**
   - Verify upgrade over existing Windows installation preserves user projects and uninstall preserves user data by default.
   - Document Windows installation, SmartScreen guidance, and troubleshooting in BookStack & repository docs.
   - **Stop at:** `Stage 20-M2 — IMPLEMENTED, AWAITING USER VISUAL ACCEPTANCE` (with explicit checklist for any manual Windows verification if CI/VM is unavailable to Hydrogen).

---

## 16. Approved Architecture Decisions

The following decisions were approved by the user on `2026-12-01` prior to Stage 20-M1 implementation:

1. **Desktop Runtime:** **Approved** — Local Go server plus system browser, optionally launching Chrome/Edge in application-window mode (`--app=`).
2. **FFmpeg Distribution Policy:** **Approved** — Discover existing installations and support a side-by-side executable (`bin/ffmpeg`). Do not bundle FFmpeg initially; provide clear installation guidance.
3. **Project License:** **MIT** preferred, subject to verification of code ownership, existing third-party licenses, and redistribution rights (verified: all direct and indirect Go dependencies are MIT, BSD-3-Clause, or Apache-2.0 — compatible with MIT).
4. **Windows Code Signing:** **Approved** — Plan for an unsigned initial Windows test release in Stage 20-M2 with accurate SmartScreen documentation; do not disable Windows security protections.
5. **Release Versioning:** **Approved** — Use `v1.3.0` as the intended distribution release version, subject to successful verification; do not tag an unverified release.
