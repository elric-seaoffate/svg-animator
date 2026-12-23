# SVG Animator Studio — Architectural Decisions & Rejected Approaches

Preserves authoritative engineering decisions and explicitly rejected/superseded paths so future agents do not re-litigate or undo them. Legacy Phase 1 ADRs also live in [docs/decisions/](../decisions/).

## 1. Accepted Permanent Architectural Decisions

| ID | Decision | Rationale / Enforcement |
|---|---|---|
| `DEC-001` | **Go is the single authoritative engine** (`pkg/engine/`, `internal/`) | Eliminates dual-logic drift across Studio UI, CLI, REST, MCP, and WASM; JS is a thin presentation adapter (`TestPhase1ArchitecturalInvariants`). See [ADR-004](./decisions/ADR-004-go-authoritative-and-native-scripting.md). |
| `DEC-002` | **Preserve existing functionality across stages** | Stages 16–27 remain backward-compatible with `.sva` v1.0.0, SQLite v1.2.0 projects, and 122 Node regression scenarios. |
| `DEC-003` | **External Agent Skill evolves with the engine** (`AGENTS.md` §21) | `skills/svg-animator/` is embedded into the binary and CI-tested for endpoint, MCP-tool, and YAML-example parity so external AIs never reverse-engineer `js/*.js`. See [ADR-005](./decisions/ADR-005-remote-ai-skill-and-streaming-export.md). |
| `DEC-004` | **AI Recovery Knowledge Base evolves with implementation** (`AGENTS.md` §22) | `docs/ai-recovery/` is validated by `internal/recoverycheck` and kept separate from the public external skill bundle. |
| `DEC-005` | **Direct HTTP streaming is the default remote export mode** | Prevents unbounded server disk growth on Kiwiberry; internal scratch is cleaned up per request. |
| `DEC-006` | **Temporary artifacts require bounded storage, TTL & zero disk fallback** | `output_storage.temp_dir` (e.g. Linux `tmpfs`) enforces `temp_max_bytes` → HTTP `507 TEMP_STORAGE_FULL`; scratch storage is kept separate. |
| `DEC-007` | **Persistent server outputs require admin-approved named destinations** | Prevents arbitrary remote path writes and path traversal (`400 INVALID_DESTINATION` / `UNSAFE_PATH`). |
| `DEC-008` | **Local-first with conservative network access defaults** | Workflow execution & HTTP MCP require scoped Bearer tokens; public internet/Cloudflare exposure requires explicit owner approval and security design. |
| `DEC-009` | **Windows requires real Hazelnut runtime verification** | Cross-compilation and `go vet` do not catch Windows-only runtime bugs (e.g. WinGet `Gyan.FFmpeg` 8.x removing `-filter_complex_script`, Windows Credential Manager behavior). See [ADR-006](./decisions/ADR-006-dependency-non-bundling-and-verification-discipline.md). |
| `DEC-010` | **macOS runtime remains explicitly unverified** | No macOS host exists in the test lab; never claim macOS runtime verification. |
| `DEC-011` | **Optional FFmpeg & Chromium/Edge are accepted but never bundled** | Keeps Studio lightweight and licence-clean; Windows installer presents explicit independent consent & licensing pages (`THIRD_PARTY_NOTICES.md`). |
| `DEC-012` | **Compiled Go applets are bounded in-process extensions, not replacements or RCE** | Active `/api/agent/v1/applets*` and `pkg/engine/applets/` execute only registered compiled-in Go applets with typed schemas, no filesystem/network/subprocess access, and zero runtime compilation (`stage33-compiled-go-applets`). |
| `DEC-013` | **Production deployment, merges & releases require explicit owner approval** | Kiwiberry `:8088`, `main` merges, release tags, and public routing are never altered autonomously. |

## 2. Rejected & Superseded Directions (Do NOT Reintroduce)

| Rejected Direction | Why Rejected / Superseded |
|---|---|
| **Generic template-driven website builder** | Out of scope; Studio is a precision vector/animation/widget/diagram engineering engine, not a generic CMS/site builder. |
| **Making graphical or workflow logic browser-JavaScript-only** | Breaks headless CLI, remote AI REST/MCP execution, deterministic Go SVG compilation, and Windows/Linux parity. |
| **Relying on external Bash, Python, WSL, or Git Bash for normal workflows** | Breaks standard Windows desktop installations; replaced by native Go `slideshow.build` and `sva-remote` (`CGO_ENABLED=0`). |
| **Requiring external AIs to inspect/reverse-engineer `js/*.js`** | Fragile and context-wasteful; replaced by `/api/agent/v1/discovery`, `/openapi.json`, and embedded `skills/svg-animator/`. |
| **Treating a green build or schema check as proof of visual/runtime correctness** | Disproven repeatedly (e.g. Project 36 `overlays[]`, 0-byte widget ZIP, Core Router `breathe` CSS transform bug, WinGet FFmpeg 8.x flag removal). |
| **Assuming complex SVG dashboards adapt to phones via naive uniform scaling** | Destroys legibility and touch targets; future responsive composition requires explicit layout/breakpoint rules. |
| **Plaintext Windows credential fallback** | Weakens OS security boundary; removed in Stage 21-M3 hardening. |

## Detailed ADRs

- [decisions/INDEX.md](./decisions/INDEX.md)
- [decisions/ADR-004-go-authoritative-and-native-scripting.md](./decisions/ADR-004-go-authoritative-and-native-scripting.md)
- [decisions/ADR-005-remote-ai-skill-and-streaming-export.md](./decisions/ADR-005-remote-ai-skill-and-streaming-export.md)
- [decisions/ADR-006-dependency-non-bundling-and-verification-discipline.md](./decisions/ADR-006-dependency-non-bundling-and-verification-discipline.md)
