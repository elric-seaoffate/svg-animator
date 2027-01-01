# Stage 36A.2 — Residual Risk Assessment (`RES-01` – `RES-06`)

**Audit Date:** `2027-01-01` (UTC)  
**Verified Candidate Commit:** `754cbca` on `stage36a2-release-readiness`  
**Framing Principle:** Security and reliability assurance is a bounded, evidence-backed risk-management decision — **never** an absolute claim that software is "completely secure" or "vulnerability-free".

---

## 1. Classification Key

- **Acceptable for `v1.4.2`:** Risk is clearly bounded, mitigated by defense-in-depth controls verified on `754cbca`, and does not block an owner-approved `v1.4.2` maintenance release.
- **Requires Further Verification Before Publication:** Must be explicitly executed and verified green during the post-merge `v1.4.2` release procedure prior to publishing any public tag or release asset.
- **Future Maintenance Task (Stage 36B+):** Tracked explicitly in [`docs/roadmap/TECHNICAL-DEBT-REGISTER.md`](../../roadmap/TECHNICAL-DEBT-REGISTER.md) and [`STAGE36B-REFACTORING-PLAN.md`](./STAGE36B-REFACTORING-PLAN.md) without silently hiding or dropping the item.

---

## 2. Explicit Re-Examination of `RES-01` through `RES-06`

| Risk ID | Subsystem | Residual Risk & Stage 36A.2 Re-Examination | Mitigations Verified on `754cbca` | Classification | Concrete Owner / Release Action |
|---|---|---|---|---|---|
| `RES-01` | **SVG / CSS Sanitization** | Token/regex CSS & SVG sanitization (`internal/web/svg_sanitize.go`, `pkg/engine/scene/{widget,dt_compat}.go`, `js/svg-widget.js`) carries inherent parser-differential complexity against novel browser quirks. Stage 36A.2 closed the last `dt_compat.go` tag/URI parity delta (`S36A2-INT-01`) and removed the `pass < 8` script-strip cap (`S36A2-INT-02`), further tightening defense-in-depth. | Canonical Go XML decoder (`svg_sanitize.go`, `dt_compat.go`), unbounded length-decreasing script convergence (`widget.go`), browser `DOMParser` + SVG namespace verification + `ALLOWED_WIDGET_PROPERTIES` allowlist (`svg-widget.js`), preview delegation (`applet-studio.js`, `component-library.js`), HTTP CSP headers, real Chrome 155 CDP verification (`xssMarker: 0`). | **Acceptable for `v1.4.2` / Future Maintenance Task** | Acceptable for `v1.4.2`; complete standalone `js/svg-sanitize.js` extraction (`DEBT-06`) & CI headless browser E2E (`DEBT-07`) in **Stage 36B**. |
| `RES-02` | **Monolithic Code Complexity** | Nine large files (`app.js` `8.4k` LOC, `engine-bridge.js` `5.7k` LOC, `commands.go` `5.4k` LOC, `svg-widget.js` `4.2k` LOC, `stage.js` `3.5k` LOC, `server.go` `2.5k` LOC, `executor.go` `2.4k` LOC, `widget.go` `1.9k` LOC, `workflow_handlers.go` `1.8k` LOC) elevate future change review cost and regression risk. | Full 21-package Go `-count=1` & `-race`, 3-OS `go vet`, `139/139` Node/WASM scenarios, `verify-architecture.sh` (`ARCH-01..10`), real Linux Chrome 155 + physical Windows 11 compatibility suites, and two independent multi-domain audits. | **Acceptable for `v1.4.2` / Future Maintenance Task** | Acceptable for `v1.4.2` (zero new structural churn added); execute sequenced **Stage 36B** decomposition plan (`STAGE36B-REFACTORING-PLAN.md`, Workstreams 1–6 covering `DEBT-01..14`). |
| `RES-03` | **Live GitHub Actions Multi-OS CI** | Changes to `.github/workflows/{build-distributions,build-windows-installer}.yml` (including Stage 36A.1 `REV-E-03`/`REV-E-06` and Stage 36A.2 `S36A2-INT-05`) have been verified statically and emulated locally via 3-OS `go vet`, 21-package `-race`, isolated Linux `build-release.sh` + `verify-distribution.sh`, and physical Windows 11 testing — **not yet executed on live GitHub Actions `ubuntu-latest` / `windows-latest` runners**. | Isolated local Linux packaging (`DISTRIBUTION VERIFICATION PASSED`, 0 failures), `shellcheck` 0 warnings, physical Hazelnut Win11 binary tests, `dpkg --compare-versions 1.4.1 lt 1.4.2` verified. | **Requires Further Verification Before Publication** | **MANDATORY RELEASE GATE:** After owner-approved `--no-ff` merge to `main` (and again on annotated tag `v1.4.2`), confirm green GitHub Actions runs on both `ubuntu-latest` and `windows-latest` with 3-runner bit-for-bit `engine.wasm` & Skill ZIP parity **before** promoting any draft release. |
| `RES-04` | **Physical Elderberry Client Host (`192.168.100.77`)** | Direct SSH from Blackgrape to physical Elderberry remains `BLOCKED` (`TODO-S27-002`, `Permission denied (publickey,password)`). | Verified compiled `sva-remote` (Linux) and `sva-remote.exe` (Windows 11) against isolated candidate servers, plus bit-for-bit cross-OS Skill ZIP parity (`59c7c99c...`). | **Acceptable for `v1.4.2`** | Keep `TODO-S27-002` explicitly recorded as `BLOCKED (SSH Access)`; owner may run optional manual verification directly from Elderberry using the staged handoff kit. |
| `RES-05` | **macOS Native Runtime** | No macOS hardware or macOS CI runner is available to execute native binaries, desktop launcher, or macOS Keychain runtime tests. | `GOOS=darwin GOARCH=arm64 go vet ./...` passes with `0` warnings/errors. | **Acceptable for `v1.4.2` (Scope-Excluded Platform)** | Explicitly keep macOS documented as **NOT TESTED / NOT PUBLISHED** in `v1.4.2` release notes and manifests (same as `v1.4.1`). |
| `RES-06` | **AI `AllowContextSharing` Settings UI Toggle (`DEBT-14`)** | Server-side enforcement of `AllowContextSharing` (default `false`, fail-closed) was implemented and regression-tested in Stage 36A.1 (`C-SEC-02`), while the dedicated Settings-tab checkbox UI polish remains deferred (`DEBT-14`). | Server fails closed (`AllowContextSharing: false` strips context summaries server-side even if omitted by a client) and enforces `ErrRemoteConsentRequired` (HTTP 428) precedence. | **Acceptable for `v1.4.2` / Future Maintenance Task** | Acceptable for `v1.4.2`; add dedicated Settings UI checkbox in **Stage 36B** (`DEBT-14`). |

---

## 3. Additional Minor Residual Observations (Non-Blocking)

Two minor LOW observations from Stage 36A.1 Final Reviewer B (`34dcdc44`) and Reviewer E (`3ac675f6`) remain intentionally deferred to Stage 36B to avoid unnecessary churn before `v1.4.2`:
1. **`pkg/engine/scene/image.go` & `component_builder.go:238` (`LOW-B-01`, `LOW-B-02` residual):** Eight crop/clip/bake image mutators return shallow copies immediately marshaled across WASM, and `DefineParametricComponent` copies `ap.Actions` without cloning inner `*bool`/`*float64` pointers. Tracked in Stage 36B Workstream 2 (`DEBT-10`).
2. **`scripts/install-linux-server.sh` & `scripts/verify-architecture.sh` (`POST-E-04` residual):** Minimal `realpath` fallback on non-coreutils minimal containers and updating a static footer comment in `verify-architecture.sh`. Tracked in Stage 36B Workstream 6 (`DEBT-12`).

---

## 4. Go / No-Go Residual Risk Summary

- **Zero unmitigated Critical, High, or Medium risks** remain on `stage36a2-release-readiness` (`754cbca`).
- The **sole pre-publication verification gate** is **`RES-03`** (confirming live GitHub Actions multi-OS CI green after owner-approved merge/tag, plus verifying freshly built CI Windows/Linux packages before promoting a draft `v1.4.2` release).
