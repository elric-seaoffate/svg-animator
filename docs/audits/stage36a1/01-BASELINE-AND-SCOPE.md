# Stage 36A.1 — Baseline, Authority, Scope & Frozen Boundaries

**Audit Date:** `2026-12-30` (UTC)  
**Branch:** `stage36a1-security-assurance` (branched cleanly from preserved Stage 36A baseline `stage36a-maintainability-audit` @ `6f444f3045600f2ae01a1b216970eaf1b912c585`)  
**Scope:** Independent adversarial security assurance, fix-completeness verification, regression testing, and `v1.4.2` maintenance-release readiness evaluation of Stage 36A (`stage36a-maintainability-audit`) and its surrounding attack surfaces.

---

## 1. Verified Git Baseline & Frozen References

| Reference | Commit SHA | Status During Stage 36A.1 |
|---|---|---|
| `main` | `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af` | **UNTOUCHED** (not merged into) |
| `v1.4.1` (immutable GA tag) | `7ae0c013b12ed1db60d3af3862713c3329ba5f7c` → `2d95af9` | **UNTOUCHED** |
| `v1.4.0` (immutable historical tag) | `34809bf` | **UNTOUCHED** |
| `stage36a-maintainability-audit` | `6f444f3045600f2ae01a1b216970eaf1b912c585` | **PRESERVED AS HISTORICAL BASELINE** |
| `stage36a1-security-assurance` | Checkpoints 1 (`3a846f0`), 2 (`381baf3`), 3 (`e406aad`), 4 (docs), 5 (final) | **ACTIVE ASSURANCE BRANCH** |

## 2. Preserved Live Installations (Zero Production Mutation)

- **Kiwiberry (`192.168.100.40:8088`):** `PID 2352304`, `v1.4.0-rc3` (`167c42f`), uptime continuous (`1-16:26:50`), 18 historical projects preserved untouched. All Stage 36A.1 Linux Chrome 155 + FFmpeg tests executed in isolated `/tmp/sva-s36a1-test` on `127.0.0.1:18098` and removed cleanly afterwards.
- **Hazelnut (`192.168.111.20`, `C:\SVGAnimator\`):** `PID 324` (`started 29/12/2026 06:23:04`), `v1.4.0-rc3` (`167c42f`), 4 historical projects preserved untouched. All Stage 36A.1 Windows 11 tests executed in isolated `C:\Temp\sva-s36a1-test` under stripped `PATH` on `127.0.0.1:18099` and removed cleanly afterwards.

## 3. Authorised Scope vs Strict Boundaries

- **Authorised:** Adversarial security review of all 28 Stage 36A Critical/High fixes (`S36-C01..C02`, `S36-H01..H26`) and surrounding subsystems across 5 security domains (A: SVG/DOM/Browser, B: Go Concurrency & Resources, C: Workflows/Applets/AI/API, D: Storage/Import/Export/Platform, E: Fix Completeness/Tests/CI/Packaging); concrete reproduction in isolated tests; surgical security & regression corrections; rebuilt `engine.wasm` & `widget-runtime-manifest.json`; isolated cross-platform Linux Chrome 155 & Windows 11 testing; final independent post-fix review sign-off; Stage 36A.1 dossier & BookStack Book `353` logging; pushing `stage36a1-security-assurance` to `origin`, `gitea`, and `github`.
- **Explicitly Excluded:** Merging into `main`, creating/moving tags (`v1.4.0`, `v1.4.1`, `v1.4.2`), publishing any release, altering live Kiwiberry or Hazelnut, altering BookStack Book `478` or `v1.4.1` PDFs, or starting Stage 36A.2 / Stage 36B structural monolith decomposition (`DEBT-01..DEBT-14` preserved).

## 4. Stage 36A Diff Baseline Summary

- Diff `main..stage36a-maintainability-audit`: `122` files changed, `+6,128` insertions, `-566` deletions.
- Adversarial Round 1 panel (5 fresh independent read-only `research` reviewers: `bc8a1344`, `8d598952`, `c4903969`, `4da81759`, `ae4c4bd5`) systematically attempted to break every Stage 36A fix and adjacent trust boundary.
