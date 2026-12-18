# Stage 26 — Third-Party Dependency & Go Runtime Licensing Audit

**Scope:** Stage 26 AI Assistant Apply & Run UX + Native Cross-Platform Scripting (`slideshow.build`, run logs, portable recipes)  
**Notice:** Internal engineering licensing audit — not independent legal certification.

## 1. Go Toolchain & Runtime Licensing Position
- SVG Animator Studio is compiled with **Go `1.26.0`**, whose standard library, runtime, and WebAssembly support (`wasm_exec.js`) are licensed under the **BSD-3-Clause** license (https://go.dev/LICENSE).
- The Go runtime is statically linked into the distributed `svg-animator` (Linux) and `svg-animator.exe` / `svg-animator-console.exe` (Windows) binaries.
- End users do **not** install the Go compiler, Go toolchain, Python, Bash, Git Bash, MSYS2, or WSL.
- Required BSD-3-Clause attribution for Go 1.26.0 is preserved in `THIRD_PARTY_NOTICES.md` (bundled in every installer and portable archive).

## 2. `go.mod` Dependency Diff Audit for Stage 26
- **New third-party Go modules introduced in Stage 26:** **0** (zero changes to `go.mod` or `go.sum`).
- All existing direct and indirect modules remain permissive (MIT, BSD-3-Clause, or MIT/Apache-2.0) and are documented verbatim in `THIRD_PARTY_NOTICES.md`:
  - `github.com/chromedp/chromedp` `v0.21.0` (MIT)
  - `github.com/chromedp/cdproto` `v0.157.8` (MIT)
  - `modernc.org/sqlite` `v1.61.0` + `modernc.org/{libc,mathutil,memory}` (BSD-3-Clause)
  - `gopkg.in/yaml.v3` `v3.0.1` (MIT / Apache-2.0)
  - `golang.org/x/sys` `v0.49.0` (BSD-3-Clause)
  - `github.com/google/uuid` `v1.6.0` (BSD-3-Clause)
  - `github.com/dustin/go-humanize` `v1.1.0` (MIT)
  - `github.com/go-json-experiment/json` (BSD-3-Clause)
  - `github.com/mattn/go-isatty` `v0.0.24` (MIT)
  - `github.com/ncruces/go-strftime` `v1.1.0` (MIT)
  - `github.com/remyoudompheng/bigfft` (BSD-3-Clause)

## 3. Windows Installer & Non-Bundling Verification
- `packaging/windows/svg-animator.iss` adds **no** language runtime, compiler, Python, Bash, or WSL installation steps.
- Existing Stage 20-M3 optional **FFmpeg (`Gyan.FFmpeg`, GPL-3.0)** and **Headless Browser (`Google.Chrome.EXE` / Microsoft Edge reuse)** consent wizard pages and non-bundling policies remain 100% intact.
- Native SVG, widget, component, macro, and SVG slideshow workflows require **zero** external third-party binaries.
