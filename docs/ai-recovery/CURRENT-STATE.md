# SVG Animator Studio — Current State & Continuation Checkpoint

**Evidence Timestamp:** `2026-12-17` (UTC)
**Checked-Out Branch:** `stage31a-preflight-candidate` (linear cumulative branch from `stage30-5-config-user-guide` `835e80e`)

## 1. Active Git Branches & Ancestries

| Branch | Verified Commit | Remotes Synced | Status | Notes |
|---|---|---|---|---|
| `main` | `70aad1b` | `origin`, `gitea`, `github` | **VERIFIED / DEPLOYED (Kiwiberry)** | Stage 25 merged + Stage 26 Part 1 (`▶ Apply & Run` UX) |
| `stage26-native-scripting` | `887eabb` | `origin`, `gitea`, `github` | **VERIFIED (Awaiting Merge Approval)** | Native Go `slideshow.build` (42nd skill), run logs, Hazelnut Win11 & Linux 10-point parity |
| `stage27-remote-ai-integration` | `c01b3ff` | `origin`, `gitea`, `github` | **IMPLEMENTED / TESTED (Partial Block)** | Discovery, OpenAPI, embedded skill, streaming/temp/dest export, HTTP MCP, `sva-remote` |
| `stage28-ai-recovery-kb` | `a846f98` | `origin`, `gitea`, `github` | **VERIFIED (Awaiting Merge Approval)** | Permanent `docs/ai-recovery/` KB, `AGENTS.md`/`AI_GUIDE.md` rules, Go validator & 12-question drill |
| `stage29-engineering-audit` | `97c7d33` | `origin`, `gitea`, `github` | **VERIFIED (Awaiting Merge Approval)** | Comprehensive audit (55 findings), security hardening, DB/workflow/slideshow reliability, Go/WASM sync parity, Job H & Job L drills |
| `stage30-release-readiness` | `4b1198a` | `origin`, `gitea`, `github` | **VERIFIED (Superseded by Stage 30.5/31A)** | Cumulative Stages 26–30 consolidation, `INT-001`–`INT-010`, `RB-1`/`RB-2`, 12/12 Hazelnut Win11 scripting, 5-phase Kiwiberry DB rehearsal |
| `stage30-5-config-user-guide` | `835e80e` | `origin`, `gitea`, `github` | **VERIFIED** | Unified `SVG_ANIMATOR_CONFIG`, relative `data_dir` anchoring, `-print-config` & `ValidateAccessPolicy`, BookStack Book `478` (*SVG Animator User Guide*, 20 pages), deployment guides & release notes |
| `stage31a-preflight-candidate` | Active final candidate branch | Synced at Stage 31A finish | **VERIFIED (Ready for Stage 31B/31C Owner Approval)** | Documentation closure (`AI_GUIDE.md`, `AGENTS.md`, `Windows_Binary_Deployment_Guide.md`), updated `KIWIBERRY-ROLLOUT-PACKAGE.md` (`-print-config` + explicit `-config`), rebuilt `release/stage31a-rc/` candidate from final commit, independent deployment package review & full regression pass |

## 2. Live Environment Verification Snapshot

| Host | Role | Observed State | Status |
|---|---|---|---|
| **Blackgrape** (`192.168.100.47`) | Linux dev/build host | Debian Linux, Go `1.26.0`, FFmpeg `5.1.9`, Node `v24.22.2`; no local Chrome binary | **VERIFIED** |
| **Kiwiberry** (`192.168.100.40:8088`) | Production-adjacent Studio server | Running `v1.4.0-rc2` (`70aad1b`, PID `1589027`), Chrome `155.0.8059.84`, FFmpeg `6.1.1`, 41 workflow skills, 17 projects (`5..36`, 42 MB `studio_library.db`), legacy CWD `config.json` (no `access_policy` set yet), Ollama on Quince configured | **DEPLOYED (Untouched; Pre-Stages 26 Addendum–30)** |
| **Hazelnut** (`192.168.111.20`) | Windows 11 Pro test VM | Stage 30 verified all 12 native Win11 scripting checks on stripped `PATH` (`C:\Windows\System32;C:\Windows`, spaces in paths, interrupt/recover/resume `2/8`→`8/8`, history, selective rerun, slideshow SVGs + WinGet FFmpeg MP4 `1,024,715` B, server restart/reload, `browserFound=True`, `ffmpegFound=True`); clean teardown | **VERIFIED (Stage 30)** |
| **Elderberry** (`192.168.100.77`) | Independent AI client host | Reaches Kiwiberry on LAN; SSH from Blackgrape returned `Permission denied (publickey,password)` | **BLOCKED (No authorised SSH from Blackgrape)** |

## 3. Stage & Capability Status Classifications

| Workstream | Status | Evidence / Caveat |
|---|---|---|
| Stage 20-M1..M3 Windows Installer & Licensing | **VERIFIED** | Accepted on Hazelnut; `release/v1.3.0/` preserved (8/8 SHA-256 OK) |
| Stages 21–25 Merged into `main` | **VERIFIED** | Merged at `db91d11`; `release/v1.4.0-rc2/` preserved (14/14 SHA-256 OK) |
| Stage 26 Part 1 — AI Assistant `▶ Apply & Run` | **DEPLOYED / VERIFIED** | On `main` (`70aad1b`) and Kiwiberry; live Chrome + Quince Ollama verified |
| Stage 26 Addendum — Native Scripting & `slideshow.build` | **VERIFIED** | On `stage26-native-scripting` (`887eabb`); Hazelnut Win11 CI `49596114188` + Linux manifest parity (7/10 SHA-256 identical); awaiting merge approval |
| Stage 27 — Server Discovery, Skill Bundle, Export Storage, HTTP MCP, `sva-remote` | **TESTED** | On `stage27-remote-ai-integration` (`c01b3ff`) + hardened on Stages 29–30; Go + `-race` + 122 Node + isolated Linux Tests A–G + Stage 30 remote AI acceptance + Hazelnut Win11 E2E PASS |
| Stage 27 — Live Kiwiberry Upgrade | **BLOCKED** | Requires explicit owner approval before replacing/restarting Kiwiberry `:8088` |
| Stage 27 — Physical Elderberry Host Tests | **BLOCKED** | Blocked by (1) Kiwiberry upgrade approval and (2) SSH access from Blackgrape to Elderberry |
| Stage 28 — Permanent AI Recovery Knowledge Base | **VERIFIED** | Built on `stage28-ai-recovery-kb` (`a846f98`); 7/7 `internal/recoverycheck` checks + 12-question fresh-agent drill PASS |
| Stage 29 — Engineering Audit, Security Hardening & Reliability | **VERIFIED (Awaiting Merge Approval)** | Built on `stage29-engineering-audit` (`97c7d33`); 55 findings + Job H & Job L drills PASS |
| Stage 30 — Cumulative Consolidation, Integration Review & Release Readiness | **VERIFIED (Ready for Owner-Gated Rollout)** | Built on `stage30-release-readiness`; fixed `INT-001`–`INT-010` + Job 9 `RB-1`/`RB-2` & `NBD-1`–`NBD-4`; 18 Go / 16 `-race` / 122 Node / fuzz / 12/12 Hazelnut Win11 / 5-phase real Kiwiberry DB snapshot upgrade & rollback rehearsal PASS; `release/stage30-rc/` & `KIWIBERRY-ROLLOUT-PACKAGE.md` ready |
| Custom Compiled Go Applets | **AGREED REQUIREMENT / NOT IMPLEMENTED (Extension Point Reserved Only)** | `/api/agent/v1/discovery` reserves `applets.supported: false` (`/api/agent/v1/applets`); runtime NOT implemented or authorised yet |
| macOS Native Runtime | **NOT TESTED** | No macOS test host; never claim verified |

## 4. Known Defects & Security Advisories

- **Fixed on `stage27-remote-ai-integration` (`c01b3ff`) & `stage29-engineering-audit` (`563f096`), NOT YET deployed to Kiwiberry:**
  1. Stage 27 SVG fidelity fixes (`GET /api/export/widget-package?id=N` 0-byte SVG, Project 36 `overlays[]`, `text-lite` border/rounded tracer, animated node CSS `transform` nesting).
  2. Stage 29 security & trust-boundary hardening (`SEC-001`..`SEC-016`, `ARCH-001`/`003`/`008`, `DBWF-007`/`013`/`017`): `wrapAccessPolicy` middleware (`authenticated` default, `localhost_only`, `cidr_allowlist`, `public_unauthenticated`), anti-proxy `isDirectLoopbackRequest`, AI config key-clear on endpoint change + SSRF/redirect blocking, FFmpeg `bgColor` validation + `-protocol_whitelist file`, XML-token SVG/HTML sanitizer, workflow protected-path blocking (`workflow.db*`, `outputs/`, `history/`, `checkpoints/`, `components/`), Bearer `workflow:artifact` on `delivery: "destination"` + extension matching, MCP `resources/read` `ScopeArtifact` + `workflow_restore_version` `ScopeRestore`, IP-first rate limiting, and `sva-remote` same-origin & ZIP-bomb hardening.
  3. Stage 29 DB integrity & workflow/slideshow reliability (`DBWF-001`..`022`, `ARCH-013`) and architecture/`CompileSVG`/Go↔WASM sync parity (`ARCH-002`, `004`..`017`).
- **Remaining Deferred Item (Low Priority):** `TODO-ARCH-001` — future retirement of legacy JS operational fallback blocks in `internal/web/static/js/engine-bridge.js` (`ARCH-016` part 1; kept intentionally to preserve non-WASM fallback compatibility).

## 5. Required Owner Approvals & Next Executable Actions

1. **Approve merge chain** (`stage26-native-scripting` → `stage27-remote-ai-integration` → `stage28-ai-recovery-kb` → `stage29-engineering-audit` into `main` via `--no-ff`, followed by post-merge CI).
2. **Approve Kiwiberry upgrade** using [procedures/remote-ai-and-kiwiberry-rollout.md](./procedures/remote-ai-and-kiwiberry-rollout.md) and minting a scoped Bearer token for Elderberry (note: set `access_policy` explicitly in Kiwiberry `config.json` — e.g. `cidr_allowlist` for trusted LAN or `authenticated` with Bearer tokens).
3. **Run physical Elderberry acceptance** using [docs/stage27-remote-ai/ELDERBERRY-INSTALL-AND-TESTS.md](../stage27-remote-ai/ELDERBERRY-INSTALL-AND-TESTS.md) (or grant authorised SSH access to Elderberry).
4. **Decide release timing** for formal `v1.4.0` tag (never publish without approval).
