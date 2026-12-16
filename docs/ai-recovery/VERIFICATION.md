# SVG Animator Studio — Verification Ledger

Records directly observed verification evidence. Distinguishes unit tests, compiled binary tests, isolated integration tests, physical machine tests, browser visual inspection, and production deployment. Never promotes unexecuted checks to PASS.

## 1. Master Verification Matrix

| Capability | Platform | Environment / Type | Commit | Test / Command | Result | Evidence |
|---|---|---|---|---|---|---|
| Stage 20-M3 Windows Installer & Licensing Consent | Windows 11 Pro | Physical VM (Hazelnut) | `7784440` | Inno Setup install/uninstall, WinGet FFmpeg, Edge/Chrome, MP4/WebP/APNG, data preservation | **PASS (Accepted)** | GH Run `47838196831`, BookStack Page 537, `release/v1.3.0/` (8/8 SHA-256 OK) |
| Stages 21–25 Integrated Suite & Blind AI Website | Linux + Win11 | Blackgrape + Hazelnut + GH CI | `db91d11` / `c1ff1d8` | Go + `-race`, 121 Node, MCP/REST/DT, 500-obj stress, Win11 upgrade | **PASS** | GH Runs `49328243412` / `49328301371`, `release/v1.4.0-rc2/` (14/14 OK), BookStack Page 590 |
| Stage 26 Part 1 — AI Assistant `▶ Apply & Run` | Linux (Chrome) | Live Production (Kiwiberry + Quince Ollama) | `70aad1b` | `TestStage26AIAssistantApplyAndRunControls`, Node Scenario 122, live Chrome UI + PNG inspection | **PASS (Deployed)** | `modalClosed: true`, `playerStatus: playing`, `exportCalls: 0`, Undo/Redo OK |
| Stage 26 Addendum — Native Scripting & `slideshow.build` | Windows 11 Pro + Linux | Physical VM (Hazelnut, stripped `PATH`) + Blackgrape | `4974b6c` / `887eabb` | 10-point Hazelnut vs Linux parity, `Gyan.FFmpeg` 8.x MP4 decode, `MISSING_DEPENDENCY` check | **PASS** | GH Run `49596114188`, 7/10 artifacts bit-for-bit SHA-256 identical, BookStack Page 593 |
| Stage 27 — Embedded Skill & CI Parity Gate | Linux | Go unit/integration (`go test ./skills/... ./internal/web/...`) | `c01b3ff` | `TestEmbeddedSkillBundle*`, `TestStage27*`, 19/19 MCP doc parity, 4/4 YAML examples | **PASS** | Deterministic ZIP `4cc965224acce3d6`, 0 broken links, 0 data races (`-race`) |
| Stage 27 — Isolated Client Tests A–G & Visual PNG Inspection | Linux (Blackgrape staging + Kiwiberry Chrome 155) | Compiled `sva-remote` + live Stage 27 binary (no repo access) | `c01b3ff` | Tests A–G (discovery, Project 36 SVG+PNG, gauge, net diagram, HTTP MCP, stream/temp/507/dest/traversal, rerun) | **PASS** | 3 real PNGs visually inspected; caught & fixed Project 36 `overlays[]` & `breathe` CSS transform bugs |
| Stage 27 — Untouched Kiwiberry Baseline | Linux LAN | Blackgrape `sva-remote` → Kiwiberry `:8088` | `70aad1b` (server) / `c01b3ff` (client) | Legacy `discover`, `projects get --id 36`, unauth `workflows list` (`401`) | **PASS** | Kiwiberry PID `1589027` untouched, zero DB changes |
| Stage 27 — Cross-Platform `sva-remote` Compilation | Linux `amd64`/`arm64`, Win `amd64` | Blackgrape cross-build + Windows `go vet` | `d5b590a` / `c01b3ff` | `CGO_ENABLED=0 go build ./cmd/sva-remote` + `GOOS=windows go vet` | **PASS** | 6.2 MB / 5.7 MB / 6.4 MB binaries built cleanly |
| Stage 27 — Physical Hazelnut Runtime of `sva-remote.exe` | Windows 11 Pro | Physical VM (Hazelnut) | `c01b3ff` | Live Windows CLI run against Stage 27 server | **NOT TESTED** | Cross-build & `go vet` passed; physical Win11 runtime execution pending |
| Stage 27 — Physical Elderberry → Upgraded Kiwiberry | Linux LAN | Physical Elderberry (`192.168.100.77`) | `c01b3ff` | End-to-end physical client run against upgraded Kiwiberry | **BLOCKED** | Requires owner approval to upgrade Kiwiberry + SSH/local execution on Elderberry |
| Stage 28 — AI Recovery KB Validator & Fresh-Agent Drill | Linux | Go validator (`./internal/recoverycheck/...`) + isolated `research` subagent | `stage28-ai-recovery-kb` | 7 Go parity/link/path/schema tests + 12-question blind retrieval drill | **PASS** | 7/7 Go checks pass (`0.019s`); fresh `research` agent answered 12/12 accurately from `docs/ai-recovery/` alone and 6 minor polish items were resolved |
| macOS Native Desktop & CLI Runtime | macOS | None | N/A | None | **NOT TESTED** | No macOS host available |

## 2. Explicit Verification Caveats

1. **Isolated client tests ≠ physical Elderberry acceptance:** Stage 27 Tests A–G proved the real compiled `sva-remote` binary + live HTTP server + real Project 36 + Chrome 155 pixels, but physical execution on Elderberry against an upgraded Kiwiberry awaits deployment approval and Elderberry access.
2. **Schema validation ≠ visual correctness:** Project 36 (`overlays[]`, missing border/corner fidelity) and the Core Router `breathe` CSS `transform` override both passed unit schema checks and were caught only by real rendering and PNG visual inspection.
3. **Windows cross-build ≠ Windows runtime proof:** Always verify Windows runtime behaviour on physical Hazelnut (e.g., Stage 26 caught WinGet `Gyan.FFmpeg` 8.x removing `-filter_complex_script` only on physical Hazelnut).
4. **Automated doc checks ≠ semantic proof:** `internal/recoverycheck` proves link, path, section, ID, and route/tool consistency, not prose accuracy; human/agent source verification remains mandatory.
