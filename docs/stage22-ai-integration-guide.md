# SVG Animator Studio — Stage 22 External AI Integration Guide (Antigrav, Claude & Compatible Agents)

**Engine Macro Language:** `sva-macro` (`schemaVersion: "1.0.0"`)  
**Authoritative Architecture:** `Go Engine → WASM Bridge / HTTP REST / Batch CLI / MCP Stdio → Browser SVG / Digital Twin`

---

## 1. Quick Discovery Commands (Zero-Assumption Onboarding)

External AI agents discover every supported skill, parameter constraint, JSON Schema, and runtime export capability directly from the binary or local HTTP API:

```bash
# CLI Discovery (offline, zero network calls)
svg-animator -workflow-discover capabilities
svg-animator -workflow-discover schemas
svg-animator -workflow-discover skills
svg-animator -workflow-discover examples
svg-animator -workflow-discover primitive.create
```

```bash
# HTTP REST Discovery (local Studio server)
curl -s http://127.0.0.1:8088/api/workflow/v1/capabilities
curl -s http://127.0.0.1:8088/api/workflow/v1/schemas
curl -s http://127.0.0.1:8088/api/workflow/v1/skills
curl -s http://127.0.0.1:8088/api/workflow/v1/examples
```

---

## 2. Scoped Bearer Token Authentication & Workspace Sandbox

External HTTP callers **must** authenticate with a least-privilege Bearer token. Plaintext tokens are displayed **once** at creation and persisted only as SHA-256 digests in `<configDir>/workflow_tokens.json` (`0600`). Workspaces are strictly sandboxed under `<dataDir>/workflows/` with path traversal and symlink rejection (`os.Lstat`).

### Supported Permission Scopes
- `workflow:discover` — list projects, components, effective skills, and run status
- `workflow:validate` — validate scripts and compute dry-run execution plans
- `workflow:execute` — run workflows, selective reruns, pause/resume/cancel, DT `.dtpack` export
- `workflow:artifacts:read` — read `output-manifest.json`, version history, comparisons, and generated artifacts
- `workflow:modify` — initialize workspaces and write master/child scripts or clean SVG assets
- `workflow:restore` — restore preserved historical task versions

### Minting a Scoped Token (CLI or Studio GUI → ⚙️ Workflows → AI API & MCP)
```bash
svg-animator -workflow-token-create "antigrav-agent" \
  -workflow-scopes "workflow:discover,workflow:validate,workflow:execute,workflow:artifacts:read,workflow:modify,workflow:restore"
```

---

## 3. MCP Stdio Server Configuration (Antigrav / Claude Desktop / Claude Code)

SVG Animator Studio ships a native JSON-RPC 2.0 MCP stdio adapter (`-workflow-mcp`) exposing **12 sandboxed tools** routed directly through the Go engine:

`workflow_discover_capabilities`, `workflow_list_skills`, `workflow_get_schemas`, `workflow_list_projects`, `workflow_init_project`, `workflow_validate_project`, `workflow_plan_project`, `workflow_execute_project`, `workflow_get_history`, `workflow_rerun_target`, `workflow_compare_versions`, `workflow_restore_version`.

### Example MCP Client Configuration (`mcp_config.json`)
```json
{
  "mcpServers": {
    "svg-animator-studio": {
      "command": "/path/to/svg-animator",
      "args": [
        "-workflow-mcp",
        "-workflow-root",
        "/path/to/svg-animator-data/workflows"
      ]
    }
  }
}
```

---

## 4. Four-Level Parametric Component Authoring & Dynamic Skills

1. **Level 1 — Primitive (`primitive.create`, `primitive.boolean`):** Regular/irregular polygons (`3..64` sides), stars, arcs, sectors, rings, annular sectors, sci-fi chamfered/notched panels, Bézier/SVG paths, 2D projected polyhedra (`dodecahedron-2d`, `icosahedron-2d`, `cube-isometric-2d`, `octahedron-2d`), and deterministic 2D Boolean ops (`union`, `difference`, `intersection`, `exclusion`).
2. **Level 2 — Assembly (`assembly.create`):** Groups named child slots with layout anchors.
3. **Level 3 — Component Definition (`component.define`):** Promotes an assembly to a SemVer-versioned, SHA-256 hashed reusable component persisted under `components/<qualifiedName>@<version>.json` and automatically published into the workspace Skill Catalogue as **`component.use:<qualifiedName>`**.
4. **Level 4 — Component Instance (`component.instantiate` or `component.use:<qualifiedName>`):** Instantiates independent copies with typed parameter overrides while preserving override isolation across master upgrades (`v1.0.0 → v1.1.0`).

---

## 5. Batch CLI & Selective Regeneration Workflow

```bash
# Validate a workspace
svg-animator -workflow-validate examples/stage22-fantasy-scifi-netmon

# Full approved run
svg-animator -workflow-run /path/to/workspace -workflow-approve

# Selective rerun of a single component instance (preserves v1, marks downstream stale)
svg-animator -workflow-rerun /path/to/workspace \
  -workflow-target "task:hex-gauges/fleet-grid/hex-gauge-07" \
  -workflow-approve -workflow-supersede \
  -workflow-overrides '{"overrides":{"utilization":97,"statusState":"critical","ringColor":"#ef4444"}}'

# Component-family upgrade regeneration (regenerates all 20 hex-gauge instances only)
svg-animator -workflow-rerun /path/to/workspace \
  -workflow-target "component:network.hex-status-gauge" \
  -workflow-approve -workflow-supersede

# Inspect history, compare v1 vs v2, and safely restore v1
svg-animator -workflow-history /path/to/workspace -workflow-target "hex-gauges/fleet-grid/hex-gauge-07"
svg-animator -workflow-root /path/to/workspace -workflow-compare "hex-gauges/fleet-grid/hex-gauge-07:1:2"
svg-animator -workflow-root /path/to/workspace -workflow-restore "hex-gauges/fleet-grid/hex-gauge-07:1"
```

---

## 6. Digital Twin (`0.5.0-rc1`) Dual-Compatible Export

- `export.dt_svg` compiles pure declarative CSS-animated SVGs passing `ValidateDTSafeSceneSVG` (no `<script>`, no SMIL `<animate*>`, no `<foreignObject>`, no CSS `url(`, `@media (prefers-reduced-motion: reduce)` + `html[data-reduced-motion="true"]`, unique DOM IDs, `<= 1 MiB`).
- `export.dtpack` builds deterministic `dt-pack-v1` archives (`dtpack.json` + `scene-manifest.yaml` `dt-scene-v1` + `<scene>.svg`) verifiable directly by `nigel/digital-twin` (`pkg/dtpack`, `dt-designer`, `dt-presenter`).
- `export.widget_package` preserves full Stage 16F external-controller widget packaging.
