# Stage 27 — Kiwiberry Rollout & Rollback Plan (Requires Owner Approval)

> **APPROVAL BOUNDARY:** Kiwiberry's running SVG Animator service (`192.168.100.40:8088`, currently `v1.4.0-rc2` commit `70aad1b`, PID `1589027`) has **NOT** been modified, restarted, or upgraded. All existing SQLite projects (including Project 36, "Fleet Sanctum Test Button") and configuration remain completely untouched.

## 1. What Changes on Kiwiberry When Approved

1. Replace `/home/nigel/svg-animator` binary with the tested Stage 27 binary built from `stage27-remote-ai-integration` (containing all Stage 26 native scripting + Stage 27 remote AI discovery, embedded `svg-animator` skill bundle, fixed Project 36 SVG compilation + animated node transform fix, `/api/agent/v1/export`, bounded temp storage, named destinations, and authenticated HTTP MCP).
2. Add optional `output_storage` (dedicated `tmpfs` mountpoint e.g. `/run/svg-animator-temp` or `/tmp/svg-animator-temp` with `temp_max_bytes: 268435456`, `temp_ttl_seconds: 900`, separate `scratch_dir`, and optional `named_destinations`) and `access_policy` to Kiwiberry's `config.json` (preserving existing `host`, `port`, `data_dir`, and Ollama/Quince AI config!).
3. Provision a scoped Bearer token on Kiwiberry for Elderberry's agent:
   ```bash
   ./svg-animator -workflow-token-create "elderberry-antigrav" \
     -workflow-scopes "workflow:discover,workflow:validate,workflow:modify,workflow:execute,workflow:artifact"
   ```

## 2. Exact Deployment Procedure (Execute ONLY After Owner Approval)

```bash
# 1. Back up Kiwiberry's current binary, SQLite database, and config (on Kiwiberry)
ssh nigel@192.168.100.40 '
  cp -a ~/svg-animator ~/svg-animator.v1.4.0-rc2-70aad1b.bak
  cp -a ~/studio_library.db ~/studio_library.db.pre-stage27.bak
  cp -a ~/config.json ~/config.json.pre-stage27.bak 2>/dev/null || true
'

# 2. Build verified Linux amd64 binary on Blackgrape and upload to Kiwiberry staging path
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -ldflags "-s -w -X main.Version=1.4.0-s27 -X main.GitCommit=$(git rev-parse --short HEAD) -X main.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -o /tmp/svg-animator-kiwiberry ./cmd/svg-animator
scp /tmp/svg-animator-kiwiberry nigel@192.168.100.40:~/svg-animator.new

# 3. Optional Linux tmpfs mount for bounded temporary artifacts (e.g. 256 MiB)
# sudo mkdir -p /mnt/sva-temp && sudo mount -t tmpfs -o size=256M,mode=0700,uid=nigel,gid=nigel tmpfs /mnt/sva-temp

# 4. Atomic swap & clean restart of existing service (preserve SQLite DB & AI config)
ssh nigel@192.168.100.40 '
  chmod +x ~/svg-animator.new
  pkill -TERM -f "^.*/svg-animator" || true
  sleep 1
  mv ~/svg-animator.new ~/svg-animator
  nohup ~/svg-animator -mode server -serve :8088 > ~/svg-animator.log 2>&1 &
  sleep 2
  curl -fsS http://127.0.0.1:8088/api/agent/v1/discovery | head -c 400
'
```

## 3. Exact Rollback Procedure

```bash
ssh nigel@192.168.100.40 '
  pkill -TERM -f "^.*/svg-animator" || true
  sleep 1
  cp -a ~/svg-animator.v1.4.0-rc2-70aad1b.bak ~/svg-animator
  cp -a ~/config.json.pre-stage27.bak ~/config.json 2>/dev/null || true
  # Note: Do NOT overwrite studio_library.db unless database rollback is explicitly requested
  nohup ~/svg-animator -mode server -serve :8088 > ~/svg-animator.log 2>&1 &
  sleep 2
  curl -fsS http://127.0.0.1:8088/api/system/health
'
```
