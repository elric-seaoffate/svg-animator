# 14 — Digital Twin (DT) Architecture, Compatibility Audit & Migration Matrix

## 1. Objective
Establish ground-truth compatibility between SVG Animator Studio Stage 22 and the existing Digital Twin (`nigel/digital-twin`) suite so DT remains 100% operational, participates in Stage 22 visual/AI workflows, and requires zero breaking rewrites.

## 2. Ground-Truth DT Discovery (Audited Read-Only via Local Gitea)
- **Repository:** `https://127.0.0.1:3000/nigel/digital-twin.git` (`elric-seaoffate/digital-twin`)
- **Verified Version & Baseline:** `VERSION = 0.5.0-rc1`, `main` HEAD `68a0e4a` (2026-11-22), Go `go.work` multi-module workspace (`pkg/calc`, `pkg/dtnet`, `pkg/dtpack`, `dt-collector`, `dt-bridgehead`, `dt-designer`, `dt-presenter`).
- **DT Governance Rule (`.agents/rules/dt-workflow.md`):** Strict local-commit guard and no unapproved remote pushes — therefore Stage 22 adopts a **zero-modification compatibility-first strategy** for `nigel/digital-twin` (adapter & exporter in `svg-animator`, verified live against a clean read-only clone of `nigel/digital-twin`!).
- **DT Component Roles & Interfaces:**
  - `dt-collector`: Stateless edge scraper programmed via `manifest.json`, exposing `/api/v1/schema`.
  - `dt-bridgehead`: Symmetric WSS/UDS binary frame multiplexer (`pkg/dtnet`).
  - `dt-designer`: Authoring studio (`internal/sceneexport/sceneexport.go`) mapping telemetry/semantic properties (`text`, `level`, `fill`, `stroke`, `opacity`, `width`, `height`, `visible`) to SVG DOM IDs and compiling `scene-manifest.yaml` (`dt-scene-v1`) + `.dtpack` (`dt-pack-v1`).
  - `dt-presenter`: Live browser renderer (`internal/web/svg_validate.go`, `adapter.js`) hydrating `.dtpack` scenes and mutating SVG attributes via Go/WASM.
- **Exact DT Safe-SVG & `.dtpack` Rules (`svg_validate.go` & `pkg/dtpack/dtpack.go`):**
  - SVG `<= 1 MiB`, valid UTF-8, no NUL bytes, no `DOCTYPE`/`ENTITY`/PIs, single `<svg viewBox="...">` root.
  - **Blocked elements:** `<script>` (including JSON manifests!), `<foreignObject>`, `<iframe>`, `<object>`, `<embed>`, `<audio>`, `<video>`, `<canvas>`, `<form>`, `<input>`, `<button>`, `<set>`, `<animate>`, `<animateMotion>`, `<animateTransform>`, `<animateColor>`, `<handler>`, `<listener>`.
  - **Blocked attributes & CSS:** Any `on*` event attribute; `href`/`src` with `http(s):`/`javascript:`/`data:` (only `#fragment` or registered packaged `assets/...` on `<image>`); CSS `url(`, `expression(`, `@import`, `javascript:`, `vbscript:`, `data:` inside `<style>` or `style="..."`; avoid `!important` on telemetry-bound properties.
  - **Allowed & Recommended:** Pure CSS `@keyframes` inside `<style>`, `@media (prefers-reduced-motion: reduce)` + `html[data-reduced-motion="true"]`, SVG presentation attributes (`fill="url(#id)"`, `clip-path="url(#id)"`), `<g id="<slug>-group" data-semantic-object="<slug>">`, unique IDs matching `^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`.
  - **`.dtpack` (`dt-pack-v1`, `schema_version: 1`):** Deterministic ZIP (`modTime = 1980-01-01T00:00:00Z`) with `dtpack.json`, `scene-manifest.yaml` (`dt-scene-v1`), `<scene>.svg`, and optional `assets/*.png|jpg|webp`, exact 1-to-1 SHA-256 & size entries in `dtpack.json` `files[]` (`<= 16 MiB` total, `<= 64` files, compression ratio `<= 50x`).

## 3. Compatibility & Migration Matrix

| Integration Point | Existing DT (`0.5.0-rc1` `68a0e4a`) | Existing SVG Animator (`v1.3.0`) | Proposed Stage 22 Behaviour | Compat Preserved? | DT Changes Needed | SVG Animator Changes Needed | Security / Risk |
|---|---|---|---|---|---|---|---|
| **Stage 16F Widget Package ZIP** | Consumes `widget-manifest.json` + isolated SVG + `svg-widget.js` | `pkg/engine/scene/dt_compat.go` (`ValidateWidgetPackageDTCompatibility`) | Exposed as `export.widget_package` skill; unchanged contract | **Yes (100%)** | None | Wrap existing builder as workflow skill (WS-4) | Low — existing 64-param & 4 MiB bounds preserved |
| **DT Scene SVG (`dt-scene-v1`)** | `svg_validate.go` rejects `<script>`, SMIL, `data:` `<image>`, CSS `url(` | Browser JS `buildFullSVG` emitted SMIL & `data:` SVG images | Pure-Go `Scene.CompileSVG(DTSafeMode: true)` + `ValidateDTSafeSceneSVG` + `export.dt_svg` inlining sanitized SVG icons, pure CSS `@keyframes`, reduced-motion rules, unique semantic IDs | **Yes (100%)** | None | Implement `DTSafeMode` in `svg_compile.go` & `ValidateDTSafeSceneSVG` in `dt_compat.go` (WS-2) | High security gain — eliminates XXE/XSS/SMIL conflicts |
| **DT Scene Package (`.dtpack`)** | `pkg/dtpack` + `dt-designer` `ImportPackage` (`dt-pack-v1` + `dt-scene-v1`) | Not previously exported by SVG Animator | `export.dtpack` skill & `/api/workflow/v1/projects/{id}/dt-export` generates deterministic `.dtpack` with `dtpack.json`, valid `scene-manifest.yaml`, and DT-safe SVG | **Yes (Additive)** | None | Implement `internal/workflow/dtpack_export.go` (WS-4) | Medium — exact SHA-256 & zip-slip bounds enforced |
| **DT AI / Macro Participation** | DT has no duplicate macro engine; DT Designer imports scenes | Stage 22-M1 read-only discovery API/CLI | DT or an orchestrator driving DT uses `/api/workflow/v1/*`, CLI, or MCP (`-workflow-mcp`) with scoped Bearer tokens to discover skills/components, submit scripts, rerun widgets, and pull `.dtpack` / DT-safe SVGs | **Yes (Additive)** | None required (optional client adapter via REST/CLI/MCP) | Scoped auth, sandboxed workspaces, MCP adapter, DT export endpoint (WS-5) | High — enforces SEC-01/SEC-07 privilege separation |
| **Existing `.sva` Projects** | N/A (owned by SVG Animator) | `.sva` v1.0.0 / schema `1.2.0` | Optional `Primitive`, `Slots`, `LayoutAnchors`, `InstanceOverrides` fields use `omitempty`; old `.sva` files load identically | **Yes (100%)** | None | Backward-compatible optional JSON fields (WS-2 & WS-3) | Low — verified by SVA regression suite |

## 4. Verification Requirements
1. Run `nigel/digital-twin`'s existing Go tests (`pkg/dtpack`, `dt-designer/internal/sceneexport`, `dt-presenter/internal/web`) on a clean read-only clone in `/tmp/dt-stage22-verify` to confirm baseline health.
2. Execute a real cross-repository Go integration test importing Stage 22's macro-generated `fantasy-sci-fi` `.dtpack` and `network.hex-status-gauge` SVGs directly through DT's real `dtpack.LoadFile`, `sceneexport.ImportPackage`, and `dt-presenter`'s `ValidateAndExtractSVGWithAssets`.

## 5. Post-Implementation Cross-Repo Verification Results (WS-6 & WS-7)
Executed `scripts/verify-stage22-dt-compat.sh` against a read-only clone of `nigel/digital-twin` (`0.5.0-rc1`, commit `68a0e4a`, zero edits or pushes to DT remotes):
- **DT Baseline Tests:** `digital-twin/pkg/dtpack`, `dt-designer/internal/sceneexport`, and `dt-presenter/internal/web` SVG validator — **ALL PASS**.
- **Real Defects Caught & Fixed by Cross-Repo Testing:**
  - `DEF-S22-003`: `dtpack.json` manifest `content_type` updated from `"application/yaml"` to DT's exact required `"application/x-yaml"`.
  - `DEF-S22-004`: `scene-manifest.yaml` updated to match `dt-designer/internal/sceneexport.Manifest` (`scene_id`, `revision: 1`, `generated_at`, nested `scene: { svg: ... }`).
- **Verified Cross-Repo Import Results (After Fixes):**
  - `dtpack.LoadFile` + `sceneexport.ImportPackage` on `scifi-netmon.dtpack`: **PASS** (`8352` bytes SVG, title `"Fantasy Sci-Fi Network Monitor"`).
  - `dt-presenter` `ValidateAndExtractSVGWithAssets`: **PASS** on all 5 tested Stage 22 SVGs (`scifi-netmon-dt.svg` 28 IDs, `hex-gauge-01.svg` 19 IDs, `hex-gauge-07.svg` 19 IDs, `router-status-widget.svg` 10 IDs, `menu-dashboard.svg` 10 IDs).
  - **Dual Export Strategy Confirmed:** Zero changes required in `nigel/digital-twin`; both Stage 16F widget packages (`export.widget_package`) and DT `0.5.0-rc1` packages (`export.dt_svg` + `export.dtpack`) are natively supported.
