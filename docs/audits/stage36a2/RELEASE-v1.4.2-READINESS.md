# SVG Animator Studio v1.4.2 — Maintenance Release Readiness & Execution Runbook

**Prepared:** `2027-01-01` (UTC)  
**Source Candidate:** `stage36a2-release-readiness` @ `754cbca` (NOT yet merged into `main`, NOT tagged, NOT published)  
**Supersedes Public GA:** `v1.4.1` (`2d95af9` on `main` `c80dee4`; GitHub `id=503519615` immutable, Gitea `id=16`)  
**Status:** **PREPARED — AWAITING EXPLICIT OWNER APPROVAL TO MERGE, TAG & PUBLISH**

> **Important Distinction:** Every package, manifest, and checksum listed in this document is a **planned target for post-approval publication**, **not** an already-built or already-published `v1.4.2` release binary. No `v1.4.2` Git tag or public release exists today.

---

## 1. Proposed `v1.4.2` Maintenance Release Notes (Draft)

### Overview
**SVG Animator Studio `v1.4.2`** is a focused **security hardening, stability, and defect-remediation maintenance release** following `v1.4.1`. It introduces **no breaking schema, `.sva`, API, or configuration changes**, adds **zero new third-party dependencies or licensing obligations**, and preserves full drop-in compatibility with existing `v1.4.x` SQLite libraries (`studio_library.db`) and `.sva` project packages.

### Highlights & Defect-Fix Inventory
1. **SVG, CSS, Widget Runtime & Export Security Hardening (Stage 36A + 36A.1 + 36A.2):**
   - Eliminated zero-click embedded-manifest attribute injection XSS in `SVGWidget.mount()` via strict `ALLOWED_WIDGET_PROPERTIES` allowlisting, `paramDef.type` validation, and strict SVG namespace checks (`ADV-A-01`, `ADV-A-06`).
   - Replaced `innerHTML` with safe DOM text builders in exported standalone widget `demo.html` (`ADV-A-02`) and hardened `PresentationManager.injectDeckIntoSVG` JSON escaping.
   - Hardened Go `IsolateSVGWidget` with unbounded length-decreasing `<script>` / `<svg:script>` convergence (`ADV-A-03`, `S36A2-INT-02`), canonical `<style>` entity/CDATA/PI/CSS-escape sanitization (`S36-C01`, `ADV-A-04`, `ADV-A-05`), and full DT XML tag & URI parity (`S36A2-INT-01`).
   - Unified Studio preview SVG sanitization onto `SVGWidget.parseAndSanitizeSVGDocument` and removed residual `innerHTML` / unescaped attribute builders across Studio UI (`S36-H19`, `ADV-A-07..10`).
2. **Media Export, Rasterizer & Archive Reliability / Security:**
   - Fixed permanent `fanOutDistributor.Abort()` deadlock on stalled FFmpeg workers (`S36-H10`, `ADV-B-01`) and enforced 256 MiB FFmpeg output `-fs` + bounded stderr capture (`S36-H11`, `D-HIGH-05`).
   - Hardened audio inspection (`/api/export/audio/inspect`) and slideshow audio (`internal/workflow/slideshow.go`) with magic-byte container detection (`DetectSafeAudioDemuxer`) and explicit `-f <demuxer>` pinning, blocking disguised HLS/concat local file reads (`D-HIGH-02`, `D-ASSURE-HIGH-01`).
   - Suppressed raw FFmpeg/rasterizer stderr in `/api/export` and `/api/agent/v1/export` HTTP 500 responses (`S36A2-INT-03`) and moved export semaphore acquisition strictly after auth & body decoding (`D-HIGH-03`).
   - Hardened `.sva` & `.dtpack` ZIP decoders against forged `CompressedSize64` ratios, duplicate normalized entries, symlinks, multiple SVGs, and raster image pixel bombs (`S36-H06`, `S36-H07`, `D-HIGH-04`).
3. **Browser Studio Usability, Widget Export & Undo/Redo Reliability:**
   - Fixed `WidgetExportDialog` and `ComponentBuilder` group/applet target lookup (`S36-C02`, `S36-H13`) so exporting groups, Semantic Group Mappings, Composites, and Compiled Go Applets works cleanly.
   - Fixed `HistoryManager.recordExternalGoMutation` so Studio Undo/Redo preserves `redoStack` cleanly (`S36-H15`, `REV-E-01`).
   - Fixed Ripple live editor opening (`S36-H12`), `studio-auth.js` project refresh (`S36-H14`), camera target lookup (`S36-H18`), `stage.js` tangent math (`S36-H20`, `REV-E-10`), and `index.html` script load order (`S36-H17`, `37/37` including `js/svg-widget.js`).
4. **Workflows, AI Privacy, Concurrency & Cross-Platform Safety:**
   - Enforced server-side `AllowContextSharing` policy (fail-closed default `false`) and `SelectedObjects` cap while preserving `ErrRemoteConsentRequired` (HTTP 428) precedence (`C-SEC-02`), plus `secret-tool` timeouts and fail-closed `DeleteAPIKey` (`S36-H24`, `C-REV-02`).
   - Implemented `group.create`, `flow.create from/to`, `optics.configure`, and `presentation.slide.add camera` parity (`S36-H21`), per-task checkpoints with pre-task scene rollback on every failure (`S36-H22`, `C-SEC-03`, `C-SEC-04`), context-aware workspace locking (`ADV-B-04`, `MED-B-01`), and read-only `OpenExistingWorkspace` (`C-SEC-05`, `C-REV-01`).
   - Closed Linux backslash DB-path bypass (`.\workflow.db`) & missing `dt-export` guard (`C-SEC-01`) and Windows reserved device names (`CON`, `CON .svg`, `NUL`, `COM1..9`, `LPT1..9`) / trailing-dot / ADS bypasses uniformly on Linux and Windows (`D-HIGH-01`, `D-ASSURE-MED-01`).
   - Eliminated Go scene mutex aliasing & ghost-group bugs (`S36-H01..H05`, `ADV-B-05..08`), pinned-key rate-limiter unbounded growth (`ADV-B-03`), and blocking `DiscoverDependencies` mutex contention (`ADV-B-02`).
   - Fixed embedded Agent Skill reference parity (`S36-H25`) and multi-OS build/CI/packaging hygiene (`S36-H26`, `REV-E-03`, `S36A2-INT-05`).

---

## 2. User Compatibility & Upgrade Notes

- **SQLite Project Library (`studio_library.db`):** Schema version `1.2.0` unchanged. Verified read/write/reopen compatibility against copied production-adjacent v1.4.x databases on both Linux (`18` projects) and Windows 11 Pro (`5` projects).
- **`.sva` Project Format & WASM Protocol:** `1.0.0` unchanged. Fully backwards-compatible.
- **Configuration (`config.json`):** No breaking changes. `AllowContextSharing` defaults to `false` server-side (opt-in privacy protection).
- **Strict Input Validation Notices (Security Improvements):**
  - Disguised non-audio containers (e.g., HLS `.m3u8` renamed to `.ogg`) are now rejected with HTTP 400 on `/api/export/audio/inspect` and `slideshow.build`.
  - Workflow filenames containing Windows reserved device names (`CON`, `NUL`, `PRN`, `AUX`, `COM1..9`, `LPT1..9`), trailing dots/spaces, or ADS colons (`:`) are rejected uniformly across Linux and Windows.
  - Exported widgets with unrecognized custom manifest `property` names outside `ALLOWED_WIDGET_PROPERTIES` are rejected by `SVGWidget.mount()`.
- **Supported Platforms:** **Linux AMD64 (`linux/amd64`)** and **Windows 10/11 AMD64 (`windows/amd64`)**. **Linux ARM64** and **macOS** remain **not published** (macOS native runtime is **NOT TESTED**).
- **Windows Signing Status:** Unsigned (`NotSigned`), matching `v1.4.1`; users verify SHA-256 against `SHA256SUMS.txt`.

---

## 3. Exact 12-File Version Bump Checklist (Execute ONLY After Owner Approves `v1.4.2`)

Do **not** modify these until explicit owner approval of `--no-ff` merge + `v1.4.2` publication (matches every version-bearing file bumped in `v1.4.1` commit `2d95af9`):

1. `cmd/svg-animator/main.go:25` — `Version = "1.4.2"`
2. `cmd/sva-remote/main.go:31` — `ClientVersion = "1.4.2"`
3. `packaging/windows/svg-animator.iss:10,13,16` — `#define AppVersion "1.4.2"`, `SourceDir "..\..\release\v1.4.2\win-stage"`, and `OutputDir "..\..\release\v1.4.2"`
4. `scripts/build-release.sh:7` — `VERSION="${1:-1.4.2}"`
5. `scripts/build-windows-installer.ps1:10,13` — `.EXAMPLE` version reference and `[string]$Version = "1.4.2"`
6. `.github/workflows/build-distributions.yml:7,9,46,117` — manual dispatch description/default `"1.4.2"` and both Linux/Windows `env.RELEASE_VERSION` fallback `'1.4.2'` literals
7. `.github/workflows/build-windows-installer.yml:7,9,18` — manual dispatch description/default `"1.4.2"` and `env.RELEASE_VERSION` fallback `'1.4.2'` literal
8. `skills/svg-animator/manifest.json:4` — `"version": "1.4.2"` (embedded via `//go:embed`, served at `/api/agent/v1/skill/manifest.json`, and exported inside `svg-animator-skill-1.4.2.zip`)
9. `docs/installation/README.md` — version header and download filenames (bundled inside all Linux `.tar.gz`/`.deb`, Windows `.exe`/`.zip`, and `svg-animator-1.4.2-installation-manual.zip`)
10. `docs/installation/PACKAGE-MANIFEST.md` — `1.4.2` package filenames & verification manifest references
11. `README.md` — top-level public release download instructions
12. `docs/release_notes.md` — final `v1.4.2` release notes (plus refresh `internal/web/static/widget-runtime-manifest.json` and rebuild `internal/web/static/wasm/engine.wasm` via `./scripts/build-wasm.sh` prior to tagging `v1.4.2` if source metadata changes)

---

## 4. Planned `v1.4.2` Release Package Matrix (17 Assets — Matching `v1.4.1` Scope)

| # | Planned Asset Filename | Platform | Source |
|---:|---|---|---|
| 1 | `svg-animator_1.4.2_linux_amd64.tar.gz` | `linux/amd64` | GH Actions `ubuntu-latest` (`build-distributions.yml`) |
| 2 | `svg-animator_1.4.2_linux_desktop_amd64.tar.gz` | `linux/amd64` | GH Actions `ubuntu-latest` |
| 3 | `svg-animator_1.4.2_amd64.deb` | `linux/amd64` | GH Actions `ubuntu-latest` (`dpkg --compare-versions 1.4.1 lt 1.4.2` TRUE) |
| 4 | `SVG-Animator-Studio-1.4.2-setup-x64.exe` | `windows/amd64` | GH Actions `windows-latest` (Inno Setup 6, unsigned) |
| 5 | `svg-animator_1.4.2_windows_amd64.zip` | `windows/amd64` | GH Actions `windows-latest` |
| 6 | `sva-remote.exe` | `windows/amd64` | GH Actions `windows-latest` |
| 7 | `svg-animator-skill-1.4.2.zip` | Cross-platform | Verified bit-for-bit identical across `ubuntu-latest`, `windows-latest`, and local |
| 8 | `svg-animator-1.4.2-installation-manual.zip` | Documentation | Packaged 12-doc `docs/installation/` manual |
| 9 | `SVG-Animator-Studio-v1.4.2-User-Guide.pdf` | Documentation | Freshly verified/regenerated from BookStack Book `478` (see §7) |
| 10 | `SVG-Animator-Studio-v1.4.2-Installation-and-Administration.pdf` | Documentation | Freshly verified/regenerated from BookStack Book `478` (see §7) |
| 11 | `BUILD-METADATA-v1.4.2.json` | Metadata | Generated from tagged commit `v1.4.2` |
| 12 | `RELEASE_NOTES.md` | Documentation | Final `v1.4.2` release notes |
| 13 | `LICENSE` | Legal | Repository root `LICENSE` (unchanged) |
| 14 | `THIRD_PARTY_NOTICES.md` | Legal | Repository root `THIRD_PARTY_NOTICES.md` (unchanged; 0 new deps) |
| 15 | `RELEASE-MANIFEST-v1.4.2.md` | Provenance | Generated after Step 5.5 CI completion, attached to draft release in Step 8.3, and committed to `docs/distribution/` on `main` post-publish (matching `c80dee4` after `v1.4.1`) |
| 16 | `RELEASE-MANIFEST-v1.4.2.json` | Provenance | Generated after Step 5.5 CI completion, attached to draft release in Step 8.3, and committed to `docs/distribution/` on `main` post-publish (matching `c80dee4` after `v1.4.1`) |
| 17 | `SHA256SUMS.txt` | Checksums | SHA-256 digests for all 16 companion release assets (`sha256sum -c` verified) |

---

## 5. CI Verification & Provenance Matrix (Post-Merge Mandatory Gate — Closes `RES-03`)

1. Merge `stage36a2-release-readiness` into `main` via `--no-ff` (preserving full Stage 36A / 36A.1 / 36A.2 history).
2. Apply the 12-file `v1.4.2` version bump + release notes commit on `main`, run full Go `-count=1` & `-race`, 3-OS `go vet`, `shellcheck`, `verify-architecture.sh`, and `139/139` Node/WASM.
3. Push `main` to `origin`, `gitea`, and `github` (verify matching SHA across all 3 remotes).
4. Create annotated tag `v1.4.2` on the verified `main` commit and push tag to all 3 remotes.
5. Wait for GitHub Actions `build-distributions.yml` (`ubuntu-latest` + `windows-latest`) to complete with `conclusion: success`:
   - Verify **3-runner bit-for-bit parity** on `engine.wasm` and `svg-animator-skill-1.4.2.zip` (Linux CI == Windows CI == Blackgrape local).
   - Run `bash scripts/verify-distribution.sh` on both downloaded Linux and Windows CI artifact directories (`0 failures`).
   - Run clean install & upgrade smoke tests on Linux AMD64 (`.deb` upgrade `1.4.1 → 1.4.2` + `systemd` + Chrome 155 `-smoke-test`) and physical Windows 11 Pro (Inno Setup `1.4.1 → 1.4.2` upgrade + Portable ZIP `-smoke-test`).
   - Generate `RELEASE-MANIFEST-v1.4.2.{md,json}` and `SHA256SUMS.txt` from the verified CI + BookStack PDF assets, attach them in the draft-first release (§8), and commit `docs/distribution/RELEASE-MANIFEST-v1.4.2.{md,json}` to `main` post-publish without altering the immutable `v1.4.2` tag.

---

## 6. Upgrade & Data-Preservation Plan (Self-Hosted Users & Optional Lab Deployments)

- **Linux Server (`.deb` / `systemd`):** Stop service cleanly (`SIGTERM`) or run `sudo dpkg -i svg-animator_1.4.2_amd64.deb`; preserves `/etc/svg-animator/config.json` (`0640`), `/var/lib/svg-animator/studio_library.db`, users, and Bearer tokens untouched.
- **Linux Desktop (XDG):** Run `install-linux-desktop.sh` from `svg-animator_1.4.2_linux_desktop_amd64.tar.gz`; replaces binaries while preserving `~/.local/share/svg-animator/studio_library.db` and `~/.config/svg-animator/`.
- **Windows Desktop (Inno Setup 6 / Portable ZIP):** Run `SVG-Animator-Studio-1.4.2-setup-x64.exe` over existing installation (or extract Portable ZIP binaries); preserves `%LOCALAPPDATA%\SVG Animator Studio\studio_library.db` and `config.json`.
- **Optional Future Kiwiberry / Hazelnut Upgrade:** Requires separate owner deployment authorisation; relies on existing VM snapshots per owner policy and preserves all 18 Kiwiberry & 5 Hazelnut projects.

---

## 7. BookStack & PDF Accuracy / Refresh Plan

- **STRICT PROHIBITION:** Do **NOT** simply rename or relabel `SVG-Animator-Studio-v1.4.1-*.pdf` as `v1.4.2` without verifying content accuracy!
- **Required `v1.4.2` BookStack & PDF Steps (After Tagging `v1.4.2`):**
  1. Audit **BookStack Book `478`** (*SVG Animator User Guide*) for any `v1.4.1` version numbers, checksum tables (Page `508`), or security notes (`AllowContextSharing` server-side default `false`, strict audio container validation, widget property allowlist).
  2. Update affected Book `478` pages cleanly (preserving all screenshots and diagrams; zero private hostnames/IPs/secrets).
  3. Regenerate both `SVG-Animator-Studio-v1.4.2-User-Guide.pdf` and `SVG-Animator-Studio-v1.4.2-Installation-and-Administration.pdf` with `v1.4.2` version & generation date, inspect rendered PNG page previews for 0 blank pages, 0 broken images, and 0 private leaks, and cross-check against `docs/installation/`.
  4. Record the completed `v1.4.2` publication in **BookStack Book `353`** (*Engineering Log*).

---

## 8. Mandatory Draft-First Immutable Release Procedure (GitHub & Gitea)

Because **GitHub Immutable Releases** permanently locks a published release's asset list the moment `draft: false` is set (the root cause of the empty `v1.4.0` release `503426563`), `v1.4.2` **MUST** follow this exact sequence on both GitHub and Gitea:

1. **Create Draft Release:** `POST /releases` with `"tag_name": "v1.4.2"`, `"draft": true`, `"prerelease": false`, and verified release notes body.
2. **Verify Draft State:** Confirm `"draft": true` via `GET` before uploading a single byte.
3. **Upload All 17 Verified Assets:** Upload all 16 release assets + `SHA256SUMS.txt` into the draft release.
4. **Verify Complete Asset Table in Draft:** Confirm exact asset count (`17/17`), exact byte sizes, and zero partial/failed uploads while still in draft.
5. **Atomic Publish:** `PATCH` the draft release with `"draft": false` (and `"make_latest": "true"` on GitHub).
6. **Post-Publish Public Download Verification:** Download all `17/17` assets unauthenticated from GitHub (and authenticated from Gitea) into a clean `/tmp` directory and verify `sha256sum -c SHA256SUMS.txt` passes `100%`!

---

## 9. Rollback & Incident Response Plan

- **Pre-Publish Failure (During Draft Stage):** Delete the unpublished draft release cleanly, fix the defect on `main`, and if the tag must not be reused, advance to `v1.4.3` (never force-overwrite an immutable tag).
- **Post-Publish Regression Discovery:** Never delete or mutate the immutable `v1.4.2` release; document the advisory in release notes, keep `v1.4.1` available as known-good rollback (`dpkg -i svg-animator_1.4.1_amd64.deb` or re-run `v1.4.1` installer — schema `1.2.0` is 100% compatible in both directions), and ship a clean patch release (`v1.4.3`).
