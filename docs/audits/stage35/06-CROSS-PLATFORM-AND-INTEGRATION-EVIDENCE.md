# Stage 35 — Cross-Platform & End-to-End Integration Verification Evidence

**Branch:** `stage35-comprehensive-platform-audit`  
**Verified Candidate Commit:** `ef90cdf`  
**Verification Date:** 2026-12-27  
**Production Preservation Confirmed:**
- **`main` branch:** Untouched at `513fb7fe03dbf6a406fc901584d9b12aabde13a6`.
- **Kiwiberry Production (`192.168.100.40:8088`):** Untouched (`PID 2117217`, deployed commit `6b59ef0`, verified `{"status":"ok"}` pre- and post-test).
- **Hazelnut Persistent Installation (`C:\SVGAnimator\`, `127.0.0.1:8088`):** Untouched (`PID 1420`, deployed commit `6b59ef0`, verified `{"status":"ok"}` pre- and post-test).
- **Raisin Reverse Proxy (`echo4svg.seaoffate.net`, `e3animator.seaoffate.net`):** Untouched.

---

## 1. Isolated Linux Verification — Kiwiberry (`192.168.100.40`, `127.0.0.1:18095`)

- **Runtime Environment:** Ubuntu Linux x86_64, Google Chrome `155.0.8059.84` (`/usr/bin/google-chrome`), FFmpeg `6.1.1`, isolated workspace `/tmp/stage35-linux-verify` (removed after test).
- **Stage 34A Database Migration Compatibility:** Copied live `42.1 MB` `/home/nigel/studio_library.db` (+ `-wal`/`-shm`) into `/tmp/stage35-linux-verify/data/`; all **23 existing projects** loaded cleanly under `PRAGMA user_version = 1` with zero schema or asset errors.
- **Real Chrome GUI & Geometry Measurements (`1440×900`):**
  - **`UI-001` (`gauge-lite` `hbar` Go/JS parity):** `ui001PreviewOk: true`, `ui001CanvasOk: true` — single `"TRAFFIC: 76%"` readout inside full-height amber horizontal bar in both `#appletPreviewSvgStage` and live `#svgContainer` (zero duplicate stacked bottom text).
  - **`UI-002` (Group member count & non-overlapping compact-canvas dock):**
    - `ui002BadgeText`: `"Group: link-core-uplink-01 (6 members)"`
    - `#svgContainer` bounding box (`320×180` compact canvas auto-zoomed to `180%`): `{left: 433, top: 223, right: 1009, bottom: 547, width: 576, height: 324}`
    - `#floatingContextEditor` bounding box: `{left: 1019, top: 218, right: 1388, bottom: 745, width: 369, height: 527}`
    - **Measured pixel overlap area:** **`0.0 px²`** (right icon rail `1392..1440` also `100%` clear).
  - **Integrated Diagram + All 3 Applets + Undo/Redo + SQLite Round-Trip:** Created `EDGE-GW` (`hexagon`), `CORE-SWITCH` (`rounded`), animated `orb` flow, `cpu-server-status` (`COMPUTE-01`, `92%` `CRITICAL`), `network-link-status` (`WAN-FIBRE`, `68%` `ONLINE`), and `server-rack-status` (`RACK-A01`, `4` slots `WARNING`); verified single-step Undo (`3 -> 2` groups) & Redo (`2 -> 3` groups); saved as Project `#54` and reloaded (`reloadedGroups: 3`).
  - **`TODO-S27-005` AI Settings Policy Card:** `#aiServerPolicyModeBadge` rendered `cidr_allowlist` with `"Runtime: server • LAN CIDRs: configured • Reverse proxy: direct • Output delivery: stream (max 2 concurrent) • Temp quota: 0.0/64 MiB (TTL 600s)"`. Verified Stage 21 remote-consent gate (`HTTP 422` when `remoteConsentGranted: false` on remote Quince Ollama `http://quince.seaoffate.net:11434/v1`).
- **HTTP MCP & Native Workflow Execution (`s35-e2e-wf`):**
  - `workflow_init_project` over `/api/agent/v1/mcp`: `mcpRedactedOk: true` (zero host paths in response).
  - `workflow_execute_project`: `completed (3/3 tasks, 0 failed)` (`canvas.configure` -> `applet.invoke` DT-Safe -> `export.svg`), output `wf-link.svg` SHA-256 `81f8da6ba5c79d20f9f79f4a98a7717b3ac0ca7b066aa4c7ae306472ff677dbc`.
- **`TODO-RAST-001` Multi-Frame Small-Viewport & Project Exports (Chrome 155 + FFmpeg 6.1.1):**
  - `120x25_png`: **`120×25` exact** (`1,383 bytes` in `3,335 ms`)
  - `120x25_apng_10f`: **`120×25` exact** (`2,436 bytes` in `3,586 ms` — vs pre-fix `25,132 ms` hang at frame 4!)
  - `120x25_webp_10f`: `7,086 bytes` in `3,838 ms`
  - `120x25_mp4_10f`: `2,796 bytes` in `2,771 ms` (`ffprobe`: `120×26`, `10` frames, H.264 `yuv420p` even pad)
  - `240x64_mp4_12f`: `4,558 bytes` in `3,062 ms` (`ffprobe`: `240×64`, `12` frames — vs pre-fix `25,129 ms` hang at frame 5!)
  - `project_sva`: `6,677 bytes` | `project_widget-package`: `62,388 bytes` | `project_dtpack`: `3,876 bytes`

---

## 2. Isolated Windows 11 Verification — Hazelnut (`192.168.111.20`, `127.0.0.1:18095`)

- **Runtime Environment:** Windows 11 Pro x64, stripped `PATH` (`C:\Windows\System32;C:\Windows;...` — zero Go, Python, Git Bash, MSYS2, or WSL), directory with spaces (`C:\Users\svg\AppData\Local\Temp\Stage35 Win11 Verify\data dir`), Windows PowerShell 5.1 UTF-8 BOM `config.json` (`WIN-01` verified live!), automatic discovery of native Windows Chrome + WinGet `Gyan.FFmpeg` (`mediaReady: True, browserFound: True, ffmpegFound: True`).
- **Stage 34A Database Migration Compatibility:** Copied `C:\SVGAnimator\data\studio_library.db`; all **4 existing Windows projects** loaded cleanly, saved new integrated 3-applet project (`savedProjectId: 5`, `reloadedGroups: 3`).
- **Real Windows Chrome GUI & Geometry Measurements (`1440×900`):**
  - `ui001PreviewOk: true`, `ui001CanvasOk: true`
  - `ui002BadgeText`: `"Group: link-core-uplink-01 (6 members)"`
  - `#svgContainer` bounding box: `{left: 403, top: 123, right: 1332, bottom: 646, width: 929, height: 523}`
  - `#floatingContextEditor` bounding box: `{left: 52, top: 123, right: 393, bottom: 644, width: 341, height: 521}` (docked cleanly over left drawer, leaving `48px` left icon rail `[0..48]` and `#svgContainer` `[403..1332]` untouched!)
  - **Measured pixel overlap area:** **`0.0 px²`**
- **HTTP MCP & Cross-Platform Determinism:**
  - `workflowRunStatus`: `completed (3/3 tasks, 0 failed)`, `mcpRedactedOk: true`
  - Generated `wf-link.svg` SHA-256: `81f8da6ba5c79d20f9f79f4a98a7717b3ac0ca7b066aa4c7ae306472ff677dbc` (**bit-for-bit identical to Linux x86_64!**)
- **Windows 11 Multi-Frame Small-Viewport & Project Exports:**
  - `120x25_png`: **`120×25` exact** (`1,167 bytes` in `848 ms`)
  - `120x25_apng_10f`: **`120×25` exact** (`3,078 bytes` in `1,259 ms`)
  - `120x25_webp_10f`: `7,432 bytes` in `1,013 ms`
  - `120x25_mp4_10f`: `2,835 bytes` in `1,089 ms`
  - `240x64_mp4_12f`: `4,526 bytes` in `1,187 ms`
  - `project_sva`: `6,677 bytes` | `project_widget-package`: `62,388 bytes` | `project_dtpack`: `3,876 bytes`
- **Clean Shutdown & Orphan Check:** `Orphan check: newChrome=0 newFFmpeg=0`; live `C:\SVGAnimator\` (`127.0.0.1:8088`, `PID 1420`) verified `{"status":"ok"}`.

---

## 3. Environment Limitations & Untested Targets (Truthful Disclosure)

- **Physical Elderberry Host (`192.168.100.77`, `TODO-S27-002`):** **BLOCKED (Environment SSH Credential Block)** — SSH from Blackgrape to `192.168.100.77` remains `Permission denied (publickey,password)`. Remote Agent Skill discovery, Bearer-authenticated HTTP MCP, and streaming exports were verified end-to-end across Blackgrape, Kiwiberry, and Hazelnut, and previously passed physical Elderberry testing in Stage 31C when owner session access was active; Stage 35 did **not** fabricate or simulate an Elderberry SSH run.
- **macOS (`darwin`) Runtime Execution:** **NOT TESTED (No physical macOS host in lab)** — `GOOS=darwin GOARCH=arm64 go vet` passed cleanly on all cross-platform packages, but live macOS desktop browser/Keychain execution was not run.
