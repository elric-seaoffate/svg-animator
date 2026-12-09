# 00 — Master Orchestrator Programme Instructions (Stage 22)

**Orchestrator:** Carbon | **Implementer:** Neon  
**Branch:** `stage22-scriptable-skills` (branched from verified Stage 21 `bd5e1af`)  
**Protected Baselines:** `main` (`7784440`), `stage21-ai-authoring` (`83cda07`), `stage21-m4-endurance` (`bd5e1af`), `release/v1.3.0/` Stage 20-M3 Windows artifacts, Kiwiberry production (`192.168.100.40:8088`), and `nigel/digital-twin` remotes.

## 1. Objective
Deliver the complete SVG Animator Studio Stage 22 engineering programme as one integrated, extensively verified candidate combining:
- Authoritative Go parametric primitive builder, 2D Boolean compound geometry, polygonal `perimeter-tracer`, and pure-Go `Scene.CompileSVG`.
- Four-level reusable component hierarchy (`Primitive → Assembly → Component Definition → Component Instance`) with typed parameter bindings, instance override preservation across master upgrades, and project-scoped skill publication.
- Hierarchical project/subproject/stage/task macro execution, persistent SQLite version history, selective reruns, version comparison, and safe restoration.
- Authenticated local REST API, batch CLI, tested MCP JSON-RPC 2.0 stdio adapter, and Studio Workflow GUI.
- Full Digital Twin (`nigel/digital-twin` `0.5.0-rc1` commit `68a0e4a`) compatibility (`dt-scene-v1` Safe-SVG + `dt-pack-v1` `.dtpack` + Stage 16F Widget Packages) without rewriting DT.
- End-to-end **Fantasy Sci-Fi Network Monitoring GUI Asset Library** & `network.hex-status-gauge` (20+ instances, master upgrade, single-instance selective rerun) verified across Linux, cross-repo DT, Windows GitHub Actions CI, and Hazelnut Windows 11.

## 2. Workstream Order & Quality Gates
| WS | Scope | Gate |
|---|---|---|
| **WS-1** | Persistent orchestrator suite (`00`–`14`, `STATUS`, `DECISIONS`, `DEFECTS`), Architecture Audit, Threat Model, DT Compatibility Matrix | Gate A & B Baseline |
| **WS-2** | Parametric Primitive Builder, 2D Boolean Composition, Polygonal `perimeter-tracer`, Go `Scene.CompileSVG`, WASM parity | Gate A & C |
| **WS-3** | Four-Level Component Builder (`Group.Slots`, `LayoutAnchors`, `InstanceOverrides`, `CompositeDef.ComponentParameters`, `UpgradeComponentInstances`) | Gate A & C |
| **WS-4** | Expanded Go Skill Registry, Dynamic Component Skills, Deterministic Macro Executor, Selective Reruns, DT `.dtpack` Exporter | Gate B & C |
| **WS-5** | Scoped Bearer Auth & Workspace Sandbox, Full REST API, Batch CLI, MCP Stdio Server, Studio Workflow GUI (`js/workflow-studio.js`) | Gate B & D |
| **WS-6** | `Fantasy Sci-Fi Network Monitoring GUI` & `network.hex-status-gauge` x20 End-to-End API/CLI/MCP Demo + Real Cross-Repo DT Verification | Gate D |
| **WS-7** | Code Review, Security Retest, Endurance Campaign, Full Linux/WASM/Node/Windows CI & Hazelnut Verification, BookStack Page 551 & Final Report | Gate E & F |

## 3. Escalation & Recovery Rules
- Maintain `STATUS.md`, `DECISIONS.md`, and `DEFECTS.md` after every workstream commit.
- Never merge into `main`, publish a release tag, modify Kiwiberry production, modify `nigel/digital-twin` remotes, weaken security checks, or incur paid API charges.
- If interrupted, resume directly from `STATUS.md`, `git log -5 --oneline`, and the active workstream prompt document (`01`–`14`).
