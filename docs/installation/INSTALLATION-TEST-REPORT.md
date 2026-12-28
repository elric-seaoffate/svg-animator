# Installation Verification & Test Report

**Verification Date:** `2026-12-28` (UTC)  
**Tested Distribution Commit:** `90f4b96` (branch `stage35c-installation-documentation`, descending from Stage 35B `df2f5a2` and Stage 35 `64fb976`)  
**Multi-OS GitHub Actions CI Run:** `52359201332` (`linux-amd64` and `windows-amd64` — both **`success`**, CI artifacts only; no public release published)

> **Important Scope Note:** This report records fresh documentation-driven installation verification performed directly against the built `1.4.0-rc3` distribution packages by following the written guides in `docs/installation/` step by step. Final public release artifacts must be rebuilt from the owner-approved `main` merge commit prior to any public release.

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

An independent read-only reviewer audited all 10 Stage 35C review areas (manual completeness, command examples, package manifest accuracy, Linux `systemd`, Windows installer & portable instructions, desktop launcher behaviour, upgrade/uninstall data preservation, security defaults, public documentation hygiene, and CI/automated checks) and issued **`APPROVED WITH OBSERVATIONS`** (`0 CRITICAL`, `0 HIGH`). All follow-up polish items (`WINDOWS-PORTABLE.md` Desktop `cache/`/`CACHE_DIRECTORY` clarification, expanded path in `LINUX-DESKTOP.md` `.desktop` example, `UNINSTALL.md` extracted-archive reminder, multi-line CLI continuation checking in `installation_docs_test.go`, `RELEASE_NOTES.md` inclusion in Linux CI artifact upload, and `docs/ai-recovery/` provenance alignment) were applied and re-verified before final remote synchronisation.
