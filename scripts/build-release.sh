#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

VERSION="${1:-1.4.1}"
OUT_DIR="${OUT_DIR:-release/v${VERSION}}"
ARCHS="${ARCHS:-amd64 arm64}"
BUILD_WINDOWS="${BUILD_WINDOWS:-1}"
GIT_COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
GIT_FULL_COMMIT="$(git rev-parse HEAD 2>/dev/null || echo unknown)"
if [ -n "$(git status --porcelain 2>/dev/null || true)" ]; then
  GIT_COMMIT="${GIT_COMMIT}-dirty"
fi
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
GO_VER="$(go version | awk '{print $3}')"
HOST_ARCH="$(go env GOARCH)"

echo "============================================================"
echo " SVG Animator Studio — Reproducible Distribution Builder"
echo "   Version    : ${VERSION}"
echo "   Git Commit : ${GIT_COMMIT}"
echo "   Build Date : ${BUILD_DATE}"
echo "   Go Version : ${GO_VER}"
echo "   Linux Arch : ${ARCHS}"
echo "   Output Dir : ${OUT_DIR}"
echo "============================================================"

# 1. Compile authoritative Go/WASM engine first so //go:embed embeds fresh WASM
./scripts/build-wasm.sh
WASM_SHA256="$(sha256sum internal/web/static/wasm/engine.wasm | awk '{print $1}')"
echo ">> Embedded engine.wasm SHA-256: ${WASM_SHA256}"

rm -rf "${OUT_DIR}"
mkdir -p "${OUT_DIR}"

STAGE_TMP="$(mktemp -d)"
trap 'rm -rf "${STAGE_TMP}"' EXIT

LDFLAGS="-s -w -X main.Version=${VERSION} -X main.GitCommit=${GIT_COMMIT} -X main.BuildDate=${BUILD_DATE} -X main.GoVersion=${GO_VER}"
REMOTE_LDFLAGS="${LDFLAGS} -X main.ClientVersion=${VERSION}"

# 2. Build a host binary first (or reuse amd64) to export the exact matching Agent Skill ZIP
HOST_BIN="${STAGE_TMP}/svg-animator-host"
CGO_ENABLED=0 GOOS=linux GOARCH="${HOST_ARCH}" \
  go build -trimpath -ldflags="${LDFLAGS}" -o "${HOST_BIN}" ./cmd/svg-animator
chmod 0755 "${HOST_BIN}"

SKILL_ZIP="${OUT_DIR}/svg-animator-skill-${VERSION}.zip"
"${HOST_BIN}" -export-skill-bundle "${SKILL_ZIP}" >/dev/null
SKILL_SHA256="$(sha256sum "${SKILL_ZIP}" | awk '{print $1}')"
echo ">> Exported matching Agent Skill bundle: ${SKILL_ZIP} (${SKILL_SHA256})"

build_arch() {
  local goarch="$1"
  local debarch="$2"
  local bin_path="${STAGE_TMP}/svg-animator-linux-${goarch}"
  local remote_path="${STAGE_TMP}/sva-remote-linux-${goarch}"

  echo ">> Building linux/${goarch} binaries (svg-animator & sva-remote)..."
  CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" \
    go build -trimpath -ldflags="${LDFLAGS}" -o "${bin_path}" ./cmd/svg-animator
  CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" \
    go build -trimpath -ldflags="${REMOTE_LDFLAGS}" -o "${remote_path}" ./cmd/sva-remote
  chmod 0755 "${bin_path}" "${remote_path}"

  # A. Linux Server & Portable tar.gz archive (explicit allowlist — zero runtime state/secrets)
  local srv_root="${STAGE_TMP}/tar-srv-${goarch}/svg-animator-${VERSION}-linux-${goarch}"
  mkdir -p "${srv_root}/bin" "${srv_root}/packaging/linux" "${srv_root}/docs/installation"
  cp "${bin_path}" "${srv_root}/svg-animator"
  cp "${remote_path}" "${srv_root}/bin/sva-remote"
  cp "${SKILL_ZIP}" "${srv_root}/"
  cp LICENSE THIRD_PARTY_NOTICES.md Linux_Binary_Deployment_Guide.md "${srv_root}/"
  cp docs/installation/*.md "${srv_root}/docs/installation/"
  cp packaging/linux/svg-animator.service \
     packaging/linux/svg-animator@.service \
     packaging/linux/config.server.example.json \
     packaging/linux/config.lan-example.json \
     packaging/linux/svg-animator.desktop \
     packaging/linux/svg-animator-desktop.desktop \
     packaging/linux/svg-animator.svg \
     packaging/linux/svg-animator.xml \
     "${srv_root}/packaging/linux/"
  cp scripts/install-linux-server.sh scripts/install-linux-desktop.sh scripts/uninstall-linux-desktop.sh "${srv_root}/"
  chmod 0755 "${srv_root}/svg-animator" "${srv_root}/bin/sva-remote" \
             "${srv_root}/install-linux-server.sh" "${srv_root}/install-linux-desktop.sh" "${srv_root}/uninstall-linux-desktop.sh"

  local srv_out="${OUT_DIR}/svg-animator_${VERSION}_linux_${goarch}.tar.gz"
  tar -C "${STAGE_TMP}/tar-srv-${goarch}" -czf "${srv_out}" "svg-animator-${VERSION}-linux-${goarch}"
  echo ">> Created Linux server/portable archive: ${srv_out}"

  # B. Linux Desktop Launcher tar.gz archive (non-root XDG user install)
  local desk_root="${STAGE_TMP}/tar-desk-${goarch}/svg-animator-desktop-${VERSION}-linux-${goarch}"
  mkdir -p "${desk_root}/bin" "${desk_root}/packaging/linux" "${desk_root}/docs/installation"
  cp "${bin_path}" "${desk_root}/svg-animator"
  cp "${remote_path}" "${desk_root}/bin/sva-remote"
  cp LICENSE THIRD_PARTY_NOTICES.md Linux_Binary_Deployment_Guide.md "${desk_root}/"
  cp docs/installation/*.md "${desk_root}/docs/installation/"
  cp packaging/linux/svg-animator-desktop.desktop \
     packaging/linux/svg-animator.svg \
     packaging/linux/svg-animator.xml \
     "${desk_root}/packaging/linux/"
  cp scripts/install-linux-desktop.sh scripts/uninstall-linux-desktop.sh "${desk_root}/"
  chmod 0755 "${desk_root}/svg-animator" "${desk_root}/bin/sva-remote" \
             "${desk_root}/install-linux-desktop.sh" "${desk_root}/uninstall-linux-desktop.sh"

  local desk_out="${OUT_DIR}/svg-animator_${VERSION}_linux_desktop_${goarch}.tar.gz"
  tar -C "${STAGE_TMP}/tar-desk-${goarch}" -czf "${desk_out}" "svg-animator-desktop-${VERSION}-linux-${goarch}"
  echo ">> Created Linux desktop archive: ${desk_out}"

  # C. Debian/Ubuntu .deb package
  if command -v dpkg-deb >/dev/null 2>&1; then
    local deb_root="${STAGE_TMP}/deb-${debarch}"
    mkdir -p \
      "${deb_root}/DEBIAN" \
      "${deb_root}/usr/bin" \
      "${deb_root}/usr/share/svg-animator" \
      "${deb_root}/usr/share/applications" \
      "${deb_root}/usr/share/icons/hicolor/scalable/apps" \
      "${deb_root}/usr/share/mime/packages" \
      "${deb_root}/usr/share/doc/svg-animator/installation" \
      "${deb_root}/lib/systemd/system"

    cp "${bin_path}" "${deb_root}/usr/bin/svg-animator"
    cp "${remote_path}" "${deb_root}/usr/bin/sva-remote"
    chmod 0755 "${deb_root}/usr/bin/svg-animator" "${deb_root}/usr/bin/sva-remote"
    cp "${SKILL_ZIP}" "${deb_root}/usr/share/svg-animator/"
    cp packaging/linux/config.server.example.json packaging/linux/config.lan-example.json "${deb_root}/usr/share/svg-animator/"
    cp packaging/linux/svg-animator.desktop "${deb_root}/usr/share/applications/"
    cp packaging/linux/svg-animator.svg "${deb_root}/usr/share/icons/hicolor/scalable/apps/"
    cp packaging/linux/svg-animator.xml "${deb_root}/usr/share/mime/packages/"
    cp packaging/linux/svg-animator.service packaging/linux/svg-animator@.service "${deb_root}/lib/systemd/system/"
    cp LICENSE THIRD_PARTY_NOTICES.md Linux_Binary_Deployment_Guide.md "${deb_root}/usr/share/doc/svg-animator/"
    cp docs/installation/*.md "${deb_root}/usr/share/doc/svg-animator/installation/"

    local installed_kb deb_version
    installed_kb="$(du -sk "${deb_root}" | awk '{print $1}')"
    # Debian dpkg requires Version to start with a digit and sorts tilde (~) pre-release versions lower than GA (e.g. 1.4.0~rc3 < 1.4.0)
    deb_version="${VERSION#v}"
    deb_version="${deb_version//-/\~}"

    cat > "${deb_root}/DEBIAN/control" <<EOF
Package: svg-animator
Version: ${deb_version}
Section: graphics
Priority: optional
Architecture: ${debarch}
Installed-Size: ${installed_kb}
Recommends: ffmpeg
Suggests: google-chrome-stable | chromium
Maintainer: SVG Animator Studio Contributors <noreply@github.com>
Description: SVG Animator Studio — Self-hosted SVG animation, widget, and presentation studio
 Self-hosted Go/WASM SVG animation studio supporting Desktop Mode and systemd
 Server Mode, compiled Go applets, Low-Load widgets, reusable components,
 native macro workflows, MCP automation, and optional Chromium/FFmpeg exports.
EOF

    cat > "${deb_root}/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = "configure" ]; then
  if ! getent group svg-animator >/dev/null 2>&1; then
    if command -v groupadd >/dev/null 2>&1; then
      groupadd --system svg-animator || true
    fi
  fi
  if ! id -u svg-animator >/dev/null 2>&1; then
    if command -v useradd >/dev/null 2>&1; then
      NOLOGIN="/usr/sbin/nologin"
      [ -x "$NOLOGIN" ] || NOLOGIN="/sbin/nologin"
      [ -x "$NOLOGIN" ] || NOLOGIN="/bin/false"
      useradd --system --gid svg-animator --home-dir /nonexistent --no-create-home --shell "$NOLOGIN" --comment "SVG Animator Studio Service" svg-animator || true
    fi
  fi
  mkdir -p /etc/svg-animator /var/lib/svg-animator /var/cache/svg-animator
  if [ ! -f /etc/svg-animator/config.json ] && [ -x /usr/bin/svg-animator ]; then
    /usr/bin/svg-animator -init-config -config /etc/svg-animator/config.json -datadir /var/lib/svg-animator >/dev/null 2>&1 || true
  fi
  if id -u svg-animator >/dev/null 2>&1; then
    chown -R svg-animator:svg-animator /etc/svg-animator /var/lib/svg-animator /var/cache/svg-animator || true
    chmod 0750 /etc/svg-animator /var/lib/svg-animator /var/cache/svg-animator || true
    [ -f /etc/svg-animator/config.json ] && chmod 0640 /etc/svg-animator/config.json || true
  fi
  if command -v systemd-detect-virt >/dev/null 2>&1 && systemd-detect-virt --container --quiet 2>/dev/null; then
    for unit in svg-animator.service svg-animator@.service; do
      mkdir -p "/etc/systemd/system/${unit}.d"
      cat > "/etc/systemd/system/${unit}.d/container-compat.conf" <<'DROPIN'
[Service]
ReadWritePaths=
ProtectSystem=no
ProtectHome=no
PrivateTmp=no
PrivateDevices=no
ProtectKernelTunables=no
ProtectKernelModules=no
ProtectKernelLogs=no
ProtectControlGroups=no
ProtectClock=no
ProtectHostname=no
DROPIN
    done
  fi
  if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload >/dev/null 2>&1 || true
  fi
fi
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi
if command -v update-mime-database >/dev/null 2>&1; then
  update-mime-database /usr/share/mime >/dev/null 2>&1 || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor >/dev/null 2>&1 || true
fi
exit 0
EOF

    cat > "${deb_root}/DEBIAN/prerm" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = "remove" ] && command -v systemctl >/dev/null 2>&1; then
  systemctl stop svg-animator.service >/dev/null 2>&1 || true
  systemctl stop 'svg-animator@*.service' >/dev/null 2>&1 || true
fi
exit 0
EOF

    cat > "${deb_root}/DEBIAN/postrm" <<'EOF'
#!/bin/sh
set -e
# Never delete user project data (~/.local/share/svg-animator, ~/.config/svg-animator, /var/lib/svg-animator, or /etc/svg-animator).
if [ "$1" = "purge" ]; then
  if command -v systemctl >/dev/null 2>&1; then
    systemctl disable svg-animator.service >/dev/null 2>&1 || true
  fi
  rm -rf /var/cache/svg-animator || true
  rm -f /etc/systemd/system/svg-animator.service.d/container-compat.conf /etc/systemd/system/svg-animator@.service.d/container-compat.conf || true
  rmdir /etc/systemd/system/svg-animator.service.d /etc/systemd/system/svg-animator@.service.d 2>/dev/null || true
fi
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload >/dev/null 2>&1 || true
fi
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi
if command -v update-mime-database >/dev/null 2>&1; then
  update-mime-database /usr/share/mime >/dev/null 2>&1 || true
fi
exit 0
EOF

    chmod 0755 "${deb_root}/DEBIAN/postinst" "${deb_root}/DEBIAN/prerm" "${deb_root}/DEBIAN/postrm"

    local deb_out="${OUT_DIR}/svg-animator_${VERSION}_${debarch}.deb"
    dpkg-deb --root-owner-group --build "${deb_root}" "${deb_out}" >/dev/null
    echo ">> Created Debian package: ${deb_out}"
  else
    echo ">> [WARN] dpkg-deb not found; skipping .deb build for ${debarch}"
  fi
}

for a in ${ARCHS}; do
  build_arch "${a}" "${a}"
done

build_windows_amd64() {
  local win_stage="${STAGE_TMP}/win-amd64/svg-animator-${VERSION}-windows-amd64"
  mkdir -p "${win_stage}/bin" "${win_stage}/docs/installation"

  echo ">> Cross-compiling windows/amd64 GUI binary (svg-animator.exe)..."
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags="${LDFLAGS} -H=windowsgui" -o "${win_stage}/svg-animator.exe" ./cmd/svg-animator

  echo ">> Cross-compiling windows/amd64 diagnostic console binary (svg-animator-console.exe)..."
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags="${LDFLAGS}" -o "${win_stage}/svg-animator-console.exe" ./cmd/svg-animator

  echo ">> Cross-compiling windows/amd64 remote client (bin/sva-remote.exe)..."
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags="${REMOTE_LDFLAGS}" -o "${win_stage}/bin/sva-remote.exe" ./cmd/sva-remote

  cp packaging/windows/svg-animator.ico "${win_stage}/"
  cp packaging/windows/README-FFMPEG.txt "${win_stage}/bin/"
  cp "${SKILL_ZIP}" "${win_stage}/"
  cp LICENSE THIRD_PARTY_NOTICES.md Windows_Binary_Deployment_Guide.md "${win_stage}/"
  cp docs/installation/*.md "${win_stage}/docs/installation/"

  local zip_out="${OUT_DIR}/svg-animator_${VERSION}_windows_amd64.zip"
  python3 - "${STAGE_TMP}/win-amd64" "${zip_out}" <<'PYEOF'
import os, sys, zipfile
src_root, zip_path = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(zip_path, 'w', compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
    for root, dirs, files in os.walk(src_root):
        dirs.sort()
        files.sort()
        for fn in files:
            full = os.path.join(root, fn)
            rel = os.path.relpath(full, src_root)
            zf.write(full, rel)
PYEOF
  echo ">> Created Windows portable archive: ${zip_out}"
}

if [ "${BUILD_WINDOWS}" = "1" ]; then
  build_windows_amd64
fi

cat > "${OUT_DIR}/BUILD_MANIFEST.txt" <<EOF
SVG Animator Studio Distribution Manifest
Version:      ${VERSION}
GitCommit:    ${GIT_COMMIT}
GitFullSHA:   ${GIT_FULL_COMMIT}
BuildDate:    ${BUILD_DATE}
GoVersion:    ${GO_VER}
WasmSHA256:   ${WASM_SHA256}
SkillSHA256:  ${SKILL_SHA256}
License:      MIT (see LICENSE and THIRD_PARTY_NOTICES.md)
WindowsNote:  Windows Inno Setup installer (SVG-Animator-Studio-${VERSION}-setup-x64.exe) is compiled on Windows via scripts/build-windows-installer.ps1 using packaging/windows/svg-animator.iss.
EOF

cat > "${OUT_DIR}/RELEASE_NOTES.md" <<EOF
# SVG Animator Studio v${VERSION}

- **Commit:** \`${GIT_COMMIT}\`
- **Build Date:** \`${BUILD_DATE}\`
- **Go Toolchain:** \`${GO_VER}\`
- **Embedded WASM SHA-256:** \`${WASM_SHA256}\`
- **Embedded Agent Skill SHA-256:** \`${SKILL_SHA256}\`

## Included Artefacts

- \`svg-animator_${VERSION}_linux_amd64.tar.gz\` — Self-hosted Linux x86_64 server & portable archive (includes \`install-linux-server.sh\`, hardened \`systemd\` units, example configs, \`sva-remote\`, \`docs/installation/\`, and Agent Skill ZIP)
- \`svg-animator_${VERSION}_linux_desktop_amd64.tar.gz\` — Non-root Linux x86_64 Desktop Mode launcher archive (includes \`install-linux-desktop.sh\`, \`.desktop\`, icon, \`docs/installation/\`, and \`.sva\` MIME registration)
- \`svg-animator_${VERSION}_amd64.deb\` — Debian/Ubuntu x86_64 package (Desktop + hardened \`systemd\` service + \`/usr/share/doc/svg-animator/installation/\`)
- \`svg-animator_${VERSION}_linux_arm64.tar.gz\`, \`svg-animator_${VERSION}_linux_desktop_arm64.tar.gz\`, \`svg-animator_${VERSION}_arm64.deb\` — Linux ARM64 cross-built packages (when \`arm64\` is included in \`ARCHS\`; cross-built and hygiene-verified; native ARM64 runtime NOT TESTED)
- \`svg-animator_${VERSION}_windows_amd64.zip\` — Portable Windows 10/11 x64 archive (GUI, Diagnostic Console, \`sva-remote.exe\`, \`docs/installation/\`, and Agent Skill ZIP; when \`BUILD_WINDOWS=1\` or built via \`build-windows-installer.ps1\`)
- \`svg-animator-skill-${VERSION}.zip\` — Standalone portable Agent Skill bundle
- \`BUILD-METADATA.json\` & \`SHA256SUMS.txt\` — Machine-readable build metadata and SHA-256 verification checksums

## Windows Installer

Build the per-user Inno Setup 6 installer (\`SVG-Animator-Studio-${VERSION}-setup-x64.exe\`) on Windows 10/11 via:

\`\`\`powershell
powershell -ExecutionPolicy Bypass -File scripts\\build-windows-installer.ps1 -Version ${VERSION}
\`\`\`

Neither FFmpeg nor any Chromium browser binary is bundled; both remain optional, independent third-party dependencies.
EOF

# Generate structured BUILD-METADATA.json and SHA256SUMS.txt
python3 - "${OUT_DIR}" "${VERSION}" "${GIT_COMMIT}" "${GIT_FULL_COMMIT}" "${BUILD_DATE}" "${GO_VER}" "${WASM_SHA256}" "${SKILL_SHA256}" <<'PYEOF'
import hashlib, json, os, sys
out_dir, version, git_commit, git_full, build_date, go_ver, wasm_sha, skill_sha = sys.argv[1:9]
artifacts = []
sum_lines = []
for fn in sorted(os.listdir(out_dir)):
    full = os.path.join(out_dir, fn)
    if not os.path.isfile(full) or fn in ("SHA256SUMS.txt", "BUILD-METADATA.json"):
        continue
    h = hashlib.sha256()
    with open(full, "rb") as f:
        for chunk in iter(lambda: f.read(65536), b""):
            h.update(chunk)
    digest = h.hexdigest()
    artifacts.append({
        "name": fn,
        "sizeBytes": os.path.getsize(full),
        "sha256": digest,
    })
    sum_lines.append(f"{digest}  {fn}")

meta = {
    "application": "SVG Animator Studio",
    "version": version,
    "gitCommit": git_commit,
    "gitFullCommit": git_full,
    "buildDate": build_date,
    "goVersion": go_ver,
    "wasmSha256": wasm_sha,
    "skillBundleSha256": skill_sha,
    "license": "MIT",
    "thirdPartyBundledBinaries": False,
    "artifacts": artifacts,
}
meta_path = os.path.join(out_dir, "BUILD-METADATA.json")
with open(meta_path, "w", encoding="utf-8") as f:
    json.dump(meta, f, indent=2)
    f.write("\n")

h = hashlib.sha256()
with open(meta_path, "rb") as f:
    h.update(f.read())
sum_lines.append(f"{h.hexdigest()}  BUILD-METADATA.json")
sum_lines.sort(key=lambda s: s.split("  ", 1)[1])

with open(os.path.join(out_dir, "SHA256SUMS.txt"), "w", encoding="utf-8") as f:
    f.write("\n".join(sum_lines) + "\n")
PYEOF

echo ">> Distribution artefacts generated in ${OUT_DIR}:"
ls -lh "${OUT_DIR}"
