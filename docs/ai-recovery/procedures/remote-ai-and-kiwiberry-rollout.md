# Remote AI Skill Testing & Owner-Gated Kiwiberry Rollout / Rollback

## 1. Read-Only Health & Baseline Check Against Kiwiberry (Safe)

```bash
# Verified read-only diagnostics against live Kiwiberry
curl -sS http://192.168.100.40:8088/api/system/health
curl -sS http://192.168.100.40:8088/api/system/diagnostics
curl -sS http://192.168.100.40:8088/api/workflow/v1/capabilities
```

## 2. Local Isolated Client Verification (Blackgrape Staging)

To test the full remote AI flow without touching Kiwiberry:
1. Build `svg-animator` and `sva-remote` into a temporary directory (`/tmp/s27-dist/`).
2. Configure an isolated staging `config.json` with `output_storage.temp_dir`, small `temp_max_bytes`, short `temp_ttl_seconds`, separate `scratch_dir`, and a test `named_destinations` folder.
3. Mint a scoped Bearer token via `svg-animator -workflow-root <staging> -workflow-token-create "test-agent"` (store in `0600` file; never print).
4. Start staging `svg-animator` on a high loopback port (e.g., `127.0.0.1:18088`) and run `sva-remote` from a separate directory containing **zero** repository files:
   - `discover`, `fetch-skill`, `projects get/save`, `export` (`stream` / `temp` / `destination` / `507` / `400`), `download` (`410` after TTL), `workflows init/execute/rerun/history`, `mcp`, `verify`.
5. Cleanly terminate staging `svg-animator` and delete temporary directories.

## 3. Physical Elderberry → Kiwiberry Acceptance Checklist

Full copy-paste commands for physical Elderberry (`192.168.100.77`, Antigravity global skill path `~/.gemini/config/skills/svg-animator/`) live in [docs/stage27-remote-ai/ELDERBERRY-INSTALL-AND-TESTS.md](../../stage27-remote-ai/ELDERBERRY-INSTALL-AND-TESTS.md).

## 4. Kiwiberry Deployment & Rollback (REQUIRES EXPLICIT OWNER APPROVAL)

**Do NOT execute without explicit owner authorisation.**

- **Rollout summary:**
  1. Back up `~/svg-animator`, WAL-safe backup of `~/studio_library.db`, and `~/config.json` on Kiwiberry (`192.168.100.40`).
  2. Upload compiled Linux `amd64` Stage 26–29 binary (`~/svg-animator.new`), optionally configure bounded `tmpfs` `output_storage.temp_dir` in `config.json`, and **explicitly configure `access_policy`** in `config.json` (e.g., `cidr_allowlist` for the trusted LAN or `authenticated` with Bearer tokens) because Stage 29 defaults unset `access_policy.mode` to `authenticated`.
  3. Cleanly stop old PID, atomically move `~/svg-animator.new` → `~/svg-animator`, restart `-mode server -serve :8088`, and verify `GET /api/agent/v1/discovery` (`200`) + Project 36 intact.
  4. Mint a scoped Bearer token for Elderberry via `./svg-animator -workflow-token-create "elderberry-antigrav"`.
- **Rollback summary:** Stop new binary, restore `~/svg-animator.v1.4.0-rc2-70aad1b.bak` and `~/config.json.pre-stage27.bak` (do **not** overwrite `studio_library.db` unless explicitly requested), restart `-mode server -serve :8088`, and verify `/api/system/health`.
- **Full verified command script:** [docs/stage27-remote-ai/KIWIBERRY-ROLLOUT-AND-ROLLBACK.md](../../stage27-remote-ai/KIWIBERRY-ROLLOUT-AND-ROLLBACK.md).
