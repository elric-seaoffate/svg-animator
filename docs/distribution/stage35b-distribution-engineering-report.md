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
| Windows Per-User Inno Setup 6 Installer (`SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe`) | Windows 10/11 `x64` | Yes (GH Actions `windows-latest` Run `52331312393`) | **Yes** — clean isolated install on physical Windows 11 Pro (`Hazelnut`, stripped `PATH`, isolated `LOCALAPPDATA`/`APPDATA`, zero third-party downloads) + GH runner silent install/uninstall | **PASS** | `5/5` SHA-256 OK, 10/10 `-smoke-test` (`1358ms`, `120×25` PNG), Desktop launch, single-instance reuse, SQLite persistence across upgrade/restart, data-preserving uninstall (`studio_library.db` `53,248` B preserved), `newChrome=0 newFFmpeg=0`, live `C:\SVGAnimator\` `PID 1420` untouched |
| Windows Portable ZIP (`svg-animator_1.4.0-rc3_windows_amd64.zip`) | Windows 10/11 `x64` | Yes (GH Actions + cross-build) | **Yes** — extracted & verified on physical Windows 11 Pro & GH `windows-latest` (`-smoke-test`, `verify-windows-m2.ps1`) | **PASS** | Includes `svg-animator.exe`, `svg-animator-console.exe`, `bin/sva-remote.exe`, `svg-animator-skill-1.4.0-rc3.zip`, `LICENSE`, `THIRD_PARTY_NOTICES.md`, `Windows_Binary_Deployment_Guide.md` |
| Standalone Agent Skill Bundle (`svg-animator-skill-1.4.0-rc3.zip`) | Cross-platform | Yes | **Yes** — exported via `-export-skill-bundle`, verified by `verify-distribution.sh` & `-smoke-test` | **PASS** | Deterministic ZIP containing `SKILL.md` + `manifest.json` |
| Multi-OS Distribution CI (`.github/workflows/build-distributions.yml`) | `ubuntu-latest` + `windows-latest` | Yes | **Yes** — Run `52331312393` (`1f21f80`) both jobs `success` (CI artifacts only; zero public release/tag) | **PASS** | Artifacts `18063154510` (Linux) & `18063848791` (Windows) |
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

### Linux Local Build (`scripts/build-release.sh`, Verified by `verify-distribution.sh` — 0 Failures)

| File | SHA-256 |
|---|---|
| `svg-animator_1.4.0-rc3_linux_amd64.tar.gz` | `975dbf51d411a21ff47f87d509ccf35812e78a69d848fff4b08763347db12a00` |
| `svg-animator_1.4.0-rc3_linux_desktop_amd64.tar.gz` | `5a936c1fa86e4a2d73d7ffa852d2e48d6ba340c2719f30cc1d86385d742153da` |
| `svg-animator_1.4.0-rc3_amd64.deb` | `a93084047862234a5429836ec0ca149c1db83e126711a8b6c5af8c095542500a` |
| `svg-animator-skill-1.4.0-rc3.zip` | `6723d0e706214da8eda9aab0fe18f87ceca6f965198cad53f975ed094fca51b5` |

### Windows CI Build (GitHub Actions Run `52331312393`, Commit `1f21f80`, Artifact `18063848791`)

| File | Size | SHA-256 |
|---|---|---|
| `SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe` | `10,210,047` B | `380f3a5f3db10afe4083d9b1ca9365206d34066287b7918e470ff6080d550b54` |
| `svg-animator_1.4.0-rc3_windows_amd64.zip` | `24,108,434` B | `b27d6de4febec3673bc92ec51974acafd87fdeb9a230aa9cc67704442b1401bf` |
| `sva-remote.exe` | `6,589,440` B | `5f7183a2265c3c28d684de4a0f5d4f102f525f76cbb179fbf96d60884cb4fdb9` |
| `svg-animator-skill-1.4.0-rc3.zip` | `25,877` B | `94738676d1eadedc9f3c2efdb4d04ade0554244f02a542f8fdfc97271f046ceb` |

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
