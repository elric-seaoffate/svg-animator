# In-App Studio AI Assistant & Keystores

- **Purpose:** Optional, offline-by-default Studio AI assistant supporting local Ollama (e.g. Quince `qwen-coder-big:latest`) and OpenAI-compatible providers for read-only guidance, editable SVG scene proposals, and editable multi-slide animated presentations with atomic undoable apply (`▶ Apply & Run` / `✓ Apply`).
- **Status:** `VERIFIED / DEPLOYED` (Stage 21 + Stage 26 Part 1 live on Kiwiberry `70aad1b`).
- **Ownership:** `internal/ai/`, `pkg/engine/ai/`, `internal/web/ai_handlers.go`, `internal/web/static/js/ai-assistant.js`.
- **Entrypoints:** `internal/web/ai_handlers.go` (`/api/ai/{config,guidance,propose,propose-presentation,validate-plan}`), `pkg/engine/scene/ai_apply.go` (`AI.ApplyPlan`).
- **Primary source files:** `internal/ai/config.go`, `internal/ai/keystore.go`, `internal/ai/keystore_windows.go`, `internal/ai/keystore_unix.go`, `internal/ai/provider.go`, `internal/ai/propose.go`, `internal/ai/presentation_propose.go`, `pkg/engine/ai/`, `pkg/engine/scene/ai_apply.go`, `internal/web/static/js/ai-assistant.js`.
- **Important types/interfaces:** `ai.ProviderConfig`, `ai.CredentialStore`, `engineai.ActionPlan`, `scene.AIApplyResult`.
- **Inputs:** Natural-language prompt, optional selected object context, provider config.
- **Outputs:** Validated structured `ActionPlan` JSON preview; upon explicit user approval, single atomic undoable scene mutation + optional playback start (`▶ Apply & Run`).
- **State/persistence:** `<ConfigDir>/ai_config.json` (no API keys); API keys stored in Windows Credential Manager (`CredWriteW`) or Linux `libsecret`/`0600` file.
- **Dependencies:** Pure Go HTTP client (optional local Ollama or remote OpenAI-compatible API), `golang.org/x/sys/windows`.
- **Called by:** Browser Studio AI Assistant modal (`#aiAssistantModal`).
- **Calls:** Configured LLM endpoint (only if enabled + remote consent granted for non-loopback hosts), Go/WASM `AI.ApplyPlan` + `AppCoordinator.syncFromGoSnapshot`.
- **Failure modes:** LLM emitting `//` comments or trailing commas in JSON (sanitized in `propose.go`), stale plan revision rejected when scene mutated before approval, missing remote consent (`403`), Windows non-interactive credential store refusal (no plaintext fallback).
- **Security boundaries:** AI output treated as untrusted and strictly schema-validated in Go; cannot run OS commands or access filesystem; credentials never serialized into `ai_config.json`, `.sva`, SQLite, API responses, or logs; Stage 29 clears stored API keys on endpoint host change, blocks SSRF redirects in the AI HTTP client, and enforces `access_policy` + IP rate limiting on `/api/ai/*`.
- **Tests:** `go test ./internal/ai/... ./pkg/engine/ai/... ./internal/web -run "TestAI|TestStage26"`, Node Scenarios `107`, `108`, `122`, `cmd/ai-endurance-lab`.
- **Known limitations:** Live interactive Windows Credential Manager verification requires an interactive desktop logon session on Hazelnut.
- **Change impact:** Changes to `ActionPlan` schema or AI apply UX must keep `pkg/engine/ai`, `pkg/engine/scene/ai_apply.go`, `ai-assistant.js`, and Scenario `107`/`108`/`122` in sync.
- **Related documents:** [../databases/file-and-credential-stores.md](../databases/file-and-credential-stores.md), [studio.md](./studio.md).
