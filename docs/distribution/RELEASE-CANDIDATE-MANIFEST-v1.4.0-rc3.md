# SVG Animator Studio — Integrated `main` Release-Candidate Manifest (`v1.4.0-rc3`)

> **Status:** **INTEGRATED ON `main` & DEPLOYED TO MANAGED LINUX/WINDOWS HOSTS (STAGE 35E TECHNICAL VERIFICATION PASSED) — AWAITING OWNER GRAPHICAL ACCEPTANCE & PUBLIC RELEASE DECISION** (Merged via `--no-ff` into `main`, rebuilt from merged `main`, verified across Linux & Windows CI and live dual-platform deployments; **NOT YET TAGGED or PUBLICLY PUBLISHED as `v1.4.0`**).

---

## 1. Build Identity & Source Provenance

| Property | Value |
|---|---|
| **Product Name** | SVG Animator Studio |
| **Candidate Version** | `1.4.0-rc3` *(Debian control version: `1.4.0~rc3`, sorting strictly `< 1.4.0`)* |
| **Branch** | `main` |
| **Non-Fast-Forward Merge Commit** | `7a17cd80ae5ca1e7938c092cedd182e5e055cc50` (parents: prior `main` `513fb7f` + `stage35c-final-release-candidate` `5f47e8b`) |
| **Verified `main` Build Source Commit** | `167c42f2483479542c1c2e9ac4c29bc18ecde949` (`167c42f`, clean working tree on all 3 builders) |
| **Verified Development Lineage** | `513fb7f` (Stage 34A) → `64fb976` (Stage 35) → `df2f5a2` (Stage 35B) → `66f5228` (Stage 35C Part 1) → `5f47e8b` (Stage 35C Part 2) → `7a17cd8` (`--no-ff` merge) → `167c42f` (Stage 35D hardening & merged-`main` build) |
| **Go Toolchain Version** | `go1.26.0` (`CGO_ENABLED=0`, `-trimpath`) |
| **Embedded WASM Build Identity** | `internal/web/static/wasm/engine.wasm` — `10,378,921` bytes (`9.9 MB`), SHA-256 `1252093630ec526b084185b3a6dd4629d39dbd53d8cd4ef6656af3203b78bf39` (**bit-for-bit identical across Local Debian, GitHub `ubuntu-latest`, and GitHub `windows-latest`**) |
| **Embedded Agent Skill Bundle Identity** | `svg-animator-skill-1.4.0-rc3.zip` — `25,660` bytes, SHA-256 `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` (**bit-for-bit identical across Local Debian, GitHub `ubuntu-latest`, and GitHub `windows-latest`**) |
| **GitHub Actions `main` CI Runs** | Run `52457584373` (`Build Self-Hosted Distributions (Linux & Windows)` — `linux-amd64` + `windows-amd64` **`success`**) and Run `52457584390` (`Build Windows Installer (Stage 20-M2)` — `windows-amd64` **`success`**) |
| **Build Date (UTC)** | `2026-12-29T05:38:10Z` (Linux CI) / `2026-12-29T05:37:34Z` (Windows CI) |
| **License** | MIT (`LICENSE`); 100% bundled Go module disclosures in `THIRD_PARTY_NOTICES.md` |
| **Third-Party Bundled Binaries** | **None** (`false` — neither FFmpeg nor Chromium/Edge/Chrome binaries are bundled) |

---

## 2. Supported Operating Systems, Architectures & Exact Package Inventory (`main` `167c42f`)

### 2.1 Linux Packages (GitHub Actions Run `52457584373` — Artifact `svg-animator-v1.4.0-rc3-linux`)

| Filename | OS / Arch | Size (Bytes) | SHA-256 Checksum | Verification Status |
|---|---|---:|---|---|
| `svg-animator_1.4.0-rc3_linux_amd64.tar.gz` | Linux `amd64` | `13,405,320` | `9c43a37dacc7d0ebbb56dfe09bf6f9f47c282183e4bcede5d40f5d0fc42372d4` | **PASS** (Built, `verify-distribution.sh` 0 failures, live `systemd` install/restart/upgrade/SIGTERM/uninstall & Stage 35E live Linux server upgrade verified) |
| `svg-animator_1.4.0-rc3_linux_desktop_amd64.tar.gz` | Linux `amd64` | `13,374,951` | `1576aaa51e24b2616bdfcd5811b94625e39a7f94e439d4008fd2f066add27dfd` | **PASS** (Built, verified, non-root XDG + reuse + upgrade + uninstall + Chrome 155 tested) |
| `svg-animator_1.4.0-rc3_amd64.deb` | Debian/Ubuntu `amd64` | `10,441,370` | `c739ab82f865e6652aabd4d2a7565fdebbd3004f748e7927edeb13959af14650` | **PASS** (`DEBIAN/control` `Version: 1.4.0~rc3 < 1.4.0`, `postinst` `0640` config mode, isolated `dpkg --unpack`, `-smoke-test` PASS) |
| `svg-animator_1.4.0-rc3_linux_arm64.tar.gz` | Linux `arm64` | `12,499,825` | `f468fe98e3ac4d04cf448e374b7ae11c3d8f3dc595083991d722718a3f51bae2` | **CROSS-BUILT & HYGIENE-VERIFIED** (Native ARM64 runtime **NOT TESTED**) |
| `svg-animator_1.4.0-rc3_linux_desktop_arm64.tar.gz` | Linux `arm64` | `12,475,211` | `063cf7782d0eb568d04365ac3e57dc4b43876d17a4ea50abf3fbbbf0be4812df` | **CROSS-BUILT & HYGIENE-VERIFIED** (Native ARM64 runtime **NOT TESTED**) |
| `svg-animator_1.4.0-rc3_arm64.deb` | Debian/Ubuntu `arm64` | `9,468,826` | `1a0155b4090b09874e941e72c57df84f1823a3ec6c3d77532173110defe53152` | **CROSS-BUILT & HYGIENE-VERIFIED** (`Version: 1.4.0~rc3`; native ARM64 runtime **NOT TESTED**) |
| `svg-animator-skill-1.4.0-rc3.zip` | Cross-platform | `25,660` | `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` | **PASS** (Bit-for-bit identical across Local, Linux CI & Windows CI) |
| `BUILD_MANIFEST.txt` | Linux CI Provenance | `612` | `06dc24872ee373a5d957e3501620b289f4553fdb093d1db7834d00fbfc45b3e4` | **PASS** |
| `RELEASE_NOTES.md` | Release Summary | `2,043` | `4cdc28261f770fdbf44de5e8d56091455a82f7cb2add753825371e7952a89cbb` | **PASS** |

### 2.2 Windows Packages (GitHub Actions Run `52457584373` — Artifact `svg-animator-v1.4.0-rc3-windows-amd64`)

| Filename | OS / Arch | Size (Bytes) | SHA-256 Checksum | Verification Status |
|---|---|---:|---|---|
| `SVG-Animator-Studio-1.4.0-rc3-setup-x64.exe` | Windows 10/11 `x64` | `10,227,355` | `ad087bb385f57342e2f81134770e10875b3c4e24f1d3ed57e4b13ffcae972e16` | **PASS** (Built on `windows-latest` CI; physical Win11 spaced-path install/shortcuts/Chrome UI + screenshot/`10/10` `-smoke-test`/upgrade/uninstall tested; `NotSigned` honestly documented) |
| `svg-animator_1.4.0-rc3_windows_amd64.zip` | Windows 10/11 `x64` | `24,134,185` | `29cd3bda5e5471944b0b86a286a43faaab2e4d0cdc1feab9998297729b85ec12` | **PASS** (Built on `windows-latest` CI; physical Win11 spaced-path extract, 3 applets, `-init-config`/`-print-config`, `-smoke-test` tested) |
| `sva-remote.exe` | Windows 10/11 `x64` | `6,589,952` | `e15777ef966c5ffe212a3a1830f681d40b61bae543440264bee60e3d42a08020` | **PASS** |
| `svg-animator-skill-1.4.0-rc3.zip` | Cross-platform | `25,660` | `7d6628acc01347a29fc823e9e1f63658a7221ff7d33c348da9a60b50f5b7b4f0` | **PASS** (Bit-for-bit identical to Linux CI) |

---

## 3. Prerequisites, Optional Dependencies & Documentation Locations

- **Runtime Prerequisites:** Standard 64-bit Linux (`systemd` optional for Server Mode) or Windows 10/11 `x64` plus any modern web browser. **Zero developer toolchain required** (no Go, Node.js, Python, Git, Bash, MSYS2, or WSL).
- **Optional Third-Party Dependencies (Not Bundled):**
  - **Chromium / Google Chrome / Microsoft Edge:** Optional rasterization and animation frame capture.
  - **FFmpeg:** Optional MP4, Animated WebP, and APNG encoding (Windows installer offers optional unchecked-by-default WinGet `Gyan.FFmpeg` GPL v3.0 opt-in).
  - **Optional AI Provider (Ollama / OpenAI-compatible):** Strictly disabled and offline by default.
- **Bundled Installation Manual & Notices:** All 12 documents in `docs/installation/`, `LICENSE` (MIT), and `THIRD_PARTY_NOTICES.md` are bundled in every Linux `.tar.gz`/`.deb` and Windows `.exe`/`.zip` package.

---

## 4. Known Limitations (Honest Disclosures)

1. **Unsigned Windows Executables:** Windows installer and executables are unsigned (`Authenticode: NotSigned`). Windows Defender SmartScreen prompts may appear on first launch; both `WINDOWS-INSTALLER.md` and `WINDOWS-PORTABLE.md` document SHA-256 verification and advise never disabling Defender globally.
2. **Linux ARM64 Cross-Built Only:** ARM64 `.tar.gz` and `.deb` archives are cross-compiled and archive-hygiene verified; native ARM64 runtime execution is **NOT TESTED**.
3. **macOS Native Runtime:** `GOOS=darwin GOARCH=arm64 go vet` passes, but macOS native runtime is **NOT TESTED** and macOS support is not claimed.
4. **Bare-Metal Linux Reboot Persistence:** Verified via `systemd` `systemctl enable --runtime` and `systemctl restart` inside a Linux container; physical bare-metal reboot persistence is **NOT TESTED**.

*(Note: The Stage 35C Part 2 Debian pre-release version-ordering observation has been **RESOLVED** in `167c42f` via `DEBIAN/control` `Version: 1.4.0~rc3`, verified `dpkg --compare-versions 1.4.0~rc3 lt 1.4.0` = TRUE.)*

---

## 5. Independent Post-Merge Review Verdicts (Stage 35D)

| Reviewer | Scope | Verdict | Findings |
|---|---|---|---|
| **Post-Merge Reviewer 1 (`4ed14676`)** | Git ancestry, `--no-ff` preservation, WASM/Skill provenance, `167c42f` fixes, CI & manifest parity | **APPROVED WITH OBSERVATIONS** | `0 CRITICAL`, `0 HIGH`, `0 MEDIUM`, `2 LOW`, `3 OBS` (`LOW-01` stale pre-merge doc rows resolved in final sync commit) |
| **Post-Merge Reviewer 2 (`4bfd98e3`)** | Linux/Windows packaging, security defaults, public hygiene, installation docs & third-party notices | **APPROVED WITH OBSERVATIONS** | `0 CRITICAL`, `0 HIGH`, `0 MEDIUM`, `2 LOW`, `2 OBS` (`0` private leaks; `LOW-1` & `LOW-2` resolved in final sync commit) |

---

## 6. Remaining Owner Approvals Required

1. **Owner Graphical Acceptance (Stage 35E):** Controlled upgrades of the managed Linux server and persistent Windows 11 desktop installation to `v1.4.0-rc3` (`167c42f`) completed on `2026-12-29` with all automated and live browser checks passing; final owner graphical inspection is pending.
2. **Formal Public `v1.4.0` Release Publication Approval (Separate Decision):** Tagging `v1.4.0` on `main`, rebuilding GA `1.4.0` packages from the tag, and publishing a public GitHub Release remain gated on explicit owner approval.
