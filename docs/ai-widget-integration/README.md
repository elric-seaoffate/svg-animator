# SVG Animator Studio — External AI Widget Integration Package (`v1.0.0`)

**Audience:** External AI agents (Antigrav, Claude, OpenAI-compatible orchestrators, automated CI pipelines) using **SVG Animator Studio** as a self-describing visual component, animation, and widget design engine for web applications and Digital Twin dashboards.

**Zero Source-Code Inspection Needed:** Every capability, parameter schema, component definition, execution plan, dry-run impact report, artifact hash, and revision history is discoverable through SVG Animator Studio's public REST, CLI, and MCP interfaces.

## Package Contents

| File | Purpose |
|---|---|
| [widget-integration-spec.json](./widget-integration-spec.json) | Machine-readable versioned specification (`1.0.0`) of discovery endpoints, auth scopes, widget contract, and revision protocol |
| [01-SKILL-AND-SCHEMA-DISCOVERY.md](./01-SKILL-AND-SCHEMA-DISCOVERY.md) | Live discovery via REST, CLI, and MCP (`tools/list`, `resources/list`, `resources/read`) |
| [02-MACRO-AND-COMPONENT-SCHEMAS.md](./02-MACRO-AND-COMPONENT-SCHEMAS.md) | Master/child YAML & JSON authoring, parametric primitives, nested components, layout constraints, animation states, and shared libraries |
| [03-THEME-ASSETS-AND-MANIFESTS.md](./03-THEME-ASSETS-AND-MANIFESTS.md) | Shared theme tokens, original SVG icon assets, `output-manifest.json` widget contract, and Digital Twin `dt-telemetry-bindings-v1` |
| [04-WEB-GUI-AND-ACCESSIBILITY.md](./04-WEB-GUI-AND-ACCESSIBILITY.md) | Mounting generated SVG widgets into HTML/CSS/JS apps, live data binding without rebuilding the site, ARIA/keyboard/reduced-motion rules |
| [05-REVISION-AND-ERROR-RECOVERY.md](./05-REVISION-AND-ERROR-RECOVERY.md) | Dry-run impact analysis, approval gates, atomic batch updates, selective regeneration, crash recovery, compare/restore, and structured errors |

## 5-Minute Quick-Start Workflow

1. **Discover capabilities & skills:**
   - REST: `GET /api/workflow/v1/capabilities`, `GET /api/workflow/v1/skills`, `GET /api/workflow/v1/schemas`, `GET /api/workflow/v1/libraries`
   - MCP stdio (`svg-animator -workflow-mcp -workflow-root <dir>`): `initialize` → `tools/list` (19 tools) → `resources/list` → `resources/read` (`workflow://capabilities`, `workflow://skills`, `workflow://libraries`)
2. **Initialize a sandboxed project workspace:**
   - `POST /api/workflow/v1/projects` with `projectId`, `masterScript` (YAML/JSON), `childScripts` (`scripts/*.yaml`), and optional clean SVG icons in `assets`.
3. **Validate & plan dry-run impact (non-mutating):**
   - `GET /api/workflow/v1/projects/{id}/plan` → verify `validation.valid == true`
   - `POST /api/workflow/v1/projects/{id}/impact` (`{"scope":"full"}`) → inspect tasks to create/update/rerun, affected components, and superseded approvals.
4. **Execute with explicit approval:**
   - `POST /api/workflow/v1/projects/{id}/execute` (`{"scope":"full","approved":true}`)
   - Unapproved calls when `approvalRequired: true` are rejected with `HTTP 428 Precondition Required`.
5. **Retrieve `output-manifest.json` & artifacts:**
   - `GET /api/workflow/v1/projects/{id}/artifacts` (returns `outputs/output-manifest.json` with SHA-256 hashes, versions, and `widget` contract metadata)
   - `GET /api/workflow/v1/projects/{id}/artifacts/{relPath}` (or MCP `workflow_read_artifact`).
6. **Iterate safely on user feedback:**
   - Submit multi-file script edits atomically via `POST /api/workflow/v1/projects/{id}/scripts/batch` (rolls back completely with HTTP 422 on any schema error).
   - Run `POST /impact` → selectively regenerate ONLY the affected `subproject:`, `stage:`, `task:`, or `component:` scope via `POST /rerun` (`approved: true, supersedeApproved: true`).
   - Verify unaffected artifacts retain byte-identical SHA-256 hashes; compare/restore prior versions anytime via `/compare` and `/restore`.

## Security & Authentication Summary

- External REST requests require `Authorization: Bearer <token>` minted via Studio GUI or CLI (`svg-animator -workflow-token-create <label>`).
- Tokens are least-privilege scoped (`workflow:discover`, `workflow:validate`, `workflow:execute`, `workflow:artifacts:read`, `workflow:modify`, `workflow:restore`), stored as SHA-256 digests only (`0600`), and support TTL expiry (`ttlSeconds`), atomic rotation (`POST /api/workflow/v1/tokens/rotate`), and revocation (`DELETE /api/workflow/v1/tokens/{id}`).
- Arbitrary OS/shell/network commands are strictly forbidden (`[security/FORBIDDEN_SKILL]`); all paths are sandboxed with symlink and traversal rejection; untrusted component definitions are scanned against XSS/script injection and size ceilings; sliding-window API rate limits return `HTTP 429` with `Retry-After`.
