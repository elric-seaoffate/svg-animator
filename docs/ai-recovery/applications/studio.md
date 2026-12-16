# Browser Web Studio & WASM Adapter

- **Purpose:** Browser-based visual editor (thin Layer 1 UI + Layer 2 coordinator) backed by the compiled Go/WASM engine.
- **Status:** `VERIFIED / DEPLOYED` (Kiwiberry `70aad1b`; Stage 26–28 branches preserve all 122 scenarios).
- **Ownership:** `internal/web/static/` (embedded via `//go:embed static/*` in `internal/web/server.go`) and `cmd/wasm/`.
- **Entrypoints:** `internal/web/static/index.html`, `internal/web/static/js/app.js`, `cmd/wasm/main.go`.
- **Primary source files:** `internal/web/static/js/coordinator.js`, `internal/web/static/js/engine-bridge.js`, `internal/web/static/js/stage.js`, `internal/web/static/js/ai-assistant.js`, `internal/web/static/js/workflow-studio.js`, `internal/web/static/js/stage23-authoring.js`, `internal/web/static/js/stage24-orchestration.js`, `internal/web/static/js/component-builder.js`, `internal/web/static/js/svg-widget.js`.
- **Important types/interfaces:** `window.AppCoordinator` (`syncFromGoSnapshot`, `applySnapshot`), `window.EngineBridge`, `window.GoEngineDispatch`, `window.ShapeRegistry`, `window.HistoryManager`, `window.SVGWidget`.
- **Inputs:** User pointer/keyboard/form events, SQLite project JSON (`v1.2.0`), Go/WASM snapshots.
- **Outputs:** Live browser SVG DOM, REST calls to `/api/*`, downloadable `.sva`/SVG/widget/media exports.
- **State/persistence:** Authoritative state lives in Go/WASM (`pkg/engine/scene`); persisted via `/api/projects/save` and `/api/recovery-draft`.
- **Dependencies:** `internal/web/static/wasm/engine.wasm`, `internal/web/static/js/wasm_exec.js`.
- **Called by:** End-user browser (desktop Chromium/Edge or LAN browser).
- **Calls:** `cmd/wasm` (`GoEngineDispatch`) and `internal/web` REST endpoints.
- **Failure modes:** Layer 3 DOM invariant violation (`document.getElementById(` inside `coordinator.js`/`effects.js`/`shape-registry.js`), stale `engine.wasm` out of sync with Go `pkg/engine/`, missing `syncFromGoSnapshot` repaint.
- **Security boundaries:** Same-origin cookies (`sva_desktop_session` in desktop mode), loopback-only token minting, no API keys in browser storage or project JSON.
- **Tests:** `node scripts/regression-harness.js` (122 scenarios), `internal/web/server_test.go` (`TestPhase1ArchitecturalInvariants`, `TestStage26AIAssistantApplyAndRunControls`).
- **Known limitations:** Interactive drag/drop, marquee selection, and visual Bézier handle dragging are browser/WASM-only (not remote REST).
- **Change impact:** Any change to `pkg/engine/protocol` or `pkg/engine/scene` affecting WASM requires rebuilding `internal/web/static/wasm/engine.wasm` and running `node scripts/regression-harness.js`.
- **Related documents:** [go-engine.md](./go-engine.md), [../interfaces/cli-and-wasm.md](../interfaces/cli-and-wasm.md).
