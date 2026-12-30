# Stage 36A.1 — Final Security Assurance Assessment

**Audit Date:** `2026-12-30` (UTC)  
**Branch:** `stage36a1-security-assurance` (Checkpoints 1–5: `3a846f0` → `381baf3` → `e406aad` → `995da54` → `4685e88` → Checkpoint 5; descends cleanly from preserved `stage36a-maintainability-audit` @ `6f444f3` → `main` @ `c80dee4` / `v1.4.1` @ `2d95af9`)  
**Final Panel Verdict:** **5/5 INDEPENDENT REVIEWERS SIGNED OFF (`1 APPROVED`, `4 APPROVED WITH OBSERVATIONS`, `0 CRITICAL`, `0 HIGH`, `0 MEDIUM`)**  
**Decision:** **GO — READY FOR OWNER REVIEW OF `--no-ff` MERGE INTO `main` AND `v1.4.2` MAINTENANCE RELEASE**

---

## 1. Executive Summary

Stage 36A.1 subjected all **28 Stage 36A Critical and High fixes** (`S36-C01..C02`, `S36-H01..H26`) and their surrounding trust boundaries to two rounds of independent, 5-domain adversarial security and regression assurance.

That adversarial process proved decisively valuable:
- **Round 1 Discovery (against `6f444f3`):** Uncovered **3 CRITICAL** (`ADV-A-01` zero-click embedded manifest `SVGWidget.mount()` attribute injection XSS, `ADV-A-02` exported widget `demo.html` Stored DOM XSS, `ADV-A-03` `IsolateSVGWidget` script-stripping bypasses), **25 deduplicated (27 raw) HIGH** (including `fanOutDistributor.Abort()` deadlock, FFmpeg HLS audio demuxer LFI on `/api/export/audio/inspect`, Linux backslash `.\workflow.db` bypass & missing `dt-export` guard, Windows reserved-device/trailing-dot/space path bypasses, unenforced server-side `AllowContextSharing`, workflow final-failure scene rollback & checkpoint recovery, ZIP forged-ratio & symlink hardening, pinned-key rate-limiter ceiling, `HistoryManager.recordExternalGoMutation` `redoStack` clobbering, and Windows CI exit-code checks), and **22 MEDIUM/LOW** defects.
- **Round 2 Post-Fix Adversarial Audit (against `995da54`):** Uncovered **4 additional HIGH** (`<style>` CDATA/PI/tag chunk-splitting bypass, `IsolateSVGWidget` `<scr<script>ipt>` reconstruction & `<svg:script>` bypass, `PresentationManager.injectDeckIntoSVG` XML JSON XSS, and `internal/workflow/slideshow.go` unpinned FFmpeg/ffprobe demuxer + missing `-fs` + unbounded MP4 read) and **7 additional MEDIUM** gaps (`svg-widget.js` `paramDef.type` bypass, `CompileSVG` lite colors, `ExecuteWorkspace`/`ResumeRun` `LockCanonicalDirContext`, `GET /components`/async/MCP `OpenExistingWorkspace`, `unixCredentialStore.DeleteAPIKey` fail-open, Win32 `CON .svg` space-before-dot bypass, and `dt_compat.go` `xml.NewDecoder` migration), plus vacuous HTTP test keys (`audioName`/`audioB64`).
- **Round 2 Remediation (`4685e88`) & Re-Verification:** Every single Critical, High, and Medium finding across both rounds was fixed, locked down with automated regression tests, and independently re-verified by the 5-domain panel (**5/5 sign-off, `0 CRIT / 0 HIGH / 0 MED`**).

## 2. Final Verified Automated & Cross-Platform Evidence (`4685e88`)

- **Rebuilt Artifacts:**
  - `internal/web/static/wasm/engine.wasm` SHA-256: `827e54a654ab169123dc5ca45b67bced6a7b43c041251e90f6cae992c5d27c93`
  - `internal/web/static/js/svg-widget.js` & `widget-runtime-manifest.json` (`1.2.1`, 63 properties) SHA-256: `cd40731b34ec358873be3f2d50de34081841dc139bed553a852711730a25428b`
- **Full Go Test Suite (`-count=1`):** **21/21 packages PASS**
- **Full Go Race Detector (`-race -count=1`):** **21/21 packages PASS** (0 data races)
- **Cross-OS Static Analysis (`go vet`):** `linux/amd64`, `windows/amd64`, `darwin/arm64` — **0 warnings/errors**
- **Shell & Architecture Gates:** `shellcheck -S warning scripts/*.sh` (**0 warnings**); `bash scripts/verify-architecture.sh` (**PASS**, `ARCH-01..10`, `246 == 246` tracked controls)
- **Node/WASM Regression Harness:** **139/139 scenarios PASS strictly (exit 0)** (including extended Scenario `139a..139p`)
- **Isolated Real Linux Chrome `155.0.8059.84` + FFmpeg (Kiwiberry `/tmp/sva-s36a1-test`, `:18098`, cleaned):** `10/10` `-smoke-test`, live CDP real-browser adversarial XSS/SVG/widget suite (`xssMarker: 0`, `a1HasOnAnimStart: false`, `a11PreservedChildCombinator: true`, `wxErrVisible: false`, screenshot inspected)
- **Isolated Physical Windows 11 Pro (Hazelnut `C:\Temp\sva-s36a1-test`, stripped `PATH`, `:18099`, cleaned):** `10/10` `-smoke-test`, `sva-remote.exe discover`, bit-for-bit Linux/Windows Agent Skill ZIP parity (`59c7c99c...`), `CON` HTTP 400, `C-SEC-05` zero-dir check

## 3. Preserved Boundaries & Explicit Caveats

- **Untouched:** `main` (`c80dee4`), `stage36a-maintainability-audit` (`6f444f3`), `v1.4.1` (`2d95af9`), `v1.4.0` (`34809bf`), live **Kiwiberry** (`PID 2352304`, `v1.4.0-rc3`), persistent **Hazelnut** (`PID 324`, `v1.4.0-rc3`), BookStack Book `478`, `v1.4.1` PDFs, and all 14 `DEBT-01..14` items.
- **Honest Framing:** This assessment establishes a defensible, evidence-backed maintenance release candidate—**not** a claim that the software is "completely secure" or "vulnerability-free". Documented residual risks (`RES-01..RES-06`, including untested macOS native runtime, blocked Elderberry SSH, and post-merge GitHub Actions CI run requirement) are recorded in [`07-RESIDUAL-RISK-AND-RELEASE-READINESS.md`](./07-RESIDUAL-RISK-AND-RELEASE-READINESS.md).

## 4. Recommended Owner Next Steps

1. Review this Stage 36A.1 assurance dossier and authorise `--no-ff` merge of `stage36a1-security-assurance` into `main`.
2. Confirm green multi-OS GitHub Actions CI on merged `main` (Linux AMD64 & Windows AMD64).
3. Publish `v1.4.2` maintenance release using the mandatory draft-first procedure (`draft: true` → upload all verified assets → verify → `PATCH draft: false`), optionally upgrading Kiwiberry & Hazelnut under separate deployment approval.
4. Proceed to **Stage 36B** structural decomposition prioritizing security-bearing modules (`DEBT-05`, `DEBT-04`, `DEBT-06`, `DEBT-07`, `DEBT-02`) and closing the preserved LOW observations.
