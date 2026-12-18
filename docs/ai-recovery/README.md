# SVG Animator Studio — AI Recovery Knowledge Base

Authoritative repository-local orientation and recovery index for AI development agents.
**Audience:** Developer AI agents working inside this source repository.
**Distinct from:** The portable external user-agent skill at [skills/svg-animator/SKILL.md](../../skills/svg-animator/SKILL.md), which is served publicly by Studio for external agents without repository access.

## Mandatory Startup Sequence (Progressive Disclosure)

Read in this order at the start of any substantial task:

1. [MASTER.md](./MASTER.md) — Stable architecture, invariants, formats, and subsystem inventory.
2. [CURRENT-STATE.md](./CURRENT-STATE.md) — Current branch, commits, verified status, blockers, and approvals required.
3. Only the task-specific documents below (do not load the entire directory for a small edit).

## Task-Oriented Reading Router

| Task / Problem Area | Read First | Then Consult |
|---|---|---|
| **Recovering after interrupted session** | [CURRENT-STATE.md](./CURRENT-STATE.md), [VERIFICATION.md](./VERIFICATION.md) | [OPERATIONS.md](./OPERATIONS.md), [TODO.md](./TODO.md) |
| **Graphics, shapes, primitives, SVG compilation** | [applications/go-engine.md](./applications/go-engine.md) | [applications/animation-rendering.md](./applications/animation-rendering.md), [SYSTEM-MAP.md](./SYSTEM-MAP.md) |
| **Browser Studio UI or WASM bridge** | [applications/studio.md](./applications/studio.md) | [interfaces/cli-and-wasm.md](./interfaces/cli-and-wasm.md) |
| **Workflows, macros, scripts, checkpoints** | [applications/scripting-workflows.md](./applications/scripting-workflows.md) | [databases/workflow-sqlite.md](./databases/workflow-sqlite.md), [interfaces/mcp-and-agent-skill.md](./interfaces/mcp-and-agent-skill.md) |
| **Reusable components, themes, shared libraries** | [applications/components-libraries.md](./applications/components-libraries.md) | [databases/studio-library-sqlite.md](./databases/studio-library-sqlite.md), [databases/file-and-credential-stores.md](./databases/file-and-credential-stores.md) |
| **Database schema, SQLite, storage, credentials** | [DATABASES.md](./DATABASES.md) | [databases/INDEX.md](./databases/INDEX.md), [applications/projects-persistence.md](./applications/projects-persistence.md) |
| **Remote AI, Agent Skill, streaming export, MCP HTTP** | [applications/remote-ai-integration.md](./applications/remote-ai-integration.md) | [INTERFACES.md](./INTERFACES.md), [interfaces/rest-api.md](./interfaces/rest-api.md), [interfaces/mcp-and-agent-skill.md](./interfaces/mcp-and-agent-skill.md) |
| **In-app AI Assistant, Ollama/OpenAI, keystores** | [applications/ai-assistant.md](./applications/ai-assistant.md) | [databases/file-and-credential-stores.md](./databases/file-and-credential-stores.md) |
| **Media export (PNG/WebP/APNG/MP4) & slideshows** | [applications/media-slideshows.md](./applications/media-slideshows.md) | [applications/animation-rendering.md](./applications/animation-rendering.md), [DEPENDENCIES.md](./DEPENDENCIES.md), [OPERATIONS.md](./OPERATIONS.md) |
| **Digital Twin `.dtpack` & DT-safe SVG** | [applications/digital-twin-integration.md](./applications/digital-twin-integration.md) | [interfaces/rest-api.md](./interfaces/rest-api.md) |
| **Planning new features or architecture changes** | [DECISIONS.md](./DECISIONS.md), [FUTURE-PLANS.md](./FUTURE-PLANS.md) | [TODO.md](./TODO.md), [SYSTEM-MAP.md](./SYSTEM-MAP.md) |
| **Build, test, Windows CI, backup, rollout/rollback** | [OPERATIONS.md](./OPERATIONS.md) | [procedures/INDEX.md](./procedures/INDEX.md), [VERIFICATION.md](./VERIFICATION.md) |

## Complete Index

- **Core:** [MASTER.md](./MASTER.md) · [CURRENT-STATE.md](./CURRENT-STATE.md) · [SYSTEM-MAP.md](./SYSTEM-MAP.md) · [DATABASES.md](./DATABASES.md) · [INTERFACES.md](./INTERFACES.md) · [DEPENDENCIES.md](./DEPENDENCIES.md) · [DECISIONS.md](./DECISIONS.md) · [FUTURE-PLANS.md](./FUTURE-PLANS.md) · [TODO.md](./TODO.md) · [OPERATIONS.md](./OPERATIONS.md) · [VERIFICATION.md](./VERIFICATION.md) · [CHANGELOG.md](./CHANGELOG.md)
- **Sub-Indexes:** [applications/INDEX.md](./applications/INDEX.md) · [databases/INDEX.md](./databases/INDEX.md) · [interfaces/INDEX.md](./interfaces/INDEX.md) · [decisions/INDEX.md](./decisions/INDEX.md) · [procedures/INDEX.md](./procedures/INDEX.md)

## Automated Maintenance Check

Run the Go recovery knowledge-base validator locally or in CI:

```bash
go test -v ./internal/recoverycheck/... ./skills/...
```
