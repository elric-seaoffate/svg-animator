# Stage 36A.2 — Integration Baseline, Cumulative Lineage & Dependency Audit

**Audit Date:** `2027-01-01` (UTC)  
**Branch:** `stage36a2-release-readiness`  
**Cumulative Base:** `main` @ `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af` (Public Release `v1.4.1` @ `2d95af9d46c0c1847b60e4fef2822280be6ceb76`)  
**Parent Branch:** `stage36a1-security-assurance` @ `540976a7a157953482b712989b78029f014734aa` (descending from `stage36a-maintainability-audit` @ `6f444f3045600f2ae01a1b216970eaf1b912c585`)  
**Candidate Code Commit:** `754cbca` (`6155e6f` → `4b3cd3d` → `754cbca`)  

---

## 1. Verified Git Lineage & Protected References

All protected references were verified prior to starting Stage 36A.2 and remain completely untouched:

| Reference | Commit SHA | Status |
|---|---|---|
| `main` (local, `origin`, `gitea`, `github`) | `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af` | **UNTOUCHED** (awaiting explicit owner `--no-ff` merge approval) |
| Tag `v1.4.1` (annotated → commit) | `7ae0c013...` → `2d95af9d46c0c1847b60e4fef2822280be6ceb76` | **IMMUTABLE / UNTOUCHED** |
| Tag `v1.4.0` (annotated → commit) | `d681caa3...` → `34809bf` | **IMMUTABLE / UNTOUCHED** |
| `stage36a-maintainability-audit` | `6f444f3045600f2ae01a1b216970eaf1b912c585` | **PRESERVED / UNTOUCHED** |
| `stage36a1-security-assurance` | `540976a7a157953482b712989b78029f014734aa` | **PRESERVED / UNTOUCHED** |
| `stage36a2-release-readiness` | `754cbca` (+ Checkpoint 2/3 docs) | **ACTIVE CANDIDATE** (final integration assurance & `v1.4.2` readiness) |

---

## 2. Live Production-Adjacent Installations (Verified Untouched)

| Host | Running Version | Process | Status |
|---|---|---|---|
| **Kiwiberry** (`192.168.100.40:8088`) | `v1.4.0-rc3` (`167c42f`) | `PID 2352304` (uptime `3-04:42:43`) | **UNTOUCHED** (all 18 projects preserved) |
| **Hazelnut** (`192.168.111.20`, `C:\SVGAnimator\`) | `v1.4.0-rc3` (`167c42f`) | `PID 324` (started `29/12/2026 06:23:04`) | **UNTOUCHED** (all 5 DB projects preserved) |

---

## 3. Cumulative Integration Diff Inspection (`main..754cbca`)

Inspecting the full cumulative diff across Stage 36A (`5c9790c`..`6f444f3`), Stage 36A.1 (`3a846f0`..`540976a`), and Stage 36A.2 (`6155e6f`..`754cbca`):

- **Scope:** `161` files changed (`+9,857 / -1,150` lines prior to Stage 36A.2 dossier) — strictly defect remediation, security hardening, regression tests, CI/packaging hygiene, and audit/roadmap documentation.
- **Zero Structural Refactoring Started:** None of the 14 deferred Stage 36B items (`DEBT-01..DEBT-14`) were started.
- **Zero New Third-Party Dependencies or Licence Changes:**
  - `git diff --stat main..754cbca -- go.mod go.sum THIRD_PARTY_NOTICES* LICENSE* packaging/` returned **0 changed lines**.
  - Go toolchain baseline remains `go1.26.0`, `CGO_ENABLED=0`.
- **Version Metadata Discipline:** All version defaults (`cmd/svg-animator/main.go`, `cmd/sva-remote/main.go`, `packaging/windows/svg-animator.iss`, `.github/workflows/build-*.yml`, `scripts/build-release.sh`, `scripts/build-windows-installer.ps1`) cleanly remain at `1.4.1` on `stage36a2-release-readiness` until the owner approves the `v1.4.2` version bump and release.

---

## 4. Stage 36A.2 Cumulative Integration Fixes (`6155e6f`, `4b3cd3d`, `754cbca`)

During cumulative integration inspection of overlapping Stage 36A and Stage 36A.1 patches, five targeted integration polish items were discovered and cleanly resolved:

| Fix ID | Commit | Affected Files | Integration Defect & Resolution | Verification |
|---|---|---|---|---|
| `S36A2-INT-01` | `6155e6f` | `pkg/engine/scene/dt_compat.go`, `pkg/engine/scene/stage36a1_dt_archive_test.go` | Stage 36A.1 Round 2 migrated `ValidateWidgetPackageDTCompatibility` to `xml.NewDecoder` (`D-ASSURE-MED-02`), inadvertently omitting `button`, `set`, `animatecolor`, `handler`, `listener` from `blockedWidgetTags` and `file:`/`\\` normalization + `;`/`,` MIME delimiter check on `data:image/*` (flagged by Reviewer D `OBS-LOW-01`). Restored full parity with `ValidateDTSafeSceneSVG` and `sanitizeSVGMarkup`. | `TestStage36A1_D_HIGH04_DTCompatRejectsArchiveAbuseAndDisguisedScripts` (`stage36a1_dt_archive_test.go:10,88-90`, `-race` PASS) |
| `S36A2-INT-02` | `6155e6f` | `pkg/engine/scene/widget.go`, `pkg/engine/scene/stage36a1_widget_security_test.go` | `IsolateSVGWidget` capped its strictly length-decreasing `<script>`-stripping fixed-point loop at `pass < 8` (Reviewer A observation). Removed arbitrary cap (`for pass := 0; ; pass++`) so arbitrarily nested `<scr<script>ipt>` reconstructions converge to a guaranteed fixed point (bounded by input length). | `TestStage36A1_PostReviewA2_A5_IsolateScriptReconstructionAndLiteColors` (`stage36a1_widget_security_test.go:110-119`, 10-layer nesting, `-race` PASS) |
| `S36A2-INT-03` | `6155e6f` | `internal/web/server.go`, `internal/web/agent_api.go` | `/api/export` (lines `1725`, `1783`) and `/api/agent/v1/export` (line `1044`) returned raw FFmpeg/rasterizer error strings in HTTP 500 bodies (Reviewer D `OBS-LOW-02`), inconsistent with `/api/export/audio/inspect` and `slideshow.go`. Logged raw stderr server-side (`os.Stderr`) and returned generic `"Rasterizer export failed"`. | `internal/web` full `-race` PASS + live Kiwiberry MP4/HLS checks |
| `S36A2-INT-04` | `4b3cd3d`, `754cbca` | `internal/web/static/widget-runtime-manifest.json`, `internal/web/static/wasm/engine.wasm` | Synchronised `widget-runtime-manifest.json` (`1.2.1`, 63 verified properties, `svg-widget.js` SHA-256 `cd40731b34ec358873be3f2d50de34081841dc139bed553a852711730a25428b`) and rebuilt `engine.wasm` via canonical `./scripts/build-wasm.sh` (`-trimpath -buildvcs=false -ldflags="-s -w"`, SHA-256 `e8b14c10ef1f1ecb8d0749c83d9e6c592cfa55202299209c42be8ec3add34d5a`), guaranteeing bit-for-bit parity with `scripts/build-release.sh`. | `TestStage36A_RuntimeManifestAndNoticesParity`, `verify-architecture.sh`, `139/139` Node/WASM PASS, isolated Linux `build-release.sh` parity verified |
| `S36A2-INT-05` | `6155e6f` | `.github/workflows/build-windows-installer.yml` | Manual workflow dispatch inputs with a leading `v` (e.g., `v1.4.2`) were not normalized identically to `build-distributions.yml` (Reviewer E `POST-E-04`). Added `$ver = $ver -replace '^v', ''` normalization. | Static workflow audit + `scripts/verify-distribution.sh` |

---

## 5. Rebuilt Deterministic Artifacts (`754cbca`)

| Artifact | Canonical Build Command | SHA-256 |
|---|---|---|
| `internal/web/static/wasm/engine.wasm` | `./scripts/build-wasm.sh` (`GOOS=js GOARCH=wasm CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags="-s -w"`) | `e8b14c10ef1f1ecb8d0749c83d9e6c592cfa55202299209c42be8ec3add34d5a` |
| `internal/web/static/js/svg-widget.js` | Embedded runtime (`1.2.1`, 63 verified properties) | `cd40731b34ec358873be3f2d50de34081841dc139bed553a852711730a25428b` |
| Embedded Agent Skill Bundle ZIP | `-export-skill-bundle` (bit-for-bit identical across Linux AMD64 & Windows 11 AMD64) | `59c7c99c8d720ea5ad78d8178a0e108a388584138517655e2b0e2a4511cd869d` |
