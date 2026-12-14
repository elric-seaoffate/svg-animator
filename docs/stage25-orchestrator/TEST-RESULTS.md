# Stage 25 — Comprehensive Test & Verification Results

## 1. Release Candidate Checksums (`release/v1.4.0-rc1/SHA256SUMS.txt` — 13/13 OK)
```text
6e8fc743ea7b86550a0fde5da34f13a1ff4f86773591f773dce3e187221553a8  SVG-Animator-Studio-1.4.0-rc1-setup-x64.exe
2fdff779e5567dca15094306d772fef11a990e10e66adff3559df14eb81dac88  svg-animator_1.4.0-rc1_windows_amd64.zip
6649c24a81ff669cd05b9aaef1235a6c718a2b78f901904ffe531d6623931082  svg-animator_1.4.0-rc1_amd64.deb
d0fb7107e412c74a5cc614ea7eb1b48fd921b8ed6644dc4f239bdaa2b90f513d  svg-animator_1.4.0-rc1_arm64.deb
db57eba09abf2d07ace18a373745dc78842630a173cacd1be93f30bc8d746288  svg-animator_1.4.0-rc1_linux_amd64.tar.gz
9e1dd66c7aae82e79bf83114853dd1d3bbceb07f530bc3273b764ee3111605fb  svg-animator_1.4.0-rc1_linux_arm64.tar.gz
d2a37480d0a8da5dbb1a604771aa58a9677fbd99c1225e59051a2404f3d467ca  THIRD_PARTY_NOTICES.md
ff478eade91ea7137255cadfa573964fbf29f32cabe243f4c21df299b58a2607  LICENSE
3fe9c781765416eefebd235642e72be2776fc264cc34deed1fdbca8913782b7d  RELEASE_NOTES.md
e55a2adc9b8b1a6f97c7b7cce4a7edd539ee9208e4eb87c2597740e878745634  UPGRADE_GUIDE.md
3761c303f615ac945c967bb1a35632df7730b87c6e84e861d3ec959f7f23182a  COMPATIBILITY_AND_LIMITATIONS.md
5d5a722b4e446f6c2906fc5d065dd7e99a5bb2a5bd443625489faedfacad7df2  SECURITY_REVIEW.md
7fe2b2e9e38957c2b49e9053184b2af360aef83c9650772ce91a1dd9659352e6  TEST_REPORT.md
```
- Preserved `release/v1.3.0/SHA256SUMS.txt`: **8 / 8 OK**.

## 2. Go, Race, Static Analysis, Fuzzing & Node Regression
| Check | Result |
|---|---|
| `go test ./...` | **14 / 14 packages PASS** |
| `go test -race ./...` | **PASS** (0 data races) |
| `go vet ./...` (Linux & `GOOS=windows`) | **0 warnings** |
| `FuzzResolveSandboxedSubpath` | **20,153 execs**, 0 escapes — **PASS** |
| `FuzzMasterScriptParseAndValidate` | **24,354 execs**, 0 panics — **PASS** |
| `FuzzDTSafeSVGValidator` | **22,280 execs**, 0 panics — **PASS** |
| `engine.wasm` (`9.1 MB`) + `node scripts/regression-harness.js` | **121 / 121 scenarios PASS** |
| Merged `main` (`2d90d5b`) Windows CI | Run [`49315520096`](https://github.com/elric-seaoffate/svg-animator/actions/runs/49315520096) — **`success`** |
| Stage 25 RC1 (`d1bdfb0`) Windows Installer CI | Run [`49321245814`](https://github.com/elric-seaoffate/svg-animator/actions/runs/49321245814) — **`success`** |

## 3. Scale, Performance & Endurance Metrics (`TestStage25*` under `-race`)
| Benchmark | Measured Metric | Result |
|---|---|---|
| **520 Scene Objects** | Create `12 ms`, DT-Safe SVG compile+validate `129 ms` (`201,575 B`), `.sva` round-trip `190 ms` (`16,158 B`), Heap `2.46 MB` | **PASS** |
| **104 Nested Component Instances (`208` groups)** | 20 repeated transitive imports + 104 instances + DT-Safe SVG (`217,055 B`): `5.043 s`, Peak Heap `3.35 MB` | **PASS** |
| **10 Sequential Library Revisions** | `23 ms` total | **PASS** |
| **5 Sequential Crash / Recover / Resume Cycles** | `1.498 s`, `45` verified checkpoints skipped, 0 failures | **PASS** |
| **16×5 Concurrent Readers under `-race`** | `502 ms`, 0 data races | **PASS** |

## 4. Blind External-AI Website Widget Library & 3 Iterative Refinements
- **Workspace:** `examples/stage25-ai-scifi-netmon-webgui/` (16 YAML scripts, 5 custom SVG icons, 6 reusable components, 126 tasks, 21 outputs: 19 SVGs + `router-core-01.dtpack` + `router-core-01-telemetry.json`, `66,132 B`).
- **Revision A (Theme v2.0.0 Emerald-Gold):** HTTP 428 gate enforced, `2693.4 ms`, `21 / 21` outputs updated.
- **Revision B (`network.router-widget` v1.1.0 Octagon + `5.2s` tracer):** HTTP 428 gate enforced, `728.4 ms`, `4 / 21` router outputs updated (`router-core-01.svg` `facfd3a2...` → `0828c100...`), `17 / 21` unaffected outputs byte-identical.
- **Revision C (`cpu-gauge-primary` ONLY — `"CORE CPU"`, `240×240`, `91%`, `#f59e0b`):** HTTP 428 gate enforced, `303.4 ms`, `1 / 21` output updated (`cpu-gauge-primary.svg` `f0dafa86...` → `afb4a69b...`), `20 / 21` unaffected outputs byte-identical (including sibling `mem-gauge-primary.svg` `bbd5feb1...`); `GET /compare` + `POST /restore` `v4 <-> v5` round-trip verified.
- **Digital Twin `0.5.0-rc1` (`68a0e4a`) Cross-Repo Verification:** `dt-designer` imported `router-core-01.dtpack`; `dt-presenter` validated **19 / 19** SVGs + `dt-telemetry-bindings-v1` (`safeSvgCompatible=true`) — **100% PASS**.

## 5. Hazelnut Windows 11 Pro (`192.168.111.20`) Real Acceptance Verification
- **`v1.3.0 -> v1.4.0-rc1` In-Place Upgrade:** Installed `v1.3.0` → created `studio_library.db` (`4,096 B`) + user `.sva` → upgraded to `v1.4.0-rc1` (`commit: d1bdfb0`) → `userDataPreserved=True`, `notices=True`, `startMenu=True`, `svaAssoc=True` — **PASS**.
- **Data-Preserving Uninstall & Fresh Install:** Uninstalled cleanly (binaries removed, DB + `.sva` preserved) → clean fresh install of `v1.4.0-rc1` — **PASS**.
- **Runtime Diagnostics & AI Defaults:** Chrome `158.0.8127.108` + FFmpeg `9.1-full_build-www.gyan.dev` detected (`mediaReady=true`), `/api/system/notices` (`6,035 B`), `/api/ai/config` (`credentialBackend: "windows_credential_manager"`, `enabled: false`, `remoteConsentGranted: false`) — **PASS**.
- **Decoded Media Exports (`ffprobe`):**
  - `export-test.mp4` (`4,260 B`): `codec_name=h264 width=320 height=180 nb_frames=12` — **PASS**
  - `export-test.webp` (`20,420 B`): `codec_name=webp_anim width=320 height=180` — **PASS**
  - `export-test.apng` (`6,337 B`): `codec_name=apng width=320 height=180` — **PASS**
- **Live Chrome Studio GUI & Interactive Website DOM Verification:**
  - `wasmReady=true`, `studioConsoleErrors=[]`, polygon edited, parametric component defined, 2 instances created, resized, alert animation state applied, theme updated, DT-Safe SVG compiled (`8,833 B`).
  - Website DOM: `mountedSVGs=26`, `ariaHiddenSVGs=19`, `accessibleButtons=9`, `ariaLiveRegions=5`, `cpuSlider -> 97` live-updated SVG gauge readout to `"97%"`.
  - **11 Real Windows 11 Chrome Screenshots Visually Inspected:** `webgui-desktop.png`, `webgui-mobile.png`, `revA-before/after-header.png`, `revB-before/after-router.png`, `revC-before/after-cpu.png`, `s25-standalone-ops-fixed.png`, `studio-gui-modal-win11.png`, `studio-gui-canvas-win11.png`.
- **Clean Shutdown & Cleanup:** `LEFTOVER_PROCESSES=0` — **PASS**.
