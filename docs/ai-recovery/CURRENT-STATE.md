# SVG Animator Studio — Current State & Continuation Checkpoint

**Evidence Timestamp:** `2026-12-22` (UTC)
**Checked-Out Branch:** `main` (`9f01ee5`, Stage 32 merged via `--no-ff` from `stage32-reverse-proxy-compatibility` `8b35567`; deployed to Kiwiberry `192.168.100.40:8088` PID `1979605`, binary SHA-256 `5c66a468...`, canonical HTTPS route `https://echo4svg.seaoffate.net` verified; awaiting owner `nigel` Studio password stdin provisioning)

## 1. Active Git Branches & Ancestries

| Branch | Verified Commit | Remotes Synced | Status | Notes |
|---|---|---|---|---|
| `main` | `9f01ee5` (Stage 32) | `origin`, `gitea`, `github` | **MERGED & DEPLOYED TO KIWIBERRY (Stage 32 `9f01ee5`, PID `1979605`)** | `--no-ff` merge `9f01ee5` of `stage32-reverse-proxy-compatibility` (`8b35567`) onto `818d9ca`; `trusted_proxies: ["192.168.100.9/32"]`, `external_origins: ["https://echo4svg.seaoffate.net"]`; BookStack Page `607` updated |
| `stage32-reverse-proxy-compatibility` | `8b35567` | `origin`, `gitea`, `github` | **MERGED INTO `main` (`9f01ee5`)** | Adds `trusted_proxies`, strict `external_origins` canonical enforcement (blocking secondary `e3animator.seaoffate.net` logins/mutations), RFC 7239 `Forwarded` / `X-Forwarded-For` / `X-Real-IP` parsing & conflict fail-closed (`400`), `trusted_proxy_auth`, browser Studio sessions (`/api/auth/{session,login,logout}` + `studio_users.json` PBKDF2-SHA256 + CSRF), proxy-aware `checkSameOrigin` & rate limiting, `X-Accel-Buffering: no`, `Cache-Control: no-store`, public discovery/UI reachability behind proxies |
| `stage31d-ai-apply-run-fix` | `ae78db9` (descends from `stage31d-ai-apply-lite-fix` `e89c03e`) | `origin`, `gitea`, `github` | **MERGED INTO `main` (`7c8f484`)** | Fixed built-in AI Assistant `lite.create` parameter/coordinate drop, `node.create`/`node.update` aliases & pixel-to-percent/object-animation normalization, proposal categorisation (`lite.create`→`create`), offline/prompt gauge support, `executeProposalApply` error guards, and `HistoryManager.updateButtonsUI()` Go-history sync |
| `stage26-native-scripting` | `887eabb` | `origin`, `gitea`, `github` | **MERGED INTO `main`** | Native Go `slideshow.build` (42nd skill), run logs, Hazelnut Win11 & Linux 10-point parity |
| `stage27-remote-ai-integration` | `c01b3ff` | `origin`, `gitea`, `github` | **MERGED INTO `main`** | Discovery, OpenAPI, embedded skill, streaming/temp/dest export, HTTP MCP, `sva-remote` |
| `stage28-ai-recovery-kb` | `a846f98` | `origin`, `gitea`, `github` | **MERGED INTO `main`** | Permanent `docs/ai-recovery/` KB, `AGENTS.md`/`AI_GUIDE.md` rules, Go validator & 12-question drill |
| `stage29-engineering-audit` | `97c7d33` | `origin`, `gitea`, `github` | **MERGED INTO `main`** | Comprehensive audit (55 findings), security hardening, DB/workflow/slideshow reliability, Go/WASM sync parity, Job H & Job L drills |
| `stage30-release-readiness` | `4b1198a` | `origin`, `gitea`, `github` | **MERGED INTO `main`** | Cumulative Stages 26–30 consolidation, `INT-001`–`INT-010`, `RB-1`/`RB-2`, 12/12 Hazelnut Win11 scripting, 5-phase Kiwiberry DB rehearsal |
| `stage30-5-config-user-guide` | `835e80e` | `origin`, `gitea`, `github` | **MERGED INTO `main`** | Unified `SVG_ANIMATOR_CONFIG`, relative `data_dir` anchoring, `-print-config` & `ValidateAccessPolicy`, BookStack Book `478` (*SVG Animator User Guide*, 20 pages), deployment guides & release notes |
| `stage31a-preflight-candidate` | `0ee7807` | `origin`, `gitea`, `github` | **MERGED INTO `main` (`803b760`)** | Documentation closure, hardened `KIWIBERRY-ROLLOUT-PACKAGE.md`, `workflow:artifacts:read` scope fixes, `release/stage31a-rc/` (9/9 SHA-256 OK) |

## 2. Live Environment Verification Snapshot

| Host | Role | Observed State | Status |
|---|---|---|---|
| **Blackgrape** (`192.168.100.47`) | Linux dev/build host | Debian Linux, Go `1.26.0`, FFmpeg `5.1.9`, Node `v24.22.2`; no local Chrome binary | **VERIFIED** |
| **Kiwiberry** (`192.168.100.40:8088`) | Production-adjacent Studio server | Upgraded in Stage 31E to `v1.4.0-main` (`803a45d`, PID `1940652`, SHA-256 `458bbfcd...`), started via `nohup /home/nigel/svg-animator -mode server -config /home/nigel/config.json -serve :8088`; `access_policy.mode: "cidr_allowlist"` (`192.168.100.0/24`, `allow_lan_ai_config: false`), bounded `output_storage` (256 MiB / 900s), Chrome `155.0.8059.84`, FFmpeg `6.1.1`, 42 skills, 19 MCP tools, all 17 historical projects (`[5..20, 36]`) + 1 component intact, Quince Ollama live (`qwen-coder-big:latest`), Stage 31E backup `/home/nigel/backups/pre-stage31e-20261221T133353Z/` (6/6 OK) | **DEPLOYED (Stage 31E; Awaiting Owner Manual Acceptance)** |
| **Hazelnut** (`192.168.111.20`) | Windows 11 Pro test VM | Stage 30 verified all 12 native Win11 scripting checks on stripped `PATH` (`C:\Windows\System32;C:\Windows`, spaces in paths, interrupt/recover/resume `2/8`→`8/8`, history, selective rerun, slideshow SVGs + WinGet FFmpeg MP4 `1,024,715` B, server restart/reload, `browserFound=True`, `ffmpegFound=True`); clean teardown | **VERIFIED (Stage 30)** |
| **Elderberry** (`192.168.100.77`) | Independent AI client host | Reaches Kiwiberry on LAN; SSH from Blackgrape returned `Permission denied (publickey,password)` | **BLOCKED (No authorised SSH from Blackgrape)** |

## 3. Stage & Capability Status Classifications

| Workstream | Status | Evidence / Caveat |
|---|---|---|
| Stage 20-M1..M3 Windows Installer & Licensing | **VERIFIED** | Accepted on Hazelnut; `release/v1.3.0/` preserved (8/8 SHA-256 OK) |
| Stages 21–25 Merged into `main` | **VERIFIED** | Merged at `db91d11`; `release/v1.4.0-rc2/` preserved (14/14 SHA-256 OK) |
| Stage 26 Part 1 — AI Assistant `▶ Apply & Run` | **MERGED & DEPLOYED (Stage 31E `803a45d`)** | Stage 31D fixed `ActionLiteCreate` parameter drop / off-canvas clipping + `ActionNodeCreate`/`ActionNodeUpdate` aliases & object-animation normalization (`pkg/engine/scene/ai_apply.go`), `lite.create` categorisation (`pkg/engine/ai/schema.go`), `proposalSystemPrompt` / offline gauge support (`internal/ai/propose.go`), `executeProposalApply` guards (`ai-assistant.js`), and `HistoryManager.updateButtonsUI()` (`history.js`); merged at `7c8f484` & deployed in Stage 31E (`803a45d`, PID `1940652`) with live Chrome 155 verification |
| Stage 26 Addendum — Native Scripting & `slideshow.build` | **MERGED / DEPLOYED (Stage 31B/31C)** | Merged in `803b760` (`887eabb`); Hazelnut Win11 CI `49596114188` + Linux manifest parity (7/10 SHA-256 identical); deployed to Kiwiberry `29b8778` |
| Stage 27 — Server Discovery, Skill Bundle, Export Storage, HTTP MCP, `sva-remote` | **MERGED / DEPLOYED (Stage 31B/31C)** | Merged in `803b760` (`c01b3ff`) + hardened on Stages 29–30; deployed to Kiwiberry `29b8778`; isolated LAN client + Fleet Sanctum WebGUI workflow PASS |
| Stage 27 — Live Kiwiberry Upgrade | **DEPLOYED / VERIFIED (Stage 31C)** | Upgraded to `v1.4.0-main` (`29b8778`, PID `1775665`) with `cidr_allowlist`, 42 skills, 19 MCP tools, skill SHA `eefdc6bd...`; awaiting owner manual acceptance |
| Stage 27 — Physical Elderberry Host Tests | **BLOCKED (SSH Access)** | Direct SSH from Blackgrape to `192.168.100.77` returned `Permission denied (publickey,password)`; all remote client flows verified from isolated repo-free client staging over LAN (`sva-remote` + downloaded skill + 7-widget Fleet Sanctum panel + selective `v1→v2` rerun + scope rejection); handoff kit & `0600` token staged on Kiwiberry |
| Stage 28 — Permanent AI Recovery Knowledge Base | **MERGED / VERIFIED** | Built on `stage28-ai-recovery-kb` (`a846f98`), merged in `803b760`; 7/7 `internal/recoverycheck` checks + 12-question fresh-agent drill PASS |
| Stage 29 — Engineering Audit, Security Hardening & Reliability | **MERGED / DEPLOYED (Stage 31B/31C)** | Built on `stage29-engineering-audit` (`97c7d33`), merged in `803b760`, deployed to Kiwiberry `29b8778`; 55 findings + Job H & Job L drills PASS |
| Stage 30 — Cumulative Consolidation, Integration Review & Release Readiness | **MERGED / DEPLOYED (Stage 31B/31C)** | Built on `stage30-release-readiness` (`4b1198a`), merged in `803b760`, deployed to Kiwiberry `29b8778`; `INT-001`–`INT-010` + `RB-1`/`RB-2` + 12/12 Hazelnut Win11 + 5-phase Kiwiberry DB rehearsal PASS |
| Stage 31D–31E — AI Assistant `Apply & Run` Fix & Kiwiberry Deployment | **DEPLOYED (Stage 31E `803a45d`)** | Kiwiberry `:8088` PID `1940652`; live Chrome 155 + Quince Ollama verified |
| Stage 32 — Reverse-Proxy Compatibility & External Auth | **MERGED & DEPLOYED (`9f01ee5`, Kiwiberry PID `1979605`, `https://echo4svg.seaoffate.net`)** | `trusted_proxies: ["192.168.100.9/32"]`, `external_origins: ["https://echo4svg.seaoffate.net"]`; live Chrome 155 HTTPS login/gauge/reload/logout + `sva-remote` (`discover`, `fetch-skill`, `mcp`, streaming `export`) + `123/123` Node + `-race` PASS; `e3animator.seaoffate.net` login/mutations rejected; backup `/home/nigel/backups/pre-stage32-20261222T061144Z/` (6/6 OK); awaiting owner `nigel` stdin password creation & optional `raisin` Nginx headers (`X-Forwarded-Host`, `proxy_buffering off`, `proxy_request_buffering off`) |
| Custom Compiled Go Applets | **AGREED REQUIREMENT / NOT IMPLEMENTED (Extension Point Reserved Only)** | `/api/agent/v1/discovery` reserves `applets.supported: false` (`/api/agent/v1/applets`); runtime NOT implemented or authorised yet |
| macOS Native Runtime | **NOT TESTED** | No macOS test host; never claim verified |

## 4. Known Defects & Security Advisories

- **Merged into `main` (`803b760`) & deployed to Kiwiberry (`29b8778`, Stage 31C; awaiting owner manual acceptance):**
  1. Stage 27 SVG fidelity fixes (`GET /api/export/widget-package?id=N` 0-byte SVG, Project 36 `overlays[]`, `text-lite` border/rounded tracer, animated node CSS `transform` nesting).
  2. Stage 29 security & trust-boundary hardening (`SEC-001`..`SEC-016`, `ARCH-001`/`003`/`008`, `DBWF-007`/`013`/`017`): `wrapAccessPolicy` middleware (`authenticated` default, `localhost_only`, `cidr_allowlist`, `public_unauthenticated`), anti-proxy `isDirectLoopbackRequest`, AI config key-clear on endpoint change + SSRF/redirect blocking, FFmpeg `bgColor` validation + `-protocol_whitelist file`, XML-token SVG/HTML sanitizer, workflow protected-path blocking (`workflow.db*`, `outputs/`, `history/`, `checkpoints/`, `components/`), Bearer `workflow:artifacts:read` on `delivery: "destination"` + extension matching, MCP `resources/read` `ScopeArtifact` + `workflow_restore_version` `ScopeRestore`, IP-first rate limiting, and `sva-remote` same-origin & ZIP-bomb hardening.
  3. Stage 29 DB integrity & workflow/slideshow reliability (`DBWF-001`..`022`, `ARCH-013`) and architecture/`CompileSVG`/Go↔WASM sync parity (`ARCH-002`, `004`..`017`).
- **Open Post-Deployment Media Defect (`TODO-RAST-001`):** Headless Chrome 155 stalls on multi-frame (`>= 6` frames) exports when `--window-size` is tiny (`height <= 128 px`, e.g. `240x64`); `640x360` 24-FPS MP4 (`2.09s`) and single-frame `240x64` PNG (`<1s`) work normally.
- **Remaining Deferred Item (Low Priority):** `TODO-ARCH-001` — future retirement of legacy JS operational fallback blocks in `internal/web/static/js/engine-bridge.js` (`ARCH-016` part 1; kept intentionally to preserve non-WASM fallback compatibility).

## 5. Required Owner Approvals & Next Executable Actions

1. ~~**Approve merge chain**~~ — **DONE (Stage 31B, `803b760`).**
2. ~~**Approve Stage 31C Kiwiberry production upgrade**~~ — **DONE (Stage 31C, `v1.4.0-main` `29b8778`, PID `1775665`).**
3. **Owner manual acceptance & physical Elderberry execution:** Inspect Studio UI on `http://192.168.100.40:8088/`, review the staged Fleet Sanctum WebGUI demo (`/home/nigel/stage31c-fleet-sanctum-panel/index.html` or `demo/stage31c-fleet-sanctum-panel/index.html`), copy the staged `sva-remote` binary + `0600` token from Kiwiberry (`/home/nigel/elderberry-handoff/`, `/home/nigel/.config/sva-remote/elderberry.token`) to Elderberry (`192.168.100.77`) to install the portable Agent Skill locally, and verify interactive in-browser AI Assistant proposal approval.
4. **Decide release timing** for formal `v1.4.0` tag / GitHub Release (separate approval; never publish without owner authorisation).
5. **Stage 31E manual owner acceptance:** Open `http://192.168.100.40:8088/`, test `"Create a 240 × 240 circular CPU gauge displaying 74%, labelled CORE CPU, with dark-blue and gold styling."` in AI Assistant -> **Apply & Run**, verify visible gauge, edit/Undo/Redo, and save/reload (`TODO-S31D-001` deployed and ready for owner acceptance).
6. **Follow-up defect to schedule:** Investigate headless Chrome 155 multi-frame (`>= 6` frames) screenshot stall at tiny viewports (`height <= 128 px`, e.g. `240x64` — `640x360` 24-FPS MP4 completes in `2.09s`, single-frame `240x64` PNG completes in `<1s`; likely fixed by enforcing a minimum Chrome `--window-size` of `800,600` while retaining `SetDeviceMetricsOverride` for exact output dimensions).
