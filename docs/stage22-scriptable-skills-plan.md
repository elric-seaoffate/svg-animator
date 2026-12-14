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

## 8. Four-Level Parametric Primitive & Reusable Component Architecture

To enable external AI agents (Antigrav, Claude, etc.) to construct arbitrary composite widgets from foundational geometry, register them as versioned reusable components, and instantiate or revise them via macros without duplicating the existing Go engine, Stage 22 adopts a strict four-level model inside `pkg/engine/geometry/` and `pkg/engine/scene/`:

`Primitive  ──►  Assembly  ──►  Component Definition  ──►  Component Instance`

1. **Level 1 — Parametric Primitives:** Validated 2D geometric building blocks (rectangles, rounded rectangles, circles, ellipses, lines, regular & irregular polygons with configurable `sides`, stars, arcs/rings/sectors, chamfered/notched sci-fi panels, quadratic/cubic Bézier & SVG paths, connector arrowheads, text, and clearly defined 2D projected faces) with deterministic bounds, anchors, fills, strokes, transforms, and animation target IDs.
2. **Level 2 — Assemblies:** Multi-primitive compositions with stable named child slots (`slotId`), nested child assemblies/components, relative layout anchors/constraints, layer ordering, declarative `<clipPath>`/`<mask>` or 2D polygon Boolean composition (`union`, `difference`, `intersection`, `exclusion`), and attached Low-Load animations (`gauge-lite`, `text-lite`, polygonal `perimeter-tracer`, `pulse`, `glow`).
3. **Level 3 — Component Definitions:** Versioned (`MAJOR.MINOR.PATCH`), content-hashed (`SHA-256`) `CompositeDef` templates exposing typed, range/enum-constrained parameters bound to internal primitive geometry (e.g. polygon `sides`, dimensions), styles (`mainColor`, `accentColor`), data (`gaugeValue`, `labelText`), and animation controls (`tracerDuration`, `glowEnabled`, `animationEnabled`), dynamically published as **project-scoped discoverable skills** in the Stage 22 Skill Catalogue (zero arbitrary code in parameter bindings).
4. **Level 4 — Component Instances:** Placed concrete instances retaining `ComponentID`, `ComponentVersion`, `InstanceID`, `VersionPolicy`, and an explicit per-instance `Overrides` map so master-component revisions (e.g. adding a decorative element) cleanly upgrade compatible instances while preserving every instance's custom overrides, and single-instance revisions never touch unrelated instances.

---

## 9. Evidence-Based Codebase Audit & Gap Analysis

Audited against current repository HEAD (`pkg/engine/geometry/`, `pkg/engine/scene/`, `internal/db/`, `internal/web/`):

| Subsystem | Already Implemented in Go Engine (Reuse Directly) | Missing Capabilities Required for Stage 22 (Prioritised) |
|---|---|---|
| **Parametric Geometry (`pkg/engine/geometry/shapes.go`, `flowpath.go`)** | 13 fixed `BuiltinShapes` (`rounded`, `rect`, `pill`, `diamond`, `hexagon`, `parallelogram`, `cylinder`, `cloud`, `circle`, `callout`, `textbox`, `axes`, `actor`) emitting deterministic `ShapeElement[]`, `ShapeBounds`, `ShapeAnchors`, and `TextPlacement`; quadratic Bézier & polyline `Flow` routing. | **P1:** Parametric primitive generator supporting arbitrary `sides` (`3..24`), `innerRadius` (stars/rings), `startAngle`/`endAngle` (arcs/sectors), `chamfer`/`notch` corner treatments (angled sci-fi panels), validated custom SVG/Bézier paths, arrowheads, and 2D projected isometric/extruded faces. |
| **Compound Shapes & Clipping (`pkg/engine/scene/image.go`, `transform.go`)** | Non-destructive object-local crop/clip workspace for `ImageObject`. | **P2:** Deterministic Go/WASM 2D polygon Boolean operations (`union`, `difference`, `intersection`, `exclusion`) on vertex paths + declarative primitive `<clipPath>`/`<mask>` bindings. |
| **Low-Load Tracers & Indicators (`pkg/engine/scene/lite_effect.go`)** | All 8 Low-Load Effects (`gauge-lite` 5 styles, `text-lite` T1–T4, `perimeter-tracer`, `pulse`, `flash`, `flow-lite`, `radar-lite`, `oscilloscope-lite`). | **P1:** Extend `perimeter-tracer` to trace parametric `N`-sided polygons and custom primitive paths (required by `network.hex-status-gauge`). |
| **Assemblies & Groups (`pkg/engine/scene/group.go`, `layer.go`)** | Persistent `Group` wrappers (`ParentGroupID` nesting, `Opacity`, `Visible`, multiplicative `Speed`, `Play`, `GroupPropertyMapping` fan-out) and unified `Layer` z-ordering. | **P1:** Stable named child-slot identifiers (`slotId`) within assemblies + relative layout anchors so resizing an instance scales/repositions children predictably. |
| **Component Definitions & Instances (`pkg/engine/scene/component.go`, `composite.go`, `internal/db/sqlite.go`)** | `CompositeDef` (`ComponentID`, SemVer `Version`, `ContentHash`, `Dependencies`, `DetectComponentCycle`), `CreateComponentFromSelection`, `InstantiateComponent` (with `InstanceID` & `scaleX`/`scaleY`), `CheckComponentUpgradeCompatibility`, `ApplyComponentUpdateToInstance` (preserving center, name, `InstanceID`, and parameter defaults), and SQLite `components` + `component_revisions` tables. | **P1:** Bindings from component parameters to parametric geometry (`sides`, `width`, `height`) and conditional sub-effects (`glowEnabled`, `animationEnabled`); explicit per-instance `Overrides` map on `Group`; **dynamic projection of saved project components into the Stage 22 Skill Catalogue** (`/api/workflow/v1/skills` & component schema discovery). |

---

## 10. Updated Stage 22 Milestone Sequence & Mandatory Demonstrations

| Milestone | Scope | Status |
|---|---|---|
| **Stage 22-M1** | Versioned macro-language specification & JSON Schema (`sva-macro` `1.0.0`), 18-skill machine-readable catalogue, hierarchical project/stage/task model, structured AI error contract, SQLite + workspace version persistence, read-only HTTP/CLI discovery & dry-run validation, and evidence-based Primitive/Component gap analysis. | **Complete — Awaiting Owner Review** |
| **Stage 22-M2A** | **Parametric Primitive, Polygonal Tracer & Compound Shape Foundation:** Extend `pkg/engine/geometry/` and `pkg/engine/scene/` with parametric polygons (`sides`), stars, arcs/rings/sectors, chamfered/notched sci-fi panels, Bézier/SVG paths, polygonal `perimeter-tracer`, deterministic 2D polygon Boolean/clipping ops, and Go/WASM parity tests. | Planned (next after M1 review) |
| **Stage 22-M2B** | **Four-Level Assembly/Component Builder & Deterministic Macro Executor:** Stable assembly child slots & anchors, geometry/animation component parameter bindings, explicit instance `Overrides` map, dynamic project-scoped component skill catalogue exposure, and deterministic sequential macro executor with pause/resume/cancel and validation checks. | Planned |
| **Stage 22-M3** | **External AI Execution API, Batch CLI, Studio Workflow GUI & MCP Adapter:** Authenticated local REST execution endpoints, batch CLI, Studio GUI Project Workflow tree/inspector, and tested MCP adapter. | Planned |
| **Stage 22-M4** | **Selective Reruns, Master-Component Revision Propagation & Version Restoration:** Task/stage/subproject selective reruns, component `v1 → v2` upgrade propagation with instance override preservation, version comparison, restore previous version, and stale downstream tracking. | Planned |
| **Stage 22-M5** | **End-to-End Demonstrations & Cross-Platform Endurance Verification:** (1) Full `fantasy-sci-fi` **Science-Fiction Network Monitor GUI** workflow + reusable component library (`angled-panel`, `nav-button`, `router-status-card`, `server-status-card`, `circular-gauge`, `alert-indicator`, `network-connector`) & Router Widget refinement; (2) **`network.hex-status-gauge`** macro-authored component instantiated across **20+ independent instances**, master-component decorative update preserving all 20 overrides, and single-instance selective rerun verified on Linux and Hazelnut Windows 11 with real SVG artifacts and visual previews. | Planned |

---

## 11. Stage 22 Full Programme Implementation & Verification Summary (WS-1 through WS-7 Complete)

All Stage 22 workstreams (M1 + WS-1 through WS-7) have been implemented and verified on branch `stage22-scriptable-skills`:
- **Parametric Primitives & 2D Booleans:** 18 primitive kinds (including 4 explicit 2D projected polyhedra), 2D polygon Booleans (`union`/`difference`/`intersection`/`exclusion`), polygonal `perimeter-tracer`, pure-Go `Scene.CompileSVG`, and `ValidateDTSafeSceneSVG`.
- **Four-Level Parametric Component Builder:** `Primitive → Assembly → Component Definition → Component Instance` with typed parameter bindings, instance override isolation, `v1.0.0 → v1.1.0` upgrade preservation, and dynamic `component.use:<qualifiedName>` skill catalogue publication.
- **Macro Engine, Auth, CLI, MCP & Studio GUI:** 26 built-in skills + dynamic component skills, deterministic sequential executor, selective reruns (`task:`, `stage:`, `subproject:`, `component:`), immutable versioned artifacts, scoped Bearer token manager (`0600`, SHA-256 only), symlink-safe workspace sandbox, full `/api/workflow/v1/*`, batch CLI, 12-tool JSON-RPC 2.0 MCP stdio server (`-workflow-mcp`), and Studio Workflow GUI (`js/workflow-studio.js`).
- **End-to-End, Digital Twin `0.5.0-rc1`, Endurance & Windows 11 Verification:** 20/20 external API/CLI/MCP E2E checks PASS; real cross-repo `nigel/digital-twin` (`68a0e4a`) `dtpack.LoadFile`, `sceneexport.ImportPackage`, and `dt-presenter` `ValidateAndExtractSVGWithAssets` ALL PASS; Endurance (10 runs, 200 instances, 60 reruns, 100 SQLite reopens, 20 restores) PASS (`16.95s`); 110/110 Node/WASM + 300/300 Stage 21 regressions PASS; Hazelnut Windows 11 Pro E2E + Chrome PNG visual inspection PASS (`LEFTOVER_PROCESSES=0`).
- **Status:** Complete on `stage22-scriptable-skills` — **Awaiting Consolidated Owner Acceptance** prior to `main` merge or release tagging.
