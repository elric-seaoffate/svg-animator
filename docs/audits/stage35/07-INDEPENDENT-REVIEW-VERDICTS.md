# Stage 35 — Independent Domain Review Verdicts & Re-Verification Ledger

**Branch Audited:** `stage35-comprehensive-platform-audit`  
**Initial Review Target Commit:** `35b6ab23f7dd537c79f23ab6b4269ce99d5f4627`  
**Post-Remediation Re-Verified Commit:** `e1344382946480588810a6691bbbe07fc9f7db60` (plus 3 non-blocking Low/Observation micro-polishes on HEAD)  
**Baseline `main` Commit (Untouched):** `513fb7fe03dbf6a406fc901584d9b12aabde13a6`  
**Review Protocol (§16):** Four separate, fresh, read-only `research` subagents with independent domain scopes audited the codebase skeptically in Round 1, followed by full remediation, WASM rebuild, Go `-race` + 133-scenario Node/WASM verification, and Round 2 adversarial re-verification by all four reviewers.

---

## 1. Summary of Four Independent Domain Verdicts

| Reviewer | Domain Scope | Subagent ID | Round 1 Verdict (`35b6ab2`) | Round 1 Findings | Round 2 Verdict (`e134438`) | Open `Crit`/`High`/`Med` |
| :--- | :--- | :--- | :--- | :--- | :--- | :---: |
| **Reviewer A** | Go Engine & Architecture (`pkg/engine/`, `cmd/wasm/`, `internal/ai/`) | `d6caac2e-e2c4-41e5-9d4e-9651f8bfd147` | `CHANGES REQUIRED` | `3 High`, `2 Medium`, `3 Low` | **`APPROVED WITH OBSERVATIONS`** | **`0`** |
| **Reviewer B** | Security & External Interfaces (`internal/web/`, `internal/workflow/`, `skills/`) | `33ba3dad-02e6-4e02-9feb-b17dd245a32c` | `CHANGES REQUIRED` | `1 High`, `2 Medium`, `2 Low` | **`APPROVED WITH OBSERVATIONS`** | **`0`** |
| **Reviewer C** | Frontend Studio & Visual Integration (`internal/web/static/`, `scripts/regression-harness.js`, Linux/Win11 PNGs) | `93abdc52-78c2-4835-a026-1184b3fa1f33` | `CHANGES REQUIRED` | `0 High`, `3 Medium`, `3 Low` | **`APPROVED WITH OBSERVATIONS`** | **`0`** |
| **Reviewer D** | Export Pipeline, Cross-Platform & Operational Integrity (`internal/rasterizer/`, `internal/db/`, `cmd/`, Windows CI/Installer, Audit Docs) | `a903489c-defc-4b11-a1a9-e37f0925920b` | `APPROVED WITH OBSERVATIONS` | `0 High`, `2 Medium`, `4 Low` | **`APPROVED`** | **`0`** |

---

## 2. Complete Post-Review Remediation Ledger (Round 1 → Round 2)

### A. Reviewer A Findings (Go Engine & Architecture)
1. **`RA-01` (`High` → CLOSED):** Updated exact substring assertion in `pkg/engine/applets/applets_test.go:173` (`class="lite-payload lite-gauge-arc"`) after `ENG-07` added `.lite-payload` to `ring` gauges; `go test -race -count=1 ./pkg/engine/applets` verified green.
2. **`RA-02` (`High` → CLOSED):** Corrected `proposalSystemPrompt` in `internal/ai/propose.go:80-82` so documented `applet.invoke` inner enums (`gaugeStyle` `"ring"|"hbar"`, `theme` `"dark-blue-gold"|"slate-cyan"|"emerald-ops"|"crimson-alert"|"custom"`, `slotStates` `"ok,warn,crit,offline"`) match authoritative applet manifests in `pkg/engine/applets/`; added `promptContractPlan` contract test in `pkg/engine/applets/stage35_applets_test.go`.
3. **`RA-03` (`High` → CLOSED):** Aligned `pkg/engine/scene/svg_compile.go` runtime widget hooks across all `LiteEffect` kinds (`data-gauge-direction="forward"|"reverse"`, `segmented` logical `data-cell-index="%d"` using `cellIdx` with full `opacity="1"`, `class="lite-payload"` on `pulse`/`flash`/`radar-lite`, `class="lite-text-box"` + `class="lite-text-element"` + 10 curated font stacks via `resolveTextLiteFontStack` on `text-lite`, `class="lite-osc-screen"` + `class="lite-payload lite-osc-wave"` on `oscilloscope-lite`).
4. **`RA-04` (`Medium` → CLOSED):** Updated `PastePayload` (`pkg/engine/scene/clipboard.go`) to use `DeepCopy*` and `ensureUniqueObjectNameLocked` across all 6 object types; updated `UpdateImagePatch` (`pkg/engine/scene/image.go`) to clone `DeepCopyImage(img)` before mutating `CropVersions[0]` or running `ValidateImage`; added deep copies on `UpdateFlow`, `AddWaypoint`/`RemoveWaypoint`/`UpdateWaypoint`, `FindGlowAt`, `FindRippleAt`, and `group.go` returns.
5. **`RA-05` (`Medium` → CLOSED):** Added `isFiniteFloat` validation across float, waypoint, bend, and `*float64` pointer fields in `ValidateFlow`, `ValidateGlow`, `ValidateRipple`, and `ValidateLiteEffect`.
6. **`RA-06` & `RA-08` (`Low` → CLOSED):** Pruned dangling `Group.Slots` entries on member deletion/detachment (`group.go`); added recursive `UNRESOLVED_THEME_TOKEN` checks inside `ParamObject` and `ParamArray` (`pkg/engine/workflow/validate.go`); added UTF-8 BOM YAML and `"id": "1"` `.sva` asset-collision tests.

### B. Reviewer B Findings (Security & External Interfaces)
7. **`REV-B-01` (`High` → CLOSED):** Replaced raw-copy fast-path scanning in `internal/web/svg_sanitize.go` with HTML5/XML-aligned attribute quote tokenization (`"`/`'` only open quoted strings immediately after `=`), canonical tag/attribute re-serialization (`reValidXMLName` + `html.EscapeString` double-quoted values + balanced `openTags` closure), strict `<svg>...</svg>` root envelope isolation, self-closing `<style/>` rejection, raw `<?...>` PI stripping at the first `>` (defeating HTML5 bogus-comment desync and XSLT `<?xml-stylesheet?>`), HTML5 abrupt/bang comment handling (`<!-->`, `<!--->`, `--!>`) with `<`/`>`/`-` body scrubbing, CSS entity + line-continuation + hex-escape decoding *before* comment stripping (`java\73/**/cript:`, `@/**/import`), external `http(s):`/`//`/`file:` blocking on `href`/`src`/CSS `url(...)`, and client-side `DOMParser` (`image/svg+xml`) + `document.importNode` mounting in `internal/web/static/js/component-library.js`. Verified by strict `encoding/xml` AST checks across all adversarial payloads in `internal/web/stage35_security_test.go`.
8. **`REV-B-02` (`Medium` → CLOSED):** Enforced `mgr.loginLimiter.enforceKey` unconditionally before `VerifyCredentials` (`internal/web/studio_auth.go`) with pinned-key eviction protection (`internal/web/rate_limit.go`) so attempt #11 returns `HTTP 429` identically for existing and non-existent usernames.
9. **`REV-B-03` (`Medium` → CLOSED):** Added live `m.users.RoleForUser(sess.Username)` re-check in `lookupSession` (revoking deleted users immediately and syncing role demotions) and enforced `m.users.HasUser(proxyUser)` on `proxy_auth` when `AllowedUsers` is empty and `studio_users.json` is populated.
10. **`REV-B-04` & `REV-B-05` (`Low` → CLOSED):** Blocked headerless `proxy_auth` Studio mutations (`403 CROSS_ORIGIN_BLOCKED`), replaced string-prefix ancestor checks in `RestrictProtectedDirectories` (`internal/web/output_storage.go`) with `filepath.Rel` (covering filesystem root `/`), scrubbed both `filepath.Clean` and `filepath.EvalSymlinks` `WorkspaceRoot` paths from MCP error strings (`internal/workflow/mcp.go`), and gated `SceneContextSummary` on `req.IncludeSceneContext` (`internal/ai/propose.go`).

### C. Reviewer C Findings (Frontend Studio & Visual Integration)
11. **`F-C01` & `R-C01` (`Medium` / `Low` → CLOSED):** Escaped all dynamic HTML interpolations in `window.renderGroupSemanticMappingsSection` and `renderWidgetPropertyCards` (`internal/web/static/js/app.js`), and verified live execution via `S35-132g` (`scripts/regression-harness.js`).
12. **`F-C02` & `R-C02` (`Medium` / `Low` → CLOSED):** Fixed `window.StillExportStudio.close()`, `window.WidgetExportDialog.close()`, `window.DraftPreviewExporter.close()`, and `window.closeBakeModal()` in `internal/web/static/js/workspace.js`, registered all 15 blocking Studio modals, and selected the highest effective `z-index` open dialog on `Escape` (`S35-132h..j`).
13. **`F-C03` (`Medium` → CLOSED):** Resolved `ccw`/`reverse` direction vocabulary, `[2..32]` segment clamping, bottom-readout `cellH` clearance, and `vbar` `.lite-gauge-label-text` parity across `svg_compile.go`, `svg-widget.js`, and `lite-effects.js` (`S35-129m..q`).
14. **`F-C05` (`Low` → CLOSED):** Triggered `loadServerPolicyAndStorageSummary()` directly on `AIAssistant` `openModal()` (`internal/web/static/js/ai-assistant.js`).
15. **Direct Visual Pixel Verification:** Reviewer C independently inspected all 10 Linux and Windows 11 Chrome PNG screenshots (`s35-{linux,win11}-01..04.png`, `s35-{linux,win11}-120x25_png.png`) and telemetry reports, confirming `0 px²` compact-canvas inspector overlap, accurate `(6 members)` badge, single `"TRAFFIC: 76%"` `hbar` readout parity, crisp `120×25` PNG output, and clean AI Settings policy card rendering on both platforms.

### D. Reviewer D Findings (Export, Cross-Platform & Operational Integrity)
16. **`CI-WIN-01` (`Medium` → CLOSED):** Added `skills/**` trigger and `./internal/generator/... ./internal/recoverycheck/... ./cmd/svg-animator/...` (including the `WIN-01` UTF-8 BOM `config.json` test) to Windows CI `go test` in `.github/workflows/build-windows-installer.yml`.
17. **`PKG-WIN-01` (`Medium` → CLOSED):** Added `Source: "{#SourceDir}\bin\sva-remote.exe"; DestDir: "{app}\bin"; Flags: ignoreversion` to `[Files]` in `packaging/windows/svg-animator.iss` and injected `$BaseLdflags` version/commit metadata into `sva-remote.exe` in `scripts/build-windows-installer.ps1`.
18. **`WF-BATCH-01`, `RAST-AGENT-01`, `RAST-02`, `WIN-JOB-01`, `AUDIT-DOC-01` (`Low` / `Observation` → CLOSED):** Backed up legacy `master.yml`/`master.json` before batch swap (`internal/workflow/batch_update.go`), enabled browser-only `format: "png"` in `DependencyDiagnostics.CanExport` (`internal/runtime/deps.go`, `internal/web/agent_api.go`), promoted `SetDeviceMetricsOverride` errors to fatal (`internal/rasterizer/rasterizer.go`), initialized Windows `KILL_ON_JOB_CLOSE` Job Object immediately after `flag.Parse()` (`cmd/svg-animator/main.go`), and reconciled all audit doc citations.
