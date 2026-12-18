# Remote AI Integration & Portable Agent Skill

- **Purpose:** Enables independent external AI agents (Antigrav, Claude Code, Gemini CLI) on remote machines (e.g. Elderberry) to discover Studio capabilities, download the matching portable `svg-animator` Agent Skill, invoke workflows/MCP, and receive rendered SVG/raster/video artifacts directly—without source-repo access or reverse-engineering `js/*.js`.
- **Status:** `IMPLEMENTED / TESTED` (`stage27-remote-ai-integration` `c01b3ff`; Kiwiberry upgrade & physical Elderberry run `BLOCKED` on owner approval / SSH access).
- **Ownership:** `internal/web/agent_api.go`, `internal/web/output_storage.go`, `skills/`, `cmd/sva-remote/`.
- **Entrypoints:** `internal/web/agent_api.go` (`registerAgentRoutes`), `skills/embed.go` (`BuildSkillBundle`), `cmd/sva-remote/main.go`.
- **Primary source files:** `internal/web/agent_api.go`, `internal/web/output_storage.go`, `internal/workflow/mcp.go` (`ParseMCPCallMetadata`, `HandleJSONRPCBytes`), `skills/embed.go`, `skills/skill_test.go`, `skills/svg-animator/SKILL.md`, `skills/svg-animator/manifest.json`, `cmd/sva-remote/main.go`.
- **Important types/interfaces:** `web.OutputStorageConfig`, `web.AccessPolicyConfig`, `web.OutputStorageManager`, `skills.SkillBundle`, `skills.SkillManifest`.
- **Inputs:** HTTP requests to `/api/agent/v1/*`, `config.json` (`output_storage`, `access_policy`), Bearer token for MCP/workflow exports.
- **Outputs:** Discovery JSON, OpenAPI 3.1 JSON, deterministic `svg-animator` skill ZIP, streamed/temp/named-destination rendered artifacts with `X-Artifact-SHA256`, JSON-RPC 2.0 MCP responses.
- **State/persistence:** In-memory temp artifact index backed by bounded `output_storage.temp_dir`; isolated `scratch_dir`; admin-configured `named_destinations`.
- **Dependencies:** `pkg/engine/scene`, `pkg/engine/sva`, `internal/workflow`, `internal/rasterizer`, `skills`.
- **Called by:** External AI agents via `cmd/sva-remote` or plain HTTP (`curl`/fetch).
- **Calls:** `pkg/engine/scene/svg_compile.go` (`CompileSVG`), `internal/db`, `internal/workflow/mcp.go`, `internal/rasterizer`.
- **Failure modes:** `401`/`403` on missing/insufficient Bearer scope for MCP, workflow artifacts, or `delivery: "destination"`, `507 TEMP_STORAGE_FULL` (zero disk fallback), `410 Gone` on expired temp ID, `400 INVALID_DESTINATION`/`UNSAFE_PATH` (including format/extension mismatch on destination writes), legacy `404` on pre-Stage 27 servers (handled gracefully by `sva-remote discover`).
- **Security boundaries:** Discovery is read-only and never exposes internal host paths or `docs/ai-recovery/`; downloading skill ZIP never executes code; Stage 29 enforces `access_policy` (`authenticated` default on non-loopback), per-tool & per-resource HTTP MCP scopes (`workflow_restore_version` → `workflow:restore`; `resources/read` → `workflow:artifact`, 2 MiB cap, `workflow.db*` blocked), `delivery: "destination"` Bearer `workflow:artifact` + extension match, and `sva-remote` same-origin enforcement + ZIP-slip/bomb extraction caps + atomic `.part`+`rename` writes.
- **Tests:** `go test -v ./skills/... ./internal/web -run TestStage27`, `go test -race ./internal/web/...`, cross-compiled `sva-remote` isolated Tests A–G.
- **Known limitations:** Custom Go applets extension point (`/api/agent/v1/applets`) is reserved (`supported: false`), not implemented; physical Elderberry host run awaits Kiwiberry upgrade + Elderberry access.
- **Change impact:** Permanent gate (`AGENTS.md` §21): any externally exposed API, workflow skill, or MCP tool change MUST update `skills/svg-animator/` and pass `go test ./skills/... ./internal/web/...`.
- **Related documents:** [../interfaces/rest-api.md](../interfaces/rest-api.md), [../interfaces/mcp-and-agent-skill.md](../interfaces/mcp-and-agent-skill.md), [../procedures/remote-ai-and-kiwiberry-rollout.md](../procedures/remote-ai-and-kiwiberry-rollout.md).
