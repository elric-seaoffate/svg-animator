# 15 — Stage 22 Genuine External-AI Acceptance Exercise (Blind Antigrav Master AI Client)

**Date:** 2026-12-09  
**Branch:** `stage22-scriptable-skills`  
**External AI Client:** Isolated Antigrav subagent (`8c4a9cef-8adf-4e1e-98ff-32ceaa9bf72f`) using authorised Antigrav model capabilities (zero commercial external API keys)  
**Target Interfaces (Zero Internal Go Bypass):**
- Live HTTP REST server: `http://127.0.0.1:18088/api/workflow/v1/*` (authenticated via scoped Bearer token minted with `-workflow-token-create`, stored as SHA-256 only, zero plaintext leaks)
- Live MCP JSON-RPC 2.0 Stdio Server: `svg-animator -workflow-mcp -workflow-root <sandbox>/workflows`
- Hard isolation enforced: zero reads of `pkg/`, `internal/`, `cmd/`, `docs/`, `examples/`, or `scripts/`; zero direct `go` invocations.

---

## 1. Independent Black-Box Discovery
The blind Antigrav client independently discovered the entire Stage 22 authoring contract via:
- `GET /api/workflow/v1/capabilities` → `sva-macro` v1.0.0, `skillCount: 26`, `mcpAdapter: { available: true, toolCount: 12, transport: "stdio-jsonrpc-2.0" }`, 6 permission scopes.
- `GET /api/workflow/v1/schemas` → JSON Schema Draft 2020-12 definitions for `master` and `child` scripts.
- `GET /api/workflow/v1/skills` & `/skills/{id}` & `/examples` → all 26 skills, parameter constraints, theme token interpolation (`${theme.palette.*}`), and starter example.
- Live MCP `initialize`, `notifications/initialized`, `tools/list` → all 12 sandboxed MCP workflow tools.

---

## 2. Real External-AI Discovery Friction Caught & Fixed (`DEF-S22-008`, `DEF-S22-009`)
The genuine blind exercise uncovered two real external-AI onboarding frictions (logged transparently in `friction.log`), both fixed and regression-tested:
1. **`DEF-S22-008` — Undocumented `ComponentParamDef` Sub-Schema & Lenient Unmarshaling:**
   - `/api/workflow/v1/skills/component.define` previously omitted the inner field schema (`bindings: [{slot, property}]`, `options: [...]`), and `executor.go` silently ignored unknown keys (`slot`/`property`/`enum`) instead of failing fast.
   - **Fix:** Expanded `component.define` parameter description and example in `pkg/engine/workflow/catalogue.go` to document all `ComponentParamDef` keys and binding properties, and switched `component.define` in `internal/workflow/executor.go` to strict `json.Decoder.DisallowUnknownFields()` returning actionable `INVALID_PARAM_DEF` errors (`TestComponentDefine_RejectsUnknownParamDefFields` PASS).
2. **`DEF-S22-009` — Unpublished REST Request Envelopes:**
   - `/api/workflow/v1/capabilities` listed endpoint paths without documenting JSON request body shapes for `/projects` and `/projects/{id}/scripts`.
   - **Fix:** Published explicit `restRequestSchemas` directly in `GET /api/workflow/v1/capabilities` (`internal/web/workflow_handlers.go`).

---

## 3. Independently Authored Project (`antigrav-scifi-gui`, Archived in `examples/stage22-antigrav-live-authored/`)
- **6 original clean vector SVG icons:** `router.svg`, `server.svg`, `switch.svg`, `firewall.svg`, `alert.svg`, `uplink.svg`.
- **`master.yaml` + 10 child scripts across 5 subprojects (88 topological tasks):**
  - `components`: `scifi.hud-card` (`v1.0.0`) & `network.hex-status-gauge` (`v1.0.0`, 10 typed parameters).
  - `main-menu`: 6 independent navigation button SVGs (`nav-overview`, `nav-topology`, `nav-nodes`, `nav-alerts`, `nav-telemetry`, `nav-settings`).
  - `device-widgets`: 6 independent device/status widget SVGs (`card-core-router`, `card-compute-server`, `card-dist-switch`, `card-edge-firewall`, `card-alert-banner`, `card-uplink-traffic`).
  - `hex-fleet`: **12 independent instances** (`hex-node-01` .. `hex-node-12`) with distinct device labels, utilizations (`19%`–`97%`), and colours.
  - `topology-exports`: 1280×720 animated topology scene (`AETHER-NET SECTOR 7 // LIVE TELEMETRY TOPOLOGY`) exporting `.sva`, Stage 16F widget package ZIP, DT-safe `.svg`, and Digital Twin `.dtpack`.
- **Approval Gate Verified:** `POST /execute` with `{"approved": false}` returned **HTTP 428 (`APPROVAL_REQUIRED`)**.
- **Initial `v1` Run (`run-1796840323846745888`):** **88 / 88 tasks completed, 0 failed**; dynamic `component.use:network.hex-status-gauge` and `component.use:scifi.hud-card` verified in `GET /api/workflow/v1/skills?projectId=antigrav-scifi-gui`.

---

## 4. Hexagonal Gauge Revision (`v1.0.0 → v1.1.0`) & Selective Regeneration Hash Proof
Revised ONLY `scripts/comp-hex-gauge.yaml` (`v1.1.0`, adding decorative `hud-inner-ring` primitive slot), uploaded via `POST /api/workflow/v1/projects/antigrav-scifi-gui/scripts`, and executed selective reruns:
- `scope: "stage:components/hex-gauge-def"` → **9/9 completed**
- `scope: "component:network.hex-status-gauge"` → **13/13 completed** (all 12 `hex-node-01..12` + `topo-central-hex-gauge`)
- `scope: "stage:topology-exports/topology-scene"` → **20/20 completed** (refreshed `.dtpack` & DT SVG with `v1.1.0` gauge)

### Before / After SHA-256 Verification Summary
- **All 12 `hex-node-01..12` instances:** Upgraded `v1 → v2` (every `v2` SVG verified to contain `hud-inner-ring`, `data-component-version="1.1.0"`, and its exact distinct label/utilization/colour; e.g., `hex-node-01`: `dad2b9e72e9e7631...` `4,149 B` → `9c21e790b433bfde...` `4,527 B`).
- **All 12 unrelated outputs (`nav-*` x6 + `card-*` x6):** Retained **100% byte-identical `v1` SHA-256 output hashes** and `version: 1`:
  - `nav-overview`: `43fc9f761ebd7221b606f72c0a67ee1f055809d83eae6ec9ec193bdecb7128e9` (`v1`, unchanged)
  - `nav-topology`: `3b8f73bf2fb430833562ca8fedd5fe8add0c3739ac232eeb00abe4ed566e0e86` (`v1`, unchanged)
  - `nav-nodes`: `349c789dc365f25058008b9bb72acc4f35c3140550faee69f63c5295ec117a17` (`v1`, unchanged)
  - `nav-alerts`: `6f4ccae52814bd7f5cb61a05f209984d656fde90cedc9811e4bf7d3f750f0ead` (`v1`, unchanged)
  - `nav-telemetry`: `a8aaa250ed7e2d922a36e27451644691f729a4e8d2c1f1d13903c5eb646dc547` (`v1`, unchanged)
  - `nav-settings`: `1750ad16c667d9f8749aca48ed58b6c5decfbda6235043a1fe8fa25b132db122` (`v1`, unchanged)
  - `card-core-router`: `073cc73a67de361d63aaf1171fb90373846f08b093aeb6948920513c85c8c30c` (`v1`, unchanged)
  - `card-compute-server`: `59fcc9cb5aa280991eb6a09b1249d5c36498ec9118f0cc6cb681c15cad8e850b` (`v1`, unchanged)
  - `card-dist-switch`: `d453e6d6cf936cd56a7eb7c0c3c59bf5a30cf61b4de43b253d7df7f3152fa75b` (`v1`, unchanged)
  - `card-edge-firewall`: `65e5de1cc2c3b1c8f27c72db8aa18733011375de62220f2b8fdc44ba080e61e5` (`v1`, unchanged)
  - `card-alert-banner`: `9f3121675bb47bc7861ac4f2c545d59a06cf3f08064af28bdf5430054d5c67c8` (`v1`, unchanged)
  - `card-uplink-traffic`: `940908ef69cc4355965248dd8468cd3cebc72e5152708cbcefbaf24e92e12b02` (`v1`, unchanged)
- **Live MCP History & Version Compare (`-workflow-mcp`):** `workflow_get_history` and `workflow_compare_versions(v1, v2)` on `hex-fleet/fleet-instances/hex-node-01` verified both `v1` (`4,149 B`) and `v2` (`4,527 B`) preserved and downloadable side-by-side (`outputChanged: true`).

---

## 5. Visual Inspection & Real Cross-Repo Digital Twin `0.5.0-rc1` (`68a0e4a`) Interoperability
- **Headless Chrome PNG Visual Inspection (Hazelnut Windows 11):** Rendered and visually inspected `hex-node-01-v1.png`, `hex-node-01-v2.png` (clearly showing `78% CORE-RTR-01` + newly added inner HUD ring), `card-core-router-v1.png` (chamfered cyan card + router icon + `78%` ring), and `antigrav-scifi-gui-dt.png` (1280×720 animated topology with 6 custom icons, 3 dashed flows, centered `74% SECTOR-CORE` `v1.1.0` hex gauge, sine oscilloscope, and radar).
- **Real Cross-Repo Digital Twin `0.5.0-rc1` Verification (Read-Only Clone `/tmp/dt-stage22-live-verify`):**
  - `digital-twin/pkg/dtpack.LoadFile` + `dt-designer/internal/sceneexport.ImportPackage` on `antigrav-scifi-gui.dtpack`: **PASS** (`scene_key="antigrav-scifi-gui"`, `title="Antigrav Sci-Fi Network Monitoring Topology"`, `svg_bytes=12502`, `element_ids=33`).
  - `dt-presenter/internal/web.ValidateAndExtractSVGWithAssets`: **PASS (5/5)**:
    - `antigrav-scifi-gui-dt.svg` (`12,502 B`, `33` object IDs)
    - `hex-node-01-v1.svg` (`4,149 B`, `15` object IDs)
    - `hex-node-01-v2.svg` (`4,527 B`, `16` object IDs)
    - `card-core-router-v1.svg` (`3,689 B`, `10` object IDs)
    - `nav-overview-v1.svg` (`2,749 B`, `8` object IDs)

---

## 6. Limitations & Scope Notes
- Executed using Antigrav's authorised local orchestration model capabilities (zero additional commercial cloud API keys configured or billed).
- `headless_browser` was `false` on the headless Linux controller host (as accurately reported by `/api/workflow/v1/capabilities`), so PNG raster previews were rendered on the Windows 11 Hazelnut test host where Chrome is installed.
- All post-fix regressions (`go test ./pkg/engine/workflow/... ./internal/workflow/... ./internal/web/...`, Linux + Windows `go vet`, `bash scripts/build-wasm.sh`, `110/110` Node/WASM scenarios, `20/20` E2E checks) passed cleanly.
