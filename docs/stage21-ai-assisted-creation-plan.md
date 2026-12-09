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

### Stage 21-M2 — AI-Assisted Scene Creation & Editing of Real Editable SVG Objects *(Implemented & Verified — Awaiting Owner Review)*
- **Go Authoritative Atomic Plan Execution (`pkg/engine/scene/ai_apply.go`, `ai_apply_test.go`, `pkg/engine/protocol/commands.go`):**
  - `Scene.ApplyAIPlan(plan, expectedRevision, approved)` enforces explicit approval, full schema validation, stale-plan revision guard (`Scene.GetRevision`), pre-plan snapshot rollback on any mid-plan error, and single-step atomic Undo/Redo via `HistoryManager`.
  - Supports `node`, `flow` (including `$ref:<idx>` cross-references to newly created objects), `glow`, `ripple`, `lite`, `group`, `camera`, `optics`, and `canvas` operations.
- **Proposal Generation & Offline Deterministic Builder (`internal/ai/propose.go`, `POST /api/ai/propose`):**
  - Converts natural-language requests + optional selection-aware context into Go-validated Stage 21 `1.0.0` plans with categorized `DiffPreview` (`create`, `modify`, `animation`, `delete`), enforcing HTTP `428` remote consent.
  - Works 100% offline via deterministic proposal generation when AI is disabled.
- **Studio UI Workflow (`js/ai-assistant.js`, `js/engine-bridge.js`, `index.html`):**
  - **Describe → Generate Proposal → Categorized Visual Diff Preview → Approve & Apply or Reject → Undo/Redo**.

### Stage 21-M3 — AI-Generated Editable Animated Slide Presentations & Directed Sequences *(Implemented & Verified — Awaiting Owner Acceptance)*
- **Windows Credential Security Hardening (`internal/ai/keystore_windows.go`):** Disabled unencrypted plaintext file fallback on Windows; API keys are stored exclusively in native **Windows Credential Manager (`CredWriteW`/`CredReadW`/`CredDeleteW`)** (interactive desktop logon required; non-interactive S4U/SSH sessions return a clear error rather than weakening credential protection).
- **Presentation Schema & Atomic Execution (`pkg/engine/ai/schema.go`, `pkg/engine/scene/ai_apply.go`):**
  - Added `presentation.configure`, `presentation.slide.add`, `presentation.slide.update`, `presentation.slide.delete` with strict transition/duration/optical/camera validation (`MaxSlidesPerPlan = 20`) and `PresentationPreview` metadata.
  - Executes complete multi-slide editable presentations atomically with `$ref:<idx>` camera/spotlight target resolution and single-step Undo/Redo.
- **Presentation Proposal Engine & UI (`internal/ai/presentation_propose.go`, `POST /api/ai/propose-presentation`, `js/ai-assistant.js`, `index.html`):**
  - Topic, audience, slide count (`1..20`), approximate duration (`5..180s`), and natural-language description → rich storyboard preview (slide count, titles, notes, transitions, durations, camera focus, editable objects) → explicit Approve / Reject → full manual editing, `.sva` round-trip, and export compatibility across SVG, Interactive HTML, MP4, Animated WebP, APNG, Draft Preview, and Presentation Export.

---

### Stage 21-M4 — Extended AI Generation, Creative Quality, Regression & Endurance Testing (Verified — Awaiting Owner Visual Acceptance)

- **Authoritative Endurance Harness (`cmd/ai-endurance-lab`):**
  - 300 distinct scenarios across 6 categories (`A` SVG Scene Generation, `B` Animation Effects, `C` Selection-Aware Editing, `D` Animated Presentations 3–20 slides, `E` Long & Complex Generation, `F` Invalid/Adversarial/Recovery), 20 multi-step progressive creative sessions (15 steps each), 215 `.sva` save/reopen cycles, 235 Undo/Redo cycles, 25 near-limit large projects, objective 6-dimension creative quality scoring, and 3 consecutive clean-restart memory/latency passes.
- **Defects Discovered & Resolved:**
  - **DEF-M4-001 (High):** Fixed `Fill`↔`FillColor`, `Stroke`↔`StrokeColor`, and `Animation`↔`Anim` field desynchronisation in `pkg/engine/scene/scene.go` (`CreateNode`) and `pkg/engine/scene/ai_apply.go` (`ActionNodeCreate`/`ActionNodeUpdate`); rebuilt `engine.wasm` and added `TestApplyAIPlan_PreservesNodeColorsAndAnimation`.
  - **DEF-M4-002 (Medium):** Aligned `PresentationProposalRequest.Normalize()` and `#aiPresSlideCountInput` to `engineai.MaxSlidesPerPlan` (`20`) with `(Part N)` cycle title disambiguation; added `TestOfflineProposePresentation_SupportsUpTo20Slides`.
- **Windows 11 Live 50-Export Endurance (`scripts/verify-stage21-m4-windows.ps1`):**
  - 50/50 PASS on Hazelnut (`15` MP4, `15` Animated WebP, `10` APNG, `5` Draft Preview, `5` Presentation) with `ffprobe` + full `ffmpeg` decoded frame-diff checks, mid-run clean desktop server restart, and `0` leftover Studio/FFmpeg processes.
- **Detailed Report:** See [stage21-m4-endurance-report.md](stage21-m4-endurance-report.md).
- **Real Model-Backed Provider Testing:** `BLOCKED` (no local Ollama or authorised remote AI API configured).
