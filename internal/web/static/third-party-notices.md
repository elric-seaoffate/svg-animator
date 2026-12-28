# Third-Party Software Notices & Licensing Information

SVG Animator Studio itself is licensed under the **MIT License** (see `LICENSE`). All bundled Go and WebAssembly dependencies use permissive open-source licenses (MIT, BSD-3-Clause, or Apache-2.0) compatible with the MIT License.

---

## 1. Bundled Go & WebAssembly Dependencies

| Component | Version | License | Source |
|---|---|---|---|
| Go Standard Library, Statically Linked Runtime & `wasm_exec.js` | Go 1.26.0 | BSD-3-Clause | https://go.dev/LICENSE |
| `github.com/chromedp/chromedp` | v0.21.0 | MIT | https://github.com/chromedp/chromedp |
| `github.com/chromedp/cdproto` | v0.157.8 | MIT | https://github.com/chromedp/cdproto |
| `modernc.org/sqlite` | v1.61.0 | BSD-3-Clause | https://gitlab.com/cznic/sqlite |
| `modernc.org/libc` | v1.79.0 | BSD-3-Clause | https://gitlab.com/cznic/libc |
| `modernc.org/mathutil` | v1.7.1 | BSD-3-Clause | https://gitlab.com/cznic/mathutil |
| `modernc.org/memory` | v1.12.1 | BSD-3-Clause | https://gitlab.com/cznic/memory |
| `github.com/google/uuid` | v1.6.0 | BSD-3-Clause | https://github.com/google/uuid |
| `github.com/dustin/go-humanize` | v1.1.0 | MIT | https://github.com/dustin/go-humanize |
| `github.com/go-json-experiment/json` | v0.0.0-20260213210345-44df1a37e875 | BSD-3-Clause | https://github.com/go-json-experiment/json |
| `github.com/mattn/go-isatty` | v0.0.24 | MIT | https://github.com/mattn/go-isatty |
| `github.com/ncruces/go-strftime` | v1.1.0 | MIT | https://github.com/ncruces/go-strftime |
| `github.com/remyoudompheng/bigfft` | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause | https://github.com/remyoudompheng/bigfft |
| `golang.org/x/sys` | v0.49.0 | BSD-3-Clause | https://golang.org/x/sys |
| `gopkg.in/yaml.v3` | v3.0.1 | MIT / Apache-2.0 | https://gopkg.in/yaml.v3 |

---

## 2. Optional External Runtime Dependencies (Not Bundled)

SVG Animator Studio does **not** bundle or redistribute FFmpeg, Google Chrome, Chrome for Testing, Chromium, or Microsoft Edge binaries in its installer or portable archives.

When present on the user's system (either pre-installed, installed independently by the user, or installed via Windows Package Manager after explicit user opt-in during setup), SVG Animator Studio invokes them solely as external subprocesses for optional rasterized media exports (MP4/MPEG video, Animated WebP, APNG, Draft Preview video, and Presentation video exports). Each external tool remains independent third-party software governed strictly by its own license or terms.

### 2.1 FFmpeg (Optional Media Encoding)
- **Purpose:** Encodes rendered animation frames into MP4 (H.264), Animated WebP, and APNG, and inspects optional audio tracks.
- **Recommended Windows WinGet Package:** `Gyan.FFmpeg` (published by Gyan Doshi at https://www.gyan.dev/ffmpeg/builds/).
- **License & Obligations:** **GNU General Public License v3.0 (GPL-3.0)** — full build incorporating GPL-licensed libraries such as `libx264` (NOT LGPL-only). Users redistributing FFmpeg binaries must comply with all GPL-3.0 source-availability and notice obligations.
- **Official References:**
  - FFmpeg Project: https://ffmpeg.org/
  - FFmpeg Legal & License Compliance: https://ffmpeg.org/legal.html
  - Gyan.dev FFmpeg Builds & Source Information: https://www.gyan.dev/ffmpeg/builds/
- **Note:** SVG Animator Studio works without FFmpeg for drawing, `.sva` projects, SVG, Still PNG/JPEG/WebP, Standalone HTML, Interactive Presentation HTML, and Widget packages.

### 2.2 Headless Rendering Browser (Optional Animation Frame Rendering)
- **Purpose:** Renders deterministic SVG/HTML animation frames via Chrome DevTools Protocol (`chromedp`) for media export and optionally opens the Studio desktop UI.
- **Compatible Existing Browsers Reused Automatically:**
  - **Microsoft Edge** (pre-installed on Windows 10/11; Publisher: Microsoft Corporation; governed by Microsoft Software License Terms; built on Chromium open-source software).
  - **Google Chrome** (Publisher: Google LLC; governed by Google Chrome and ChromeOS Additional Terms of Service: https://www.google.com/chrome/terms/; open-source credits available in-browser at `chrome://credits`).
  - **Chromium / Brave** (open-source Chromium project: https://www.chromium.org/, BSD-3-Clause and component-specific licenses).
- **Optional Windows WinGet Package:** `Google.Chrome.EXE` (per-user scope, published by Google LLC, SHA-256 verified by WinGet, governed by the **Google Chrome Terms of Service**: https://www.google.com/chrome/terms/).
- **Important Note Regarding Chrome for Testing / `chrome-headless-shell`:**
  - While the `GoogleChromeLabs/chrome-for-testing` metadata and tooling repository (https://github.com/GoogleChromeLabs/chrome-for-testing) is licensed under Apache-2.0, the precompiled **Chrome for Testing** and **`chrome-headless-shell`** binaries themselves are official Google Chrome builds governed by the **Google Chrome Terms of Service** (and include proprietary components), **not** pure Chromium BSD-3-Clause or Apache-2.0.
  - Accordingly, SVG Animator Studio does **not** bundle Chrome for Testing or `chrome-headless-shell` binaries. Users may reuse an already installed compatible browser (such as Windows 11 Microsoft Edge or Google Chrome) or opt in to installing Google Chrome directly from Google via WinGet (`Google.Chrome.EXE`).
  - Official reference: https://developer.chrome.com/docs/automation-and-testing/chrome-for-testing

---

## 3. Compliance Notice

Selecting an opt-in checkbox during installation records only the user's choice to invoke Windows Package Manager for that independent package; it does not modify or supersede the third-party software's license terms, nor does SVG Animator Studio remove independently installed FFmpeg or browser software when SVG Animator Studio is uninstalled.
