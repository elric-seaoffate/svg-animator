# Stage 22 — Self-Describing Scriptable Visual Skills, Macro Language & Hierarchical Workflows

**Status:** **Stage 22-M1 Implemented & Verified — Awaiting Owner Review before Stage 22-M2**  
**Development Branch:** `stage22-scriptable-skills`  
**Macro-Language Contract:** `sva-macro` (`schemaVersion: "1.0.0"`, JSON Schema Draft 2020-12 + YAML/JSON authoring)  
**Authoritative Architecture:** `Go Engine (pkg/engine/workflow/) → WASM / Local API & CLI → Thin JS Adapter`  
**Preserved Baselines:** `main` (`7784440`), Stage 20-M3 Windows installer (`release/v1.3.0/`), Stage 21 (`stage21-ai-authoring` / `stage21-m4-endurance`), and Kiwiberry production (`192.168.100.40:8088`) remain untouched.

---

## 1. Mission & Self-Describing Engine Principle

SVG Animator Studio acts as a **self-describing visual automation engine** driven interactively by Studio users and programmatically by external AI agents (Antigrav, Claude, and compatible systems).

- SVG Animator Studio is **not** a general-purpose autonomous software developer; an external AI designs the broader application or presentation and delegates fine-grained visual asset generation, animation, validation, and export to SVG Animator Studio.
- External AIs **never need to guess syntax** or inspect Go source code: the authoritative **JSON Schema**, **18-skill catalogue**, **parameter ranges/enums**, **required capabilities**, **permission scopes**, and **validated working examples** are generated directly from the live Go skill registry (`pkg/engine/workflow/catalogue.go` and `jsonschema.go`).
- Arbitrary OS commands, shell invocations, unapproved network access, path traversal, embedded `<script>` content, and workspace-stored credentials are rejected by schema validation.

---

## 2. Project Workspace Structure

A Stage 22 hierarchical workflow workspace is a self-contained directory containing zero credentials:

```text
<workspace-root>/
├── master.yaml                 # Master project script (YAML or JSON, schemaVersion: "1.0.0")
├── scripts/                    # Reusable child scripts referenced by stages
│   ├── main-menu.yaml
│   └── widgets.yaml
├── theme/                      # Shared theme definitions and immutable snapshots
│   └── fantasy-sci-fi.yaml
├── assets/                     # Named, versioned input SVG icons (originals preserved, SHA-256 verified)
│   ├── router.svg
│   ├── server.svg
│   ├── switch.svg
│   ├── firewall.svg
│   ├── warning.svg
│   └── dashboard.svg
├── outputs/                    # Versioned, immutable task artifacts (never overwritten)
│   └── <subproject>/<stage>/<task>/v<N>/<artifact>
├── history/                    # Immutable script content snapshots (by SHA-256) & manifests
└── workflow.db                 # Local SQLite persistence (restart-safe execution & version records)
```

---

## 3. Versioned Macro Language (`sva-macro` v1.0.0)

JSON Schema (Draft 2020-12) is the authoritative machine-readable contract (`GET /api/workflow/v1/schemas` or `svg-animator -workflow-discover schemas`). YAML and JSON both validate against the exact same Go contract.

### Key Constructs
- **Master Script (`MasterScript`):** `schemaVersion` (`"1.0.0"`), `project` (`id`, `name`, `version`, `description`, `author`), `theme` (`ThemeConfig`), `assets` (`[]AssetRef` with optional `sha256` & `licenseNote`), `defaults`, `failurePolicy` (`stop` | `continue` | `skip_dependents`), `approvalRequired`, and `subprojects`.
- **Subprojects & Stages (`SubprojectSpec`, `StageSpec`):** Hierarchical grouping with `themeOverride`, `dependsOn` (subproject, stage, or task dependencies), allowlisted `when` conditions, `scriptRef` imports, `paramOverrides`, and inline `tasks`.
- **Fine-Grained Tasks (`TaskSpec`):** `id`, `name`, `skill` (from the live Go `SkillCatalogue`), `dependsOn`, allowlisted `when` (`ConditionSpec`), `params` (supporting `${theme.palette.<key>}`, `${theme.backgrounds.<key>}`, and `${asset.<id>}` interpolation), `assetRefs`, `outputPath`, `validations` (`non_empty`, `valid_svg`, `bounds_check`, `contrast_min`, `object_count_min`, `file_exists`, `sha256_recorded`), `failurePolicy`, and `approvalRequired`.
- **Allowlisted Conditional Execution (`ConditionSpec`):**
  - Strictly declarative `field` namespaces: `theme.*`, `params.*`, `capability.*`
  - Strictly allowlisted `operator` set: `equals`, `not_equals`, `in`, `not_in`, `exists`, `truthy`, `gt`, `gte`, `lt`, `lte`
  - Zero `eval` or arbitrary expression execution.

---

## 4. Authoritative Go Skill Catalogue (18 Registered Visual Skills)

Generated from a single shared definition in `pkg/engine/workflow/catalogue.go` (synchronisation enforced by `TestSkillCatalogueAndExamplesSynchronized`):

| Skill ID | Version | Category | Required Capabilities | Summary |
|---|---|---|---|---|
| `asset.place_svg` | `1.0.0` | `assets` | — | Place a declared workspace SVG icon onto the canvas with recorded SHA-256 provenance |
| `camera.configure` | `1.0.0` | `camera_and_optics` | — | Configure Stage 18 Camera Rig motion (`static`, `ken-burns`, `perspective-tilt`, `handheld-drift`, `pan`) |
| `canvas.configure` | `1.0.0` | `canvas` | — | Configure Studio canvas dimensions (`20..3840`), background colour, transparency, and duration |
| `export.html` | `1.0.0` | `exports` | — | Export standalone animated HTML or interactive presentation HTML |
| `export.media` | `1.0.0` | `exports` | `ffmpeg`, `headless_browser` | Render MP4, Animated WebP, or APNG (respects Stage 20-M3 optional dependency gating) |
| `export.svg` | `1.0.0` | `exports` | — | Export standalone animated SVG or collision-free Stage 16C/16F isolated widget SVG |
| `flow.create` | `1.0.0` | `animations` | — | Create animated data flow connectors between nodes or percentage coordinates |
| `glow.create` | `1.0.0` | `effects` | — | Create animated hotspot glow / status beacon |
| `group.create` | `1.0.0` | `groups` | — | Create persistent named object group with opacity and multiplicative speed |
| `lite.create` | `1.0.0` | `low_load_effects` | — | Create filter-free Low-Load Effect (`perimeter-tracer`, `pulse`, `flash`, `flow-lite`, `radar-lite`, `gauge-lite`, `oscilloscope-lite`, `text-lite`) |
| `node.create` | `1.0.0` | `nodes` | — | Create editable SVG shape node from Studio Shape Registry |
| `node.update` | `1.0.0` | `nodes` | — | Modify properties, styling, position, or animation of an existing node |
| `optics.configure` | `1.0.0` | `camera_and_optics` | — | Configure Stage 18 Optical Effects (`vignette`, `filmGrain`, `chromaticAberration`) |
| `presentation.configure` | `1.0.0` | `presentation` | — | Configure Stage 19 multi-slide animated presentation deck |
| `presentation.slide.add` | `1.0.0` | `presentation` | — | Append an editable slide with transition, hold timing, and Camera Rig target |
| `project.save_sva` | `1.0.0` | `persistence` | — | Package and validate native `.sva` Studio project archive |
| `ripple.create` | `1.0.0` | `effects` | — | Create expanding shockwave/liquid ripple effect |
| `timeline.configure` | `1.0.0` | `timeline` | — | Configure deterministic timeline duration, FPS, and loop mode |

---

## 5. Structured External-AI Error Contract

Validation returns machine-actionable `ValidationError` objects rather than unstructured log text:

```json
{
  "scriptPath": "scripts/widgets.yaml",
  "subprojectId": "component-widgets",
  "stageId": "status-cards",
  "taskId": "router-canvas",
  "skillId": "canvas.configure",
  "field": "params.width",
  "parameter": "width",
  "category": "parameter",
  "code": "OUT_OF_RANGE",
  "message": "parameter \"width\" value 5 is below minimum 20",
  "expected": "number range[20..3840]",
  "suggestion": "Set \"width\" >= 20."
}
```

---

## 6. Stage 22-M1 Read-Only Discovery & Validation Interfaces (HTTP & CLI)

### Local Loopback HTTP Endpoints
- `GET /api/workflow/v1/capabilities` — Engine version, macro-language version (`1.0.0`), authoring formats, runtime media capabilities (`ffmpeg`, `headless_browser`), permission scopes, and MCP adapter status (`planned_stage22_m3` — never claimed before M3 implementation).
- `GET /api/workflow/v1/schemas` (`?kind=master|child`) — Authoritative Draft 2020-12 JSON Schemas.
- `GET /api/workflow/v1/skills` (`?category=`) — Complete 18-skill catalogue with parameter schemas and examples.
- `GET /api/workflow/v1/skills/{skillId}` — Single skill definition, ranges, enums, required capabilities, and working examples.
- `GET /api/workflow/v1/examples` — Complete validated starter workflow (`fantasy-sci-fi` master + child scripts).
- `POST /api/workflow/v1/validate` — Read-only validation and deterministic topological dry-run execution plan preview (`HTTP 200` when valid, `HTTP 422` with structured `ValidationError[]` when invalid).

### CLI Discovery & Validation Commands (Antigrav / Claude Quickstart)
```bash
# 1. Discover engine capabilities & runtime dependencies
svg-animator -workflow-discover capabilities

# 2. Retrieve authoritative Master & Child JSON Schemas
svg-animator -workflow-discover schemas

# 3. Retrieve complete 18-skill catalogue (or inspect a single skill)
svg-animator -workflow-discover skills
svg-animator -workflow-discover lite.create

# 4. Retrieve working fantasy-sci-fi starter master + child YAML examples
svg-animator -workflow-discover examples

# 5. Validate a project workspace directory or standalone master.yaml (read-only dry-run)
svg-animator -workflow-validate ./my-scifi-workspace
```

---

## 7. Versioned Persistence, Approved-Artifact Protection & Downstream Stale Tracking

Implemented in `internal/workflow/store.go` and `internal/workflow/workspace.go` (`workflow.db` SQLite + `outputs/` + `history/`):
- Records `macroSchemaVersion`, `skill`, `skillVersion`, `scriptVersion`, `scriptSha256` (with immutable snapshot in `history/`), `resolvedParams`, `themeVersion`, `assetVersions` (`version@sha256`), `inputArtifactHashes`, `engineVersion`, timestamps, `outputs` (`path`, `sha256`, `sizeBytes`), `validationOutcomes`, `approved`, `active`, and `stale` flags.
- Physical outputs are written exclusively to `outputs/<subproject>/<stage>/<task>/v<N>/...` and refuse to overwrite existing versioned files.
- Active `Approved: true` task versions cannot be silently replaced without explicit supersede authorisation, and historical versions remain restorable via `SetActiveVersion` across process restarts.
- `ExecutionGraph.DownstreamTasks(taskKey)` + `Store.MarkDownstreamStale(...)` identify and flag only transitive dependent tasks while leaving unrelated subprojects/widgets untouched.

---

## 8. Stage 22 Milestone Roadmap

| Milestone | Scope | Status |
|---|---|---|
| **Stage 22-M1** | Versioned macro-language specification & JSON Schema, 18-skill machine-readable catalogue, hierarchical project/stage/task model, structured AI error contract, SQLite + workspace version persistence, read-only HTTP/CLI discovery & dry-run validation, and unit/regression tests. | **Complete — Awaiting Owner Review** |
| **Stage 22-M2** | Concrete Go skill execution wrappers + deterministic sequential macro executor with pause/resume/cancel and post-task validation checks. | Planned (after M1 review) |
| **Stage 22-M3** | Authenticated external AI execution REST API, batch execution CLI, Studio GUI Project Workflow panel, and tested MCP adapter. | Planned |
| **Stage 22-M4** | Selective task/stage/subproject reruns, parameter/script revision preview, version diffing, restore previous version, and stale downstream regeneration. | Planned |
| **Stage 22-M5** | Full `fantasy-sci-fi` Science-Fiction Network Monitor GUI workflow execution, Router Status Widget refinement demonstration, Linux & Hazelnut Windows 11 verification, and complete Antigrav/Claude integration package. | Planned |
