# Stage 25 — Final Post-Merge Test, Provenance & RC2 Verification Results

## 1. Final Release Candidate Provenance & Checksums (`release/v1.4.0-rc2/SHA256SUMS.txt` — 14/14 OK)
- **Source Commit Built:** `c1ff1d8` (`main` after `--no-ff` Stage 25 merge `db91d11` + human-viewable review package `demo/stage25-scifi-netmon-review/`)
- **Previous RC1 (`d1bdfb0`) → Final Stage 25 (`2ad9d81`) Delta:** 9 non-binary files only (`.gitignore`, 7 `docs/stage25-orchestrator/` files, 3 CSS lines in `examples/stage25-ai-scifi-netmon-webgui/web/styles.css`). Zero Go/WASM/JS/installer code changed, yet `v1.4.0-rc2` was cleanly rebuilt from merged `main` commit `c1ff1d8` so all binaries embed exact merged `main` provenance.
- **Windows CI Build Run (`c1ff1d8`, `1.4.0-rc2`):** [`49328301371`](https://github.com/elric-seaoffate/svg-animator/actions/runs/49328301371) (`completed` / `success`); Push CI Run [`49328243412`](https://github.com/elric-seaoffate/svg-animator/actions/runs/49328243412) (`completed` / `success`).

```text
c82294557a00c2fdc5905372143b879b43b5975392c443f4b1e2275e4e201bbd  SVG-Animator-Studio-1.4.0-rc2-setup-x64.exe
97fc3c846322a95a491b8e61c40b50deb6bd1cf641f90940ffde3890d3836e33  svg-animator_1.4.0-rc2_windows_amd64.zip
ca57857574d9787df7b183173c3294e9f0b9a3886d006cfbb5f48c38b0612da5  svg-animator_1.4.0-rc2_amd64.deb
66851c8af7bd760cbf63898c8087049e92e996e99e25e49e02e536b3c4ad8002  svg-animator_1.4.0-rc2_arm64.deb
70e8171dd971021918e8794056616e908f17be7a9cc2288296ae80d32b1c6881  svg-animator_1.4.0-rc2_linux_amd64.tar.gz
4c5a490c380117ecdfb72ba70fecec3321d1afb55e91eeba1e9f4d2bd1b31906  svg-animator_1.4.0-rc2_linux_arm64.tar.gz
d2a37480d0a8da5dbb1a604771aa58a9677fbd99c1225e59051a2404f3d467ca  THIRD_PARTY_NOTICES.md
ff478eade91ea7137255cadfa573964fbf29f32cabe243f4c21df299b58a2607  LICENSE
6d3ef78de926568863c4e106fb8f3141b0f21c06f54eb6af19a100f585da4a33  PROVENANCE.md
b369cbe19a164edc6c3cd9591feecd326ad9d2f500ad4a0f8b1eccb319aa9dca  RELEASE_NOTES.md
c7f7d2b0ca18173bf5b500db667a83086e322a671fd7a84c253ba78ee52c34c7  UPGRADE_GUIDE.md
2f6fd804963e334189d3b8802c89c66c786c2c10225ddb0f81b1a3f9a3db83f1  COMPATIBILITY_AND_LIMITATIONS.md
b784c61ba14f0afa4f2e615fc19e690e49ba22f633c400950214a22611fa476c  SECURITY_REVIEW.md
be3261e21a08ccb316c9a706614d6c9edf21cbf8e61a795940571b6e5ef2393b  TEST_REPORT.md
```
- Preserved `release/v1.3.0/SHA256SUMS.txt`: **8 / 8 OK**.

## 2. Post-Merge `main` Verification Suite (`db91d11` / `c1ff1d8`)
| Suite | Result |
|---|---|
| `go test -count=1 ./internal/... ./pkg/engine/...` | **14 / 14 packages PASS** |
| `go test -race ./pkg/engine/... ./internal/workflow/... ./internal/web/... ./internal/ai/...` | **10 / 10 packages PASS** (0 races) |
| `go vet ./...` (Linux) & `GOOS=windows GOARCH=amd64 go vet ./cmd/svg-animator/... ./internal/... ./pkg/engine/...` | **0 warnings** |
| `GOOS=js GOARCH=wasm go build ./cmd/wasm` | **PASS** (`9.3 MB` unstripped / `9.1 MB` stripped) |
| `node scripts/regression-harness.js` | **121 / 121 scenarios PASS** |
| `go run ./cmd/stage22-e2e-verify` (REST + CLI + live MCP stdio) | **20 / 20 checks PASS** |
| AI Web GUI Full Reproducibility (`-workflow-validate` + `-workflow-run -workflow-approve`) | **126 / 126 tasks PASS** (21 outputs, 19 SVGs, 6 components) |
| AI Web GUI Selective Rerun (`-workflow-rerun -workflow-target stage:telemetry/cpu-gauge`) | **PASS** (only 2 `cpu-gauge` outputs incremented to `v2`; 19 other outputs stayed `v1` byte-identical) |
| Digital Twin `0.5.0-rc1` (`68a0e4a`, strict-TLS read-only) | `dt-designer` `dtpack.LoadFile` + `ImportPackage` **PASS**; `dt-presenter` **19 / 19** SVGs **PASS** |
| Go Fuzzing (`FuzzResolveSandboxedSubpath`, `FuzzMasterScriptParseAndValidate`, `FuzzDTSafeSVGValidator`) | **66,787 execs**, 0 panics / 0 escapes — **PASS** |
| Scale & Endurance (`TestStage25*` under `-race`) | 520 objects (`129 ms`), 104 nested instances / 208 groups (`5.043 s`, heap `3.35 MB`), 5 crash/recover cycles (`45` checkpoints skipped), 16 concurrent readers — **PASS** |

## 3. Hazelnut Windows 11 Pro (`192.168.111.20`) Verification (`v1.4.0-rc2`)
- **`v1.4.0-rc2` Installer Upgrade & Runtime Check:**
  - `svg-animator.exe -version` → `SVG Animator Studio v1.4.0-rc2 (commit: c1ff1d8, built: 2026-12-14T15:57:59Z, go: go1.26.0)`
  - `dbPreserved=True`, `markerPreserved=True`, `notices=True`, `startMenu=True`, `svaAssoc=True`
  - `/api/system/diagnostics`: `version=1.4.0-rc2`, `commit=c1ff1d8`, `mediaReady=True`, `browser=True`, `ffmpeg=True`
  - Decoded MP4 export (`3,826 B`): `codec_name=h264 width=320 height=180 nb_frames=12` — **PASS** (full MP4 + WebP + APNG + v1.3.0→upgrade + data-preserving uninstall + fresh install + live Chrome Studio GUI + Website DOM E2E verified on `1.4.0-rc1` with identical Go/WASM code)
  - `RC2_LEFTOVER_PROCESSES=0` — **PASS**
- **Windows Credential Manager Status (Honest Disclosure):**
  - **Verified:** `credentialBackend: "windows_credential_manager"`; plaintext credential file fallback is disabled in source (`internal/ai/keystore_windows.go`) and verified live on Hazelnut (`PLAINTEXT_FALLBACK_EXISTS=False`, `LEAKED_IN_CONFIG=False`, write cleanly rejected in non-interactive SSH).
  - **UNVERIFIED (Interactive Desktop Logon Required):** Live create/retrieve/update/delete inside an interactive Windows desktop logon session could not be tested because `qwinsta` confirmed zero logged-in desktop user sessions on Hazelnut (`console` blank, `rdp-tcp` listening only); no Windows security controls were bypassed.
