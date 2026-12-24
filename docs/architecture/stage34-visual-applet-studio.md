# Stage 34 — Visual Applet Studio, Schema-Driven Parameter Editing & Reusable Engineering Applets

**Status:** **Merged into `main` (`de0098b312fc687501eca3f932399be5ca9a7ff8` / WASM build `6b59ef0ca84a1445245857ea480af720a0ce5032`) & Deployed Dual-Platform in Stage 34A** (Kiwiberry `192.168.100.40:8088` & persistent Hazelnut Windows 11 `C:\SVGAnimator\`)  
**Authoritative Packages:** `pkg/engine/applets/`, `pkg/engine/protocol/`, `pkg/engine/ai/`, `pkg/engine/scene/`, `internal/web/`  
**Layer 1 Studio Adapter:** `internal/web/static/js/applet-studio.js`, `internal/web/static/js/context-editor.js`, `internal/web/static/index.html`, `internal/web/static/css/style.css`

## 1. Architecture & Go Authority

Stage 34 preserves SVG Animator Studio's strict three-layer architecture and Go-authoritative runtime:

```text
Studio UI (#appletStudioModal / applet-studio.js, Layer 1)
   │  Applet.List / Applet.Get / Applet.Validate / Applet.Preview / Applet.Invoke
   ▼
Go WASM Engine (cmd/wasm -> pkg/engine/protocol -> pkg/engine/applets.DefaultRegistry())
   │  RunAtomic / PrepareParamsForScene / temporary isolated preview scene
   ▼
Authoritative Scene (*scene.Scene) ──► AppCoordinator.syncFromGoSnapshot() ──► SVG Stage
```

- **Zero JS Shadow Engine:** Browser JavaScript renders form controls directly from `AppletManifest.Parameters`, sends parameters to Go for validation (`Applet.Validate`), requests isolated SVG previews (`Applet.Preview`), and invokes atomic scene mutations (`Applet.Invoke`).
- **Layer 3 Purity Preserved:** All modal and inspector DOM operations remain in Layer 1 (`applet-studio.js`, `context-editor.js`), keeping `TestPhase1ArchitecturalInvariants` green.

## 2. Isolated Non-Mutating Go Preview (`Applet.Preview`)

Added `Registry.Preview(baseScene *scene.Scene, req InvokeRequest) (*PreviewResult, error)` in `pkg/engine/applets/registry.go`, exposed over WASM (`Applet.Preview`) and REST (`POST /api/agent/v1/applets/{id}/preview`, requiring `ScopeValidate` + `checkSameOrigin` + CSRF for Studio sessions + IP rate limiting):

1. Creates an isolated temporary `scene.NewScene()` (`tmp`), copying only read-only canvas metadata (`baseScene.Canvas()`).
2. When previewing an update to an existing instance (`req.InstanceName`), reads `metadata["appletParams"]` from `baseScene` (read-only) so omitted optional fields preserve existing values cleanly during preview.
3. Invokes the applet on `tmp` and compiles the preview SVG with `WidgetIsolated: true` and `InstancePrefix: "applet_prev_"` (plus `ValidateDTSafeSceneSVG` when `dtSafe: true`) so preview DOM IDs and CSS animations cannot collide with `#svgContainer svg`.
4. Evaluates normalized percentage bounds `[0..100]` returned by `tmp.ComputeGroupBounds(res.GroupID, cw, ch)` and sets `OffCanvas: true` with placement warnings whenever any edge extends past `[-0.5, 100.5]`.
5. Active scene revision, objects, groups, and Undo history remain 100% unchanged.

## 3. Visual Applet Studio GUI (`applet-studio.js`)

- **Applet Browser:** Accessible via header **`🧩 Applets`** (`#btnHeaderAppletStudio`) or selected-group **`🧩 Edit Applet Parameters...`** (`#fctx-btnEditApplet`). Supports live search, category filtering, capability pills (`Create`, `Update`, `Animated`, `DT-Safe`, `Widget`), active scene applet instance listing, and graceful stale/unknown metadata warnings.
- **Schema-Driven Parameter Editor:** Dynamically builds inputs for `string`, `number`, `integer` (synchronized range + number + unit), `boolean`, `enum`, and `color` (colour picker paired with hex text input and `Clear` button so optional colour overrides can remain empty `""` for theme defaults).
- **Edit Existing Instance Lifecycle:** Tracks initial values vs user edits so partial updates emit only changed parameters, letting Go `SceneParamPreparer` preserve omitted parameters, updates the existing group ID in-place in a single atomic Undo/Redo step, and warns users clearly before overwriting manual member edits.

## 4. Registered Compiled Go Engineering Applets

`applets.DefaultRegistry()` automatically exposes all registered compiled Go applets across Studio GUI, WASM, REST (`/api/agent/v1/applets`), `/api/agent/v1/discovery`, MCP (`applet_list`, `applet_get`, `applet_invoke`), workflow `applet.invoke`, and CLI:

1. **`cpu-server-status` (`v1.0.0`, `telemetry`):** Server CPU card (`ring`/`hbar`), `35% NOMINAL` / `78% WARNING` / `96% CRITICAL` thresholds, perimeter tracer, DT binding `cpu.utilization.percent`.
2. **`network-link-status` (`v1.0.0`, `network`):** Network interface card (`linkName`, `linkState: online|degraded|offline`, `utilizationPercent`, `bandwidthLabel`, `warnThreshold`, `critThreshold`, theme & colour overrides, animated `flow-lite` activity line, horizontal traffic gauge, status badge, DT binding `network.link.utilization.percent`).
3. **`server-rack-status` (`v1.0.0`, `infrastructure`):** Multi-slot rack elevation (`rackId`, `slotCount` `2..8`, `slotStates` CSV `ok|warn|crit|offline`, `overallLoadPercent`, dynamic in-place slot grow/shrink using `Scene.AddGroupMembers` + orphan node pruning, perimeter health tracer, DT binding `rack.health.load.percent`).

## 5. Built-In AI Assistant Compatibility

Added `ActionAppletInvoke` (`applet.invoke`) to `pkg/engine/ai/schema.go` and `pkg/engine/scene/ai_apply.go` (via `RegisterAIAppletInvoker` to prevent circular imports), along with `s.historySuppressed` defer protection inside `ApplyAIPlan` so approved AI plans invoking compiled Go applets execute and Undo/Redo cleanly in a single atomic step.

## 6. Verification & Independent Audit

- **Go & Security Suites:** Full Go tests (`-count=1`), `-race` across engine & web packages, Linux + Windows `go vet`, and 128-scenario Node WASM harness pass (`Scenarios 124–128`).
- **Live Browser Acceptance (Isolated Environments Only — Production Untouched):**
  - Linux Chrome 155 on Kiwiberry (`127.0.0.1:18094`, `/tmp/stage34-browser-verify`): 18-step GUI-only acceptance across `cpu-server-status` (`35%` -> `78%` -> `96%`), preview isolation, Undo/Redo, SQLite reload, SVG/`.sva`/widget-package, plus GUI creation of `network-link-status` and `server-rack-status` (`0` exceptions; 6 PNGs inspected; temp cleaned; PID `2033437` untouched).
  - Physical Windows 11 Chrome on Hazelnut (`127.0.0.1:18094`, `C:\Users\svg\AppData\Local\Temp\stage34-win11-test`): GUI-only acceptance including colour picker & `Clear` button, `35%`/`78%`/`96%`, Undo/Redo, save/reload, export, and additional applets (`0` exceptions; 6 PNGs inspected; temp deleted; `C:\SVGAnimator\` untouched).
- **Independent Audit (`00351120`):** 0 Critical/High findings; 2 Medium (`registry.go` percentage bounds `[0..100]` check on right/bottom edges; `access_policy.go` trailing-slash normalization on `/invoke/` & `/preview/`) and 3 Low (`applet-studio.js` stale update reset on reopen; `network_link_status.go` `gaugeColor` on Create; `ai_apply.go` `defer` restoration) all fixed and re-verified.
- **Stage 34A Post-Merge Deployment & Live Dual-Platform Verification:**
  - Merged via `--no-ff` (`de0098b`) and rebuilt `engine.wasm` (`6b59ef0`), passing all 20 Go test packages, `-race`, Linux+Windows `go vet`, and 128/128 Node WASM scenarios (`task-7259`).
  - Deployed to Kiwiberry (`/home/nigel/svg-animator`, SHA-256 `5a1bc499...`, PID `2117217`, 18 historical projects `[45, 36, 20..5]` preserved) and persistent Hazelnut Win11 (`C:\SVGAnimator\svg-animator.exe`, SHA-256 `41e1e976...`, stripped `PATH` & detached launch verified).
  - Real Chrome acceptance passed on **both** deployed `:8088` servers across `cpu-server-status` (`35%`/`78%`/`96%`), `network-link-status` (`online`/`degraded`/`offline`), `server-rack-status` (`2 -> 5 -> 3` slots w/ zero orphans), animation frame progression, Undo/Redo, SQLite reload + Win11 `Stop`/`Start` persistence, and byte-identical SVG/`.sva` exports (`9` Linux + `10` Win11 PNGs visually inspected).
  - Live Kiwiberry checks passed `/api/agent/v1/*`, Bearer REST/MCP, Raisin HTTPS (`echo4svg.seaoffate.net` & `e3animator.seaoffate.net`), Quince Ollama `/api/ai/propose` (`applet.invoke`), `-workflow-run`, and `/api/export/widget-package?id=36`; independent deployment review (`5f3850c8`) passed with zero Critical/High/Medium blockers.
