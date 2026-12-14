# Stage 25 — Execution, Selective Refinement & Validation Results

## 1. End-to-End Generation Metrics
- **Authoring Mode:** Strictly isolated external AI subagent restricted to `docs/ai-widget-integration/` and public REST discovery endpoints (`/api/workflow/v1/skills`, `/api/workflow/v1/schema`).
- **Workspace Scale:** 16 YAML scripts (`master.yaml` + 15 child scripts), 5 original static SVG icons, 6 reusable parametric components, **126 executed tasks**, **21 active generated outputs** (`19` SVGs + `router-core-01.dtpack` + `router-core-01-telemetry.json`, `66,132 bytes`).
- **Post-Merge Reproducibility Check (`main` `db91d11`):**
  - `-workflow-validate`: `valid: true`, `masterSha256: 47355fc1eb8145598364d78fb8ab39a386828aa3e798020a9006f94500c68aca`.
  - Unapproved `-workflow-run`: cleanly blocked with `APPROVAL_REQUIRED`.
  - Approved `-workflow-run`: **126 / 126 tasks PASS**, generating all **21** outputs (`19` SVGs) and **6** reusable components.
  - Selective stage rerun (`-workflow-rerun -workflow-target stage:telemetry/cpu-gauge -workflow-approve -workflow-supersede`): **only** `inst-cpu-gauge-primary` and `inst-cpu-gauge-compact` incremented to `v2`; all **19** other outputs remained at `v1` with byte-identical SHA-256 hashes.

---

## 2. Three End-User Refinement Exercises (Exact SHA-256 Proofs)

Full machine-readable ledger: `manifests/refinement-evidence.json`.

| Refinement | User Request | Gate | Runtime | Regenerated Outputs | Unaffected Outputs (Byte-Identical) | Visual Proof |
|---|---|---|---|---|---|---|
| **Revision A** | Global theme upgrade `v1.0.0 → v2.0.0` (Cyan `#22d3ee` → Emerald-Gold `#10b981`/`#fbbf24`) | HTTP 428 enforced | `2693.4 ms` | **21 / 21** | 0 (intentional global theme refresh) | `screenshots/revA-before-header.png` → `screenshots/revA-after-header.png` |
| **Revision B** | Redesign `network.router-widget` `v1.0.0 → v1.1.0` (chamfered rect → 8-sided octagon + `5.2s` perimeter tracer) | HTTP 428 enforced | `728.4 ms` | **4 / 21** (`router-core-01.svg` `facfd3a2... → 0828c100...`, `router-edge-02.svg`, `.dtpack`, `-telemetry.json`) | **17 / 21** (servers, switch, firewall, nav buttons, gauges, indicators) | `screenshots/revB-before-router.png` → `screenshots/revB-after-router.png` |
| **Revision C** | Refine ONLY `cpu-gauge-primary` (`"CORE CPU"`, `240×240`, `91%`, `#f59e0b` amber border) | HTTP 428 enforced | `303.4 ms` | **1 / 21** (`cpu-gauge-primary.svg` `f0dafa86... → afb4a69b...`) | **20 / 21** (including sibling `mem-gauge-primary.svg` `bbd5feb1...`) | `screenshots/revC-before-cpu.png` → `screenshots/revC-after-cpu.png` |

- **Version History & Rollback Verified:** `GET /compare` (`v4` vs `v5`) and `POST /restore` (`v5 → v4 → v5`) preserved immutable historical artifacts cleanly.

---

## 3. Live Browser, Accessibility & Digital Twin Validation

- **Windows 11 Chrome Live DOM Check (Hazelnut `192.168.111.20`):**
  - `mountedSVGs: 26` (all 19 custom widgets + embedded icons), `0` console errors.
  - Accessibility: `ariaHiddenSVGs: 19`, `accessibleButtons: 9` (native `<button aria-label>`), `ariaLiveRegions: 5` (`aria-live="polite"`), `prefers-reduced-motion` + manual Reduced Motion toggle.
  - External telemetry binding: setting `cpuSlider.value = 97` updated the mounted SVG gauge readout live to `"97%"` without regenerating SVG files.
- **Digital Twin `0.5.0-rc1` (`68a0e4a`) Interoperability (Post-Merge `db91d11`):**
  - `dt-designer`: `dtpack.LoadFile` + `sceneexport.ImportPackage` imported `router-core-01.dtpack` — **PASS** (`0.013 s`).
  - `dt-presenter`: `ValidateAndExtractSVGWithAssets` validated **19 / 19** website SVGs (`safeSvgCompatible=true`) — **PASS** (`0.009 s`).
