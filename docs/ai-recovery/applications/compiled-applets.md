# Compiled Go Applets Subsystem

- **Purpose:** Extends SVG Animator Studio's authoritative Go engine with registered, self-describing, parameter-validated compiled Go applets (starting with `cpu-server-status` v1.0.0) that construct and update editable grouped SVG components across WASM, workflow scripts, REST, MCP, and CLI.
- **Status:** `IMPLEMENTED ON BRANCH` (`stage33-compiled-go-applets`; pending merge & Kiwiberry deployment approval).
- **Ownership:** `pkg/engine/applets/`.
- **Entrypoints:** `applets.DefaultRegistry()`, `applets.Registry.Invoke`, `protocol.Dispatch("Applet.*")`, `applet.invoke` workflow skill, `/api/agent/v1/applets*`, MCP `applet_{list,get,invoke}`, and CLI `-applet-list` / `-applet-invoke`.
- **Primary source files:** `pkg/engine/applets/types.go`, `pkg/engine/applets/registry.go`, `pkg/engine/applets/cpu_server_status.go`, `pkg/engine/scene/scene.go` (`RunAtomic`), `pkg/engine/scene/group.go` (`SetGroupExtensionMetadata`), `cmd/svg-animator/applet_cli.go`.
- **Important types/interfaces:** `applets.Applet`, `applets.AppletManifest`, `applets.ParameterSpec`, `applets.OutputSpec`, `applets.MetricBindingSpec`, `applets.RuntimeMetricBinding`, `applets.InvokeRequest`, `applets.InvokeResult`, `applets.AppletError`, `applets.CPUServerStatusApplet`.
- **Inputs:** Typed `InvokeRequest` (applet ID, mode `upsert|create|update`, instance name, bounded parameter map, optional `resizeCanvas`/`dtSafe`/`compileSvg`/`metricBinding`).
- **Outputs:** Editable grouped `scene.Group` + member `Node`/`LiteEffect` objects, semantic `GroupPropertyMapping` widget parameters, typed `InvokeResult.Outputs`, optional DT-safe SVG + SHA-256, and `Group.Metadata["dtMetricBinding"]`.
- **State/persistence:** Mutates `*scene.Scene` atomically via `RunAtomic` for Undo/Redo; persists through standard SQLite project JSON (`v1.2.0`), `.sva` (`v1.0.0`), Stage 16C widget ZIPs, and Stage 22 versioned workflow artifacts.
- **Dependencies:** `pkg/engine/scene/` only inside `pkg/engine/applets/` (pure Go stdlib; WASM-compatible).
- **Called by:** `pkg/engine/protocol/commands.go`, `internal/workflow/executor.go`, `internal/workflow/mcp.go`, `internal/web/agent_api.go`, `cmd/svg-animator/applet_cli.go`.
- **Calls:** `pkg/engine/scene` (`CreateNode`, `UpdateNode`, `CreateLiteEffect`, `UpdateLiteEffect`, `CreateGroup`, `SetGroupExtensionMetadata`, `SetGroupPropertyMapping`, `CompileSVG`, `ValidateDTSafeSceneSVG`).
- **Failure modes:** Returns structured `*AppletError` (`APPLET_NOT_FOUND`, `INVALID_PARAM`, `OUT_OF_RANGE`, `CONSTRAINT_VIOLATION`, `INSTANCE_CONFLICT`, `TARGET_NOT_FOUND`, `APPLET_EXECUTION_FAILED`) without leaving partial mutations when wrapped in `Scene.RunAtomic`.
- **Security boundaries:** Registered compiled-in Go types only (zero runtime Go compilation, zero plugin loading, zero filesystem/network/subprocess access inside applets), strict hex colour regex (`reSafeColor`) and input length caps (`MaxParamsCount = 64`, `MaxStringParamLen = 2048`), panic recovery, and HTTP `access_policy` (`ScopeExecute`/`ScopeValidate`/CSRF + `checkSameOrigin` + rate limiter).
- **Tests:** `pkg/engine/applets/applets_test.go`, `pkg/engine/protocol/applet_commands_test.go`, `internal/workflow/stage33_applets_test.go`, `internal/web/stage33_applets_api_test.go`.
- **Known limitations:** Studio UI auto-generated forms from `AppletManifest.Parameters` and live Digital Twin telemetry subscribers remain `PROPOSED` future enhancements (see [../FUTURE-PLANS.md](../FUTURE-PLANS.md)).
- **Related documents:** [go-engine.md](./go-engine.md), [scripting-workflows.md](./scripting-workflows.md), [remote-ai-integration.md](./remote-ai-integration.md), [digital-twin-integration.md](./digital-twin-integration.md), [../SYSTEM-MAP.md](../SYSTEM-MAP.md).
