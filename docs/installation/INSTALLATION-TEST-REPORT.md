# Installation Verification & Test Report

**Verification Date:** `2026-12-28` (UTC) — *Updated `2026-12-30` with `v1.4.1` Public GA confirmation*  
**Tested Distribution Commit:** `90f4b96` (pre-GA Stage 35C doc-driven verification); **`v1.4.1` Public GA Tag:** `2d95af9` (published `2026-12-30` on GitHub & Gitea with `17/17` verified downloadable release assets and SHA-256 parity across Linux AMD64 & Windows AMD64)  
**Multi-OS GitHub Actions CI Run:** `52359201332` (`1.4.0-rc3`) and `v1.4.1` release builds (`linux-amd64` and `windows-amd64` — **`success`**)

> **Scope Note:** The detailed table below preserves the original Stage 35C documentation-driven installation verification against `1.4.0-rc3`. The public **`v1.4.1`** release (`2d95af9`) passed the same multi-OS verification gates, smoke tests, and unauthenticated download/checksum verification across all 17 published release assets.

---

## 1. Summary Acceptance Register

| Installation Route / Area | Guide Followed | Environment | Result | Key Evidence |
|---|---|---|---|---|
| **Route 1: Linux Server (`systemd`)** | [LINUX-SERVER.md](./LINUX-SERVER.md), [FIRST-RUN.md](./FIRST-RUN.md), [CONFIGURATION-AND-SECURITY.md](./CONFIGURATION-AND-SECURITY.md), [UPGRADE-AND-BACKUP.md](./UPGRADE-AND-BACKUP.md), [UNINSTALL.md](./UNINSTALL.md) | 64-bit Debian Linux `amd64` with real `systemd` PID 1 (unprivileged LXC container) | **PASS** | `sha256sum -c` OK, all 12 manual docs present inside archive, `--dry-run`, `--install --start`, `systemctl enable --runtime` (`enabled-runtime`), `active` unprivileged service, Studio HTML 200, `-smoke-test` PASS (`336ms`), save -> `systemctl restart` -> reopen (`id=1`), `-studio-user-*`/`-workflow-token-create`/`-print-config`, cold backup + upgrade (`1.4.0-rc3-s35c-up`), clean SIGTERM stop (`Result=success`, exit `0`), data-preserving `--uninstall` |
| **Route 2: Linux Desktop (Non-Root XDG)** | [LINUX-DESKTOP.md](./LINUX-DESKTOP.md) | Non-root user (`PATH=/usr/bin:/bin`, zero Go/Node/Python) + isolated Linux `amd64` host with Chrome 155 & FFmpeg | **PASS** | `sha256sum -c` OK, all 6 XDG paths + quoted `%f` `.desktop` entry + 12 manual docs installed, 10/10 `-smoke-test` (`1520ms`, `120×25` PNG on Chrome 155), real Chrome 155 Studio UI + Visual Applet Studio DOM load, single-instance reuse, save -> `/api/system/shutdown` -> upgrade -> restart persistence, data-preserving uninstall |
| **Route 3: Windows 10/11 Per-User Installer (`.exe`)** | [WINDOWS-INSTALLER.md](./WINDOWS-INSTALLER.md) | Native Windows 11 Pro `x64` (`PATH=C:\Windows\System32;C:\Windows`, isolated `LOCALAPPDATA`/`APPDATA`, zero third-party downloads) | **PASS** | `Get-FileHash` matched `SHA256SUMS.txt`, silent Inno Setup 6 install (`SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe`), all documented files + 12 manual docs installed, `sva-remote 1.4.0-rc3`, 10/10 `-smoke-test` (`1123ms`, `120×25` PNG), single-instance reuse, real Windows Chrome Studio UI + Visual Applet Studio DOM load, save (`id=1`) -> clean shutdown (`ExitCode=0`) -> upgrade -> persistence -> `unins000.exe` data-preserving uninstall (`studio_library.db` `53,248` B preserved), `newChrome=0 newFFmpeg=0` |
| **Route 4: Windows Portable ZIP** | [WINDOWS-PORTABLE.md](./WINDOWS-PORTABLE.md) | Native Windows 11 Pro `x64` (`PATH=C:\Windows\System32;C:\Windows`, isolated profile) | **PASS** | `Get-FileHash` matched `SHA256SUMS.txt`, `Expand-Archive` verified all documented files + 12 manual docs, `-version` & `-smoke-test` PASS, verified **both** default `%LOCALAPPDATA%\SVG Animator Studio` mode AND self-contained `-init-config` / `-print-config` / `-config` + `-datadir` folder mode (`data\studio_library.db` `53,248` B persisted across restart), `newChrome=0 newFFmpeg=0` |
| **Debian / Ubuntu `.deb` Package** | [LINUX-SERVER.md](./LINUX-SERVER.md) §4 | Debian `amd64` (`dpkg-deb -I`/`-c`/`-R` + `verify-distribution.sh`) | **PASS (Package Verified; Host `dpkg -i` Not Mutated)** | Contains `/usr/bin/svg-animator`, `/usr/bin/sva-remote`, hardened `systemd` units, automatic LXC `container-compat.conf` (`ReadWritePaths=` reset) in `postinst`, `/usr/share/doc/svg-animator/installation/` |
| **Linux `arm64` Archives & `.deb`** | [PACKAGE-MANIFEST.md](./PACKAGE-MANIFEST.md) | Cross-compiled on `amd64` + `verify-distribution.sh` | **NOT TESTED (Runtime); PASS (Cross-Build & Hygiene)** | No native ARM64 Linux host available; cross-compilation, layout, checksums & zero-leak checks passed |
| **macOS Native Runtime** | [README.md](./README.md) §3 | `GOOS=darwin GOARCH=arm64 go vet` only | **NOT TESTED** | No macOS host available; explicitly documented as unsupported/not tested |

---

## 2. Verified Distribution Artifacts & Checksums (Commit `90f4b96`)

### 2.1 Linux & Cross-Compiled Release Build (`scripts/build-release.sh 1.4.0-rc3`, `verify-distribution.sh`: 0 Failures)

| File | SHA-256 |
|---|---|
| `svg-animator_1.4.0-rc3_linux_amd64.tar.gz` | `4b55914100c52f435b2f915b0464f79957419a245700d86d0a0e8727c348739d` |
| `svg-animator_1.4.0-rc3_linux_desktop_amd64.tar.gz` | `3252ed8f06a68ac53b28d3fe3992e8425bf81eda7cb66dacd9c0ddbf166391cc` |
| `svg-animator_1.4.0-rc3_amd64.deb` | `dbefa3338d4e7e55a5e4afd68144c85c50b557cd3694c5fe4265139f85fd811c` |
| `svg-animator_1.4.0-rc3_linux_arm64.tar.gz` | `4aa15a853a7a90b1219f8e3c6fb68a628880bd0744e05233c773bf0b494823f0` |
| `svg-animator_1.4.0-rc3_linux_desktop_arm64.tar.gz` | `c494c1a5c7b599d3d8719ec466d53d8d721569118faf7cfd469b8e495f20eb66` |
| `svg-animator_1.4.0-rc3_arm64.deb` | `0478ff1256452ac5ef08b4e976bc9c5f13ed10e66a1f43e926c8428d4118b586` |
| `svg-animator_1.4.0-rc3_windows_amd64.zip` (cross-build) | `f0ae1bbb1a7e988c310906fdfc02d5a1407bef84ee66e75a8966e71a10697b04` |
| `svg-animator-skill-1.4.0-rc3.zip` | `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` |
| `BUILD-METADATA.json` | `961337ec14434f68d7488d266120120695d72cc1d784281c8b31eae883cf66fc` |

### 2.2 Windows Native CI Build (GitHub Actions Run `52359201332`, Artifact `18075214879`, `verify-distribution.sh`: 0 Failures)

| File | Size | SHA-256 |
|---|---|---|
| `SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe` | `10,225,973` B | `cbaacfb3b6333168b51142e355c8ddabed2bc2c6111f905bb5d14ac11c447ffb` |
| `svg-animator_1.4.0-rc3_windows_amd64.zip` | `24,140,357` B | `532dc093dd0b389cbca570f2ec3a363f059fffe8f145c165c791dc22eca1b545` |
| `sva-remote.exe` | `6,589,952` B | `08efdfe3928e0bf0203bffe6e5df27d8e4ef4bbf761bfb15930f47eca9f52494` |
| `svg-animator-skill-1.4.0-rc3.zip` | `25,854` B | `f009a3d1ab15f74c6010a490a037dbea313e681db26b3333bd8d66d8d138367d` |
| `BUILD-METADATA.json` | `1,663` B | `85f061d5d2d165ec6bff2e67aa883711cdc8f3734349a038146f2191cef17a43` |

---

## 3. Automated Documentation & Packaging Verification Checks

All checks run automatically in Go tests and CI:

- `TestStage35C_InstallationManualCompletenessLinksAndHygiene` — Verifies all 12 manual documents exist, every relative Markdown link resolves, and zero private lab hostnames/IPs appear.
- `TestStage35C_InstallationDocsCLIFlagsMatchMainGo` — Verifies every `svg-animator` CLI flag cited in `docs/installation/*.md` exists in `cmd/svg-animator/main.go`.
- `TestStage35C_InstallationManualJSONExamplesParseStrictly` — Decodes all 3 JSON configuration examples in [CONFIGURATION-AND-SECURITY.md](./CONFIGURATION-AND-SECURITY.md) with `DisallowUnknownFields()` against `AppConfig` and validates via `web.ValidateAccessPolicy`.
- `TestStage35C_PackageManifestMatchesBuildScriptsAndInstallers` — Verifies every documented package filename, Inno Setup `[Files]` entry, `.desktop` `%f` launcher, and `systemd` unit matches actual build scripts.
- `scripts/verify-distribution.sh` — Verified `0 failures` on both Linux (`11/11` artifacts) and Windows CI (`5/5` artifacts), including normalizing Windows backslash ZIP paths (`docs\installation\README.md`) so bundled documentation is verified across platforms.

---

## 4. Defects Discovered & Corrected During Documentation Testing

1. **Windows backslash ZIP paths in `scripts/verify-distribution.sh`:** PowerShell `Compress-Archive` encodes subdirectory paths inside `svg-animator_<version>_windows_amd64.zip` with `\` (`docs\installation\README.md`). Updated `scripts/verify-distribution.sh` to normalize `\` to `/` when validating and extracting ZIP entries, then re-verified `0 failures` on the downloaded Windows CI artifact.
2. **Linux server reboot testing limitation:** Full host OS reboot testing was not executed inside the shared development container; boot-enablement was verified using ephemeral `systemctl enable --runtime` (`systemctl is-enabled` = `enabled-runtime`) plus `systemctl restart` persistence verification.

---

## 5. Independent Review Summary

An independent read-only reviewer audited all 10 Stage 35C review areas (manual completeness, command examples, package manifest accuracy, Linux `systemd`, Windows installer & portable instructions, desktop launcher behaviour, upgrade/uninstall data preservation, security defaults, public documentation hygiene, and CI/automated checks) and issued **`APPROVED WITH OBSERVATIONS`** (`0 CRITICAL`, `0 HIGH`). All follow-up polish items (`WINDOWS-PORTABLE.md` Desktop `cache/`/`CACHE_DIRECTORY` clarification, expanded path in `LINUX-DESKTOP.md` `.desktop` example, `UNINSTALL.md` extracted-archive reminder, multi-line CLI continuation checking in `installation_docs_test.go`, `RELEASE_NOTES.md` inclusion in Linux CI artifact upload, and `docs/ai-recovery/` provenance alignment) were applied and re-verified (`APPROVED`, `0` open findings) before final remote synchronisation.

---

## 6. Stage 35C Part 2 Final Release-Candidate Verification (`f67ba65`, CI Run `52454269802`)

Following Stage 35C Part 1 sign-off, the unified final release candidate (`v1.4.0-rc3`, commit `f67ba65098ea8702ab6a21fa49dd81e955b5eab4`, branch `stage35c-final-release-candidate`) added `-buildvcs=false` for deterministic Go/WASM compilation, `.gitattributes` LF enforcement on embedded assets, Windows CI `core.autocrlf=false`, ARM64 Linux CI artifact builds, and an explicit Windows Defender SmartScreen notice in `WINDOWS-PORTABLE.md`.

### Cross-Runner Provenance & Verification Summary

- **Bit-for-Bit Cross-Runner Parity (`PASS`):** Local Linux build, GitHub Actions `ubuntu-latest`, and GitHub Actions `windows-latest` (Run `52454269802`, both jobs **`success`**) all recorded clean commit `f67ba65` (zero `-dirty`), identical `engine.wasm` SHA-256 (`1252093630ec526b084185b3a6dd4629d39dbd53d8cd4ef6656af3203b78bf39`), and identical `svg-animator-skill-1.4.0-rc3.zip` SHA-256 (`7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0`).
- **Linux Server `systemd` & Functional Acceptance (`PASS`):** Fresh install (`svg-animator` user, `0750`/`0640` permissions, `127.0.0.1:8088` localhost default, `Restart=on-failure`, journalctl logging), Discovery (`1.4.0-rc3`, 22 MCP tools), OpenAPI 3.1, all 3 compiled Go applets (`cpu-server-status`, `network-link-status`, `server-rack-status`) via REST preview and CLI `.svg`/`.sva`, AI disabled by default, project save → widget-package ZIP → `systemctl restart` persistence, Studio user create/list/delete, unauthenticated MCP `401` + authenticated MCP 22 tools, `sva-remote discover`, native workflow execution, `-smoke-test`, clean SIGTERM (`Result=success`, `ExecMainStatus=0`), cold backup + `--upgrade` persistence, and data-preserving `--uninstall`.
- **Disposable Debian `.deb` Acceptance (`PASS`):** `dpkg-deb --info`, isolated `dpkg --root=... --unpack`, `sh -n` on `postinst`/`postrm`, bundled `docs/installation/README.md` & `svg-animator.service`, `-version` (`1.4.0-rc3`), `sva-remote version`, and `-smoke-test` (`SMOKE TEST PASSED`).
- **Non-Root Linux Desktop + Chrome 155 Acceptance (`PASS`):** Stripped `PATH=/usr/bin:/bin`, busy-port fallback (`18097` → `33853`), single-instance reuse, save → clean shutdown (`instance.lock` removed) → upgrade → persistence → data-preserving uninstall (`53,248` B DB preserved), plus isolated Chrome 155 `10/10` `-smoke-test` (exact `120×25` PNG) and live Studio DOM render.
- **Physical Windows 11 Pro Installer & Portable ZIP Acceptance (`PASS`, 0 Errors):** Run `52454269802` (`f67ba65`) `.exe` & `.zip` verified via `Get-FileHash`; honest `Get-AuthenticodeSignature` confirmed `NotSigned`; silent per-user Inno Setup 6 install into spaced folder with Desktop & Start Menu shortcuts (zero third-party downloads); clean `f67ba65` `-version`; `10/10` `-smoke-test` (`1046ms`, exact `120×25` PNG) with stripped `PATH`; single-instance reuse; real Windows Google Chrome Studio render; project save → HTTP `200` shutdown (`ExitCode=0`, `instance.lock` removed) → upgrade → persistence → data-preserving `unins000.exe` (`53,248` B DB preserved); Portable ZIP spaced-path extract, all 3 CLI applets, `-init-config`, `-print-config`, and `-smoke-test` PASS.
- **Full Regression Suites (`PASS`):** Cross-OS `go vet` (`linux`, `windows/amd64`, `darwin/arm64`), 19/19 Go test packages (`-count=1`), 13/13 Go `-race` packages (0 races), and 133/133 Node/WASM regression scenarios.
- **Release-Candidate Manifest:** Recorded in `docs/distribution/RELEASE-CANDIDATE-MANIFEST-v1.4.0-rc3.md` and `docs/distribution/RELEASE-CANDIDATE-MANIFEST-v1.4.0-rc3.json`.

---

## 7. Stage 35D Merged `main` Integration Verification (`167c42f`, CI Runs `52457584373` & `52457584390`)

Following owner merge approval, `stage35c-final-release-candidate` (`5f47e8b`) was integrated into `main` via non-fast-forward merge commit `7a17cd80ae5ca1e7938c092cedd182e5e055cc50`, followed by release-engineering hardening commit `167c42f2483479542c1c2e9ac4c29bc18ecde949` normalizing pre-release `.deb` `DEBIAN/control` versions with Debian tilde notation (`1.4.0~rc3` < `1.4.0`), enforcing `chmod 0640` on `/etc/svg-animator/config.json` in `.deb` `postinst`, checking native `go build` exit codes in `build-windows-installer.ps1`, and verifying `.deb` licence notices in `verify-distribution.sh`.

- **Merged `main` Multi-OS CI (`PASS`):** GitHub Actions Runs `52457584373` (`linux-amd64` + `windows-amd64`) and `52457584390` (`windows-amd64`) both completed **`success`** on `167c42f`. Cross-runner provenance confirmed clean `167c42f` (zero `-dirty`), identical `engine.wasm` SHA-256 (`1252093630ec526b084185b3a6dd4629d39dbd53d8cd4ef6656af3203b78bf39`), and identical `svg-animator-skill-1.4.0-rc3.zip` SHA-256 (`7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0`) across local Linux, GitHub `ubuntu-latest`, and GitHub `windows-latest`.
- **Merged `main` Regression Suite (`PASS`):** Cross-OS `go vet` (`linux`, `windows/amd64`, `darwin/arm64`), 19/19 Go test packages (`-count=1`), 13/13 Go `-race` packages (0 races), and 133/133 Node/WASM scenarios passed.
- **Merged `main` Installation Acceptance (`PASS`):** Freshly rebuilt `167c42f` packages passed Linux Server `systemd` lifecycle (`svg-animator` user, `0750`/`0640`, localhost `127.0.0.1:8088`, LAN `-print-config`, restart/upgrade persistence, SIGTERM `status=0`, cold backup, data-preserving `--uninstall`), disposable `.deb` unpack (`Version: 1.4.0~rc3`, `dpkg --compare-versions 1.4.0~rc3 lt 1.4.0` TRUE, `postinst` `0640`, `-smoke-test`), non-root Linux Desktop XDG + isolated Chrome 155 (`10/10` `-smoke-test` `1905ms` incl. `120×25` PNG), and physical Windows 11 Pro Inno Setup 6 (`NotSigned`, spaced path, Start Menu/Desktop shortcuts, `10/10` `-smoke-test` `1046ms`, live Chrome Studio screenshot captured, HTTP `200` shutdown, upgrade persistence, data-preserving uninstall) & Portable ZIP (spaced path, 3 applets, `-init-config`, `-print-config`, `-smoke-test`).
