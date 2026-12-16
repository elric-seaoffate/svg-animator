# SVG Animator Studio — Dependencies & Licensing Boundaries

Source of truth: [go.mod](../../go.mod) and [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md).

## 1. Direct Go Module Dependencies (`go.mod`, Go `1.26.0`)

| Module | Version | Purpose | License Class |
|---|---|---|---|
| `modernc.org/sqlite` | `v1.61.0` | Pure-Go CGo-free SQLite engine (`studio_library.db`, `workflow.db`) | BSD-3-Clause |
| `github.com/chromedp/chromedp` | `v0.21.0` | Headless Chrome/Edge DevTools Protocol driver (`internal/rasterizer`, `pkg/animlab`) | MIT |
| `github.com/chromedp/cdproto` | `v0.157.8` | CDP protocol bindings for `chromedp` | MIT |
| `gopkg.in/yaml.v3` | `v3.0.1` | Strict YAML parsing/encoding for `sva-macro` scripts (`pkg/engine/workflow`) | Apache-2.0 / MIT |
| `golang.org/x/sys` | `v0.49.0` | OS syscalls (Windows Job Objects, `CredReadW`/`CredWriteW`, process attrs) | BSD-3-Clause |

- **`cmd/sva-remote`** uses **Go stdlib only** (`CGO_ENABLED=0`, zero external modules).
- **Zero new Go modules** were added in Stage 26, Stage 27, or Stage 28.

## 2. Embedded Static & Build-Time Assets (`//go:embed`)

- `internal/web/server.go` embeds `internal/web/static/*` (HTML, CSS, vanilla JS, `wasm/engine.wasm`, `third-party-notices.md`).
- `skills/embed.go` embeds `skills/svg-animator/*` (portable external Agent Skill bundle; never includes `docs/ai-recovery/`).

## 3. Optional External Runtime Dependencies (NEVER Bundled)

| Tool | Required For | NOT Required For | Discovery (`internal/runtime/deps.go`) |
|---|---|---|---|
| **FFmpeg** (`Gyan.FFmpeg` on Windows WinGet; system `ffmpeg` on Linux) | `mp4`, `webp`, `apng`, `png` raster exports; `slideshow.build` with `exportMp4: true` | SVG, `.sva`, HTML, widgets, `.dtpack`, workflows, `slideshow.build` SVG slides | `-ffmpeg` flag → `SVG_ANIMATOR_FFMPEG` (`"none"` disables) → `config.json` → `PATH` → WinGet package dirs |
| **Chromium / Edge / Chrome** | Headless raster export (`png`, `webp`, `apng`, `mp4`) of arbitrary animated SVGs; Studio Draft Preview; `anim-test-lab` | SVG, `.sva`, HTML, widgets, `.dtpack`, workflows, `slideshow.build` (uses pure-Go mitered frames!) | `-browser` flag → `SVG_ANIMATOR_BROWSER` (`"none"` disables) → `config.json` → `PATH` → standard OS Edge/Chrome install paths |

## 4. Explicitly Disallowed Runtime Requirements

- **Client & end-user machines MUST NOT require:** Go compiler, Python, Bash, Git Bash, MSYS2, WSL, Node.js, or commercial paid API keys.
- **Dev/CI-only tools (Blackgrape / GitHub Actions):** Go `1.26.0`, Node.js (for `scripts/regression-harness.js`), Inno Setup 6 (`ISCC.exe` on `windows-latest` CI for `.exe` installer).
- **Licensing Boundary:** FFmpeg and Chrome/Edge are never redistributed in installers or portable ZIPs; Stage 20-M3 Windows installer consent screens (`packaging/windows/svg-animator.iss`) and `THIRD_PARTY_NOTICES.md` must be preserved intact.
