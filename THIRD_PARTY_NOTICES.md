# Third-Party Software Notices

SVG Animator Studio incorporates the following open-source libraries. All bundled Go and WebAssembly dependencies use permissive licenses (MIT, BSD-3-Clause, or Apache-2.0) compatible with the project's MIT license.

## Bundled Go & WebAssembly Dependencies

| Component | Version | License | Source |
|---|---|---|---|
| Go Standard Library & `wasm_exec.js` | Go 1.26.0 | BSD-3-Clause | https://go.dev/ |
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

## External Optional Runtime Dependencies (Not Bundled)

SVG Animator Studio does **not** bundle or redistribute Google Chrome, Chromium, Microsoft Edge, or FFmpeg. When present on the user's system (or explicitly configured by the user), SVG Animator Studio invokes them as external subprocesses for optional rasterized media exports (MP4, Animated WebP, APNG, and audio inspection). Those external applications remain governed by their own respective licenses.
