# Stage 36A.1 — Residual Risk Register & v1.4.2 Maintenance Release Readiness

**Audit Date:** `2026-12-30` (UTC)  
**Assessment Framing:** Security assurance is an evidence-backed risk-reduction decision, **not** an absolute guarantee that the codebase is "completely secure" or "vulnerability-free".

---

## 1. Documented Residual Risks (Explicit & Bounded)

| Risk ID | Subsystem | Residual Risk Description | Current Mitigation | Recommended Next Action |
|---|---|---|---|---|
| `RES-01` | SVG/CSS Sanitization | Regex/token-based CSS & SVG sanitization (`internal/web/svg_sanitize.go`, `svg-widget.js`) carries inherent parser-differential complexity against novel browser quirks. | Strict DOMParser + SVG namespace check + property allowlist (`ALLOWED_WIDGET_PROPERTIES`) + `Content-Security-Policy` headers + zero `<script>`/`<foreignObject>` policy; verified in real Chrome 155. | Complete `DEBT-06` (single canonical `js/svg-sanitize.js`) and add headless Chrome CI E2E (`DEBT-07`) in Stage 36B. |
| `RES-02` | Monolithic Complexity | Large files (`app.js` `8.4k` LOC, `engine-bridge.js` `5.7k` LOC, `commands.go` `5.4k` LOC, `svg-widget.js` `4.2k` LOC, `server.go` `2.5k` LOC, `executor.go` `2.5k` LOC) elevate review cost and drift risk (`DEBT-01..05`). | Full Go `-race` (21 packages), 139/139 Node/WASM scenarios, `verify-architecture.sh`, and isolated Chrome 155 + Win11 verification. | Prioritize security-bearing splits (`DEBT-05` `server.go`/`workflow_handlers.go`/`executor.go`, `DEBT-04` `svg-widget.js`, `DEBT-02` `commands.go`) first in Stage 36B. |
| `RES-03` | GitHub Actions Live CI | `.github/workflows/{build-distributions,build-windows-installer}.yml` fixes (`REV-E-03`, `REV-E-06`) were validated statically and via local 3-OS `go vet` / tests + Hazelnut Win11 tests, but live GitHub Actions runner execution only occurs upon push / tag / workflow dispatch. | Local 21-package `-race`, 3-OS `go vet`, physical Hazelnut Windows 11 isolated testing. | Confirm green GitHub Actions multi-OS run on `main` after owner-approved merge before tagging `v1.4.2`. |
| `RES-04` | Physical Elderberry Client | Direct SSH from Blackgrape to physical Elderberry (`192.168.100.77`) remains `BLOCKED` (`TODO-S27-002`). | Verified `sva-remote` & `sva-remote.exe` against isolated Linux & Windows 11 servers. | Optional owner/local verification from Elderberry when convenient. |
| `RES-05` | macOS Runtime | No macOS hardware is available to execute native binaries or macOS keychain tests. | `GOOS=darwin GOARCH=arm64 go vet` passes cleanly (`0` errors). | Keep macOS explicitly documented as **NOT TESTED** until hardware/CI runtime verification is performed. |
| `RES-06` | Browser Credential / Keystore UX | `DEBT-14` (`AllowContextSharing` dedicated Settings UI toggle) remains open; server-side enforcement (`C-SEC-02`) is now strict and defaults to `false`. | Default `AllowContextSharing: false` fails closed server-side even if a UI client omits the toggle. | Add dedicated Settings UI toggle in Stage 36B (`DEBT-14`). |

---

## 2. Impact on Technical Debt Ordering (Stage 36B Recommendation)

All **14 Stage 36A technical debt items (`DEBT-01` through `DEBT-14`)** are preserved intact in [`docs/roadmap/TECHNICAL-DEBT-REGISTER.md`](../../roadmap/TECHNICAL-DEBT-REGISTER.md). Based on Stage 36A.1 adversarial findings, we recommend executing security-impacting refactors first when Stage 36B is authorised:
1. **`DEBT-05`** (`server.go`, `workflow_handlers.go`, `executor.go`) — reduces route auth/semaphore/locking ordering risk.
2. **`DEBT-04` & `DEBT-06`** (`svg-widget.js` modularization & standalone `js/svg-sanitize.js` — note Stage 36A.1 already partially mitigated `DEBT-06` by delegating `applet-studio.js` & `component-library.js` previews to `SVGWidget.parseAndSanitizeSVGDocument`).
3. **`DEBT-07`** (automated headless Chrome CI E2E) — closes the gap between Node mock-DOM tests and real browser `DOMParser` execution.
4. **`DEBT-02`**, **`DEBT-01`**, **`DEBT-03`**, **`DEBT-08..14`** as scheduled in Stage 36B+.

---

## 3. v1.4.2 Maintenance Release Readiness Assessment

- **Recommendation (Subject to Final Independent Panel Sign-Off in `06-INDEPENDENT-REVIEW-VERDICTS.md`):** **READY FOR OWNER REVIEW** of a `--no-ff` merge of `stage36a1-security-assurance` into `main` and a subsequent `v1.4.2` maintenance release using the established draft-first release workflow (after green post-merge GitHub Actions multi-OS CI).
- **Why `v1.4.2` Should Include Stage 36A.1 Over Raw Stage 36A (`6f444f3`):** Stage 36A.1 uncovered and resolved **3 CRITICAL** (`ADV-A-01..03`) and **26 HIGH** defects (including zero-click embedded manifest XSS, `fanOutDistributor.Abort()` deadlock, FFmpeg HLS audio demuxer LFI, Linux backslash DB-path bypass, Windows reserved-name/trailing-dot path bypass, server-side `AllowContextSharing` bypass, workflow final-failure scene corruption, and Undo/Redo `redoStack` clobbering) that would otherwise have shipped in `v1.4.2`.
