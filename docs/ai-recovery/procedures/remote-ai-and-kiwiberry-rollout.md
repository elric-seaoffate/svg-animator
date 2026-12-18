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
  1. Back up `~/svg-animator`, WAL-consistent SQLite backup of `~/studio_library.db` via `python3` (`sqlite3.Connection.backup()`, since `sqlite3` CLI is absent on Kiwiberry), `~/config.json`, and `~/ai_config.json` with SHA-256 checksums.
  2. Upload compiled Linux `amd64` Stage 31A candidate binary (`release/stage31a-rc/svg-animator-linux-amd64` → `~/svg-animator.new`), configure bounded `output_storage.temp_dir` (`/tmp/svg-animator-temp`) in `config.json`, **explicitly configure `access_policy`** (`mode: "cidr_allowlist"`, `allowed_cidrs: ["192.168.100.0/24"]`, `allow_lan_ai_config: false`), and run `/home/nigel/svg-animator.new -mode server -config /home/nigel/config.json -print-config` before stopping the old service.
  3. Cleanly stop old `nohup` PID, atomically swap `~/svg-animator.new` → `~/svg-animator`, mint Elderberry's scoped Bearer token (`/home/nigel/svg-animator -config /home/nigel/config.json -workflow-token-create "elderberry-antigrav"` — `TokenManager` also hot-reloads on disk change), start `nohup /home/nigel/svg-animator -mode server -config /home/nigel/config.json -serve :8088 </dev/null`, and verify `GET /api/agent/v1/discovery` (`200`) + `/api/system/diagnostics` (`mediaReady: true`) + Project 36 intact.
- **Rollback summary:** Verify backup `SHA256SUMS.txt` on Kiwiberry, stop candidate, archive logs, restore matched `svg-animator` + `config.json` (and optional verified `studio_library.db` backup clearing `-wal`/`-shm`), restart `-serve :8088 </dev/null`, and verify `/api/system/health` + 17 projects intact.
- **Authoritative executable Stage 30 rollout & rollback package:** [docs/stage30-consolidation/KIWIBERRY-ROLLOUT-PACKAGE.md](../../stage30-consolidation/KIWIBERRY-ROLLOUT-PACKAGE.md).
