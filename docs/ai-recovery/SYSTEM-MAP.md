# SVG Animator Studio — End-to-End System Map

Source-grounded map of executables, Go packages, IPC/network boundaries, and infrastructure topology.

> **Important:** `pkg/engine/*` and `internal/*` are **in-process Go packages** compiled into a single binary (`cmd/svg-animator`), NOT separate network microservices.

## 1. Executable & Process Boundaries

| Binary / Artifact | Build Entrypoint | Runtime Role | Embedded Assets |
|---|---|---|---|
| `svg-animator` / `svg-animator.exe` | `cmd/svg-animator/main.go` | Primary desktop GUI server, LAN server, CLI workflow runner, MCP stdio server (`-workflow-mcp`) | `internal/web/static/*` (HTML/CSS/JS/`engine.wasm`), `skills/svg-animator/*` |
| `svg-animator-console.exe` | `cmd/svg-animator/main.go` (Windows console subsystem) | Windows CLI/diagnostic build emitting stdout JSON cleanly | Same as `svg-animator` |
| `engine.wasm` | `cmd/wasm/main.go` (`GOOS=js GOARCH=wasm`) | Authoritative Go engine running inside the browser tab | None (loaded by `js/engine-bridge.js`) |
| `sva-remote` / `sva-remote.exe` | `cmd/sva-remote/main.go` | Optional zero-dependency standalone remote HTTP/MCP client for external AI hosts | None |
| `anim-test-lab` | `cmd/anim-test-lab/main.go` | Permanent SVG animation benchmark & Chrome CDP test lab (`pkg/animlab/`) | None |
| `ai-endurance-lab` | `cmd/ai-endurance-lab/main.go` | Stage 21-M4 AI generation endurance harness | None |
| `stage22-e2e-verify` | `cmd/stage22-e2e-verify/main.go` | Stage 22/23 macro workflow end-to-end verifier | None |

## 2. Logical Architecture & Data Flow

```mermaid
flowchart LR
  subgraph Browser["Browser Tab (Thin JS Adapter)"]
    UI["index.html + js/*.js"] --> Bridge["js/engine-bridge.js"]
    Bridge -->|"JS syscall/js (protocol 1.0.0)"| WASM["cmd/wasm -> pkg/engine/*"]
  end

  subgraph ExtAI["External AI Client (e.g. Elderberry)"]
    Agent["Antigrav / Claude / Gemini"] -->|"HTTP / CLI"| Remote["sva-remote or curl"]
  end

  subgraph Server["Single Go Binary: cmd/svg-animator"]
    HTTP["internal/web (HTTP mux)"]
    WF["internal/workflow (Executor, MCP, Auth, Slideshow)"]
    AI["internal/ai (Ollama/OpenAI, OS Keystore)"]
    Eng["pkg/engine/* (Scene, Geometry, Timeline, SVA, Workflow)"]
    Rast["internal/rasterizer + generator"]
    DB["internal/db (studio_library.db)"]
    Store["internal/workflow/store.go (workflow.db)"]
    Skill["skills/embed.go (skills/svg-animator)"]
    Out["internal/web/output_storage.go"]

    HTTP --> Eng
    HTTP --> DB
    HTTP --> WF
    HTTP --> AI
    HTTP --> Rast
    HTTP --> Skill
    HTTP --> Out
    WF --> Eng
    WF --> Store
    WF --> Rast
  end

  UI -->|"REST JSON / Binary"| HTTP
  Remote -->|"REST /api/agent/v1/* & /api/workflow/v1/* & HTTP MCP"| HTTP
  AI -->|"HTTP OpenAI-compat (with consent)"| LLM["Local Ollama / Remote LLM"]
  Rast -->|"Subprocess CDP / Argv"| ExtDeps["Optional Chrome/Edge + FFmpeg"]
```

## 3. Authoritative Producer → Consumer Interaction Matrix

| Producer | Interface / Transport | Consumer | Data Exchanged | Source Location |
|---|---|---|---|---|
| `js/coordinator.js` & UI modules | In-browser JS → `window.GoEngineDispatch` (`syscall/js`) | `cmd/wasm/main.go` → `pkg/engine/protocol` | Versioned JSON commands (`Scene.*`, `Node.*`, `AI.ApplyPlan`, `SVA.*`) & scene snapshots | `internal/web/static/js/engine-bridge.js`, `cmd/wasm/main.go`, `pkg/engine/protocol/commands.go` |
| Studio Browser UI | HTTP REST (`same-origin`) | `internal/web/server.go`, `components_api.go` | Studio `v1.2.0` project JSON, `.sva` ZIP, widget ZIP, components, recovery drafts | `internal/web/server.go`, `internal/web/components_api.go`, `internal/db/sqlite.go` |
| Studio AI Assistant UI | HTTP REST `/api/ai/*` | `internal/web/ai_handlers.go` → `internal/ai/*` | Provider config (no key), contextual guidance, validated AI action plans | `internal/web/ai_handlers.go`, `internal/ai/propose.go`, `pkg/engine/ai/` |
| External AI / `sva-remote` | HTTP `GET /api/agent/v1/discovery`, `/openapi.json`, `/skill/bundle.zip` | `internal/web/agent_api.go` → `skills/embed.go` | Capability matrix, OpenAPI 3.1, deterministic skill ZIP + `X-Content-SHA256` | `internal/web/agent_api.go`, `skills/embed.go` |
| External AI / `sva-remote` | HTTP `POST /api/agent/v1/export` (`stream` / `temp` / `destination`) | `internal/web/agent_api.go` → `pkg/engine/scene` / `rasterizer` / `output_storage.go` | SVG/PNG/WebP/APNG/MP4/SVA/HTML/widget/dtpack bytes or JSON metadata + SHA-256 | `internal/web/agent_api.go`, `internal/web/output_storage.go` |
| External AI / `sva-remote` | HTTP `/api/workflow/v1/*` (Bearer) or `POST /api/agent/v1/mcp` (Bearer JSON-RPC) | `internal/web/workflow_handlers.go`, `internal/workflow/mcp.go` | `sva-macro` YAML/JSON, DAG plans, execution history, versioned artifacts, checkpoints | `internal/web/workflow_handlers.go`, `internal/workflow/executor.go`, `internal/workflow/mcp.go` |
| Local MCP Host (stdio) | Newline JSON-RPC 2.0 stdin/stdout (`svg-animator -workflow-mcp`) | `internal/workflow/mcp.go` (`ServeStdio`) | 22 sandboxed workflow & applet tools + resources | `cmd/svg-animator/workflow_cli.go`, `internal/workflow/mcp.go` |
| Compiled Go Applets | In-process Go `applets.DefaultRegistry()` (`pkg/engine/applets/`) via GUI (`js/applet-studio.js`)/WASM/REST/MCP/workflow/AI/CLI | `pkg/engine/scene` | Self-describing graphical applets (`cpu-server-status`, `network-link-status`, `server-rack-status` v1.0.0) creating/updating/previewing editable grouped widgets + DT telemetry metadata | `pkg/engine/applets/`, `internal/web/static/js/applet-studio.js`, `cmd/svg-animator/applet_cli.go`, `internal/web/agent_api.go` |
| `internal/workflow/slideshow.go` | In-process Go + `exec.CommandContext` argv (`ConfigureSubprocess`) | Pure-Go `generator` / `image/png` + Optional FFmpeg | Framed Ken Burns SVG slides, `slideshow-plan.json`, H.264/AAC MP4 | `internal/workflow/slideshow.go`, `internal/runtime/deps.go` |
| `internal/rasterizer` | Local CDP (`chromedp`) + stdin pipe to FFmpeg | Optional Chrome/Edge + FFmpeg | Headless frame PNGs → WebP / APNG / MP4 | `internal/rasterizer/rasterizer.go` |
| `internal/workflow/dtpack_export.go` | File archive (`.dtpack` ZIP) / REST `POST .../dt-export` | External Digital Twin consumer (`0.5.0-rc1`) | Sanitized DT-safe SVG + deterministic manifest + SHA-256 | `pkg/engine/scene/dt_compat.go`, `internal/workflow/dtpack_export.go` |

## 4. Infrastructure Topology (Separate from Application Architecture)

| Host | IP / Address | OS | Role in Engineering Workflow |
|---|---|---|---|
| **Blackgrape** | `192.168.100.47` | Debian Linux | Primary development, Go/WASM/Node testing, Gitea origin (`blackgrape.seaoffate.net`) |
| **Kiwiberry** | `192.168.100.40:8088` | Ubuntu Linux | Long-running Studio server (production-adjacent, holds live `studio_library.db` + Chrome + FFmpeg) |
| **Quince** | `192.168.100.75:11434` | Linux | Local LAN Ollama server (`qwen-coder-big:latest`) used passively by Kiwiberry AI Assistant |
| **Elderberry** | `192.168.100.77` | Linux | Independent AI client host running Antigrav (reaches Kiwiberry on LAN; no source repo) |
| **Hazelnut** | `192.168.111.20` | Windows 11 Pro | Physical Windows desktop installer, WinGet FFmpeg, Edge/Chrome, and native scripting test target |
