# Stage 30.5 — Jobs A & B: Service Configuration Architecture & Compatibility Audit

- **Date:** 2026-12-17
- **Branch:** `stage30-5-config-user-guide` (branched from `stage30-release-readiness` `4b1198a`)

## 1. Exact Configuration & Path Resolution Chain

```text
Executable (cmd/svg-animator)
  │
  ├─ 1. Mode Selection: -mode flag > SVG_ANIMATOR_MODE > server (if -serve/-host/-port passed) > desktop
  │
  ├─ 2. Explicit Config Path: -config flag > SVG_ANIMATOR_CONFIG env var
  │     (Stage 30.5 unified SVG_ANIMATOR_CONFIG across ResolvePaths, server startup, -print-config, and -workflow-token-create)
  │
  ├─ 3. Path Resolution (internal/runtime/paths.go :: ResolvePaths):
  │     a) Server mode + no -datadir + legacy CWD state (studio_library.db or config.json in CWD):
  │          ConfigFile = <CWD>/config.json (or explicit -config)
  │          DataDir    = <CWD>
  │          LegacyCWD  = true
  │     b) Standard OS directories otherwise:
  │          Linux:   ~/.config/svg-animator/config.json, ~/.local/share/svg-animator, ~/.cache/svg-animator
  │          Windows: %APPDATA%\SVG Animator Studio\config.json, %LOCALAPPDATA%\SVG Animator Studio
  │
  ├─ 4. Config Load & Validation (cmd/svg-animator/main.go :: loadOrCreateConfig + web.ValidateAccessPolicy):
  │     - Explicit -config / SVG_ANIMATOR_CONFIG missing -> fail fast (exit 1)
  │     - Malformed JSON -> fail fast (exit 1)
  │     - Invalid access_policy.mode or CIDR -> fail fast (exit 1; never weakens security)
  │     - Empty access_policy.mode -> normalizes to "authenticated" (fail-closed on non-loopback)
  │
  ├─ 5. Final Data Directory (resolveEffectiveDataDir):
  │     - Explicit -datadir / SVG_ANIMATOR_DATA_DIR wins
  │     - Relative data_dir in config.json (e.g. ".") anchors to filepath.Dir(ConfigFile)
  │       (prevents systemd WorkingDirectory=/ from creating an empty DB in /)
  │
  └─ 6. Resolved Runtime Stores:
        - SQLite Projects/Components DB : <DataDir>/studio_library.db
        - Workflow Workspaces & DBs     : <DataDir>/workflows/<projectId>/workflow.db
        - Render Workspace              : <DataDir>/render_workspace
        - Workflow Bearer Token Store   : <filepath.Dir(ConfigFile)>/workflow_tokens.json (0600, SHA-256 digests only, hot-reloads on disk change)
        - AI Provider Config (no keys)  : <filepath.Dir(ConfigFile)>/ai_config.json (API keys in OS keystore / 0600 file)
```

## 2. Verified Live Kiwiberry Service Baseline (Read-Only Inspection)

Inspected via read-only `/proc/1589027` on `192.168.100.40` (zero modifications):
- **Executable:** `/home/nigel/svg-animator` (`v1.4.0-rc2`, commit `70aad1b`, PID `1589027`)
- **Startup Command:** `/home/nigel/svg-animator -serve :8088` (launched via `nohup` under `nigel`, not systemd)
- **Working Directory (`CWD`):** `/home/nigel`
- **Selected Config:** `/home/nigel/config.json` (`{"host": "0.0.0.0", "port": 8088, "data_dir": "."}` — legacy CWD mode)
- **Resolved DBs & Stores:** `/home/nigel/studio_library.db` (42 MB, 17 projects `5..36`), `/home/nigel/render_workspace`, `/home/nigel/ai_config.json` (`0600`), `/home/nigel/workflows/`

## 3. Administrator Diagnostic Flag (`-print-config`, Added in Stage 30.5)

Administrators can verify exact config selection, resolved paths, and `access_policy` validity before starting or upgrading a service without exposing secrets or named-destination host paths:

```bash
./svg-animator -mode server -config /home/nigel/config.json -print-config
```

## 4. Access-Policy Privilege Boundaries

| Operation | Direct Loopback | `cidr_allowlist` (Direct LAN Peer in CIDR) | `cidr_allowlist` (Proxied or Outside CIDR) | `authenticated` (Default Non-Loopback) |
|---|---|---|---|---|
| Discovery (`/api/agent/v1/discovery`, `/openapi.json`, `/skill/*`, `/storage/status`, `/api/system/{health,diagnostics,notices}`, `/api/workflow/v1/{capabilities,schemas,skills*,examples}`) | Allowed | Allowed | Bearer required (`403` without) | Allowed (Public) |
| Studio Graphical Editing (`/api/projects*`, `/api/components*`, `/api/recovery-draft`, `/api/export*`) | Allowed | Allowed (same-origin) | Bearer (`discover`/`modify`/`artifact`) | Bearer (`discover`/`modify`/`artifact`) |
| AI Assistant Usage (`GET /api/ai/config`, `POST /api/ai/propose`, `/guidance`, `/propose-presentation`) | Allowed | Allowed (same-origin) | Bearer | Bearer |
| Sensitive AI Provider Reconfiguration (`POST /api/ai/config`) | Allowed | **Bearer `workflow:modify` required** (unless `allow_lan_ai_config: true`) | Bearer `workflow:modify` | Bearer `workflow:modify` |
| Workflow Execution, Validation & HTTP MCP (`/api/workflow/v1/*`, `/api/agent/v1/mcp`) | Allowed | **Bearer token required** (scoped) | Bearer token required (scoped) | Bearer token required (scoped) |
| Persistent Named Destination Writes (`delivery: "destination"`) | Allowed | **Bearer `workflow:artifact` + extension match required** | Bearer `workflow:artifact` + extension match | Bearer `workflow:artifact` + extension match |
| Token Administration (`/api/workflow/v1/tokens*`) | Allowed (loopback + desktop session in desktop mode) | **`403 FORBIDDEN`** | **`403 FORBIDDEN`** | **`403 FORBIDDEN`** |
