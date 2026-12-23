# Application & Subsystem Index

All subsystems below run in-process inside the single `cmd/svg-animator` executable (plus `cmd/wasm` in the browser tab and optional `cmd/sva-remote` client). They are **not** separate network microservices.

| Subsystem | Document | Primary Packages / Dirs |
|---|---|---|
| Browser Web Studio & WASM Adapter | [studio.md](./studio.md) | `internal/web/static/`, `cmd/wasm/` |
| Authoritative Go Graphics Engine | [go-engine.md](./go-engine.md) | `pkg/engine/{scene,geometry,timeline,protocol}` |
| Hierarchical Scripting & Workflows | [scripting-workflows.md](./scripting-workflows.md) | `pkg/engine/workflow/`, `internal/workflow/` |
| Reusable Components & Libraries | [components-libraries.md](./components-libraries.md) | `pkg/engine/scene/component*.go`, `internal/db/components.go`, `internal/workflow/library.go` |
| Animation & Rendering Pipeline | [animation-rendering.md](./animation-rendering.md) | `pkg/engine/scene/svg_compile.go`, `internal/generator/`, `internal/effects/`, `internal/rasterizer/` |
| Projects, `.sva` & SQLite Persistence | [projects-persistence.md](./projects-persistence.md) | `internal/db/`, `pkg/engine/sva/`, `internal/web/server.go` |
| In-App AI Assistant & Keystores | [ai-assistant.md](./ai-assistant.md) | `internal/ai/`, `pkg/engine/ai/`, `internal/web/ai_handlers.go` |
| Remote AI Integration & Agent Skill | [remote-ai-integration.md](./remote-ai-integration.md) | `internal/web/agent_api.go`, `internal/web/output_storage.go`, `skills/`, `cmd/sva-remote/` |
| Media Export & Native Slideshows | [media-slideshows.md](./media-slideshows.md) | `internal/workflow/slideshow.go`, `internal/rasterizer/`, `internal/runtime/deps.go` |
| Digital Twin Interoperability | [digital-twin-integration.md](./digital-twin-integration.md) | `pkg/engine/scene/dt_compat.go`, `internal/workflow/dtpack_export.go`, `internal/workflow/dt_telemetry.go` |
| Compiled Go Applets Architecture | [compiled-applets.md](./compiled-applets.md) | `pkg/engine/applets/`, `cmd/svg-animator/applet_cli.go`, `internal/web/agent_api.go` |
