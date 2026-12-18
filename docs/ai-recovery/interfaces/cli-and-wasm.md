# CLI Tools & Browser/WASM Bridge Reference

## 1. Primary Studio Binary CLI (`cmd/svg-animator/main.go`, `cmd/svg-animator/workflow_cli.go`)

- **Server / Desktop Runtime:** `-mode auto|desktop|server`, `-host`, `-port`, `-serve`, `-datadir`, `-config`, `-browser`, `-ffmpeg`, `-open-browser`, `-app-window`, `-version`.
- **Headless Single-Image CLI:** `-in <image>`, `-outdir`, `-name`, `-format svg|html|webp|apng|both|all`, `-fps`, `-preset`, `-duration`, `-loop`, camera/optical/frame flags.
- **Native Cross-Platform Workflow & Macro CLI (Linux + Windows `svg-animator-console.exe`):**
  - `-workflow-discover capabilities|schemas|skills|examples|<skillId>`
  - `-workflow-validate <dir|master.yaml>`
  - `-workflow-init <dir>`
  - `-workflow-run <dir>` / `-workflow-rerun <dir>` with `-workflow-target <scope>`, `-workflow-approve`, `-workflow-supersede`, `-workflow-overrides '<json>'`, `-workflow-max-retries <0..5>`, `-workflow-interrupt-after <N>`
  - `-workflow-impact <dir>`, `-workflow-recover <dir>`, `-workflow-resume <runId> -workflow-root <dir>`
  - `-workflow-history <dir>`, `-workflow-compare '<taskKey>:<vA>:<vB>'`, `-workflow-restore '<taskKey>:<v>'`
  - `-workflow-lib-list`, `-workflow-dt-export <svg> -workflow-dt-out <file.dtpack>`
  - `-workflow-token-create <label> [-workflow-scopes ...]`
  - `-workflow-mcp [-workflow-root <dir>]`

## 2. Standalone Remote AI Client (`cmd/sva-remote/main.go`)

Zero-dependency Go binary (`CGO_ENABLED=0`; builds for `linux/amd64`, `linux/arm64`, `windows/amd64`).
- Global flags: `--url` (`SVA_REMOTE_URL`), `--token-file` (`SVA_REMOTE_TOKEN_FILE` / `SVA_REMOTE_TOKEN`), `--timeout` (default `120s`).
- Subcommands: `discover` (with legacy `1.4.0-rc2` fallback), `capabilities`, `fetch-skill`, `projects (list|get|save)`, `components (list|get)`, `workflows (list|init|validate|execute|rerun|history|artifact)`, `export`/`render`, `download`, `mcp`, `verify`, `version`.
- Guarantees: atomic `.part` + `rename` writes, zip-slip protection on `fetch-skill`, `X-Artifact-SHA256` verification, never prints credentials.

## 3. Browser/WASM Bridge (`cmd/wasm/main.go` ↔ `internal/web/static/js/engine-bridge.js`)

- **Protocol Version:** `1.0.0` (`pkg/engine/protocol/commands.go`).
- **Mechanism:** `cmd/wasm/main.go` registers `js.Global().Set("GoEngineDispatch", ...)` backed by `protocol.DispatchJSON(cmd, payload)` with panic recovery.
- **Frontend Synchronization:** `js/engine-bridge.js` dispatches versioned commands; `AppCoordinator.syncFromGoSnapshot(snap)` (`internal/web/static/js/coordinator.js`) repaints the live SVG DOM from authoritative Go snapshots without violating Layer 3 DOM invariants.
- **Tests:** `node scripts/regression-harness.js` executes `122` end-to-end Go/WASM + JS adapter scenarios.
