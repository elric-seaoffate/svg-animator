# Stage 26 — Windows vs Linux Manifest & Output Comparison

**Tested Commit:** `4974b6c` (branch `stage26-native-scripting`)  
**Windows Target:** Hazelnut (`192.168.111.20`), Windows 11 Pro (`NT 10.0.26300.0`), installed via `SVG-Animator-Studio-1.4.0-s26test-setup-x64.exe` (GitHub Actions Run `49596114188`), executed with Go/Python/Bash/Git stripped from `PATH` (`C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0`).  
**Linux Target:** Blackgrape (`192.168.100.47`), Debian Linux, native `svg-animator` binary compiled from `4974b6c`.

## 1. Entry-by-Entry SHA-256 Comparison

| Recipe / Task | Output Path | Linux SHA-256 (prefix) | Linux Size | Windows SHA-256 (prefix) | Windows Size | Parity |
|---|---|---|---:|---|---:|---|
| `fleet-sanctum-widget` v1 (`export-button-svg`) | `outputs/widgets/menu-button/export-button-svg/v1/fleet-sanctum-button.svg` | `ec65e8282bf034de` | 2,525 B | `ec65e8282bf034de` | 2,525 B | **IDENTICAL** |
| `fleet-sanctum-widget` v1 (`export-button-sva`) | `outputs/widgets/menu-button/export-button-sva/v1/fleet-sanctum-button.sva` | `7fd5da98c1db34ea` | 1,350 B | `557e246863ed8a8a` | 1,350 B | Expected timestamp diff (same byte size) |
| `fleet-sanctum-widget` v2 (`export-button-svg`) | `outputs/widgets/menu-button/export-button-svg/v2/fleet-sanctum-button.svg` | `d0c4c104e58b0769` | 2,528 B | `d0c4c104e58b0769` | 2,528 B | **IDENTICAL** |
| `fleet-sanctum-widget` v2 (`export-button-sva`) | `outputs/widgets/menu-button/export-button-sva/v2/fleet-sanctum-button.sva` | `73650a1b08c18c74` | 1,354 B | `e88b553dcc556baa` | 1,354 B | Expected timestamp diff (same byte size) |
| `kenburns-slideshow` (`build-svg-slides` v1) | `outputs/slideshow/svg-slides/build-svg-slides/v1/slideshow-svg-plan.json` | `89908e40183ea533` | 2,185 B | `89908e40183ea533` | 2,185 B | **IDENTICAL** |
| `kenburns-slideshow` (`build-svg-slides` v1) | `outputs/slideshow/svg-slides/build-svg-slides/v1/slide_001.svg` | `65509b8315e65d41` | 24,051 B | `65509b8315e65d41` | 24,051 B | **IDENTICAL** |
| `kenburns-slideshow` (`build-svg-slides` v1) | `outputs/slideshow/svg-slides/build-svg-slides/v1/slide_002.svg` | `13d440b9c8181905` | 21,258 B | `13d440b9c8181905` | 21,258 B | **IDENTICAL** |
| `kenburns-slideshow` (`build-svg-slides` v1) | `outputs/slideshow/svg-slides/build-svg-slides/v1/slide_003.svg` | `f601d376e8976ce7` | 20,681 B | `f601d376e8976ce7` | 20,681 B | **IDENTICAL** |
| `kenburns-slideshow` (`compile-slideshow-mp4` v1) | `outputs/slideshow/mp4-compile/compile-slideshow-mp4/v1/slideshow-mp4-plan.json` | `d3b109acf8f13043` | 2,016 B | `d3b109acf8f13043` | 2,016 B | **IDENTICAL** |
| `kenburns-slideshow` (`compile-slideshow-mp4` v1) | `outputs/slideshow/mp4-compile/compile-slideshow-mp4/v1/kenburns-gallery.mp4` | `8c2ef0843580a447` | 1,029,756 B | `dc8393591a48471d` | 1,024,715 B | Expected encoder build variance (-0.49%) |

## 2. Explanation of Expected Non-Identical Artifacts

1. **`.sva` ZIP archives (`fleet-sanctum-button.sva` v1 & v2):** Identical byte sizes (`1,350 B` and `1,354 B`) and identical inner scene geometry, differing only in `savedAt` UTC execution timestamps and ZIP entry modification times recorded at export time.
2. **Compiled MP4 (`kenburns-gallery.mp4`):**
   - **Linux (`ffprobe`):** `h264` `1280×720` @ `24/1` fps, `aac` `44100 Hz` stereo, duration **`12.000000 s`** (`3` complete `4.0 s` audio loops), `1,029,756 B`, `ffmpeg -v error -i ... -f null -` exit `0`.
   - **Windows 11 (`ffprobe`):** `h264` `1280×720` @ `24/1` fps, `aac` `44100 Hz` stereo, duration **`12.000000 s`** (`3` complete `4.0 s` audio loops), `1,024,715 B`, `ffmpeg -v error -i ... -f null -` exit `0`.
   - The `5,041 B` (`-0.49%`) bitstream variance is expected because external optional FFmpeg builds differ between Debian Linux (FFmpeg 5/6 + distro `libx264`/AAC) and Windows WinGet `Gyan.FFmpeg` 8.x (newer `libx264`/AAC + lavf muxer headers). All deterministic Go-generated SVG slides, widget SVGs, and JSON timing plans are **100% bit-for-bit identical** across Windows 11 and Linux.
