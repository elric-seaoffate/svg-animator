# Stage 35B — Self-Hosted SVG Animator Distribution, Linux Service Installation & Desktop Packaging Engineering Report

**Date:** `2026-12-28` (UTC)  
**Branch:** `stage35b-self-hosted-distribution` (branched from Stage 35 audited candidate `stage35-comprehensive-platform-audit` at `64fb976837c37c80113e0bfe0780f25d1394e765`)  
**Untouched `main` Baseline:** `513fb7fe03dbf6a406fc901584d9b12aabde13a6` (Stage 34A deployed binary `6b59ef0`)  
**Status:** **CANDIDATE VERIFIED — READY FOR OWNER REVIEW (NOT YET MERGED / NO PUBLIC RELEASE PUBLISHED)**

> **Important Release Provenance Note:** Because Stage 35A (`main` merge) has not yet been approved by the project owner, Stage 35B artifacts were built and verified from `stage35b-self-hosted-distribution` descending from the Stage 35 audited candidate (`64fb976`). Final public release artifacts **must be rebuilt cleanly from the subsequently approved `main` merge commit** before any formal release tag or GitHub Release is published.

---

## 1. Deliverables Classification Matrix

| Deliverable | Target Platform | Built? | Installed & Executed Cleanly? | Status | Evidence |
|---|---|---|---|---|---|
| Linux Server & Portable Archive (`svg-animator_1.4.0-rc3_linux_amd64.tar.gz`) | Linux `amd64` | Yes | **Yes** — real `systemd` PID 1 install, restart, upgrade, SIGTERM stop, data-preserving uninstall | **PASS** | `install-linux-server.sh`, `systemd-analyze verify` (0 warnings), `systemctl is-active` = `active`, `Result=success ExecMainStatus=0`, project persistence verified |
| Linux Desktop Launcher Archive (`svg-animator_1.4.0-rc3_linux_desktop_amd64.tar.gz`) | Linux `amd64` | Yes | **Yes** — non-root XDG (`www-data`, stripped `PATH=/usr/bin:/bin`) + isolated Chrome 155 host | **PASS** | `install-linux-desktop.sh`, `-smoke-test` (10/10 incl. `120×25` PNG on Chrome 155), single-instance reuse, upgrade persistence, data-preserving uninstall |
| Debian/Ubuntu Package (`svg-animator_1.4.0-rc3_amd64.deb`) | Debian/Ubuntu `amd64` | Yes | Structural + hygiene + control/maintainer scripts verified (`dpkg-deb -I`/`-c`/`-R`); live `dpkg -i` not run on host to avoid mutating system `/usr/bin` | **PASS (Package Verified; Host `dpkg -i` Not Mutated)** | `verify-distribution.sh` PASS; includes `/usr/bin/svg-animator`, `/usr/bin/sva-remote`, hardened `/lib/systemd/system/svg-animator.service`, `postinst`/`postrm` |
| Linux `arm64` Archives & `.deb` (`svg-animator_1.4.0-rc3_{linux,linux_desktop}_arm64.tar.gz`, `_arm64.deb`) | Linux `arm64` | Yes | Cross-compiled & hygiene-verified (`verify-distribution.sh`); no native ARM64 Linux host | **NOT TESTED (Runtime); PASS (Cross-Build & Hygiene)** | Built cleanly via `CGO_ENABLED=0 GOARCH=arm64` & passed `verify-distribution.sh` |
| Windows Per-User Inno Setup 6 Installer (`SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe`) | Windows 10/11 `x64` | Yes (GH Actions `windows-latest` Runs `52331312393` & `52334412316`) | **Yes** — clean isolated install on physical Windows 11 Pro (`Hazelnut`, stripped `PATH`, isolated `LOCALAPPDATA`/`APPDATA`, zero third-party downloads) + GH runner silent install/uninstall | **PASS** | `5/5` SHA-256 OK (`verify-distribution.sh` 0 failures on Run `52334412316`), 10/10 `-smoke-test` (`1358ms`, `120×25` PNG), Desktop launch, single-instance reuse, SQLite persistence across upgrade/restart, data-preserving uninstall (`studio_library.db` `53,248` B preserved), `newChrome=0 newFFmpeg=0`, live `C:\SVGAnimator\` `PID 1420` untouched |
| Windows Portable ZIP (`svg-animator_1.4.0-rc3_windows_amd64.zip`) | Windows 10/11 `x64` | Yes (GH Actions + cross-build) | **Yes** — extracted & verified on physical Windows 11 Pro & GH `windows-latest` (`-smoke-test`, `verify-windows-m2.ps1`) | **PASS** | Includes `svg-animator.exe`, `svg-animator-console.exe`, `bin/sva-remote.exe`, `svg-animator-skill-1.4.0-rc3.zip`, `LICENSE`, `THIRD_PARTY_NOTICES.md`, `Windows_Binary_Deployment_Guide.md` |
| Standalone Agent Skill Bundle (`svg-animator-skill-1.4.0-rc3.zip`) | Cross-platform | Yes | **Yes** — exported via `-export-skill-bundle`, verified by `verify-distribution.sh` (incl. leak scan) & `-smoke-test` | **PASS** | Deterministic ZIP containing `SKILL.md` + `manifest.json`; zero internal lab hostnames |
| Multi-OS Distribution CI (`.github/workflows/build-distributions.yml`) | `ubuntu-latest` + `windows-latest` | Yes | **Yes** — Runs `52331312393` (`1f21f80`) & `52334412316` (`41e362c`) both jobs `success` (CI artifacts only; zero public release/tag) | **PASS** | Run `52334412316` artifacts `18066961143` (Linux) & `18067156565` (Windows) |
| macOS Native Desktop / Server Runtime | macOS | No | No macOS test host available | **NOT TESTED** | `GOOS=darwin go vet` checked; native macOS runtime explicitly not claimed |

---

## 2. Runtime, Packaging & Security Engineering Changes

1. **Unified Runtime Hardening (`cmd/svg-animator/main.go`, `internal/web/server.go`, `cmd/svg-animator/smoke_test_cli.go`):**
   - Added `-init-config` generating conservative first-run `config.json` (`host: 127.0.0.1`, `port: 8088`, `access_policy.mode: localhost_only`, zero preconfigured credentials/tokens, AI offline by default), idempotently refusing to overwrite existing configs.
   - Added `resolveEffectiveCacheDir` honoring systemd `CACHE_DIRECTORY` and anchoring server-mode cache under `<data_dir>/cache` so unprivileged service accounts with `HOME=/nonexistent` never fail under `ProtectSystem=strict`.
   - Added `ListenWithBusyPortHandling`: Desktop Mode falls back gracefully to `127.0.0.1:0` when a pinned local port is occupied; Server Mode returns an actionable non-developer port-conflict error.
   - Added `StartServerWithContext` and self-contained zero-dependency `-smoke-test` / `-smoke-test-json` verifying 10 functional areas (health/UI/diagnostics, SQLite persistence, all 3 compiled Go applets, `.sva` round-trip, widget ZIP, component library, discovery + skill ZIP + 401 invalid Bearer + 3-task MCP workflow, AI offline default, optional `120×25` PNG rasterization, graceful shutdown).
   - Upgraded startup banner with mode, Studio URL, config/data/DB/workspace paths, access policy summary, first-run `-studio-user-create` hint when `authenticated` mode has 0 users, and clean shutdown instructions.
   - Added `-version` flag support to `cmd/sva-remote/main.go` and removed internal lab hostname from public CLI usage text.

2. **Hardened Linux Server & Desktop Packaging (`packaging/linux/`, `scripts/`):**
   - Hardened `packaging/linux/svg-animator.service` and `packaging/linux/svg-animator@.service` (dedicated unprivileged `svg-animator` user/group, `127.0.0.1` default, `StateDirectory`/`CacheDirectory`/`ConfigurationDirectory`, `NoNewPrivileges=true`, `ProtectSystem=strict`, `ProtectHome=true`, `PrivateTmp=true`, `CapabilityBoundingSet=`, `KillSignal=SIGTERM`, `UMask=0027`).
   - Added `packaging/linux/config.server.example.json` (`localhost_only`) and `packaging/linux/config.lan-example.json` (`authenticated` + RFC 1918 / `example.com` reverse-proxy placeholders — zero private lab hostnames).
   - Rewrote `scripts/install-linux-server.sh` supporting `--install`, `--upgrade`, `--uninstall`, `--dry-run`, `--purge-data`, atomic binary replacement, `-init-config` first-run seeding, `-print-config` pre-start validation, and automatic unprivileged container detection (`systemd-detect-virt --container`) that avoids `226/NAMESPACE` mount-namespace failures in unprivileged LXC containers while retaining full bare-metal/VM mount sandboxing.
   - Added non-root XDG desktop helpers `scripts/install-linux-desktop.sh` and `scripts/uninstall-linux-desktop.sh` + `packaging/linux/svg-animator-desktop.desktop`.
   - Added `scripts/verify-distribution.sh` verifying `SHA256SUMS.txt`, `BUILD-METADATA.json`, absence of `.db`/`.env`/secrets/tokens/lock files, presence of `LICENSE` + `THIRD_PARTY_NOTICES.md`, Debian `.deb` structure, and zero private lab hostname/IP leaks across all packaged text files.
   - Upgraded `scripts/build-release.sh` and `scripts/build-windows-installer.ps1` (including BOM-free UTF-8 `BUILD-METADATA.json`, `sva-remote`, matching Agent Skill ZIP, and clean `SHA256SUMS.txt`).

3. **Real-World Defects Caught & Fixed During Clean Verification:**
   - **LXC `226/NAMESPACE` systemd failure:** Caught immediately during real `systemd` testing on Blackgrape (unprivileged LXC); resolved cleanly via `systemd-detect-virt --container` detection and `--container-compat` / `--full-sandboxing` flags in `install-linux-server.sh`.
   - **3 Windows-runner Go test portability bugs:** Caught on GitHub Actions `windows-latest` (`stage35_security_test.go` drive-root mismatch `C:\` vs `D:\`, `stage25_security_fuzz_test.go` NTFS `0666` perm check, `skills/skill_test.go` CRLF frontmatter); fixed in Checkpoint 3 (`1f21f80`), turning Windows CI 100% green (`52331312393`).
   - **Windows PowerShell UTF-8 BOM in `BUILD-METADATA.json`:** Caught by `verify-distribution.sh` on downloaded Windows CI artifacts; fixed in `scripts/build-windows-installer.ps1` using `UTF8Encoding($false)`.
   - **Internal lab hostname in `sva-remote` help output:** Caught during Hazelnut Windows installer verification; replaced `http://kiwiberry:8088` with `https://svg-animator.example.com` and added `-version` flag support.

---

## 3. Verified Artifact Checksums (Candidate Build `1.4.0-rc3`)

### Linux Local Clean Build (`scripts/build-release.sh`, Commit `f82d826`, Verified by `verify-distribution.sh` — 0 Failures)

| File | SHA-256 |
|---|---|
| `svg-animator_1.4.0-rc3_linux_amd64.tar.gz` | `24b0d6793ece43285c133ebc48f9d16e407fa578a1385b44d6c5b4116044daa0` |
| `svg-animator_1.4.0-rc3_linux_desktop_amd64.tar.gz` | `7103dafed8917d8cbaa1215cbdca8a93e242ee11c11aafcb3a044389e59daa25` |
| `svg-animator_1.4.0-rc3_amd64.deb` | `04894932d2e94f6620af096ce0fca1536872cc241f9b58356490cc05395a93c0` |
| `svg-animator-skill-1.4.0-rc3.zip` | `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` |
| `BUILD-METADATA.json` | `a4a4dae057690cf48dc897336f21ae7ae134cea0e8a7d3e6ded6b99935c02a8a` |

### Windows CI Build (GitHub Actions Run `52334412316`, Commit `41e362c`, Artifact `18067156565`, Verified by `verify-distribution.sh` — 0 Failures)

| File | SHA-256 |
|---|---|
| `SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe` | `3ef16d114dc6e4354ec62b4d88c0b9aaaf0a3d222f91bc9c27fab3bb96e64751` |
| `svg-animator_1.4.0-rc3_windows_amd64.zip` | `e58a86179fdaf2e5464855cb4d3cff37129ec479f4ed417a00a2a7fbdd1892f1` |
| `sva-remote.exe` | `97f141bf07ac89b8c29f182e21bdbed8e6bc6d344904cd1fc3fa677dd574a1f4` |
| `svg-animator-skill-1.4.0-rc3.zip` | `f009a3d1ab15f74c6010a490a037dbea313e681db26b3333bd8d66d8d138367d` |
| `BUILD-METADATA.json` | `58cbf3ec4c42e72378de35ce2bf929d3a2460bf59ea1e31e6791d84847c813bc` |

*(Note: Physical Windows 11 Pro clean install/upgrade/uninstall testing on Hazelnut was executed against GitHub Actions Run `52331312393` [`1f21f80`, `SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe` SHA-256 `380f3a5f3db10afe4083d9b1ca9365206d34066287b7918e470ff6080d550b54`], and the remediated Run `52334412316` [`41e362c`] additionally passed full Windows `go test`, portable `-smoke-test`, `verify-windows-m2.ps1`, silent Inno Setup install/uninstall, BOM-free `BUILD-METADATA.json`, LF `SHA256SUMS.txt`, and `verify-distribution.sh` 0 failures.)*

---

## 3B. Independent Review Verdicts (§13)

Two fresh read-only independent reviewers audited all seven Stage 35B §13 domains, uncovered genuine defects in Round 1 (`svg-animator@.service` shell expansion syntax, private lab hostnames inside `skills/svg-animator/`, 7 unknown JSON keys in `config.{server,lan-example}.json`, `.deb` LXC `container-compat.conf` & `ReadWritePaths=` reset, `.desktop` `%f` + `file://` URI decoding, `sva-remote` `ClientVersion` ldflag, `-print-config` `renderWorkspace`/`lockFile`, `0640` config perms, LF BOM-free Windows `SHA256SUMS.txt`), and re-verified all remediations cleanly:

| Reviewer | Conversation ID | Domains | Round 1 | Final Verdict | Open Findings |
|---|---|---|---|---|---|
| Packaging, Service & Licensing Reviewer | `38975463` | Linux service safety & lifecycle, Windows/Linux desktop install, supply-chain packaging, licensing/dependencies | `CHANGES REQUIRED` (`2 HIGH`, `4 MED`, `3 LOW`) | **`APPROVED`** (at `f82d826`) | `0 CRIT`, `0 HIGH`, `0 MED`, `0 LOW` |
| Security, Upgrade & Documentation Reviewer | `ee67cb4d` | Config & first-run security, upgrade & data preservation, documentation & operational accuracy | `CHANGES REQUIRED` (`3 MED`, `4 LOW`) | **`APPROVED`** (at `41e362c` + closing doc-sync) | `0 CRIT`, `0 HIGH`, `0 MED`, `0 LOW` |

---

## 4. Licensing & Third-Party Dependency Audit

- **SVG Animator Studio License:** MIT (`LICENSE`).
- **Bundled Go Dependencies (`go.mod` vs `THIRD_PARTY_NOTICES.md`):** 100% matched across all 14 direct and indirect Go modules — all permissive licenses (MIT, BSD-3-Clause, Apache-2.0) compatible with MIT redistribution.
- **Unbundled External Tools:** Neither FFmpeg (`Gyan.FFmpeg`, GNU GPL v3.0) nor Google Chrome/Chromium/Edge (`Google.Chrome.EXE`, Google Chrome Terms of Service) is bundled in any archive or installer. Stage 20-M3 independent opt-in consent pages and licensing links remain intact in `packaging/windows/svg-animator.iss`, with silent installs defaulting to zero third-party downloads.
- **Public Documentation Hygiene:** `Linux_Binary_Deployment_Guide.md`, `Windows_Binary_Deployment_Guide.md`, `packaging/linux/*`, `scripts/install-linux-*.sh`, and BookStack Book `478` (*User Guide*) are free of private lab hostnames (`Blackgrape`, `Kiwiberry`, `Hazelnut`, `Raisin`, `Quince`).

---

## 5. Safety Boundary Preservation

- `main` remains untouched at `513fb7fe03dbf6a406fc901584d9b12aabde13a6`.
- Live Kiwiberry `:8088` (`PID 2117217`), persistent Hazelnut `C:\SVGAnimator\` (`PID 1420`), Raisin Nginx (`echo4svg.seaoffate.net`, `e3animator.seaoffate.net`), Cloudflare, and DNS remain untouched.
- Zero public GitHub Releases or `v1.4.0` tags were created.
- All ephemeral test directories and temporary `/run/systemd/system/svg-animator-s35b-clean.service` units were removed cleanly.
