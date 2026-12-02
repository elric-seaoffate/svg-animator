#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

VERSION="${1:-1.3.0}"
OUT_DIR="${OUT_DIR:-release/v${VERSION}}"
GIT_COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
if [ -n "$(git status --porcelain 2>/dev/null || true)" ]; then
  GIT_COMMIT="${GIT_COMMIT}-dirty"
fi
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
GO_VER="$(go version | awk '{print $3}')"

echo "============================================================"
echo " SVG Animator Studio — Reproducible Linux Release Builder"
echo "   Version    : ${VERSION}"
echo "   Git Commit : ${GIT_COMMIT}"
echo "   Build Date : ${BUILD_DATE}"
echo "   Go Version : ${GO_VER}"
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

build_arch() {
  local goarch="$1"
  local debarch="$2"
  local bin_path="${STAGE_TMP}/svg-animator-linux-${goarch}"

  echo ">> Building linux/${goarch} binary..."
  CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" \
    go build -trimpath -ldflags="${LDFLAGS}" -o "${bin_path}" ./cmd/svg-animator
  chmod 0755 "${bin_path}"

  # Portable tar.gz archive (explicit allowlist — never includes .db, config.json, .env, or render_workspace)
  local tar_root="${STAGE_TMP}/tar-${goarch}/svg-animator-${VERSION}-linux-${goarch}"
  mkdir -p "${tar_root}/packaging/linux"
  cp "${bin_path}" "${tar_root}/svg-animator"
  cp LICENSE THIRD_PARTY_NOTICES.md Linux_Binary_Deployment_Guide.md "${tar_root}/"
  cp packaging/linux/svg-animator.desktop packaging/linux/svg-animator.svg \
     packaging/linux/svg-animator.xml packaging/linux/svg-animator.service \
     packaging/linux/svg-animator@.service "${tar_root}/packaging/linux/"
  cp scripts/install-linux-server.sh "${tar_root}/"
  chmod 0755 "${tar_root}/svg-animator" "${tar_root}/install-linux-server.sh"

  local tar_out="${OUT_DIR}/svg-animator_${VERSION}_linux_${goarch}.tar.gz"
  tar -C "${STAGE_TMP}/tar-${goarch}" -czf "${tar_out}" "svg-animator-${VERSION}-linux-${goarch}"
  echo ">> Created portable archive: ${tar_out}"

  # Debian .deb package
  if command -v dpkg-deb >/dev/null 2>&1; then
    local deb_root="${STAGE_TMP}/deb-${debarch}"
    mkdir -p \
      "${deb_root}/DEBIAN" \
      "${deb_root}/usr/bin" \
      "${deb_root}/usr/share/applications" \
      "${deb_root}/usr/share/icons/hicolor/scalable/apps" \
      "${deb_root}/usr/share/mime/packages" \
      "${deb_root}/usr/share/doc/svg-animator" \
      "${deb_root}/lib/systemd/system"

    cp "${bin_path}" "${deb_root}/usr/bin/svg-animator"
    chmod 0755 "${deb_root}/usr/bin/svg-animator"
    cp packaging/linux/svg-animator.desktop "${deb_root}/usr/share/applications/"
    cp packaging/linux/svg-animator.svg "${deb_root}/usr/share/icons/hicolor/scalable/apps/"
    cp packaging/linux/svg-animator.xml "${deb_root}/usr/share/mime/packages/"
    cp packaging/linux/svg-animator.service packaging/linux/svg-animator@.service "${deb_root}/lib/systemd/system/"
    cp LICENSE THIRD_PARTY_NOTICES.md Linux_Binary_Deployment_Guide.md "${deb_root}/usr/share/doc/svg-animator/"

    local installed_kb
    installed_kb="$(du -sk "${deb_root}" | awk '{print $1}')"

    cat > "${deb_root}/DEBIAN/control" <<EOF
Package: svg-animator
Version: ${VERSION}
Section: graphics
Priority: optional
Architecture: ${debarch}
Installed-Size: ${installed_kb}
Recommends: ffmpeg
Suggests: google-chrome-stable | chromium
Maintainer: SVG Animator Studio Maintainers <maintainers@seaoffate.net>
Description: SVG Animator Studio — SVG animation, diagram and presentation studio
 Self-hosted Go/WASM SVG animation studio supporting conventional SVG
 animations, Low-Load widgets, animated optical effects, cinematic camera
 journeys, stateful storyboard presentations, and Chromium-to-FFmpeg exports.
EOF

    cat > "${deb_root}/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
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

    cat > "${deb_root}/DEBIAN/postrm" <<'EOF'
#!/bin/sh
set -e
# Never delete user project data (~/.local/share/svg-animator, ~/.config/svg-animator, or /var/lib/svg-animator).
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi
if command -v update-mime-database >/dev/null 2>&1; then
  update-mime-database /usr/share/mime >/dev/null 2>&1 || true
fi
exit 0
EOF

    chmod 0755 "${deb_root}/DEBIAN/postinst" "${deb_root}/DEBIAN/postrm"

    local deb_out="${OUT_DIR}/svg-animator_${VERSION}_${debarch}.deb"
    dpkg-deb --root-owner-group --build "${deb_root}" "${deb_out}" >/dev/null
    echo ">> Created Debian package: ${deb_out}"
  else
    echo ">> [WARN] dpkg-deb not found; skipping .deb build for ${debarch}"
  fi
}

build_arch amd64 amd64
build_arch arm64 arm64

build_windows_amd64() {
  local win_stage="${STAGE_TMP}/win-amd64/svg-animator-${VERSION}-windows-amd64"
  mkdir -p "${win_stage}/bin"

  echo ">> Cross-compiling windows/amd64 GUI binary (svg-animator.exe)..."
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags="${LDFLAGS} -H=windowsgui" -o "${win_stage}/svg-animator.exe" ./cmd/svg-animator

  echo ">> Cross-compiling windows/amd64 diagnostic console binary (svg-animator-console.exe)..."
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags="${LDFLAGS}" -o "${win_stage}/svg-animator-console.exe" ./cmd/svg-animator

  cp packaging/windows/svg-animator.ico "${win_stage}/"
  cp packaging/windows/README-FFMPEG.txt "${win_stage}/bin/"
  cp LICENSE THIRD_PARTY_NOTICES.md Windows_Binary_Deployment_Guide.md "${win_stage}/"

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

build_windows_amd64

cat > "${OUT_DIR}/BUILD_MANIFEST.txt" <<EOF
SVG Animator Studio Release Manifest
Version:      ${VERSION}
GitCommit:    ${GIT_COMMIT}
BuildDate:    ${BUILD_DATE}
GoVersion:    ${GO_VER}
WasmSHA256:   ${WASM_SHA256}
License:      MIT (see LICENSE and THIRD_PARTY_NOTICES.md)
WindowsNote:  Windows Inno Setup installer (SVG-Animator-Studio-${VERSION}-setup-x64.exe) is compiled on Windows via scripts/build-windows-installer.ps1 using packaging/windows/svg-animator.iss.
EOF

cat > "${OUT_DIR}/RELEASE_NOTES.md" <<EOF
# SVG Animator Studio v${VERSION}

- **Commit:** \`${GIT_COMMIT}\`
- **Build Date:** \`${BUILD_DATE}\`
- **Go Toolchain:** \`${GO_VER}\`
- **Embedded WASM SHA-256:** \`${WASM_SHA256}\`

## Included Artefacts

- \`svg-animator_${VERSION}_amd64.deb\` — Debian/Ubuntu x86_64 package (Desktop + optional systemd Server Mode)
- \`svg-animator_${VERSION}_arm64.deb\` — Debian/Ubuntu ARM64 package
- \`svg-animator_${VERSION}_linux_amd64.tar.gz\` — Portable Linux x86_64 archive
- \`svg-animator_${VERSION}_linux_arm64.tar.gz\` — Portable Linux ARM64 archive
- \`svg-animator_${VERSION}_windows_amd64.zip\` — Portable Windows 10/11 x64 archive (GUI + Diagnostic Console binaries)
- \`SHA256SUMS.txt\` — SHA-256 verification checksums

## Windows Installer Note

Build the per-user Inno Setup installer (\`SVG-Animator-Studio-${VERSION}-setup-x64.exe\`) on Windows 10/11 with Inno Setup 6 via:

\`\`\`powershell
powershell -ExecutionPolicy Bypass -File scripts\\build-windows-installer.ps1 -Version ${VERSION}
\`\`\`

Initial Windows test builds are unsigned and will display a standard Windows Defender SmartScreen notice; see \`Windows_Binary_Deployment_Guide.md\`.
EOF

(
  cd "${OUT_DIR}"
  sha256sum svg-animator_* BUILD_MANIFEST.txt RELEASE_NOTES.md > SHA256SUMS.txt
)

echo ">> Release artefacts generated in ${OUT_DIR}:"
ls -lh "${OUT_DIR}"
