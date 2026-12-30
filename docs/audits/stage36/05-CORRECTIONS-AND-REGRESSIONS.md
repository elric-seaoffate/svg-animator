# Stage 36A — Corrections, New Regression Tests & Verification Evidence

**Branch:** `stage36a-maintainability-audit`  
**Baseline `main`:** `c80dee4c87b7a62767335b5fd6fd4cf3ba0736af` (`v1.4.1` tag `2d95af9` untouched)

---

## 1. Chronological Remediation Checkpoints

| Checkpoint | Commit | Scope | Gate Results |
|---|---|---|---|
| **Checkpoint 1** | `5c9790c` | Baseline measurement, complete repository inventory (`repository-inventory.json`), and 5-domain independent discovery (`A–E`). | Baseline captured: 19/19 Go `-race`, 133/133 Node, 6 `shellcheck` warnings, Windows `pkg/animlab` `go vet` fail reproduced. |
| **Checkpoint 2** | `9a8ffe0` | Go engine concurrency/safety, `S36-C01` `<style>` XSS, `S36-H06..H11` SVA/generator/rasterizer/security fixes, workflow/DT/applet/AI/`sva-remote` fixes, non-Linux `animlab` stubs. | `go test -race` PASS across all packages (9 new Go test files); Linux/Windows/Darwin `go vet` 0 errors. |
| **Checkpoint 3** | `54878e3` + `2ec4055` | `S36-C02` WidgetExportDialog group target fix, `REV-B-02..19/22` Browser Studio fixes, `svg-widget.js` XSS escaping/sanitization, regenerated `widget-runtime-manifest.json` & `engine.wasm`, embedded Agent Skill reference parity (`C-28`), CI/packaging/shellcheck/docs fixes, Node Scenarios `134–138`. | **138/138 Node/WASM scenarios PASS (strict exit 0)**; `shellcheck -S warning scripts/*.sh` = **0 warnings**; `skills` & `internal/recoverycheck` parity tests PASS under `-race`. |

---

## 2. New Automated Regression Test Suites Added in Stage 36A

### Go Regression Suites (11 New Files)
1. [`internal/web/stage36a_security_test.go`](file:///root/projects/svg-animator/internal/web/stage36a_security_test.go) — `S36-C01` `<style>` entity/CSS-escape XSS, `S36-H09` external `url()` presentation & SMIL bypasses, `D-09` UNC file URL check, `D-13` orphan scratch sweep, `D-21` `:443`/`:80` origin normalization, and `C-13` `.dtpack` sceneKey/svgFilename normalization.
2. [`internal/rasterizer/stage36a_fanout_test.go`](file:///root/projects/svg-animator/internal/rasterizer/stage36a_fanout_test.go) — `S36-H10` fan-out concurrent failure cancellation/no-deadlock/single-reap, `S36-H11` `limitedBuffer` 64 KiB cap.
3. [`pkg/engine/scene/stage36a_audit_test.go`](file:///root/projects/svg-animator/pkg/engine/scene/stage36a_audit_test.go) — `S36-H01..H05`, `S36-H07`, `A-08..A-17` concurrency, selection deep copy, `ApplyAIPlan` panic rollback, `UpdateLiteEffect` rejection safety, non-exponential overrides, image decompression bomb ceiling, clip/mask cycle guard, `"play"` reserved group alias.
4. [`pkg/engine/sva/stage36a_security_test.go`](file:///root/projects/svg-animator/pkg/engine/sva/stage36a_security_test.go) — `S36-H06` `uint64`→`int64` overflow & fail-closed version checks.
5. [`internal/generator/stage36a_generator_test.go`](file:///root/projects/svg-animator/internal/generator/stage36a_generator_test.go) — `S36-H08` hostile CSS duration, XML comment breakout, base64 sanitization, escaped `instanceID`.
6. [`internal/effects/effects_test.go`](file:///root/projects/svg-animator/internal/effects/effects_test.go) — Direct unit test coverage (`0% → 39.6%`) across optical/camera markup builders.
7. [`internal/workflow/stage36a_workflow_test.go`](file:///root/projects/svg-animator/internal/workflow/stage36a_workflow_test.go) — `C-12` DT telemetry `"group-1"` (no double prefix), `C-01/02/03` `group.create`, `flow.create` `from`/`to`, `optics.configure`, `presentation.slide.add` `camera`, per-task checkpoints, `C-23` independent token ID & fail-closed expiry, `C-22/27` MCP category filter & path redaction, `C-15` partial `mode: "update"` applet validation.
8. [`cmd/sva-remote/stage36a_cli_test.go`](file:///root/projects/svg-animator/cmd/sva-remote/stage36a_cli_test.go) — `C-26` non-zero exit on MCP `isError: true` & JSON-RPC errors, early `--out` validation before network, mock `discover` (`0% → 26.2%`).
9. [`internal/ai/stage36a_ai_test.go`](file:///root/projects/svg-animator/internal/ai/stage36a_ai_test.go) — `C-20` presentation actions in `proposalSystemPrompt`.
10. [`skills/stage36a_skill_parity_test.go`](file:///root/projects/svg-animator/skills/stage36a_skill_parity_test.go) — `C-28` automated guard proving every workflow skill ID in `skills/svg-animator/references/*.md` exists in `pkg/engine/workflow`.
11. [`internal/recoverycheck/stage36a_parity_test.go`](file:///root/projects/svg-animator/internal/recoverycheck/stage36a_parity_test.go) — `E-DEP-01/02` automated guard proving `widget-runtime-manifest.json` `runtimeSha256 == sha256(svg-widget.js)`, `THIRD_PARTY_NOTICES.md == internal/web/static/third-party-notices.md`, and `wasm_exec.js` matches active `GOROOT`.

### Browser Studio / WASM Regression Scenarios Added (`scripts/regression-harness.js`)
- **Scenario 134:** `S36-C02` `WidgetExportDialog` validates group-targeted applet parameters without phantom orphan errors.
- **Scenario 135:** `REV-B-02` `Ripples.updateActive` with open `FloatingContextEditor` + `REV-B-03` `component-builder.js` `EngineBridge.listGroups()`.
- **Scenario 136:** `REV-B-05` `HistoryManager.recordExternalGoMutation` sidecar sync, Stage 18 paired numeric snapshot sync, `Stage.fitToScreen()`.
- **Scenario 137:** `REV-B-06` `SVGWidget.isolate` `</script>` / `<!--` escaping + `SVGWidget.sanitizeMountedSVG()` active-construct stripping while preserving JSON widget manifest.
- **Scenario 138:** `REV-B-04/07/19/22` `index.html` `svg-widget.js` load, `role="dialog" aria-modal="true"`, workflow button `aria-label`, `studio-auth.js` `__svaAuthFetchWrapped` & `refreshProjectsList()`.

---

## 3. Isolated Cross-Platform End-to-End & Visual Verification Evidence

### A. Isolated Linux AMD64 + Real Chrome 155 + FFmpeg (Kiwiberry Ephemeral `127.0.0.1:18096`)
- **Production Integrity:** Verified live Kiwiberry service (`PID 2352304`, `v1.4.0-rc3`, `:8088`) untouched before and after isolated test; `/tmp/sva-s36a-test` removed cleanly.
- **Smoke Test (`svg-animator -smoke-test`):** **10/10 PASS (`1293ms`)** including `120×25` exact PNG (`1,617 B`) on real Chrome 155 + FFmpeg.
- **`sva-remote` Exports:** `120×25` PNG verified exact `120x25` (`1,531 B`), `240×64` MP4 verified `ftyp` header (`4,456 B`).
- **Live Chrome 155 CDP Studio Test:**
  - `svgWidgetLoaded: true` (`REV-B-07`)
  - `Applet.Invoke` (`cpu-server-status`, `CORE-01`, `78%`) created `group-1`, rendered visibly on canvas (`svgHasCore01: true`)
  - **`WidgetExportDialog.open()`:** `wxErrVisible: false`, `wxErrText: ""` (**`S36-C02` CRITICAL verified fixed live in Chrome 155!**)
  - `Ripples.updateActive('outerR', 72)` with open `FloatingContextEditor`: `rippleEditedRadius: 72` (`REV-B-02`)
  - **0 uncaught JavaScript exceptions.**
- **Visual Screenshot Inspection:** Both captured PNG screenshots (`stage36a-kiwi-studio-applet.png` and `stage36a-kiwi-widget-export.png`) visually inspected — Studio layout, `Engine: WASM` badge, `CORE-01` `78% WARNING` applet card, cyan ripple, and clean "Export as Widget" modal rendered accurately.

### B. Isolated Windows 11 Pro AMD64 (Hazelnut `C:\Temp\sva-s36a-test`, Stripped `PATH`)
- **Production Integrity:** Verified persistent Hazelnut installation (`PID 324`, `C:\SVGAnimator\svg-animator.exe`) untouched before and after isolated test; `C:\Temp\sva-s36a-test` removed cleanly.
- **Environment:** `PATH=C:\Windows\System32;C:\Windows;...` (zero Go, Node, Python, Bash, or WSL).
- **Verified Operations:**
  - `svg-animator-console.exe -version` → `v1.4.1-stage36a (2ec4055, go1.26.0)` PASS.
  - `svg-animator-console.exe -smoke-test` → **10/10 PASS (`1099ms`)**, `browser=true ffmpeg=true`, `120×25` exact PNG (`1,462 B`), `skill ZIP (25,734 B)`.
  - `svg-animator-console.exe -applet-list` → `3` compiled Go applets PASS.
  - Isolated Windows server (`127.0.0.1:18097`) + `sva-remote.exe discover` → `43` skills, `22` MCP tools, `3` applets, `skill.sha256: b05e97ea1865ab1f706a2ebb1de378c599c95891bbe0ebdcb10ef3ce3c1ff96c` (bit-for-bit cross-OS parity with Linux!).
