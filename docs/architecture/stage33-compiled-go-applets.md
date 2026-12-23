# Stage 33 — Compiled Go Applet Architecture & Dual-Platform Deployment

**Status:** Stage 33 / 33A / 33B Applet Foundation Phase Complete — Merged into `main` (`97a3dce`), Deployed on Kiwiberry (`v1.4.0-main`, `192.168.100.40:8088`) & Persistent Hazelnut Windows 11 (`C:\SVGAnimator\`)  
**Authoritative Package:** `pkg/engine/applets/`  
**Reference Applet:** `cpu-server-status` (`v1.0.0`)

---

## 1. Architectural Purpose & Position

Compiled Go Applets extend SVG Animator Studio's authoritative Go engine (`pkg/engine/scene/`, `pkg/engine/workflow/`) with strongly typed, domain-specific, reusable graphical capabilities written directly in Go—without replacing the scene engine, geometry system, SVG compiler, or JavaScript browser adapter.

```text
Caller (Studio WASM / REST / MCP / sva-macro / CLI)
   │
   ▼
pkg/engine/applets.DefaultRegistry()   (In-process compiled Go registry)
   ├── Validates typed ParameterSpec inputs & bounds
   ├── Mutates *scene.Scene atomically (Nodes, LiteEffects, Persistent Group, Slots, PropertyMappings)
   ├── Preserves full Studio editability, HistoryManager Undo/Redo & .sva / SQLite persistence
   └── Optionally compiles SVG & validates DT 0.5.0-rc1 Safe-SVG
```

### Core Invariants & Security Boundaries
1. **Compiled-In Registration Only:** Applets are compiled Go types registered at init time (`DefaultRegistry()`). There is **no** dynamic Go compilation (`go build`), runtime plugin loading, `eval`, or arbitrary remote code execution.
2. **In-Memory Scene Scope Only:** Applets operate exclusively on a `*scene.Scene` via validated Go APIs and have zero filesystem, subprocess, OS environment, or network access.
3. **Go Authority:** All geometry, layout coordinates, threshold evaluation, SVG compilation, and semantic parameter mappings execute in pure Go (`pkg/engine/applets/` is compiled into both the server/CLI binary and `cmd/wasm`).
4. **Access Policy & Authorization:**
   - Read-only applet catalogue (`GET /api/agent/v1/applets`, `GET /api/agent/v1/applets/{id}`) is public for discovery (including behind reverse proxies).
   - Invocation (`POST /api/agent/v1/applets/{id}/invoke`) requires `ScopeExecute` (`workflow:execute`) Bearer auth for external agents/proxied API calls, or an authenticated browser Studio session with `X-CSRF-Token`, or permitted LAN/loopback access per `access_policy.go`, plus `checkSameOrigin` and IP rate limiting.
   - Validation (`POST /api/agent/v1/applets/{id}/validate`) requires `ScopeValidate` (`workflow:validate`).

---

## 2. Core Applet Contract (`pkg/engine/applets/`)

### Interfaces & Data Structures
- **`Applet` interface (`pkg/engine/applets/types.go`):**
  - `Manifest() AppletManifest`
  - `ValidateParams(raw map[string]any) (map[string]any, error)`
  - `Apply(sc *scene.Scene, req InvokeRequest) (*InvokeResult, error)`
- **`AppletManifest`:** Self-describing metadata including `id`, `name`, `version`, `schemaVersion` (`1.0.0`), `category`, `compatibleEngineVersions` (`>=1.4.0 <2.0.0`), `capabilities` (`supportsCreate`, `supportsUpdate`, `supportsAnimation`, `supportsDtSafe`, `supportsWidgetExport`, `supportsWorkflow`), typed `parameters` (`ParameterSpec`), typed `outputs` (`OutputSpec`), declarative `metricBindings` (`MetricBindingSpec`), and explicit `executionBoundaries`.
- **`Registry` (`pkg/engine/applets/registry.go`):** Thread-safe registration, deterministic sorted listing (`List`), manifest lookup (`Manifest`), stateless parameter validation (`Validate`), and panic-recovered bounded execution (`Invoke`) with optional SVG + Digital Twin Safe-SVG verification.
- **`InvokeMode`:** `upsert` (default), `create` (rejects duplicate instance with `INSTANCE_CONFLICT`), `update` (rejects missing instance with `TARGET_NOT_FOUND`).

### Shared Scene Atomicity Enhancement
- `Scene.RunAtomic(fn func() error) error` (`pkg/engine/scene/scene.go`) suppresses intermediate history entries during multi-object + multi-mapping mutations (`SetGroupExtensionMetadata`, `SetGroupPropertyMapping`), rolling back to the pre-execution snapshot on failure and recording one clean Undo/Redo checkpoint on success.

---

## 3. Reference Applet: `cpu-server-status` (`v1.0.0`)

Constructs and updates a 5-object grouped Studio status card (`card` Node, threshold-aware `gauge-lite` with 4-band thresholds, `text-lite` server title, `text-lite` pill status badge, and threshold-responsive `perimeter-tracer`):

- **Key Inputs:** `cpuPercent` (`0..100`), `serverName` (`1..64` chars), `warnThreshold` (`1..99`), `critThreshold` (`2..100`, `critThreshold > warnThreshold`), `width`/`height` (`120..1200` px), `x`/`y` (`0..100`%), `theme` (`dark-blue-gold`, `slate-cyan`, `emerald-ops`, `crimson-alert`, `custom`), explicit colour overrides (`bgColor`, `borderColor`, `accentColor`, `okColor`, `warnColor`, `critColor`, `textColor`), `gaugeStyle` (`ring`, `hbar`), `animated` (`bool`), optional future telemetry descriptors (`metricTopic`, `metricSource`).
- **Typed Outputs:** `statusLevel` (`normal` | `warning` | `critical`), `statusLabel` (`NOMINAL` | `WARNING` | `CRITICAL`), `activeColor`, normalized metrics, `dtSafeCompatible: true`, and `metricBinding`.
- **Exposed Widget / DT Bindings:** Publishes `<instance>-group-cpu`, `<instance>-group-server`, `<instance>-group-status`, and `<instance>-group-animated` so exported Stage 16C widget packages and `BuildDTTelemetryManifest()` expose controls automatically.
- **Future Digital Twin Metric Contract (No Live DT Coupling):** Declares `metricBindings[0]` (`cpu.utilization.percent` -> `cpuPercent`, topic pattern `dt/{serverName}/cpu/utilization`) and persists `Group.Metadata["dtMetricBinding"]` without any runtime network dependency on a live DT deployment.

---

## 4. Multi-Surface Integration

| Surface | Entrypoint / Mechanism | Status |
|---|---|---|
| Go Package | `applets.DefaultRegistry().Invoke(sc, req)` | Implemented & Tested |
| WASM Protocol | `Applet.List`, `Applet.Get`, `Applet.Validate`, `Applet.Invoke` + `engine-bridge.js` thin wrappers | Implemented & Tested |
| Native Workflow (`sva-macro`) | Built-in 43rd skill `applet.invoke` (`pkg/engine/workflow/`, `internal/workflow/executor.go`) | Implemented & Tested |
| HTTP REST Discovery & Execution | `GET /api/agent/v1/applets`, `GET /.../applets/{id}`, `POST .../validate`, `POST .../invoke` + `/discovery` + `/openapi.json` | Implemented & Tested |
| MCP (stdio & HTTP JSON-RPC) | `applet_list`, `applet_get`, `applet_invoke` (22 tools total) | Implemented & Tested |
| Cross-Platform CLI | `-applet-list`, `-applet-invoke <id>` (with `-applet-instance`, `-applet-params`, `-applet-out`, `-applet-sva`, `-applet-dt-safe`) | Implemented & Tested |

---

## 5. Implemented vs. Tested vs. Proposed Classification

- **Implemented & Verified (Stages 33–33B Foundation Phase Closed):** Core `pkg/engine/applets` foundation, `cpu-server-status` applet (`v1.0.0`, create/update/upsert, thresholds, themes, SVG/DT/widget/`.sva` round-trip), `Scene.RunAtomic` (including workflow `applet.invoke` retry rollback in `internal/workflow/executor.go`), Revision-insensitive `HistoryManager.Record` deduplication + guarded Studio render sync (`__svaSkipEngineSyncDepth`), WASM commands + `engine-bridge.js` helpers, `applet.invoke` workflow skill + static validation + selective rerun, REST endpoints + `access_policy.go` + CSRF/Bearer enforcement, MCP tools (`applet_list`, `applet_get`, `applet_invoke`), Linux/Windows CLI compilation & unit tests (`cmd/svg-animator/applet_cli_test.go`), live Kiwiberry `:8088` & HTTPS `echo4svg.seaoffate.net` verification (`v1.4.0-main`, commit `97a3dce`, PID `2033437`, 17 historical projects preserved, Chrome 155 35%/78%/96% + Project 36 + HTTPS login + `.sva`/SVG export/import, 7 PNGs), persistent Windows 11 `C:\SVGAnimator\` installation on Hazelnut (`127.0.0.1:8088`, Desktop shortcut, stripped `PATH`, Chrome GUI + `Stop`/`Start` restart persistence + `.sva`/SVG export/import, 6 PNGs), full Go `-count=1` & `-race`, Linux/Windows `go vet`, 123/123 Node/WASM scenarios, `internal/recoverycheck` & `skills` parity checks, BookStack Book `478` (Pages `509`, `510`, `607`, new `646`) & Book `353` (Page `644`).
- **Planned for Future Phase (Stage 34+ — Not Implemented):** Dynamic Studio GUI Applet Panel auto-generated from `AppletManifest.Parameters`, additional domain applets (network rack, storage array, multi-node cluster), live DT telemetry subscriber pushing updates directly to active scenes, and signed external Go applet distribution.
