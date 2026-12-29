# SVG Animator Studio — Final Release-Candidate Manifest (`v1.4.0-rc3`)

> **Status:** **RELEASE CANDIDATE — READY FOR OWNER APPROVAL** (Built, installed, end-to-end tested, and verified across Linux & Windows CI; **NOT YET MERGED into `main`, NOT YET DEPLOYED to production, and NOT YET PUBLICLY RELEASED/TAGGED**).

---

## 1. Build Identity & Source Provenance

| Property | Value |
|---|---|
| **Product Name** | SVG Animator Studio |
| **Candidate Version** | `1.4.0-rc3` |
| **Release-Candidate Branch** | `stage35c-final-release-candidate` |
| **Verified Build Source Commit** | `f67ba65098ea8702ab6a21fa49dd81e955b5eab4` (`f67ba65`, clean working tree on all builders) |
| **Verified Development Lineage** | `main` (`513fb7fe03dbf6a406fc901584d9b12aabde13a6`) → Stage 35 Audit (`64fb976837c37c80113e0bfe0780f25d1394e765`) → Stage 35B Self-Hosted Distribution (`df2f5a2760cdbd3e18532add2a017d572f48b849`) → Stage 35C Part 1 Manual (`66f522813581455ca7e301558bec3252294b20e5`) → Stage 35C Part 2 RC (`f67ba65098ea8702ab6a21fa49dd81e955b5eab4`) |
| **Go Toolchain Version** | `go1.26.0` (`CGO_ENABLED=0`, `-trimpath`) |
| **Embedded WASM Build Identity** | `internal/web/static/wasm/engine.wasm` — `9.9 MB`, SHA-256 `1252093630ec526b084185b3a6dd4629d39dbd53d8cd4ef6656af3203b78bf39` (**bit-for-bit identical across Local Debian, GitHub `ubuntu-latest`, and GitHub `windows-latest`**) |
| **Embedded Agent Skill Bundle Identity** | `svg-animator-skill-1.4.0-rc3.zip` — `25,660` bytes, SHA-256 `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` (**bit-for-bit identical across Local Debian, GitHub `ubuntu-latest`, and GitHub `windows-latest`**) |
| **CI Build Run** | GitHub Actions Run `52454269802` (`Build Self-Hosted Distributions (Linux & Windows)` — `linux-amd64` + `windows-amd64` both **`success`**) |
| **Build Date (UTC)** | `2026-12-29T05:11:28Z` (Linux CI) / `2026-12-29T05:12:16Z` (Windows CI) |
| **License** | MIT (`LICENSE`); 100% bundled Go module disclosures in `THIRD_PARTY_NOTICES.md` |
| **Third-Party Bundled Binaries** | **None** (`false` — neither FFmpeg nor Chromium/Edge/Chrome binaries are bundled) |

---

## 2. Supported Operating Systems, Architectures & Exact Package Inventory

### 2.1 Linux Packages (GitHub Actions Run `52454269802` — Artifact `svg-animator-v1.4.0-rc3-linux`)

| Filename | OS / Arch | Size (Bytes) | SHA-256 Checksum | Verification Status |
|---|---|---:|---|---|
| `svg-animator_1.4.0-rc3_linux_amd64.tar.gz` | Linux `amd64` | `13,403,869` | `16cc696dfe4fca9410f1e5661af3cb6d267ba8eca6dd616e19ede80daf8a192f` | **PASS** (Built, verified, `systemd` install/restart/upgrade/SIGTERM/uninstall tested) |
| `svg-animator_1.4.0-rc3_linux_desktop_amd64.tar.gz` | Linux `amd64` | `13,373,653` | `6507ed67dd49d72667cafb0d4bbc6ff384b86c46df80c8b68f9ea0c94d8db4f1` | **PASS** (Built, verified, non-root XDG + busy-port + reuse + Chrome 155 tested) |
| `svg-animator_1.4.0-rc3_amd64.deb` | Debian/Ubuntu `amd64` | `10,440,378` | `dc80c2dc5bb2c3f9f6e7d700fb5e19751b8863d09822beeeaef2388afbc3fa6c` | **PASS** (Built, verified, isolated `dpkg --unpack`, `postinst`/`postrm` syntax & `-smoke-test` tested) |
| `svg-animator_1.4.0-rc3_linux_arm64.tar.gz` | Linux `arm64` | `12,498,522` | `7cb3fa261114c05692b773b1ba22d2cce6847edd0a62ba5dbfb06c1e65ba4bda` | **CROSS-BUILT & HYGIENE-VERIFIED** (Native ARM64 runtime **NOT TESTED**) |
| `svg-animator_1.4.0-rc3_linux_desktop_arm64.tar.gz` | Linux `arm64` | `12,473,935` | `e46a73ecf80aed6ec5cefdb426bb481f174c6a86015d2e7aefddf79f553ea59a` | **CROSS-BUILT & HYGIENE-VERIFIED** (Native ARM64 runtime **NOT TESTED**) |
| `svg-animator_1.4.0-rc3_arm64.deb` | Debian/Ubuntu `arm64` | `9,467,572` | `bfa18f3d8a5aa2f6ff5a9a57ed961e0d3914d6ddace320076a6487a7aa07d02d` | **CROSS-BUILT & HYGIENE-VERIFIED** (Native ARM64 runtime **NOT TESTED**) |
| `svg-animator-skill-1.4.0-rc3.zip` | Cross-platform | `25,660` | `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` | **PASS** (Bit-for-bit identical across Linux & Windows CI; 0 leaks) |
| `BUILD-METADATA.json` | Linux CI Metadata | `2,213` | `7d51f5de0be65ca4a37401024910fbd996876e01fb8bc1c9e65d4cb62cdedb6a` | **PASS** (UTF-8 no BOM, schema verified) |
| `BUILD_MANIFEST.txt` | Linux CI Provenance | `612` | `bda90ce921ba31db2cf5f28c4f98190a9cb3f1f61ff158d5fba0e0ce816a4da0` | **PASS** |
| `RELEASE_NOTES.md` | Release Summary | `2,043` | `7d8bf4b7d689e81bb50df5df951f13fd40c7a40808c75f8baa7c3939be4f2e96` | **PASS** |

### 2.2 Windows Packages (GitHub Actions Run `52454269802` — Artifact `svg-animator-v1.4.0-rc3-windows-amd64`)

| Filename | OS / Arch | Size (Bytes) | SHA-256 Checksum | Verification Status |
|---|---|---:|---|---|
| `SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe` | Windows 10/11 `x64` | `10,224,625` | `082ba513f0fe3da62744e77b9da11994ed17b04ec378af6aba670da3ba312ab3` | **PASS** (Built on `windows-latest` CI; physical Win11 spaced-path install/shortcuts/Chrome/upgrade/uninstall tested; unsigned `NotSigned` honestly documented) |
| `svg-animator_1.4.0-rc3_windows_amd64.zip` | Windows 10/11 `x64` | `24,132,767` | `b86f760504327496b75fe22363abde9d7df1f9450d0827cf241e074e495dabfa` | **PASS** (Built on `windows-latest` CI; physical Win11 spaced-path extract/3 applets/self-contained config/`-smoke-test` tested) |
| `sva-remote.exe` | Windows 10/11 `x64` | `6,589,952` | `5a70dbf3ba7f92b386b62dd72264491c001b3d3625dd6eefa9073cde7c02a7f2` | **PASS** (Verified clean `f67ba65` version on physical Win11) |
| `svg-animator-skill-1.4.0-rc3.zip` | Cross-platform | `25,660` | `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` | **PASS** (Bit-for-bit identical to Linux CI) |
| `BUILD-METADATA.json` | Windows CI Metadata | `1,069` | `797984b24ad1095f029267ff0fcf2851ab3dd853471e9420710cbf0dc8eb4433` | **PASS** (UTF-8 no BOM, schema verified) |

---

## 3. Prerequisites, Optional Dependencies & Documentation Locations

- **Runtime Prerequisites:** None beyond a standard 64-bit Linux (`systemd` optional for Server Mode) or Windows 10/11 `x64` system and any modern web browser. **Zero developer tools required** (no Go, Node.js, Python, Git, Bash, MSYS2, or WSL).
- **Optional Third-Party Dependencies (Not Bundled):**
  - **Chromium / Google Chrome / Microsoft Edge:** Enables PNG/JPEG/WebP still rasterization and animation frame capture. Most Windows 10/11 systems already include Microsoft Edge.
  - **FFmpeg:** Enables MP4, Animated WebP, and APNG video/animated image encoding (optional WinGet `Gyan.FFmpeg` GPL v3.0 opt-in in Windows installer, unchecked by default).
  - **Optional AI Provider (Ollama / OpenAI-compatible):** Strictly disabled and offline by default; Studio operates fully without any AI backend.
- **Bundled Installation Manual:** Complete 12-document manual under `docs/installation/` in repository and every Linux `.tar.gz`/`.deb` (`/usr/share/doc/svg-animator/installation/`, `~/.local/share/svg-animator-docs/installation/`) and Windows `.exe`/`.zip` (`docs\installation\`).
- **Third-Party Notices:** `LICENSE` (MIT) and `THIRD_PARTY_NOTICES.md` included in every installable package.

---

## 4. Known Limitations (Honest Disclosures)

1. **Unsigned Windows Executables:** Community/RC Windows `.exe` binaries and installer are currently **unsigned** (`Authenticode: NotSigned`). Windows Defender SmartScreen may display an unrecognized app prompt; both `WINDOWS-INSTALLER.md` and `WINDOWS-PORTABLE.md` instruct users to verify SHA-256 first and never disable Defender globally.
2. **Linux ARM64 Cross-Built Only:** ARM64 `.tar.gz` and `.deb` packages are cross-compiled and archive-hygiene verified, but native ARM64 runtime execution is **NOT TESTED** (no ARM64 hardware available).
3. **macOS Native Runtime:** Cross-compilation (`GOOS=darwin GOARCH=arm64 go vet`) passes, but macOS runtime is **NOT TESTED** (no macOS host available).
4. **Full Bare-Metal Reboot Persistence:** Linux `systemd` boot enablement was verified via `systemctl enable --runtime` and `systemctl restart` inside a shared Linux container; a physical host reboot cycle was **NOT TESTED**.
5. **Pre-Release `.deb` Version Ordering Note (Reviewer B):** Under Debian `dpkg` rules, pre-release hyphenated `1.4.0-rc3` sorts higher than `1.4.0` (unlike `1.4.0~rc3`). Fresh GA `1.4.0` installs and `1.4.0 → 1.4.1` upgrades are unaffected; if an RC `.deb` is distributed before GA, normalize `DEBIAN/control` `Version:` to tilde notation (`1.4.0~rc3`) prior to publishing pre-release `.deb` packages.

---

## 5. Independent Release-Candidate Review Verdicts (Stage 35C Part 2)

| Reviewer | Domain | Verdict | Findings Summary |
|---|---|---|---|
| **Reviewer A (`9443f841`)** | Release Integration (Git ancestry, WASM/Skill parity, CI, manifest) | **APPROVED WITH OBSERVATIONS** | `0 CRITICAL`, `0 HIGH`, `1 MEDIUM` (`F-INT-01` — closed in this commit by recording exact reviewer IDs/verdicts and syncing remotes), `2 LOW`, `2 OBS` |
| **Reviewer B (`29dbac12`)** | Linux Server & Desktop (`systemd`, `.deb`, XDG, hardening, upgrade/uninstall) | **APPROVED WITH OBSERVATIONS** | `0 CRITICAL`, `0 HIGH`, `1 MEDIUM` (Debian `.deb` `~rc` pre-release version-sorting note recorded above), `2 LOW`, `3 OBS` |
| **Reviewer C (`b6beaa27`)** | Windows Installer & Portable (Inno Setup 6, shortcuts, SmartScreen, data preservation) | **APPROVED WITH OBSERVATIONS** | `0 CRITICAL`, `0 HIGH`, `0 MEDIUM`, `2 LOW`, `3 OBS` |
| **Reviewer D (`13a14036`)** | Security & Public Distribution (hygiene, secrets, auth defaults, notices) | **APPROVED WITH OBSERVATIONS** | `0 CRITICAL`, `0 HIGH`, `0 MEDIUM`, `0 LOW`, `5 OBS` (`0` private hostname/IP/secret leaks) |

---

## 6. Exact Non-Fast-Forward Merge & Release Procedure (Awaiting Explicit Owner Approval)

Do **not** execute until the project owner grants explicit approval:

1. **Merge into `main` (zero conflicts verified via `git merge-tree --write-tree main HEAD`):**
   ```bash
   git checkout main
   git pull --ff-only origin main
   git merge --no-ff stage35c-final-release-candidate -m "Merge Stage 35/35B/35C self-hosted release candidate (v1.4.0-rc3)"
   ```
2. **Post-merge verification & remote sync:** Run `go test -count=1 ./...`, `node scripts/regression-harness.js`, push `main` to `origin`, `gitea`, and `github`, and verify green `Build Self-Hosted Distributions (Linux & Windows)` CI on merged `main`.
3. **Controlled Deployment (separate approval):** Back up existing SQLite databases and configs before upgrading managed servers or desktop installations.
4. **Formal Public Release (separate approval):** Only after explicit owner release approval, tag `v1.4.0` on verified merged `main` and publish the final CI-built packages + `SHA256SUMS.txt` + `RELEASE_NOTES.md`.
