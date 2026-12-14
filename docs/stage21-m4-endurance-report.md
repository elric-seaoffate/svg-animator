# Stage 21-M4 — Extended AI Generation, Creative Quality, Regression & Endurance Report

**Project:** SVG Animator Studio (`v1.3.0` / Stage 21-M4)  
**Development Branch:** `stage21-m4-endurance` (branched from `stage21-ai-authoring` `83cda07`)  
**Status:** **ENDURANCE & REGRESSION VERIFIED — AWAITING OWNER VISUAL ACCEPTANCE & MERGE APPROVAL**  
**Baseline Preserved:** `main` (`7784440`), Stage 20-M3 verified Windows installer/ZIP (`release/v1.3.0/`), and Kiwiberry production (`192.168.100.40:8088`) remain completely untouched.

---

## 1. Executive Summary

Stage 21-M4 built and executed a repeatable, authoritative Go-engine endurance and creative quality harness (`cmd/ai-endurance-lab`) alongside a 50-export live Windows 11 media-rendering verification script (`scripts/verify-stage21-m4-windows.ps1`) on Hazelnut (`192.168.111.20`).

- **Initial Run (`run1-initial`):** Executed 300 distinct scenarios and immediately exposed **2 real defects** (`60` scenario failures: `40x` in Category C and `20x` in Category D).
- **Defect Resolution:** Fixed both underlying root causes (`DEF-M4-001` in `pkg/engine/scene/` and `DEF-M4-002` in `internal/ai/` + `index.html`), added dedicated Go regression tests, and rebuilt `internal/web/static/wasm/engine.wasm`.
- **Verified Endurance Run (`run2-verified` + 3 Clean-Restart Passes):**
  - **300 / 300 scenarios PASS** (`0 FAIL`, `0 BLOCKED` in offline authoritative harness).
  - **20 / 20 multi-step creative sessions PASS** (`15` progressive steps each = `300` sequential mutations).
  - **215 `.sva` save/reopen cycles**, **235 Undo/Redo cycles**, **25 near-limit large projects**.
  - **50 / 50 real Windows 11 media exports PASS** on Hazelnut (`15` MP4, `15` Animated WebP, `10` APNG, `5` Draft Preview MP4, `5` Multi-Slide Presentation MP4), every single file verified with `ffprobe` + full `ffmpeg` frame decoding + SHA-256 pixel-difference verification, with mid-run clean server restart and **0 leftover Studio or FFmpeg processes**.
- **Real Model-Backed Provider Testing:** **BLOCKED** — no local Ollama daemon (`127.0.0.1:11434` refused) or explicitly authorised cloud API provider is configured in this environment. Deterministic offline generation is strictly labelled `offline_deterministic` / `go_validated_plan` and is never presented as model-backed generation.

---

## 2. Workload Breakdown (300 Scenarios + 20 Creative Sessions)

| Category | Scenarios | Run 1 (Initial) | Run 2 (Verified) | Source / Mode |
|---|---:|---:|---:|---|
| **A. SVG Scene Generation** | 50 | 50 PASS | **50 PASS** | `offline_deterministic` via Go Engine |
| **B. Animation Effects** (Flows, Glows, Ripples, Low-Load, Camera Rig, Optics) | 50 | 50 PASS | **50 PASS** | `go_validated_plan` via Go Engine |
| **C. Selection-Aware Editing** (incl. 10 stale-plan conflict guards) | 50 | 10 PASS / **40 FAIL** | **50 PASS** | `offline_deterministic` via Go Engine |
| **D. Animated Presentations** (3–20 slides, Camera Rig & transitions) | 50 | 30 PASS / **20 FAIL** | **50 PASS** | `offline_deterministic` via Go Engine |
| **E. Long & Complex Generation** (12–16 nodes, multi-flow, 4–9 slides, near limits) | 50 | 50 PASS | **50 PASS** | `complex_workload` via Go Engine |
| **F. Invalid, Adversarial & Recovery** (XSS, scripts, path traversal, shell cmds, stale rev, timeouts, malformed JSON, >limit) | 50 | 50 PASS | **50 PASS** | `adversarial_security` |
| **Total Distinct Scenarios** | **300** | **240 PASS / 60 FAIL** | **300 PASS / 0 FAIL** | — |
| **Multi-Step Creative Sessions** (15 progressive steps each) | **20** | 20 PASS | **20 PASS** | Progressive Go Engine workflow |

---

## 3. Structured Defect Register

| Defect ID | Severity | Subsystem | Reproduction Scenario | Expected Result | Actual Result (Run 1) | Root Cause | Fix & Regression Test | Verification |
|---|---|---|---|---|---|---|---|---|
| **DEF-M4-001** | **High** | Core Go Engine (`pkg/engine/scene/scene.go`, `pkg/engine/scene/ai_apply.go`) | Category C (`C-01`..`C-50`): Create nodes with custom `Fill`/`Stroke` and apply selection-aware `node.update` / `node.create` AI plans. | Custom `Fill`, `Stroke`, and `Animation` values are preserved on both `CreateNode` and `ApplyAIPlan`, and unselected nodes remain untouched. | `40/50` Category C scenarios failed: `CreateNode` overwrote `Fill`/`Stroke` with default `#161b22`/`#58a6ff` whenever `FillColor`/`StrokeColor` were unset; `ai_apply.go` only set `Fill`/`Stroke`/`Animation` without syncing `FillColor`/`StrokeColor`/`Anim`. | Dual legacy/modern field desynchronisation (`Fill`↔`FillColor`, `Stroke`↔`StrokeColor`, `Animation`↔`Anim`) in `Scene.CreateNode` and `Scene.executeAIAction`. | Synced both field pairs in `Scene.CreateNode` and `Scene.executeAIAction` (`ActionNodeCreate`, `ActionNodeUpdate`); rebuilt `engine.wasm`. Added `TestApplyAIPlan_PreservesNodeColorsAndAnimation`. | **PASS** — `50/50` Category C scenarios + unit test + 108 Node WASM regressions PASS. |
| **DEF-M4-002** | **Medium** | AI Presentation Proposer & UI (`internal/ai/presentation_propose.go`, `internal/web/static/index.html`) | Category D (`D-31`..`D-50`): Request animated presentations with `13..20` slides (within `engineai.MaxSlidesPerPlan = 20`). | Generate the requested `13..20` editable slides with unique titles. | `20/50` Category D scenarios failed: `requested 13..20 slides, got 12 slides`. | `PresentationProposalRequest.Normalize()` hard-capped `SlideCount` at `12` and `#aiPresSlideCountInput` had `max="12"`, diverging from authoritative `engineai.MaxSlidesPerPlan = 20`. | Updated `Normalize()` to cap at `engineai.MaxSlidesPerPlan` (`20`), added `(Part N)` disambiguation for repeated cycle titles, and updated `#aiPresSlideCountInput` to `1–20`. Added `TestOfflineProposePresentation_SupportsUpTo20Slides`. | **PASS** — `50/50` Category D scenarios + unit test PASS. |

---

## 4. Creative Quality Assessment Framework

Automated heuristic quality scoring (0–100 scale) evaluated every generated scene and presentation across six objective dimensions:

| Dimension | Max Points | Automated Check Criteria | Run 2 Avg |
|---|---:|---|---:|
| Prompt Adherence | 20 | Expected object/slide count and structural targets present | 20.0 / 20 |
| Layout & Overlap | 20 | Pairwise bounding-box overlap detection across all generated nodes | 20.0 / 20 |
| Canvas Bounds | 15 | All node centres and geometry stay within visible canvas bounds | 15.0 / 15 |
| Contrast & Legibility | 15 | WCAG 2.1 relative luminance contrast ratio (`>= 4.5:1`) between fill & text | 15.0 / 15 |
| Timing Validity | 15 | Positive, finite animation/slide durations and transition bounds | 15.0 / 15 |
| Editability & `.sva` Integrity | 15 | Full `.sva` ZIP encode/decode round-trip with zero object/slide loss | 15.0 / 15 |
| **Total Heuristic Score** | **100** | — | **100.00 / 100** |

> **Note:** Automated heuristic scores confirm structural correctness, non-overlapping placement, legible WCAG contrast, and `.sva` fidelity. They are explicitly distinct from **Owner Visual Acceptance**, which remains pending human review of rendered previews and live Studio desktop inspection.

---

## 5. Performance, Latency & Clean-Restart Stability (Linux — Blackgrape)

Three consecutive clean-restart runs of `go run ./cmd/ai-endurance-lab` (`300` scenarios + `20` sessions + `215` `.sva` cycles + `235` Undo/Redo cycles + `25` large projects per pass):

| Pass | Scenarios | Sessions | Latency p50 | Latency p95 | Latency Max | Heap Before → Mid → After | Wall Time |
|---|---|---|---:|---:|---:|---|---:|
| Verified Run (`run2-verified`) | 300/300 PASS | 20/20 PASS | 0.34 ms | 1.24 ms | 1.74 ms | 0.21 → 0.59 → 1.46 MB | 0.16 s |
| Clean Restart Pass 1 | 300/300 PASS | 20/20 PASS | 0.34 ms | 1.52 ms | 10.32 ms | 0.21 → 0.59 → 1.48 MB | 0.20 s |
| Clean Restart Pass 2 | 300/300 PASS | 20/20 PASS | 0.37 ms | 1.52 ms | 8.45 ms | 0.21 → 0.59 → 0.68 MB | 0.19 s |
| Clean Restart Pass 3 | 300/300 PASS | 20/20 PASS | 0.35 ms | 1.51 ms | 12.19 ms | 0.21 → 0.59 → 1.46 MB | 0.20 s |

No memory growth, goroutine leaks, or state corruption occurred across repeated runs.

---

## 6. Windows 11 Live 50-Export Endurance Verification (Hazelnut — `192.168.111.20`)

Executed `scripts/verify-stage21-m4-windows.ps1` against the cross-compiled `svg-animator-console.exe` running in native Windows desktop mode (dynamic loopback ports `127.0.0.1:49756` → mid-run clean restart → `127.0.0.1:55983`) using real headless Chrome + WinGet `Gyan.FFmpeg 9.1`:

- **Windows AI Proposal APIs:** `/api/ai/propose` (`sceneValid=True`), `/api/ai/propose-presentation` (`presValid=True`, `15` actions).
- **Total Real Media Exports:** **50 / 50 PASS | 0 FAIL**:
  - `15` MP4 exports (`~2.0s` each, `18` decoded frames, `ffprobe` valid, SHA-256 frame-diff confirmed)
  - `15` Animated WebP exports (`~2.2–2.6s` each, `18` decoded frames, `ffprobe` valid, SHA-256 frame-diff confirmed)
  - `10` APNG exports (`~2.15s` each, `18` decoded frames, `ffprobe` valid, frame timing/count & SHA-256 frame-diff confirmed)
  - `5` Draft Preview MP4 exports (verified with `ffprobe` + decoded frame-diff)
  - `5` Multi-Slide Presentation MP4 exports (`24` decoded frames, `~2.17s` each, `ffprobe` valid + decoded frame-diff confirmed)
- **Mid-Run Clean Server Restart:** Performed before export #26; Studio cleanly bound new loopback port `127.0.0.1:55983` and completed exports #26–#50 with zero errors.
- **Process Cleanup:** `Leftover Studio: 0 | Leftover FFmpeg: 0`.
- **Report & Decoded Preview Frames on Hazelnut:** `C:\Users\svg\Downloads\sva-m4-endurance\run\windows-50-exports-report.json` and `C:\Users\svg\Downloads\sva-m4-endurance\run\previews\preview_01..04.png`.

---

## 7. Full Regression Suite Results

- **Go Static Analysis:** `go vet ./pkg/engine/... ./internal/... ./cmd/...` (Linux) and `GOOS=windows GOARCH=amd64 go vet ./pkg/engine/... ./internal/... ./cmd/svg-animator` (Windows) — **PASSED (0 warnings)**.
- **Go Unit Tests:** `go test ./pkg/engine/... ./internal/...` — **ALL PACKAGES PASSED** (including new `TestApplyAIPlan_PreservesNodeColorsAndAnimation` and `TestOfflineProposePresentation_SupportsUpTo20Slides`).
- **Node/WASM Regression Harness:** `node scripts/regression-harness.js` — **108 / 108 scenarios PASSED**.
- **Stage 20-M3 Installer & Dependency Gating:** Preserved intact; `release/v1.3.0/` verified artifacts untouched.

---

## 8. Outstanding Items & Merge Gate

1. **Real Model-Backed Provider Testing:** `BLOCKED` (no local Ollama or authorised remote AI API provider configured).
2. **Owner Visual Acceptance:** Required on Hazelnut desktop UI (or via the 4 decoded PNG preview frames on Hazelnut) and explicit owner approval before merging `stage21-m4-endurance` / `stage21-ai-authoring` to `main` or publishing any release tag.
