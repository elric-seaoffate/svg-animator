# Stage 26 — Portable Cross-Platform Recipes (Windows & Linux)

These recipes run natively inside the installed **`svg-animator`** (Linux) or **`svg-animator.exe` / `svg-animator-console.exe`** (Windows) executable — with **zero Go compiler, Python, Bash, Git Bash, MSYS2, or WSL required**.

## 1. Fleet Sanctum Animated Menu Button (`fleet-sanctum-widget/`)

Creates a `120 × 25` animated pill menu button (royal blue `#1d4ed8`, gold `#fbbf24`, animated perimeter-tracer) and exports both a standalone `.svg` and an editable `.sva` project file. **Works 100% offline with zero external dependencies (no FFmpeg or browser required).**

### Windows (PowerShell / CMD)
```powershell
svg-animator-console.exe -workflow-validate fleet-sanctum-widget\master.yaml
svg-animator-console.exe -workflow-run fleet-sanctum-widget -workflow-approve
```

### Linux
```bash
svg-animator -workflow-validate fleet-sanctum-widget/master.yaml
svg-animator -workflow-run fleet-sanctum-widget -workflow-approve
```

---

## 2. Portable Framed Ken Burns Slideshow (`kenburns-slideshow/`)

Demonstrates the native Go `slideshow.build` skill across spaces and Unicode filenames (`Vista Alpha (1).png`, `Vista Café (2).png`, `Ridge Peak (3).png`) plus a `4.0 s` stereo WAV soundtrack (`assets/ambient_loop.wav`):

- **Stage 1 (`stage:slideshow/svg-slides`):** Generates standalone animated framed Ken Burns `.svg` slides + deterministic `slideshow-svg-plan.json` with **zero FFmpeg and zero browser required**.
- **Stage 2 (`stage:slideshow/mp4-compile`):** Renders mitered frame PNGs in pure Go and compiles a `1280×720` H.264/AAC MP4 with **3 exact complete audio loops** (`12.0 s`) when **optional FFmpeg** is available (zero browser required; returns a clear, actionable `MISSING_DEPENDENCY (ffmpeg)` error if FFmpeg is absent).

### Run SVG-Only Stage (No FFmpeg Required)
```powershell
# Windows
svg-animator-console.exe -workflow-run kenburns-slideshow -workflow-target stage:slideshow/svg-slides -workflow-approve
```
```bash
# Linux
svg-animator -workflow-run kenburns-slideshow -workflow-target stage:slideshow/svg-slides -workflow-approve
```

### Run Full Slideshow Including MP4 Compilation (With Optional FFmpeg Only)
```powershell
# Windows
svg-animator-console.exe -workflow-run kenburns-slideshow -workflow-approve
```
```bash
# Linux
svg-animator -workflow-run kenburns-slideshow -workflow-approve
```

All outputs, versioned manifests (`outputs/output-manifest.json`), and human-readable run logs (`history/run-*.log` and `outputs/last-run.log`) are saved cleanly inside the workspace directory alongside the recipe.
