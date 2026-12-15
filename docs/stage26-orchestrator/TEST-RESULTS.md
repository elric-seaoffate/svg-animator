# Stage 26 — Test Results & Acceptance Evidence

## Part 1: AI Assistant Apply vs Apply & Run UX (Merged on `main` at `70aad1b`)

- **Go Tests (`internal/web`):** `TestStage26AIAssistantApplyAndRunControls` PASS + full `go test ./internal/... ./pkg/engine/...` PASS.
- **Node/WASM Regression Harness:** `122/122` scenarios PASS (including Scenario 122: Apply vs Apply & Run, duplicate-submission guard, reduced-motion handling, failure safety, Undo/Redo, zero export side effects).
- **Live Chrome + Quince Ollama (`qwen-coder-big:latest`) Verification on Kiwiberry (`192.168.100.40:8088`):**
  - Prompt: `120 × 25` Fleet Sanctum royal blue/gold pill menu button with animated perimeter-tracer.
  - Clicking `▶ Apply & Run` closed modal (`modalClosed: true`), repainted live canvas (`120 × 25`), started playback (`playerStatus: "playing"`), triggered zero exports (`exportCalls: 0`), produced zero console errors (`consoleErrors: []`), and verified full Undo/Redo atomicity.

## Part 2: Stage 26 Addendum — Native Cross-Platform Scripting & Windows Acceptance (Branch `stage26-native-scripting`, HEAD `4974b6c`)

### Automated Test Suites
| Suite | Result | Details |
|---|---|---|
| Go Stage 26 workflow tests | **PASS** | `TestPlanSlideshowTiming_ExactCompleteAudioLoopsAndMinDurations`, `TestNaturalCompare_SpacesParenthesesUnicode`, `TestExecuteSlideshowBuild_SVGOnlyZeroExternalDepsAndRunLogs`, `TestExecuteSlideshowBuild_GracefulMissingDependencyErrors` (incl. 7 pure-Go mitered frame styles), `TestExecutePortableFleetSanctumWidgetAndSelectiveRevision` |
| Full Go unit tests (`go test -count=1 ./internal/... ./pkg/engine/...`) | **PASS** | All packages green (including updated 42-skill `TestStage24WorkflowRESTEndpointsAndSecurity`) |
| Go Race Detector (`go test -race ./pkg/engine/... ./internal/workflow/... ./internal/web/... ./internal/ai/...`) | **PASS** | Zero data races |
| Static Analysis (`go vet ./...` & `GOOS=windows GOARCH=amd64 go vet ...`) | **PASS** | Zero warnings on Linux & Windows targets |
| WASM Build (`GOOS=js GOARCH=wasm go build ./cmd/wasm`) | **PASS** | Clean compilation |
| Node/WASM Regression Harness (`node scripts/regression-harness.js`) | **PASS** | `122/122` scenarios PASS |
| GitHub Actions Windows CI (`build-windows-installer.yml`) | **PASS** | Run `49596114188` (`4974b6c`, `version=1.4.0-s26test`) — built & SHA-256 verified `SVG-Animator-Studio-1.4.0-s26test-setup-x64.exe` (8.8 MB) and `svg-animator_1.4.0-s26test_windows_amd64.zip` (20 MB) |

### Mandatory 10-Point Hazelnut Windows 11 vs Linux Acceptance Gate
1. **Start Studio on installed Windows 11 (`4974b6c`):** PASS — installed `SVG-Animator-Studio-1.4.0-s26test-setup-x64.exe` into `%LOCALAPPDATA%\Programs\SVG Animator Studio`, verified `THIRD_PARTY_NOTICES.md`, started `svg-animator.exe`, confirmed `/api/system/health` & `/api/workflow/v1/capabilities` (`skillCount=42`), clean stop (`LEFTOVER=0`).
2. **Run YAML widget-generation workflow (`fleet-sanctum-widget`) with stripped `PATH` (zero Go/Python/Bash/Git) & zero FFmpeg/browser:** PASS — `120 × 25` SVG (`ec65e8282bf034de`, 2,525 B) + `.sva` (1,350 B).
3. **Revise Fleet Sanctum button (`v1 → v2`) via selective rerun (`stage:widgets/menu-button`):** PASS — regenerated SVG (`d0c4c104e58b0769`, 2,528 B) + `.sva` (1,354 B).
4. **Run portable Ken Burns slideshow recipe (`kenburns-slideshow`) with spaces & Unicode (`Vista Alpha (1).png`, `Vista Café (2).png`, `Ridge Peak (3).png`) + looped WAV (`ambient_loop.wav`):** PASS — 3 framed Ken Burns `.svg` slides + deterministic `slideshow-svg-plan.json` (`3` complete `4.0 s` loops = `12.0 s`).
5. **Zero-FFmpeg SVG execution & graceful missing-FFmpeg error:** PASS — Stage 1 succeeded with `SVG_ANIMATOR_FFMPEG=none` & `SVG_ANIMATOR_BROWSER=none`; Stage 2 (`exportMp4: true`) failed gracefully with exit code `1` and actionable `MISSING_DEPENDENCY (ffmpeg)` error persisted to `history/run-*.log` and `outputs/last-run.log`.
6. **Real decoded MP4 with optional WinGet `Gyan.FFmpeg` 8.x:** PASS — produced `kenburns-gallery.mp4` (`1,024,715 B`, `h264 1280×720 @ 24 fps`, `aac 44.1 kHz stereo`, exact `12.000000 s`), verified with `ffmpeg.exe -v error -i ... -f null -` (exit `0`). Caught and fixed a real Windows FFmpeg 8.x defect (`-filter_complex_script` removed in FFmpeg 8.0 → replaced with cross-version `-filter_complex` / `-/filter_complex` fallback).
7. **Recipe, logs, and manifests co-located cleanly:** PASS — `master.yaml`, `scripts/`, `history/run-*.log` (`KB_HISTORY_LOGS=2`), `outputs/last-run.log`, `outputs/output-manifest.json`, and versioned SVGs/MP4 saved cleanly together.
8. **Re-run exact same portable recipes on Linux (Blackgrape):** PASS — `fleet-sanctum-widget` v1/v2 + `kenburns-slideshow` SVG & MP4 (`1,029,756 B`, `12.000000 s`, zero decode errors) succeeded cleanly.
9. **Compare Windows vs Linux manifests:** PASS — 7/10 artifacts (all SVGs & JSON timing plans) are 100% bit-for-bit SHA-256 identical; remaining 3 (`.sva` timestamps & `.mp4` FFmpeg 5/6 vs 8.x encoder builds) documented in `WINDOWS-VS-LINUX-MANIFEST-DIFF.md`.
10. **Zero undocumented runtime dependencies:** PASS — verified stripped Windows `PATH` (`C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0`) with zero Go/Python/Bash/Git/MSYS2/WSL, and zero new Go modules in `go.mod` (see `LICENSING-AUDIT.md`).
