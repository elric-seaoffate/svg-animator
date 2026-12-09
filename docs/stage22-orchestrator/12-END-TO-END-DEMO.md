# 12 — End-to-End Integrated Demonstrations Specification (WS-6)

## Objective
Prove the complete Stage 22 architecture end-to-end through the published external HTTP REST API, CLI, and MCP stdio interface (plus real Digital Twin cross-repo ingestion) using the **Fantasy Sci-Fi Network Monitoring GUI Asset Library** and **`network.hex-status-gauge`** (20+ instances).

## Required Demonstration Assets (`examples/stage22-fantasy-scifi-netmon/`)
- **Theme:** `fantasy-sci-fi` (dark navy `#070b14`/`#0f172a`, luminous cyan `#38bdf8`, emerald `#22c55e`, amber `#f59e0b`, crimson `#ef4444`).
- **Assets (`assets/`):** 6 original vector SVG icons (`router.svg`, `server.svg`, `switch.svg`, `firewall.svg`, `warning.svg`, `dashboard.svg`).
- **Subproject 1 — Main Menu (7 tasks):** background, navigation panel, Dashboard, Devices, Topology, Alerts, Settings buttons.
- **Subproject 2 — Reusable Components & 20 Gauge Instances:**
  - `scifi.angled-panel` (chamfered/notched HUD panel).
  - `network.hex-status-gauge` (`v1.0.0`): configurable polygonal outer body (default hexagon `sides: 6`), inner `gauge-lite`, `text-lite` label, status indicator, outer polygonal `perimeter-tracer`, optional `glow`/`pulse`; exposing `sides`, `width`, `height`, `labelText`, `gaugeValue`, `mainColor`, `accentColor`, `tracerSpeed`, `glowEnabled`, `animationEnabled`.
  - Router, Server, Switch, Firewall status widgets, Circular utilisation gauge, Animated warning indicator, Network traffic indicator.
  - **20 independent instances** (`hex-gauge-01`..`hex-gauge-20`) with distinct labels, gauge values, polygon sides (`5`/`6`/`8`), sizes, and colours.
- **Subproject 3 & 4 — Animations & Exports:** outer perimeter tracers, glow pulses, connection flows, status indicators, standalone SVGs, Stage 16F Widget Packages, DT `dt-scene-v1` Safe-SVGs + `.dtpack` archive, and `output-manifest.json`.

## Mandatory Refinement Proofs (Verified via SHA-256 Hashes & SQLite History)
1. **Master Component Upgrade (`v1.0.0 → v1.1.0`):** Add decorative inner HUD ring to `network.hex-status-gauge`, selectively rerun `component:network.hex-status-gauge`, confirm all 20 instances upgrade with 100% override preservation while Main Menu and unrelated device cards retain byte-identical SHA-256 hashes.
2. **Single-Instance & Router Widget Selective Rerun + Version Restore:** Revise ONLY `hex-gauge-07` and `router-status-widget`, rerun only those tasks, prove unrelated outputs unchanged, confirm downstream export manifest flagged `stale: true`, regenerate manifest, verify `RestoreVersion(v1)` & re-promotion, and verify full SQLite restart recovery.
3. **Real DT Cross-Repo Ingestion:** Load the generated `.dtpack` and DT-Safe SVGs directly through `nigel/digital-twin` (`68a0e4a`) `pkg/dtpack.LoadFile`, `sceneexport.ImportPackage`, and `dt-presenter` `ValidateAndExtractSVGWithAssets`.
