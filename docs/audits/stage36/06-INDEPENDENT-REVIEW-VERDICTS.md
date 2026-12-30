# Stage 36A — Independent Post-Fix Review Verdicts (5-Domain Panel)

**Date:** `2026-12-30` (UTC)  
**Branch Reviewed:** `stage36a-maintainability-audit` (Commits `9a8ffe0`, `54878e3`, `2ec4055`, `1c29bac`, and post-review fix commit `1acfbef`)  
**Review Independence:** Five fresh, read-only `research` subagents with zero write permissions, each auditing its own domain directly against source files, tests, and diffs.

---

## 1. Final Consolidated Verdict Panel

| Reviewer | Domain | Subagent ID | Round 1 Verdict | Round 2 Verdict (Post-`1acfbef`) | Remaining Critical / High / Medium |
|---|---|---|---|---|---|
| **Reviewer A** | Go Engine, Geometry, SVA & Concurrency | `2fa6229d` | **`APPROVED WITH OBSERVATIONS`** | **`APPROVED WITH OBSERVATIONS`** | `0 CRIT` / `0 HIGH` / `0 MED` |
| **Reviewer B** | Browser Studio, WASM Bridge & Widget Runtime | `ade459af` | `CHANGES REQUIRED` (`1H, 2M`) | **`APPROVED`** | `0 CRIT` / `0 HIGH` / `0 MED` |
| **Reviewer C** | Components, Applets, Workflows, AI, MCP & Agent Skill | `eb1e4757` | `CHANGES REQUIRED` (`1H, 2M`) | **`APPROVED WITH OBSERVATIONS`** | `0 CRIT` / `0 HIGH` / `0 MED` |
| **Reviewer D** | Security, Persistence, Rasterizer, Export & Runtime | `68348f77` | **`APPROVED WITH OBSERVATIONS`** | **`APPROVED WITH OBSERVATIONS`** | `0 CRIT` / `0 HIGH` / `0 MED` |
| **Reviewer E** | Build, CI, Distribution, Tests, Docs & Roadmap | `251b76f1` | **`APPROVED WITH OBSERVATIONS`** | **`APPROVED WITH OBSERVATIONS`** | `0 CRIT` / `0 HIGH` / `0 MED` |

**Overall Panel Result:** **5 / 5 APPROVED (`0 CRITICAL`, `0 HIGH`, `0 MEDIUM` remaining across the entire repository).**

---

## 2. Round-1 Findings Caught & Resolved in `1acfbef`

1. **Reviewer B — `H1` / `L3` (`svg-widget.js`):** Replaced `wrapper.innerHTML` mount path with direct sanitized XML DOM `document.importNode(safeRoot, true)` (fail-closed on `<parsererror>`, eliminating XML→HTML5 CDATA mXSS), added HTML integration-point `<style>`/`<script>` stripping, C0/whitespace URI normalization, custom XLink prefix `localName === 'href'` checks, SMIL `attributeName` blocking, `options.prefix` sanitization, re-escaped restored embedded manifests, and sanitized `SVGWidget.create()`. Regenerated `widget-runtime-manifest.json` (`runtimeSha256: 1aab36eb...`). **Re-verified `RESOLVED` by Reviewer B (`APPROVED`).**
2. **Reviewer B — `M1` (`scripts/regression-harness.js`):** Updated Scenario 134 to call `WidgetExportDialog.validate()` unconditionally with `{ code, message }` inspection; expanded Scenario 137 for CDATA mXSS, slash `on*`, unquoted `javascript:`, space-before-`>` `</script >`, and `<iframe>`. **Re-verified `138/138 PASS` independently by Reviewer B.**
3. **Reviewer B — `M2` / `L1` (`engine-bridge.js`, `index.html`):** Aligned all 6 Stage 18 control IDs (`camDelaySlider`/`camDelayNum`, `startXZoomNum`, `endXZoomNum`, `optDelaySlider`/`optDelayNum`, removed nonexistent `canvasGridOpacity*`; Reviewer B independently verified `121/121` synced control IDs exist in `index.html`) and added `role="dialog" aria-modal="true"` to `#saveComponentModal` and `#studioAuthModal`. **Re-verified `RESOLVED`.**
4. **Reviewer C — `H1` (`internal/workflow/executor.go`):** Upgraded `group.create` to resolve both slot names and catalogue-documented `"<type>:<id>"` strings across all 6 `SelectionType` categories, fail closed with `TARGET_NOT_FOUND` on unresolved members (removing silent all-slots catch-all), and persist optional `opacity`/`speed` metadata. Verified by `stage36a_workflow_test.go`. **Re-verified `RESOLVED`.**
5. **Reviewer C — `M2` / `M3` (`skills/svg-animator/references/{digital-twin,graphics}.md`, `internal/web/agent_api.go`, `skills/stage36a_skill_parity_test.go`):** Reconciled `.dtpack` filenames (`dtpack.json`, `scene-manifest.yaml`, `<svgFilename>`), aligned all 18 `primitive.create` kinds, expanded skill parity test to walk all `svg-animator/**/*.md` (including `SKILL.md`) and 3-segment skill IDs, and updated `agent_api.go:969` to pass `sceneKey + ".svg"` to `BuildDTPack` (verified by `TestStage36A_C13_NormalizeDTPackSceneKeyAndFilename`). **Re-verified `RESOLVED`.**
6. **Reviewers D & E Low Polish:** Added `"marker"` shorthand to `svg_sanitize.go:643`, fixed parity test error path text, added trailing-slash normalization to `install-linux-server.sh --purge-data`, and reconciled test-file counts (`11`) and exact test names in `03`/`04`/`05` audit docs.

---

## 3. Remaining Non-Blocking LOW Observations (Tracked for Stage 36B Hygiene)

- **Reviewer A:** Unchecked `s.groups[grp.ID]` write on newly created group in `component_builder.go:407`, `ApplyAIPlan` pre-existing `redoStack` restoration nuance, 32-bit `1<<52` constant assumption in `timeline.go:53` (all supported targets are 64-bit), duplicate size-error append in `dt_compat.go:244/262`.
- **Reviewer B:** Pre-existing `stage.js:1842-1852` `EffectsEngine.computeMultiStopTangents` fallback to linear interpolation (safe to adapt during Stage 36B `stage.js` split).
- **Reviewer C:** `cmd/sva-remote/stage36a_cli_test.go` positional `"call"` arg stops stdlib `flag.FlagSet` before `--tool`, dedicated unit test for `C-04` retry rollback, `SaveStageCheckpoint` disk-failure status handling, singular `"export"` category on `export.dt_telemetry_manifest`, bounded `cmdDownload` non-200 body read.
- **Reviewer D:** CSS child combinator `>` degraded to `/*gt*/` inside `<style>` (fail-safe), `FrameMouldingData` direct-caller validation in `BuildStandaloneSVG`, `limitedBuffer.String()` suffix text `"64 KiB"` when instantiated at `256 KiB`, `fanOutDistributor.Abort()` process kill ordering.
- **Reviewer E:** CI `replace(github.ref_name, 'v', '')` edge case for hypothetical `-dev` tags; adding `./pkg/animlab` & `./internal/effects/...` to Windows CI `go test` list; parameterizing env-gated `session_test.go` lab bind IP.
