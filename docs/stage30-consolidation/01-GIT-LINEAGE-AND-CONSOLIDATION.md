# Stage 30 — Job 1: Cumulative Git Lineage & Consolidation Report

- **Date:** 2026-12-16
- **Stage 30 Branch:** `stage30-release-readiness` (branched directly from verified `stage29-engineering-audit` tip `97c7d33`)
- **Deployed Kiwiberry Baseline:** `main` commit `70aad1b` (`v1.4.0-rc2`, PID `1589027`, untouched)

## 1. Verified Branch Ancestry & Remote Synchronization

All three configured Git remotes (`origin` / Gitea, `gitea`, `github`) match bit-for-bit over strict TLS across all five branches:

| Branch | Verified Commit | Parent Stage Ancestor Check | Unique Commits Added |
|---|---|---|---|
| `main` | `70aad1b` | Deployed Kiwiberry baseline (`v1.4.0-rc2` + Stage 26 Part 1 `▶ Apply & Run`) | Baseline |
| `stage26-native-scripting` | `887eabb` | `main <= stage26`: **YES** | 4 commits (`479f004`, `17048b3`, `4974b6c`, `887eabb`) |
| `stage27-remote-ai-integration` | `c01b3ff` | `stage26 <= stage27`: **YES** | 2 commits (`d5b590a`, `c01b3ff`) |
| `stage28-ai-recovery-kb` | `a846f98` | `stage27 <= stage28`: **YES** | 1 commit (`a846f98`) |
| `stage29-engineering-audit` | `97c7d33` | `stage28 <= stage29`: **YES** | 6 commits (`d3a83ab`, `6d0b8dd`, `547f62b`, `563f096`, `d72da7d`, `97c7d33`) |

**Result:** Ancestry is strictly linear (`70aad1b` → `887eabb` → `c01b3ff` → `a846f98` → `97c7d33`, 13 linear commits, zero divergent merges, zero history rewriting needed).

**Recommended Integration Strategy (Pending Owner Approval):**
Once Stage 30 verification passes and the owner grants explicit merge approval, perform a single `--no-ff` merge of `stage30-release-readiness` into `main` (preserving the linear Stage 26–30 commit history cleanly without cherry-picking or rebasing shared commits).

## 2. Cumulative Surface Changes (`main` `70aad1b` .. `97c7d33`)

- **Total Diff Size:** `144 files changed, 11,307 insertions(+), 429 deletions(-)`
- **Database Schemas (`internal/db/sqlite.go`, `components.go`, `internal/workflow/store.go`):**
  - **Zero destructive SQL schema or column changes** to `studio_library.db` or `workflow.db` tables (`projects`, `assets`, `components`, `component_revisions`, `recovery_drafts`, `workflow_*`).
  - Behavioral improvements only: unified `appruntime.BuildSQLiteDSN` (`busy_timeout(5000)`, `WAL`, `foreign_keys(1)`), `SetMaxOpenConns(1)`, closed-DB guards in `workflow.Store`, transactional `db.DeleteComponent`, `rows.Err()` checks, and proper connection cleanup on `InitDB` re-init/error.
- **Configuration Semantics (`cmd/svg-animator/main.go`, `internal/web/access_policy.go`, `output_storage.go`):**
  - Added optional `output_storage` (`temp_dir`, `temp_max_bytes`, `temp_ttl_seconds`, `scratch_dir`, `named_destinations`) and `access_policy` (`mode`, `allowed_cidrs`) fields to `config.json`.
  - **Breaking Operational Change if Unconfigured:** Stage 29 changed unset `access_policy.mode` on non-loopback requests to default to `"authenticated"`. Kiwiberry's live `/home/nigel/config.json` currently has only `{"host": "0.0.0.0", "port": 8088, "data_dir": "."}` — upgrading Kiwiberry without explicitly setting `access_policy` would block unauthenticated LAN browsers. Addressed directly in Job 3 and Job 12.
- **HTTP APIs & MCP (`internal/web/agent_api.go`, `server.go`, `workflow_handlers.go`, `ai_handlers.go`, `internal/workflow/mcp.go`):**
  - Added `/api/agent/v1/{discovery,openapi.json,skill/manifest.json,skill/bundle.zip,storage/status,export,temp/{id},mcp}`.
  - Added `access_policy` middleware, XML-token SVG/HTML sanitizer, IP-first bounded rate limiting on `/api/export`, `/api/ai/*`, `/api/workflow/v1/*`, `/api/agent/v1/export`, Bearer `workflow:validate` on remote `/api/workflow/v1/validate`, Bearer `workflow:artifact` + extension matching on `delivery: "destination"`, and tightened MCP `workflow_restore_version` (`workflow:restore`) + `resources/read` (`workflow:artifact`, 2 MiB cap, `workflow.db*` blocked).
- **Workflow Engine & Skills (`pkg/engine/workflow/`, `internal/workflow/slideshow.go`):**
  - Added 42nd skill `slideshow.build` (pure-Go mitered frames + Ken Burns SVG slides + cross-version FFmpeg 5–8 MP4 encoding with `bgColor` validation and `-protocol_whitelist file`), persisted run logs, and per-directory canonical locking (`lockCanonicalDir`).
- **Generated / Embedded Assets:**
  - Rebuilt `internal/web/static/wasm/engine.wasm` matching `pkg/engine/` Stage 29 fixes.
  - Added embedded portable Agent Skill `skills/svg-animator/` (`skills/embed.go`).
  - Added standalone client `cmd/sva-remote/`.
- **Go/JS Boundaries:**
  - `internal/web/static/js/{ai-assistant,coordinator,engine-bridge}.js` updated for Stage 29 sync parity (`ARCH-002`..`017`); `TestPhase1ArchitecturalInvariants` and 122 Node regression scenarios remain intact.
- **Tags Present:** `V1.1`, `v1.0.0`, `v1.1.0`, `v1.1.1`, `v1.2.0`, `v1.2.1` (no `v1.3.0` or `v1.4.0` tag published yet).
