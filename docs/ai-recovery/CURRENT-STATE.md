# SVG Animator Studio — Current State & Continuation Checkpoint

**Evidence Timestamp:** `2026-12-16` (UTC)
**Checked-Out Branch:** `stage28-ai-recovery-kb` (branched from `stage27-remote-ai-integration` `c01b3ff`)

## 1. Active Git Branches & Ancestries

| Branch | Verified Commit | Remotes Synced | Status | Notes |
|---|---|---|---|---|
| `main` | `70aad1b` | `origin`, `gitea`, `github` | **VERIFIED / DEPLOYED (Kiwiberry)** | Stage 25 merged + Stage 26 Part 1 (`▶ Apply & Run` UX) |
| `stage26-native-scripting` | `887eabb` | `origin`, `gitea`, `github` | **VERIFIED (Awaiting Merge Approval)** | Native Go `slideshow.build` (42nd skill), run logs, Hazelnut Win11 & Linux 10-point parity |
| `stage27-remote-ai-integration` | `c01b3ff` | `origin`, `gitea`, `github` | **IMPLEMENTED / TESTED (Partial Block)** | Discovery, OpenAPI, embedded skill, streaming/temp/dest export, HTTP MCP, `sva-remote` |
| `stage28-ai-recovery-kb` | Active working branch | Pending push | **IMPLEMENTED / IN VERIFICATION** | Permanent `docs/ai-recovery/` KB, `AGENTS.md`/`AI_GUIDE.md` rules, Go validator & recovery drill |

## 2. Live Environment Verification Snapshot

| Host | Role | Observed State | Status |
|---|---|---|---|
| **Blackgrape** (`192.168.100.47`) | Linux dev/build host | Debian Linux, Go `1.26.0`, FFmpeg, Node; no local Chrome binary | **VERIFIED** |
| **Kiwiberry** (`192.168.100.40:8088`) | Production-adjacent Studio server | Running `v1.4.0-rc2` (`70aad1b`, PID `1589027`), Chrome `155.0.8059.84`, FFmpeg `6.1.1`, 41 workflow skills, Ollama on Quince configured, Project 36 ("Fleet Sanctum Test Button") intact | **DEPLOYED (Pre-Stage 26 Addendum / Pre-Stage 27)** |
| **Hazelnut** (`192.168.111.20`) | Windows 11 Pro test VM | Verified Stage 20-M3, Stage 25 RC2, and Stage 26 `4974b6c` (`SVG-Animator-Studio-1.4.0-s26test-setup-x64.exe`, WinGet `Gyan.FFmpeg` 8.x, stripped `PATH`); clean (`LEFTOVER=0`) | **VERIFIED (Stage 26)** |
| **Elderberry** (`192.168.100.77`) | Independent AI client host | Reaches Kiwiberry on LAN; SSH from Blackgrape returned `Permission denied (publickey,password)` | **BLOCKED (No authorised SSH from Blackgrape)** |

## 3. Stage & Capability Status Classifications

| Workstream | Status | Evidence / Caveat |
|---|---|---|
| Stage 20-M1..M3 Windows Installer & Licensing | **VERIFIED** | Accepted on Hazelnut; `release/v1.3.0/` preserved (8/8 SHA-256 OK) |
| Stages 21–25 Merged into `main` | **VERIFIED** | Merged at `db91d11`; `release/v1.4.0-rc2/` preserved (14/14 SHA-256 OK) |
| Stage 26 Part 1 — AI Assistant `▶ Apply & Run` | **DEPLOYED / VERIFIED** | On `main` (`70aad1b`) and Kiwiberry; live Chrome + Quince Ollama verified |
| Stage 26 Addendum — Native Scripting & `slideshow.build` | **VERIFIED** | On `stage26-native-scripting` (`887eabb`); Hazelnut Win11 CI `49596114188` + Linux manifest parity (7/10 SHA-256 identical); awaiting merge approval |
| Stage 27 — Server Discovery, Skill Bundle, Export Storage, HTTP MCP, `sva-remote` | **TESTED** | On `stage27-remote-ai-integration` (`c01b3ff`); Go + `-race` + 122 Node + isolated `sva-remote` Tests A–G + 3 real Chrome PNG visual previews PASS |
| Stage 27 — Live Kiwiberry Upgrade | **BLOCKED** | Requires explicit owner approval before replacing/restarting Kiwiberry `:8088` |
| Stage 27 — Physical Elderberry Host Tests | **BLOCKED** | Blocked by (1) Kiwiberry upgrade approval and (2) SSH access from Blackgrape to Elderberry |
| Stage 28 — Permanent AI Recovery Knowledge Base | **VERIFIED** | Built on `stage28-ai-recovery-kb`; 7/7 `internal/recoverycheck` checks + 12-question fresh-agent recovery drill PASS |
| Custom Compiled Go Applets | **AGREED REQUIREMENT / NOT IMPLEMENTED (Extension Point Reserved Only)** | `/api/agent/v1/discovery` reserves `applets.supported: false` (`/api/agent/v1/applets`); runtime NOT implemented or authorised yet |
| macOS Native Runtime | **NOT TESTED** | No macOS test host; never claim verified |

## 4. Known Defects & Security Advisories

- **Fixed on `stage27-remote-ai-integration` (`c01b3ff`), NOT YET deployed to Kiwiberry:**
  1. `GET /api/export/widget-package?id=N` emitted 0-byte SVG when `rawSVG == ""` (fixed in `internal/web/server.go`).
  2. Real Project 36 had `"overlays": []` array alongside `"frame": {}` (fixed via `parseStudioSnapshot` in `internal/web/agent_api.go`).
  3. `text-lite` ignored `borderColor`/`strokeWidth`/`cornerRadius` and `perimeter-tracer` rounded corners in `CompileSVG` (fixed in `pkg/engine/scene/svg_compile.go`).
  4. CSS `transform` animations (`breathe`/`float`/`spin`) overwrote `<g transform="translate(cx,cy)">` in `renderCompiledNode` (fixed by inner `<g class="sva-anim-...">` wrapper in `pkg/engine/scene/svg_compile.go`).
- **Open Security Advisory (Tracked in [TODO.md](./TODO.md) `TODO-SEC-001`):** Existing Studio SQLite write endpoints (`/api/projects/save`, `/delete`, `/api/components/save`, `/delete`, `/api/ai/config`) rely on `checkSameOrigin` (browser CSRF protection, not LAN non-browser auth). Acceptable on trusted local VLAN only; enforce `access_policy` middleware before wider exposure.

## 5. Required Owner Approvals & Next Executable Actions

1. **Approve merge chain** (`stage26-native-scripting` → `stage27-remote-ai-integration` → `stage28-ai-recovery-kb` into `main` via `--no-ff`, followed by post-merge CI).
2. **Approve Kiwiberry upgrade** using [procedures/remote-ai-and-kiwiberry-rollout.md](./procedures/remote-ai-and-kiwiberry-rollout.md) and minting a scoped Bearer token for Elderberry.
3. **Run physical Elderberry acceptance** using [docs/stage27-remote-ai/ELDERBERRY-INSTALL-AND-TESTS.md](../stage27-remote-ai/ELDERBERRY-INSTALL-AND-TESTS.md) (or grant authorised SSH access to Elderberry).
4. **Decide release timing** for formal `v1.4.0` tag (never publish without approval).
