# Animation & Rendering Pipeline

- **Purpose:** Compiles scenes into declarative animated SVG/HTML, evaluates deterministic animation timelines, generates optical/camera/frame SVG pipelines, and drives headless Chromium + FFmpeg rasterization.
- **Status:** `VERIFIED` (Stage 27 `svg_compile.go` visual fixes tested with real Chrome 155 PNG inspection on `stage27-remote-ai-integration`).
- **Ownership:** `pkg/engine/scene/svg_compile.go`, `pkg/engine/timeline/`, `internal/generator/`, `internal/effects/`, `internal/rasterizer/`, `pkg/animlab/`.
- **Entrypoints:** `scene.Scene.CompileSVG`, `generator.BuildStandaloneSVG`, `generator.BuildStandaloneHTMLWithBackground`, `rasterizer.ExportContext`, `rasterizer.ExportBundleContext`.
- **Primary source files:** `pkg/engine/scene/svg_compile.go`, `pkg/engine/scene/lite_effect.go`, `pkg/engine/scene/camera.go`, `pkg/engine/scene/optics.go`, `pkg/engine/scene/frame.go`, `internal/generator/generator.go`, `internal/rasterizer/rasterizer.go`, `internal/web/server.go` (`handleExport`).
- **Important types/interfaces:** `scene.SVGCompileOptions`, `generator.Options`, `rasterizer.ProgressCallback`.
- **Inputs:** Authoritative `scene.Scene`, `generator.Options`, or sanitized `svgMarkup` + width/height/fps/duration/format.
- **Outputs:** Standalone SVG, standalone HTML, single-frame PNG, animated WebP, APNG, H.264/AAC MP4.
- **State/persistence:** Ephemeral scratch directories (`render_workspace` or `output_storage.scratch_dir`), always cleaned up via `defer os.RemoveAll`.
- **Dependencies:** Pure Go for SVG/HTML; optional `chromedp` + Chrome/Edge + FFmpeg for raster/video encoding.
- **Called by:** `internal/web/server.go`, `internal/web/agent_api.go`, `internal/workflow/executor.go`, `cmd/svg-animator` CLI, `cmd/anim-test-lab`.
- **Calls:** `internal/runtime/deps.go` (`DiscoverDependencies`), headless Chrome/Edge via CDP, FFmpeg via stdin pipe / explicit argv.
- **Failure modes:** Missing Chrome or FFmpeg (`422 MISSING_DEPENDENCY`), frame count `> 18000` or dimensions outside `16..4096` (`400`), concurrent export limit reached (`429`), CSS animation overriding SVG `transform` (fixed in `c01b3ff`).
- **Security boundaries:** Stage 29 XML-token SVG/HTML sanitizer (`internal/web/svg_sanitize.go`) strips `<script>`, `<iframe>`, `<object>`, `<embed>`, `<foreignObject>`, `on*` handlers, entity-encoded SMIL/`javascript:` schemes, `<style>` HTML breakouts, and dangerous inline CSS before Chromium rendering or SVG export; concurrency semaphore caps active renders (`max 2` default).
- **Tests:** `go test ./pkg/engine/scene/... ./pkg/engine/timeline/... ./internal/generator/... ./internal/rasterizer/...`, Node Scenarios `101–106`, `cmd/anim-test-lab` (when changing animation algorithms—see `AGENTS.md` §19).
- **Known limitations:** Headless raster export requires Chrome/Edge + FFmpeg (unavailable on headless Blackgrape without Chrome, available on Kiwiberry and Hazelnut).
- **Change impact:** Any change to `svg_compile.go`, `lite_effect.go`, `generator.go`, or `rasterizer.go` MUST run Go tests, Node regression harness (`122/122`), and **real raster PNG visual inspection** (schema tests alone do not catch visual transform bugs!).
- **Related documents:** [go-engine.md](./go-engine.md), [media-slideshows.md](./media-slideshows.md), [../VERIFICATION.md](../VERIFICATION.md).
