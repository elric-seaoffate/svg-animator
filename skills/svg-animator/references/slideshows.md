# Portable Framed Ken Burns Slideshows (`slideshow.build`)

The native Go `slideshow.build` skill (v1.0.0) runs identically on Windows and
Linux with **zero Bash, Python, WSL, or browser dependencies**.

## Key Parameters

- `imageDir` (required): workspace-relative folder under `assets/` containing PNG, JPEG, GIF, or WebP images (naturally sorted across spaces, parentheses, and Unicode filenames).
- `audioFile` (optional): workspace-relative `.wav`, `.mp3`, `.m4a`, `.aac`, `.ogg`, or `.flac`.
- `loopAudio` (default `true`): automatically adjusts slide holds and crossfades so audio completes an exact integer number of loops.
- `minHoldSec` (default `5.0`), `minTransitionSec` (default `5.0`), `fps` (default `24`).
- `canvasWidth` (`1920`), `canvasHeight` (`1080`), `maxImageHeight` (`960`), `bgColor` (`#0c0e14`).
- `frameStyles` (`["walnut", "gold", "matte", "obsidian", "oak", "mahogany", "gallery", "dark-wood", "none"]`), `frameDepth`, `frameShadow`, `kenBurns` (`true`).
- `exportSvgSlides` (`true`): produces standalone animated Ken Burns SVG slides + `slideshow-plan.json` with **zero FFmpeg required**.
- `exportMp4` (`false` by default): when `true`, renders pure-Go beveled mitered frame overlays and compiles an H.264/AAC `+faststart` MP4 using optional FFmpeg (compatible with FFmpeg 5, 6, 7, and 8). If FFmpeg is absent, returns a crisp `MISSING_DEPENDENCY (ffmpeg)` error without corrupting workspace state.
