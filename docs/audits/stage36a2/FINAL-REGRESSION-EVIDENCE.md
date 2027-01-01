# Stage 36A.2 — Final Regression, Packaging & Cross-Platform Compatibility Evidence

**Audit Date:** `2027-01-01` (UTC)  
**Verified Candidate Commit:** `754cbca` on `stage36a2-release-readiness`  
**Build Environment:** Blackgrape (Debian Linux AMD64, `go1.26.0`, Node `v24.22.2`, FFmpeg `5.1.9`, `shellcheck`) + Isolated Kiwiberry Linux (`Chrome 155.0.8059.84`, FFmpeg `6.1.1`) + Isolated Physical Hazelnut Windows 11 Pro (`Chrome 159`, FFmpeg `9.1`, stripped `PATH`)

---

## 1. Automated Verification Gates (All Executed Fresh on `754cbca`)

| Gate | Exact Command | Result | Key Metrics / Output |
|---|---|---|---|
| **Explicit Security Regression Gate** | `go test -race -count=1 -run 'TestStage(29\|32\|35\|36A\|36A1\|36A2)' ./internal/web ./internal/workflow ./internal/ai ./internal/rasterizer ./internal/generator ./internal/effects ./pkg/engine/scene ./pkg/engine/sva ./pkg/engine/workflow` | **PASS** | `9/9` security-critical packages PASS under `-race` (`0` failures, `0` races) |
| **Full Go Test Suite** | `go test -count=1 ./...` | **PASS** | `21/21` Go packages PASS (`0` failures, `0` skipped gates) |
| **Full Go Race Detector** | `go test -race -count=1 ./...` | **PASS** | `21/21` Go packages PASS (`0` data races) |
| **3-OS Static Analysis** | `go vet ./...` (`linux/amd64`), `GOOS=windows GOARCH=amd64 go vet ./...`, `GOOS=darwin GOARCH=arm64 go vet ./...` | **PASS** | `0` warnings/errors across Linux, Windows, and macOS compilation targets |
| **Shell Script Lint** | `shellcheck -S warning scripts/*.sh` | **PASS** | `0` warnings/errors |
| **Architecture & Parity Gate** | `bash scripts/verify-architecture.sh` | **PASS** | Exit `0` (`7 PASS`, `3 WARNING` — `ARCH-04`/`05`/`06` legacy Layer-3 UI notifications; `246 == 246` tracked controls, `37/37` script order parity); separate direct scan confirmed `0` DOM calls in `engine-bridge.js` |
| **Node / WASM Regression Harness** | `node scripts/regression-harness.js` | **PASS** | **`139 / 139` scenarios PASS strictly (exit 0)** against canonical `engine.wasm` (`e8b14c10...`) |
| **WASM Canonical Rebuild Parity** | `./scripts/build-wasm.sh` | **PASS** | Deterministic SHA-256 `e8b14c10ef1f1ecb8d0749c83d9e6c592cfa55202299209c42be8ec3add34d5a` |
| **Debian Version Ordering** | `dpkg --compare-versions 1.4.1 lt 1.4.2` | **PASS** | Exit `0` (`1.4.1 < 1.4.2` cleanly upgrades `.deb`) |

---

## 2. Isolated Linux Distribution Packaging Rehearsal (`754cbca`)

Executed completely outside the repository (`OUT_DIR=/tmp/sva-s36a2-dist`, cleaned immediately after verification):

- **Build Command:** `OUT_DIR=/tmp/sva-s36a2-dist ARCHS=amd64 BUILD_WINDOWS=0 bash scripts/build-release.sh 1.4.2-stage36a2`
- **Verification Command:** `bash scripts/verify-distribution.sh /tmp/sva-s36a2-dist`
- **Result:** **`DISTRIBUTION VERIFICATION PASSED (0 failures)`**
- **Verified Packages:**
  - `svg-animator_1.4.2-stage36a2_linux_amd64.tar.gz` (server tarball + systemd unit + 12-doc manual + licences)
  - `svg-animator_1.4.2-stage36a2_linux_desktop_amd64.tar.gz` (XDG desktop tarball + icon/desktop entry + 12-doc manual)
  - `svg-animator_1.4.2-stage36a2_amd64.deb` (`.deb` package with `0640` config mode, `prerm`, licence notices, 0 private leaks)
  - `svg-animator-skill-1.4.2-stage36a2.zip` (`SHA-256: 59c7c99c8d720ea5ad78d8178a0e108a388584138517655e2b0e2a4511cd869d`)
  - `SHA256SUMS.txt` (`sha256sum -c` OK), `BUILD-METADATA.json` (strict JSON, BOM-free), `RELEASE_NOTES.md`, `LICENSE`, `THIRD_PARTY_NOTICES.md`
  - **WASM Parity Confirmed:** `build-release.sh` produced `engine.wasm` `e8b14c10ef1f1ecb8d0749c83d9e6c592cfa55202299209c42be8ec3add34d5a` — bit-for-bit identical to committed `internal/web/static/wasm/engine.wasm`!

---

## 3. Isolated Linux Real-World Compatibility Testing (Kiwiberry — Copied SQLite DB + Chrome 155 + FFmpeg + Proxied Auth)

Executed on Kiwiberry in ephemeral `/tmp/sva-s36a2-test` on `127.0.0.1:18098` / `:18097` using a read-only SQLite `.backup()` copy of the existing 18-project production-adjacent database (`/home/nigel/studio_library.db`), then fully removed. **Live Kiwiberry `PID 2352304` (`3-04:42:43`) was verified completely untouched.**

| Compatibility Check | Observed Evidence | Result |
|---|---|---|
| Built-in `-smoke-test` | `10/10` functional checks PASS (`3,747 ms`, exact `120×25` PNG `1,617` B, `22` MCP tools, `3` applets, `.sva`, widget ZIP) | **PASS** |
| Skill ZIP Cross-OS Parity | `-export-skill-bundle` SHA-256 `59c7c99c8d720ea5ad78d8178a0e108a388584138517655e2b0e2a4511cd869d` | **PASS** |
| Existing SQLite DB Compatibility | All **18** existing v1.4.x projects loaded cleanly via `/api/projects`; Project `36` (`Fleet Sanctum Test Button`, `2` liteEffects) opened in live Chrome `155.0.8059.84` | **PASS** |
| Live Chrome 155 Drawing + Studio Undo/Redo | `Node.Create` + `HistoryManager.recordImmediate()` (`0 → 1` nodes) → `HistoryManager.undo()` (`1 → 0`, `canRedoAfterUndo: true`) → `HistoryManager.redo()` (`0 → 1`); `0` console errors | **PASS** |
| Compiled Go Applet Create + Update | `cpu-server-status` created (`74%`) and updated (`94%` → `statusLevel: "critical"`) in live Studio WASM | **PASS** |
| Save New Project & Reopen (Copied DB) | Saved `Stage36A2-Compat-SaveTest` (`id=52`) via `POST /api/projects/save` (`schemaJson`) and reopened via `/api/projects/get?id=52` (`reloadedNodes: 2`, `reloadedGroups: 1`) | **PASS** |
| Widget Export Modal (`S36-C02`) | Opened `#widgetExportModal` on loaded scene + applet group: `wxErrVisible: false`, visually inspected `stage36a2-kiwi-compat.png` (`150 KB`, crisp UI, zero visual errors) | **PASS** |
| Real FFmpeg + Chrome 155 MP4 Export | `POST /api/agent/v1/export` (`240×64`, `1.0s`, `10fps`, `mp4`) returned HTTP `200`, `3,660` bytes with valid `ftyp` MP4 header | **PASS** |
| Audio Demuxer Security (`D-HIGH-02` / `D-ASSURE-LOW-01`) | `POST /api/export/audio/inspect` with real `audioName`/`audioB64` HLS-as-OGG returned HTTP `400` (`Audio inspection failed: invalid or unsupported audio container`, zero FFmpeg stderr/path leak) | **PASS** |
| Proxied Studio PBKDF2 Auth & Secure Cookie | Isolated `:18097` behind simulated trusted proxy (`X-Forwarded-Proto: https`): unauth `/api/projects` → HTTP `401`; PBKDF2 login → HTTP `200` with `Set-Cookie: sva_studio_session=...; HttpOnly; Secure; SameSite=Lax` + CSRF token; authenticated `/api/projects` → HTTP `200` | **PASS** |

---

## 4. Isolated Physical Windows 11 Pro Real-World Compatibility Testing (Hazelnut — Stripped `PATH` + Copied SQLite DB)

Executed on physical Hazelnut (`192.168.111.20`) in ephemeral `C:\Temp\sva-s36a2-test` on `127.0.0.1:18099` with stripped `PATH=C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0` using a read-only copy of `C:\SVGAnimator\data\studio_library.db`, then fully removed. **Persistent live Hazelnut `PID 324` (`29/12/2026 06:23:04`, `C:\SVGAnimator\svg-animator.exe`) was verified completely untouched.**

| Compatibility Check | Observed Evidence | Result |
|---|---|---|
| `-version` & Protocol Metadata | `SVG Animator Studio v1.4.2-stage36a2` (Protocol `1.0.0`, SVA `1.0.0`, Project Schema `1.2.0`) | **PASS** |
| Cross-OS Agent Skill ZIP Parity | `WIN_SKILL_ZIP_SHA256=59c7c99c8d720ea5ad78d8178a0e108a388584138517655e2b0e2a4511cd869d` (**BIT-FOR-BIT IDENTICAL** to Linux!) | **PASS** |
| Built-in `-smoke-test` (Stripped `PATH`) | `10/10` checks PASS (`1,102 ms`, `browser=true ffmpeg=true`, exact `120×25` PNG `1,462` B, `22` MCP tools, `3` applets, `.sva`, widget ZIP) | **PASS** |
| Existing Persistent SQLite DB Compatibility | Copied DB loaded **5** existing projects cleanly via `/api/projects`; Project `2` (`Stage 34A Acceptance CPU`, `schema_len=14685`) opened cleanly via `/api/projects/get?id=2` | **PASS** |
| Save New Project & Reopen | Saved `Stage36A2-Win11-Compat` (`id=7`) via `POST /api/projects/save` and reopened cleanly | **PASS** |
| Native `sva-remote.exe` CLI | `sva-remote.exe -url http://127.0.0.1:18099 discover` succeeded under stripped `PATH` | **PASS** |
| Audio Demuxer Security (`D-HIGH-02`) | Real `audioName`/`audioB64` HLS-as-OGG (`file:///C:/Windows/win.ini`) rejected with HTTP `400` and zero leak | **PASS** |
| Windows Reserved Device Guard (`D-HIGH-01`/`D-ASSURE-MED-01`) | `POST /api/workflow/v1/projects/CON/validate` rejected with HTTP `400` | **PASS** |

---

## 5. Explicit Testing Boundaries & Caveats

1. **GitHub Actions Live Runners (`RES-03`):** Live `ubuntu-latest` & `windows-latest` CI runs will execute upon owner-approved `--no-ff` merge to `main` and `v1.4.2` tag creation; fresh CI-built `.exe` installer and Linux `.deb`/`.tar.gz` artifacts must be smoke-checked before promoting the draft `v1.4.2` release.
2. **Physical Elderberry (`RES-04`):** Direct SSH to `192.168.100.77` remains blocked (`TODO-S27-002`); `sva-remote` & `sva-remote.exe` were tested against isolated servers.
3. **macOS Native Runtime (`RES-05`):** Cross-compiled/vetted (`GOOS=darwin GOARCH=arm64 go vet ./...` PASS), **NOT runtime-tested** and **NOT published** in `v1.4.2`.
