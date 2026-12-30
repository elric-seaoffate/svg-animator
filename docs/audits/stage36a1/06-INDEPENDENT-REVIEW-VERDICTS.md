# Stage 36A.1 — Independent Review Verdicts

**Audit Date:** `2026-12-30` (UTC)  
**Final Verified Code Commit:** `4685e88576c456f92dede19a66effa4d3ce90490` on `stage36a1-security-assurance`

---

## 1. Round 1 — Adversarial Discovery Panel (Against Preserved Stage 36A Baseline `6f444f3`)

Five independent read-only `research` reviewers audited `stage36a-maintainability-audit` (`6f444f3`) with an adversarial mandate to break every Stage 36A fix and adjacent boundary:

| Reviewer | Agent ID | Domain | Round 1 Findings | Remediation Commits |
|---|---|---|---|---|
| **Reviewer A** | `bc8a1344` | SVG, DOM, Widget & Browser Security | `3` CRITICAL (`ADV-A-01..03`), `7` HIGH (`ADV-A-04..10`), `3` MEDIUM (`ADV-A-11..13`), `1` LOW (`ADV-A-14`) | `3a846f0` |
| **Reviewer B** | `8d598952` | Go Concurrency, Locking & Resource Ownership | `7` HIGH (`ADV-B-01..07`), `5` MEDIUM (`ADV-B-08..12`), `1` LOW/MED (`ADV-B-13`) | `381baf3`, `e406aad` |
| **Reviewer C** | `c4903969` | Workflows, Applets, AI & API Security | `4` HIGH (`C-SEC-01..04`), `4` MEDIUM (`C-SEC-05..08`), `2` LOW (`C-SEC-09..10`) | `e406aad` |
| **Reviewer D** | `4da81759` | Storage, Import/Export, FFmpeg & Platform Security | `5` HIGH (`D-HIGH-01..05`), `5` MEDIUM (`D-MED-01..05`), `1` grouped LOW (`D-LOW-01`) | `381baf3`, `e406aad` |
| **Reviewer E** | `ae4c4bd5` | Fix Completeness, Regression Coverage, CI & Packaging | `4` HIGH (`REV-E-01..04`), `5` MEDIUM (`REV-E-05..09`), `5` LOW (`REV-E-10..14`) | `3a846f0`, `381baf3`, `e406aad` |

---

## 2. Round 2 — Final Independent Post-Fix Assurance Panel (Initial Audit of `995da54` → Re-Verification of `4685e88`)

Five fresh independent read-only `research` reviewers audited the Stage 36A.1 corrected tree at Checkpoint 4 (`995da54`). Four reviewers (**A**, **B**, **C**, **D**) exercised genuine adversarial independence and returned **`CHANGES REQUIRED`** on **4 HIGH** and **7 MEDIUM** residual bypasses/gaps (while Reviewer **E** returned **`APPROVED WITH OBSERVATIONS`** with `0 CRIT / 0 HIGH / 0 MED / 5 LOW`).

Every single one of those **4 HIGH**, **7 MEDIUM**, and key **LOW** findings was remediated and regression-tested in commit **`4685e88`** (rebuilding `widget-runtime-manifest.json` `cd40731b...` and `engine.wasm` `827e54a6...`, passing 21/21 Go `-count=1` & `-race`, 3-OS `go vet`, `shellcheck`, `verify-architecture.sh`, and strict 139/139 Node/WASM). Reviewers **A**, **B**, **C**, and **D** then independently re-verified `4685e88` and upgraded to **5/5 sign-off with ZERO Critical, ZERO High, and ZERO Medium findings**:

| Reviewer | Agent ID | Domain | Pass 1 (`995da54`) | Pass 2 Final (`4685e88`) | Final Counts (`C / H / M / L`) | Final Verdict |
|---|---|---|---|---|---|---|
| **Final Reviewer A** | `ea3be1ab` | SVG, DOM, Widget Runtime & Browser Security | `CHANGES REQUIRED` (`0 / 3 / 2 / 2`: `<style>` chunk-splitting, `IsolateSVGWidget` script reconstruction & `<svg:script>`, `injectDeckIntoSVG` XSS, `paramDef.type` bypass, `CompileSVG` lite colors) | All 6 items verified fixed (`go test -race` + live Node exploit replay) | `0 / 0 / 0 / 1` | **`APPROVED WITH OBSERVATIONS`** |
| **Final Reviewer B** | `34dcdc44` | Go Concurrency, Locking & Resource Ownership | `CHANGES REQUIRED` (`0 / 0 / 1 / 4`: `MED-B-01` `ExecuteWorkspace`/`ResumeRun` `LockCanonicalDirContext`) | `MED-B-01`, `LOW-B-02` (slides), `LOW-B-03`, `LOW-B-04` verified fixed | `0 / 0 / 0 / 2` | **`APPROVED WITH OBSERVATIONS`** |
| **Final Reviewer C** | `a61b6093` | Workflows, Applets, AI & API Security | `CHANGES REQUIRED` (`0 / 0 / 2 / 2`: `C-REV-01` `GET /components`/async/MCP `InitWorkspace`, `C-REV-02` `DeleteAPIKey` fail-open, `C-REV-03`, `C-REV-04`) | All 4 items verified fixed (`go test -race` PASS) | `0 / 0 / 0 / 0` | **`APPROVED`** |
| **Final Reviewer D** | `feb27804` | Storage, Import/Export, FFmpeg & Platform Security | `CHANGES REQUIRED` (`0 / 1 / 2 / 4`: `D-ASSURE-HIGH-01` `slideshow.go` demuxers/`-fs`, `D-ASSURE-MED-01` Win32 `CON .svg`, `D-ASSURE-MED-02` `dt_compat` `xml.NewDecoder`, `D-ASSURE-LOW-01..04`) | All 7 items verified fixed | `0 / 0 / 0 / 2` | **`APPROVED WITH OBSERVATIONS`** |
| **Final Reviewer E** | `3ac675f6` | Fix Completeness, Traceability, CI, Packaging & v1.4.2 Readiness | `APPROVED WITH OBSERVATIONS` (`0 / 0 / 0 / 5` on `995da54`; 4 of 5 LOW items also fixed in `4685e88`) | Preserved & improved in `4685e88` | `0 / 0 / 0 / 1` *(residual)* | **`APPROVED WITH OBSERVATIONS`** |

---

## 3. Preserved Non-Blocking LOW Observations (Tracked for Stage 36B Polish)

1. **Reviewer A (`ea3be1ab`) — `pkg/engine/scene/widget.go:76`:** `IsolateSVGWidget` script-stripping fixed-point loop caps at `pass < 8` (defense-in-depth: `sanitizeWidgetSVGMarkup`, `ValidateDTSafeSceneSVG`, and `parseAndSanitizeSVGDocument` independently neutralize scripts); unbounded length-decreasing loop or fail-closed error recommended in Stage 36B.
2. **Reviewer B (`34dcdc44`) — `LOW-B-01` (`pkg/engine/scene/image.go`) & `LOW-B-02` residual (`pkg/engine/scene/component_builder.go:238`):** 8 crop/clip/bake mutators return shallow copies of `Image` (currently marshaled immediately across WASM), and `DefineParametricComponent` copies `ap.Actions` without cloning inner `*bool`/`*float64` pointers.
3. **Reviewer D (`feb27804`) — `OBS-LOW-01` (`pkg/engine/scene/dt_compat.go:325-328,380-385`) & `OBS-LOW-02` (`server.go:1725,1783`, `agent_api.go:1044`):** Restore `button`/`set`/`animatecolor`/`handler`/`listener` & `file:`/`\\` parity entries in `ValidateWidgetPackageDTCompatibility` (already enforced by `ValidateDTSafeSceneSVG` and `sanitizeSVGMarkup`); suppress raw FFmpeg stderr on `/api/export` & `/api/agent/v1/export` HTTP 500s for consistency with `/api/export/audio/inspect` and `slideshow.go`.
4. **Reviewer E (`3ac675f6`) — `POST-E-04`:** Minor non-coreutils fallback in `install-linux-server.sh` when `realpath` is absent, manual dispatch leading-`v` strip in `build-windows-installer.yml`, and static footer text in `verify-architecture.sh`.
