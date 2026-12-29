# First-Run Configuration & Verification Guide

This guide explains what happens the first time you configure and launch **SVG Animator Studio**, how Desktop Mode and Server Mode differ, and how to confirm every core subsystem works before creating production artwork.

---

## 1. Desktop Mode vs. Server Mode

| Behaviour | Desktop Mode (`--mode desktop`) | Server Mode (`--mode server`) |
|---|---|---|
| **Default Listen Address** | `127.0.0.1:0` (ephemeral loopback port) | `127.0.0.1:8088` (loopback until explicitly configured) |
| **Busy Port Handling** | Automatically falls back to another free `127.0.0.1` port | Exits cleanly with an actionable port-conflict message mentioning `-port` |
| **Browser Launch** | Opens your default browser automatically (disable with `-open-browser=false`) | Headless; never opens a local browser |
| **Single-Instance Reuse** | Reuses active instance via `instance.lock` | Managed by your service manager (`systemd`) |
| **Shutdown Control** | **Quit** button in Studio header (`/api/system/shutdown`) or `Ctrl+C` | `SIGTERM` (`sudo systemctl stop svg-animator`) or `Ctrl+C` |
| **Default Data Directory** | Linux: `~/.local/share/svg-animator`<br>Windows: `%LOCALAPPDATA%\SVG Animator Studio` | Linux `systemd`: `/var/lib/svg-animator`<br>(or explicit `-datadir` / `config.json`) |

---

## 2. Generating a Conservative First-Run Configuration (`-init-config`)

On servers (or self-contained portable setups), generate a clean starter configuration with `-init-config`:

```bash
# Linux Server example
sudo -u svg-animator /usr/local/bin/svg-animator -init-config \
  -config /etc/svg-animator/config.json \
  -datadir /var/lib/svg-animator
```

```powershell
# Windows Console example (custom portable folder)
& "$env:USERPROFILE\Apps\SVG Animator Studio\svg-animator-console.exe" -init-config `
  -config "$env:USERPROFILE\Apps\SVG Animator Studio\config.json" `
  -datadir "$env:USERPROFILE\Apps\SVG Animator Studio\data"
```

**Expected behaviour:**

- Creates `config.json` with restrictive permissions (`0640` on Unix) containing:
  - `"host": "127.0.0.1"`, `"port": 8088`
  - `"access_policy": {"mode": "localhost_only", "allow_lan_ai_config": false}`
  - `"output_storage": {"temp_max_bytes": 67108864, "temp_ttl_seconds": 600, "max_concurrent_exports": 2}`
- **Idempotent & non-destructive:** If `config.json` already exists, `-init-config` prints a notice and **never overwrites** your existing configuration.
- Contains **zero** preconfigured accounts, passwords, API keys, or Bearer tokens.

---

## 3. Inspecting Effective Settings Before Starting (`-print-config`)

Always validate configuration syntax and resolved file paths before starting or restarting a server:

```bash
svg-animator --mode server -config /etc/svg-animator/config.json -print-config
```

**Expected result:** Prints a non-secret JSON summary showing `listenAddr`, `resolvedPaths` (`dataDir`, `sqliteDb`, `workflowsRoot`, `renderWorkspace`, `cacheDir`, `aiConfigFile`, `tokenStoreFile`, `studioUsersFile`, `lockFile`), `accessPolicy`, and `outputStorage`, and exits with code `0`. If a CIDR, origin URL, or JSON field is invalid, it prints a clear error to stderr and exits with code `1`.

---

## 4. Running the Built-In Functional Smoke Test (`-smoke-test`)

Every distributed `svg-animator` / `svg-animator-console.exe` binary includes a self-contained functional smoke test that boots an ephemeral `127.0.0.1:0` server in a temporary directory and verifies 10 core subsystems without touching your real database:

```bash
# Linux
svg-animator -smoke-test

# Windows (PowerShell)
& "$env:LOCALAPPDATA\Programs\SVG Animator Studio\svg-animator-console.exe" -smoke-test
```

Pass `-smoke-test-json` for machine-readable JSON output.

**Checks executed:**

1. `health_and_diagnostics` — Studio HTML loads (`HTTP 200`), `/api/system/health` & `/api/system/diagnostics` respond
2. `sqlite_projects` — Create, save, reload, and clean a SQLite project
3. `compiled_applets` — All 3 built-in compiled Go applets (`cpu-server-status`, `network-link-status`, `server-rack-status`) discovered, previewed, and invoked
4. `sva_roundtrip` — Native `.sva` project package exported and re-imported intact
5. `widget_package` — Standalone Stage 16C widget ZIP generated with `widget-manifest.json` + `svg-widget.js`
6. `component_library` — Reusable component saved and listed via SQLite
7. `workflows_and_mcp` — Discovery (`22` MCP tools), embedded Agent Skill ZIP, invalid Bearer rejection (`401`), and a 3-task native workflow execution
8. `ai_offline_default` — Confirms optional AI assistant is disabled and offline by default
9. `optional_raster_png` — Renders an exact `120×25` PNG if Chrome/Edge/Chromium is installed (`SKIP` if absent)
10. `graceful_shutdown` — Ephemeral server shuts down cleanly

---

## 5. Opening Studio & Verifying Persistence

1. Open the Studio URL printed in the startup banner (for example `http://127.0.0.1:8088/` in Server Mode, or the opened browser tab in Desktop Mode).
2. Confirm the main canvas, left/right tool rails, and **Applets** button in the top header appear cleanly.
3. Add a shape or click **Applets** → select **CPU / Server Status Applet** → click **Create on Canvas**.
4. Click **Projects → Save Project**, enter a name (e.g., `First Test`), and save.
5. Restart Studio (Desktop: click **Quit** then relaunch; Server: `sudo systemctl restart svg-animator.service`).
6. Open **Projects** and reload `First Test` to confirm SQLite persistence is working end-to-end.

---

## 6. Next Steps

- To allow LAN users, browser authentication, HTTPS reverse proxies, or optional AI providers, continue to [Configuration & Security](./CONFIGURATION-AND-SECURITY.md).
- To set up regular backups before building important projects, read [Upgrade & Backup Guide](./UPGRADE-AND-BACKUP.md).
