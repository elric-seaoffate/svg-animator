# Media Export & Native Cross-Platform Slideshows

- **Purpose:** Native Go framed Ken Burns slideshow planner/renderer (`slideshow.build`, 42nd workflow skill) and optional FFmpeg/Chromium media encoding for MP4, Animated WebP, and APNG across Windows and Linux without Bash, Python, or WSL.
- **Status:** `VERIFIED` (Stage 26 Addendum verified on Hazelnut Windows 11 + Blackgrape Linux at `4974b6c` / `887eabb`, awaiting merge to `main`).
- **Ownership:** `internal/workflow/slideshow.go`, `internal/runtime/deps.go`, `internal/rasterizer/rasterizer.go`.
- **Entrypoints:** Workflow skill `slideshow.build` (`internal/workflow/executor.go` → `executeSlideshowBuild`), `internal/web/server.go` (`handleExport`), `internal/web/agent_api.go` (`executeAgentExport`).
- **Primary source files:** `internal/workflow/slideshow.go`, `internal/workflow/stage26_slideshow_test.go`, `internal/runtime/deps.go`, `internal/runtime/proc_windows.go`, `internal/runtime/proc_other.go`, `examples/stage26-portable-recipes/`.
- **Important types/interfaces:** `SlideshowTimingPlan`, `SlideshowPlanManifest`, `PlanSlideshowTiming`, `renderMiteredFramePNGPureGo`, `appruntime.ResolveFFmpegPath`, `appruntime.ResolveBrowserPath`.
- **Inputs:** Workspace-relative `imageDir` (PNG/JPEG/GIF/WebP, spaces & Unicode supported), optional `audioFile` (WAV/MP3/AAC/OGG/FLAC), hold/transition minimums, frame styles, `exportSvgSlides`, `exportMp4`.
- **Outputs:** Standalone framed Ken Burns `.svg` slides (zero external deps), deterministic `slideshow-plan.json`, and optional H.264/AAC `+faststart` MP4 with exact integer complete audio loops.
- **State/persistence:** Outputs versioned under workspace `outputs/`; ephemeral temp clips cleaned up via `defer os.RemoveAll`.
- **Dependencies:** Pure Go (`image/png`, `generator`, RIFF/WAVE header parser) for SVG slides + mitered frame PNG overlays; **only optional FFmpeg** (5.x/6.x/7.x/8.x) for `exportMp4: true`.
- **Called by:** `internal/workflow/executor.go` via CLI (`svg-animator` / `svg-animator-console.exe`), REST, or MCP.
- **Calls:** `internal/generator/generator.go` (`BuildStandaloneSVG`), `exec.CommandContext` (explicit arg arrays + `appruntime.ConfigureSubprocess`) to FFmpeg/ffprobe.
- **Failure modes:** Missing FFmpeg when `exportMp4: true` returns actionable `MISSING_DEPENDENCY (ffmpeg)`; WinGet `Gyan.FFmpeg` 8.x removed `-filter_complex_script` (fixed in `4974b6c` via inline `-filter_complex` up to 12 KB and `-/filter_complex` with legacy fallback).
- **Security boundaries:** Workspace-sandboxed input paths; explicit argv (zero shell interpolation); Stage 29 `bgColor` validation and `-protocol_whitelist file`; bounded worker concurrency (`1..4`) and per-command timeouts.
- **Tests:** `go test -v ./internal/workflow -run "TestPlanSlideshow|TestNaturalCompare|TestExecuteSlideshow|TestExecutePortable"`, 10-point Hazelnut Win11 vs Blackgrape Linux parity run (`docs/stage26-orchestrator/WINDOWS-VS-LINUX-MANIFEST-DIFF.md`).
- **Known limitations:** MP4 bitstreams vary slightly (`~0.5%`) across differing external FFmpeg/libx264 builds (Debian FFmpeg 6 vs WinGet FFmpeg 8) while durations, codecs, SVGs, and plans remain identical.
- **Change impact:** Changes to FFmpeg flags MUST be tested on both Debian FFmpeg (Blackgrape/Kiwiberry) AND WinGet `Gyan.FFmpeg` 8.x (Hazelnut).
- **Related documents:** [animation-rendering.md](./animation-rendering.md), [../DEPENDENCIES.md](../DEPENDENCIES.md), [../VERIFICATION.md](../VERIFICATION.md).
