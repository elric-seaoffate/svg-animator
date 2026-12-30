# Stage 36A.1 — Cross-Platform Regression & Live Environment Verification

**Audit Date:** `2026-12-30` (UTC)  
**Built Commit:** `e406aad` on `stage36a1-security-assurance`  
**WASM SHA-256 (`engine.wasm`):** `55bcb825e88c186e6c1f093a9cc91cc0684e1249d96f6ecb46643d5c42d2caf1`

---

## 1. Cross-Platform Binary Build Provenance (Ephemeral `/tmp/stage36a1-bin/`, Cleaned Post-Test)

| Artifact | Target OS/Arch | SHA-256 |
|---|---|---|
| `svg-animator` | `linux/amd64` (`CGO_ENABLED=0`) | `9eef7040ae4203c39449e9ca0821b34b1f5b122b5b2dd11ec7b2bbc3a6901c1b` |
| `sva-remote` | `linux/amd64` (`CGO_ENABLED=0`) | `4f37905d08a86c25cd0e6c6b3838253619c88003032af008a097c71634012050` |
| `svg-animator-console.exe` | `windows/amd64` (`CGO_ENABLED=0`) | `e435ec37af7cc24dcc5de3974b1a0089056239053a9e6e88d04153d69678f80e` |
| `sva-remote.exe` | `windows/amd64` (`CGO_ENABLED=0`) | `ae0e9b598d2ea5af208ebfc2579c679225ec38f7f674c74abe04419553033b9d` |

## 2. Bit-for-Bit Cross-OS Agent Skill Bundle Parity

- **Linux (`-export-skill-bundle` on Kiwiberry):** `59c7c99c8d720ea5ad78d8178a0e108a388584138517655e2b0e2a4511cd869d`
- **Windows 11 (`-export-skill-bundle` on Hazelnut):** `59c7c99c8d720ea5ad78d8178a0e108a388584138517655e2b0e2a4511cd869d`
- **Result:** **BIT-FOR-BIT IDENTICAL** (`25,785` bytes).

## 3. Isolated Linux Chrome 155 + FFmpeg Verification (Kiwiberry `/tmp/sva-s36a1-test`, `127.0.0.1:18098`)

- **Pre-Check Live Production:** `PID 2352304` (`/home/nigel/svg-animator -mode server -config /home/nigel/config.json -serve :8088`, uptime `1-16:23:00`).
- **Built-in `-smoke-test`:** **10/10 PASS** (`1,597 ms`): `health_and_diagnostics` (`browser=true ffmpeg=true`), `sqlite_projects`, `compiled_applets` (3 applets), `sva_roundtrip` (`925` B), `widget_package` (`55,648` B), `component_library`, `workflows_and_mcp` (`22` MCP tools, `25,785` B skill ZIP, `401` invalid Bearer, 3-task workflow), `ai_offline_default`, `optional_raster_png` (exact `120×25` PNG `1,617` B), `graceful_shutdown`.
- **`sva-remote discover`:** Returned valid JSON (`agent: 1.0.0`, `3` applets, `workflow: 1.0.0`).
- **`D-HIGH-02` Audio Demuxer Pinning:** `POST /api/export/audio/inspect` with `#EXTM3U` HLS playlist disguised as `evil.ogg` returned **HTTP 400** (`Invalid audio data`) with zero `/etc/passwd` or FFmpeg stderr leakage.
- **Google Chrome `155.0.8059.84` Real-Browser CDP Adversarial Security & Widget Suite:**
  - `ADV-A-01` embedded manifest `onanimationstart`: **BLOCKED** (`a1HasOnAnimStart: false`, `xssMarker: 0`).
  - `ADV-A-05` CSS `@import` & `image-set()`: **STRIPPED** (`a5StrippedImport: true`, `a5StrippedImageSet: true`).
  - `ADV-A-06` `<foreignObject>`, `onclick`, non-SVG root namespace: **BLOCKED/STRIPPED** (`a6StrippedForeignObject: true`, `a6StrippedOnClick: true`, `a6NonSvgRejected: true`).
  - `ADV-A-11` legitimate CSS `>` child combinator: **PRESERVED** (`a11PreservedChildCombinator: true`).
  - `ADV-A-12` SMIL `<set attributeName="href">`: **STRIPPED** (`a12StrippedSetHref: true`).
  - `S36-C02` `Applet.Invoke(cpu-server-status)` + `WidgetExportDialog.open()`: **PASS** (`wxErrVisible: false`, screenshot `stage36a1-kiwi-chrome155.png` visually inspected).
- **Post-Check & Cleanup:** Live `PID 2352304` untouched (`1-16:26:50`); `/tmp/sva-s36a1-test` cleanly removed.

## 4. Isolated Physical Windows 11 Pro Verification (Hazelnut `C:\Temp\sva-s36a1-test`, Stripped `PATH`, `127.0.0.1:18099`)

- **Pre-Check Live Persistent Install:** `PID 324` (`C:\SVGAnimator\svg-animator.exe`, started `29/12/2026 06:23:04`).
- **Environment:** `PATH=C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0` (zero Go, Python, Bash, or MSYS2).
- **`-version` & `-applet-list`:** Listed all 3 compiled Go applets (`cpu-server-status`, `network-link-status`, `server-rack-status`).
- **Built-in `-smoke-test`:** **10/10 PASS** (`1,099 ms`), exact `120×25` PNG rasterized (`1,462` B).
- **`sva-remote.exe discover`:** Returned valid JSON against `http://127.0.0.1:18099`.
- **`D-HIGH-02` Audio Demuxer Pinning:** `POST /api/export/audio/inspect` with `#EXTM3U` HLS playlist referencing `file:///C:/Windows/win.ini` disguised as `evil.ogg` returned **HTTP 400** with zero sensitive leak.
- **`D-HIGH-01` Windows Path Guards:** Reserved Windows device slug `CON` rejected with **HTTP 400**; trailing-dot path `outputs./pwn.svg` rejected (**HTTP 404** on non-existent project with zero side-effect directory creation).
- **`C-SEC-05` Zero-Side-Effect Read:** Confirmed `C:\Temp\sva-s36a1-test\data\workflows\valid-win` was **NOT created**.
- **Post-Check & Cleanup:** Live persistent `PID 324` untouched; `C:\Temp\sva-s36a1-test` cleanly removed.

## 5. Explicit Non-Tested Platform Boundary

- **macOS (`darwin/arm64`):** Static `GOOS=darwin GOARCH=arm64 go vet` passed cleanly (`0` errors), but **no macOS host is available** — macOS native runtime behaviour remains **NOT TESTED** and is never claimed verified.
