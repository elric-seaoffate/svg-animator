# Stage 21 — AI-Assisted Animation and Presentation Creation (Approved Specification)

**Status:** Approved by Project Owner (`2026-12-08`)  
**Baseline:** Stage 20-M3 Accepted & Closed (`7784440`, GitHub Actions run `47838196831`)  
**Development Branch:** `stage21-ai-authoring`

---

## 1. Mandatory Architectural & Security Requirements

All Stage 21 milestones (M1–M3) must satisfy the following 10 owner-approved requirements:

1. **Go-Authoritative Architecture:** Preserve `Go Engine (Authoritative) → WASM Bridge → Thin JS Browser Adapter → Browser SVG Engine` and full `.sva` project format compatibility. AI produces validated, editable Studio scenes and `.sva` projects — never flattened videos or shadow JS state.
2. **Completely Optional & Offline-First:** Studio continues functioning 100% offline with zero AI dependency when AI is disabled or unconfigured.
3. **Configurable Provider Interface:** Support local (e.g. Ollama, LM Studio, local OpenAI-compatible servers) and remote OpenAI-compatible providers via a clean provider interface. Never hard-code a commercial provider or require paid cloud services.
4. **Secure Out-of-Project Credential Storage:** Store API credentials outside `.sva` project files and outside SQLite project records, using OS credential storage where available (Windows Credential Manager on Windows; `libsecret`/`secret-tool` with strict `0600` fallback on Linux). Never echo raw keys back to the UI or export them in projects.
5. **Explicit Remote Context Consent:** Require explicit user consent before sending project content, object metadata, or selected objects to any non-loopback (remote) AI provider. Enforce on both frontend and backend (HTTP `428 Precondition Required` if missing).
6. **Validated Diff Preview & Atomic Undo (M2/M3):** Require a validated, editable scene-diff preview and explicit user approval before applying AI-generated scene mutations; all applied changes must be atomic and undoable via `HistoryManager`.
7. **Strict Validation & Resource Limits:** Reject malformed JSON, unknown fields, unknown action types, excessive action counts/payload sizes, out-of-bounds geometry, and embedded script/XSS/SVG-injection payloads (`<script`, `javascript:`, inline `on*=` handlers, `<foreignObject`, `<iframe>`).
8. **Zero Arbitrary Execution:** AI-generated instructions must never execute OS commands, access unrelated files, or bypass Studio's validated Go command interface.
9. **Zero Regression to Stages 16–20:** Preserve Stage 16F Widget Maker, Stage 17–19 animation/camera/optics/presentation features, and Stage 20-M3 Windows dependency consent, licensing notices, and media export gating.
10. **Incremental Delivery:** Complete and verify M1 before beginning M2, and complete M2 before beginning M3.

---

## 2. Milestone Breakdown

### Stage 21-M1 — Structured AI Authoring Contract, Provider Configuration & Contextual Read-Only Assistant
- **Go Authoritative Schema (`pkg/engine/ai/`):** Versioned `1.0.0` AI authoring `Plan` and `Action` schema covering real Studio objects (`node`, `flow`, `glow`, `ripple`, `lite`, `group`, `camera`, `optics`, `canvas`, `presentation.slide`), strict validator with resource limits and injection protection, and deterministic `DiffPreview` builder.
- **Provider & Credential Layer (`internal/ai/`):**
  - `ProviderConfig` stored in per-user OS config directory (`ai_config.json`), never in `.sva` or SQLite projects.
  - OS Credential Store (`CredWriteW`/`CredReadW`/`CredDeleteW` via Windows Credential Manager on Windows; `secret-tool` + `0600` fallback on Linux).
  - `OpenAICompatibleProvider` + built-in **Offline Studio Knowledge Base** so read-only guidance works even with zero AI provider configured.
  - Backend remote-consent enforcement (`HTTP 428` when sending project context to a non-loopback endpoint without explicit consent).
- **Read-Only API & Thin Studio UI (`internal/web/ai_handlers.go`, `js/ai-assistant.js`, `index.html`):**
  - `GET/POST /api/ai/config`, `POST /api/ai/guidance` (read-only), `POST /api/ai/validate-plan` (read-only schema validation + diff preview).
  - Optional `#aiAssistantModal` providing Studio guidance, provider/privacy configuration, remote-consent controls, and M1 plan validation preview. Zero canvas mutation in M1.

### Stage 21-M2 — AI-Assisted Scene Creation & Editing of Real Editable SVG Objects *(Not started until M1 accepted)*
- Prompt → validated Go `Plan` generation, interactive editable Scene-Diff Preview modal, explicit user approval gate, and atomic undoable application through Go/WASM commands.
- Selection-aware iterative refinement preserving `.sva`, Stage 16F widgets, and Stage 17–19 timelines.

### Stage 21-M3 — AI-Generated Editable Animated Slide Presentations & Directed Sequences *(Not started until M2 accepted)*
- Outline/prompt → multi-slide editable Stage 19-M2 Presentation Storyboard decks with transitions, Camera Rig stops, Optical Effects, and sequenced Low-Load animations.
- End-to-end cross-platform verification across Linux and Windows.
