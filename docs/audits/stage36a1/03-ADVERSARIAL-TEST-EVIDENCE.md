# Stage 36A.1 — Adversarial Test Evidence

**Audit Date:** `2026-12-30` (UTC)  
**Verified Commit (Code Complete):** `4685e88` on `stage36a1-security-assurance`  
**Execution Principle:** All shell gates executed with `set -euo pipefail` (zero masked exit codes).

---

## 1. New Automated Adversarial Regression Test Suites Added in Stage 36A.1

| Test File | Domain / Findings Covered | Command | Result |
|---|---|---|---|
| [`internal/web/stage36a1_svg_security_test.go`](file:///root/projects/svg-animator/internal/web/stage36a1_svg_security_test.go) | `ADV-A-04`, `ADV-A-05`, `ADV-A-11`, `ADV-A-12`: Nested `<style><style>`, CSS string-wrapped `/*`, `image-set()`, WHATWG backslash URLs, SMIL `by`/`animateColor`, CSS `>` combinator preservation | `go test -race -count=1 ./internal/web` | **PASS** |
| [`internal/web/stage36a1_workflow_api_test.go`](file:///root/projects/svg-animator/internal/web/stage36a1_workflow_api_test.go) | `C-SEC-01` (`dt-export` protected DB & backslash), `C-SEC-05` & `REV-E-09` (read-only `/skills?projectId=...&category=export` & `/history` create zero dirs), `D-HIGH-02` (`/api/export/audio/inspect` HLS-as-OGG HTTP 400 + zero stderr leak), `ADV-B-03` (pinned-key rate-limiter ceiling) | `go test -race -count=1 ./internal/web` | **PASS** |
| [`pkg/engine/scene/stage36a1_widget_security_test.go`](file:///root/projects/svg-animator/pkg/engine/scene/stage36a1_widget_security_test.go) | `ADV-A-02` (exported widget `demo.html` safe DOM construction), `ADV-A-03` (`IsolateSVGWidget` malformed `<script>` / stray `</script>` stripping), `ADV-A-09` (`CompileSVG` unsafe `<image href>` & external `url()`) | `go test -race -count=1 ./pkg/engine/scene` | **PASS** |
| [`pkg/engine/scene/stage36a1_dt_archive_test.go`](file:///root/projects/svg-animator/pkg/engine/scene/stage36a1_dt_archive_test.go) | `D-HIGH-04` (`.dtpack` forged `CompressedSize64` ratio bomb, duplicate normalized paths, symlinks, multiple `.svg`, `reDTScriptTag` whitespace bypass) | `go test -race -count=1 ./pkg/engine/scene` | **PASS** |
| [`pkg/engine/sva/stage36a1_archive_test.go`](file:///root/projects/svg-animator/pkg/engine/sva/stage36a1_archive_test.go) | `D-HIGH-04` (`.sva` forged header ratio bypass, duplicate normalized entries, symlink rejection, actual-byte enforcement) | `go test -race -count=1 ./pkg/engine/sva` | **PASS** |
| [`internal/generator/stage36a1_generator_security_test.go`](file:///root/projects/svg-animator/internal/generator/stage36a1_generator_security_test.go) | `ADV-A-08` (unsanitized `FrameMouldingData` in `generateTiledFrame` & `---` XML comment breakout) | `go test -race -count=1 ./internal/generator` | **PASS** |
| [`internal/rasterizer/stage36a1_concurrency_audio_test.go`](file:///root/projects/svg-animator/internal/rasterizer/stage36a1_concurrency_audio_test.go) | `ADV-B-01` (`fanOutDistributor.Abort()` kill-before-wait no deadlock on stalled subprocess), `ADV-B-13` (head+tail `limitedBuffer` preserves final `time=`), `D-HIGH-02` (`DetectSafeAudioDemuxer` rejects HLS/concat/ffmetadata, pins safe demuxer), `ADV-A-13` (`isSafeRasterizerDataURL`) | `go test -race -count=1 ./internal/rasterizer` | **PASS** |
| [`internal/workflow/stage36a1_workflow_security_test.go`](file:///root/projects/svg-animator/internal/workflow/stage36a1_workflow_security_test.go) | `C-SEC-01` (backslash `.\workflow.db`), `D-HIGH-01` (`CON.svg`, `NUL`, `outputs./pwn.svg`, `file.svg `, ADS `a:b`), `C-SEC-03` & `C-04` (scene rollback under `failurePolicy=continue` for `MaxRetries: 0` & `MaxRetries: 1`), `C-SEC-04` (empty `SceneCheckpointPath` reconciled to `needs_retry`), `C-SEC-05` (`OpenExistingWorkspace`), `ADV-B-04` (`LockCanonicalDirContext` cancellation) | `go test -race -count=1 ./internal/workflow` | **PASS** |
| [`internal/ai/stage36a1_ai_security_test.go`](file:///root/projects/svg-animator/internal/ai/stage36a1_ai_security_test.go) | `C-SEC-02` (`AllowContextSharing=false` enforced server-side across `AskGuidance`/`ProposePlan` + capped `SelectedObjects`), `C-SEC-10` (`ValidateEndpointURL` rejects embedded userinfo `user:pass@host`) | `go test -race -count=1 ./internal/ai` | **PASS** |
| [`pkg/engine/scene/stage36a_audit_test.go`](file:///root/projects/svg-animator/pkg/engine/scene/stage36a_audit_test.go) (repaired) | `REV-E-05` & `D-HIGH-05`: Real IEEE CRC32 PNG header verified with `png.DecodeConfig` + multi-image cumulative pixel ceiling | `go test -race -count=1 ./pkg/engine/scene` | **PASS** |
| [`scripts/regression-harness.js`](file:///root/projects/svg-animator/scripts/regression-harness.js) **Scenario 139** | `ADV-A-01` (`SVGWidget.mount()` rejects `onanimationstart` manifest property), `ADV-A-06`/`ADV-A-07` (`parseAndSanitizeSVGDocument` delegation), `ADV-A-11` (`>` combinator preserved), `REV-E-01` (`HistoryManager.recordExternalGoMutation` redo-stack preservation during Undo/Redo) | `node scripts/regression-harness.js` | **139/139 PASS** |

---

## 2. Full Automated Verification Gate Summary (`4685e88`)

- **Rebuilt WASM:** `internal/web/static/wasm/engine.wasm` SHA-256 `827e54a654ab169123dc5ca45b67bced6a7b43c041251e90f6cae992c5d27c93`
- **Widget Runtime Manifest:** `internal/web/static/widget-runtime-manifest.json` regenerated (`runtimeVersion: "1.2.1"`, `runtimeSha256: "cd40731b34ec358873be3f2d50de34081841dc139bed553a852711730a25428b"`)
- **Full Go Test Suite (`-count=1`):** **21/21 packages PASS** (`cmd/sva-remote`, `cmd/svg-animator`, `internal/{ai,db,effects,generator,rasterizer,recoverycheck,runtime,web,workflow}`, `pkg/animlab`, `pkg/engine/{ai,applets,geometry,protocol,scene,sva,timeline,workflow}`, `skills`)
- **Full Go Race Detector (`-race -count=1`):** **21/21 packages PASS** (0 data races)
- **Cross-OS Static Analysis (`go vet`):** `linux/amd64` PASS, `windows/amd64` PASS, `darwin/arm64` PASS (0 warnings)
- **Shell Hygiene (`shellcheck -S warning scripts/*.sh`):** **PASS** (0 warnings)
- **Architecture Gate (`bash scripts/verify-architecture.sh`):** **PASS** (`ARCH-01..ARCH-10`, 0 FAIL; `ARCH-09` verified `246 == 246` tracked control IDs)
- **Node/WASM Regression Harness (`node scripts/regression-harness.js`):** **139/139 scenarios PASS** (exit 0)

---

## 3. Real Browser (Google Chrome 155.0.8059.84) Adversarial Security Verification

Because the Node regression harness mocks DOM APIs without a real browser `DOMParser`, Stage 36A.1 executed a live headless **Google Chrome 155.0.8059.84** CDP adversarial suite against an isolated `e406aad` server (`127.0.0.1:18098` on Kiwiberry, live `:8088` PID `2352304` untouched):

```json
{
  "a1HasOnAnimStart": false,
  "a11PreservedChildCombinator": true,
  "a5StrippedImport": true,
  "a5StrippedImageSet": true,
  "a12StrippedSetHref": true,
  "a6StrippedForeignObject": true,
  "a6StrippedOnClick": true,
  "a6NonSvgRejected": true,
  "wxErrVisible": false,
  "wxErrText": "",
  "xssMarker": 0
}
```

- `window.__ADV_XSS` remained `0` across all injection attempts.
- Screenshot captured and visually inspected (`stage36a1-kiwi-chrome155.png`): `Export as Widget` modal cleanly open on invoked `cpu-server-status` applet (`group-1`) with zero validation errors.
