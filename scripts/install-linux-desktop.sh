#!/usr/bin/env bash
set -Eeuo pipefail

# Non-root user-level Linux Desktop installer for SVG Animator Studio.
# Installs binaries to ~/.local/bin and integrates a .desktop launcher,
# scalable icon, and .sva MIME association under XDG user directories.
# Never requires root privileges and never deletes or overwrites user projects.

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

BIN_DIR="${HOME}/.local/bin"
XDG_DATA="${XDG_DATA_HOME:-${HOME}/.local/share}"
XDG_CONFIG="${XDG_CONFIG_HOME:-${HOME}/.config}"
BINARY_SRC=""
REMOTE_SRC=""
DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: install-linux-desktop.sh [OPTIONS]

Options:
  --binary <path>       Path to svg-animator binary (auto-detected beside script if omitted)
  --sva-remote <path>   Path to sva-remote binary (auto-detected if present)
  --bin-dir <dir>       User binary directory (default: ~/.local/bin)
  --dry-run             Print planned actions without writing files
  -h, --help            Show this help message

Installs:
  ~/.local/bin/svg-animator
  ~/.local/bin/sva-remote (if present)
  $XDG_DATA_HOME/applications/svg-animator.desktop
  $XDG_DATA_HOME/icons/hicolor/scalable/apps/svg-animator.svg
  $XDG_DATA_HOME/mime/packages/svg-animator.xml
EOF
}

run_cmd() {
  if [ "${DRY_RUN}" -eq 1 ]; then
    printf '[dry-run] %s\n' "$*"
  else
    "$@"
  fi
}

while [ $# -gt 0 ]; do
  case "$1" in
    --binary) BINARY_SRC="${2:-}"; shift 2 ;;
    --sva-remote) REMOTE_SRC="${2:-}"; shift 2 ;;
    --bin-dir) BIN_DIR="${2:-}"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "[ERROR] Unknown argument: $1" >&2; usage; exit 1 ;;
  esac
done

if [ -z "${BINARY_SRC}" ] && [ -f "${SCRIPT_DIR}/svg-animator" ]; then
  BINARY_SRC="${SCRIPT_DIR}/svg-animator"
fi
if [ -z "${REMOTE_SRC}" ]; then
  if [ -f "${SCRIPT_DIR}/bin/sva-remote" ]; then
    REMOTE_SRC="${SCRIPT_DIR}/bin/sva-remote"
  elif [ -f "${SCRIPT_DIR}/sva-remote" ]; then
    REMOTE_SRC="${SCRIPT_DIR}/sva-remote"
  fi
fi

if [ -z "${BINARY_SRC}" ] || [ ! -f "${BINARY_SRC}" ]; then
  echo "[ERROR] svg-animator binary not found. Pass --binary <path> or run from an extracted release archive." >&2
  exit 1
fi

APP_DIR="${XDG_DATA}/applications"
ICON_DIR="${XDG_DATA}/icons/hicolor/scalable/apps"
MIME_DIR="${XDG_DATA}/mime/packages"
DOC_DIR="${XDG_DATA}/svg-animator-docs"

run_cmd mkdir -p "${BIN_DIR}" "${APP_DIR}" "${ICON_DIR}" "${MIME_DIR}" "${DOC_DIR}"

MAIN_BIN="${BIN_DIR}/svg-animator"
TMP_MAIN="${MAIN_BIN}.new.$$"
run_cmd install -m 0755 "${BINARY_SRC}" "${TMP_MAIN}"
run_cmd mv -f "${TMP_MAIN}" "${MAIN_BIN}"
printf '>> Installed %s\n' "${MAIN_BIN}"

if [ -n "${REMOTE_SRC}" ] && [ -f "${REMOTE_SRC}" ]; then
  REMOTE_BIN="${BIN_DIR}/sva-remote"
  TMP_REMOTE="${REMOTE_BIN}.new.$$"
  run_cmd install -m 0755 "${REMOTE_SRC}" "${TMP_REMOTE}"
  run_cmd mv -f "${TMP_REMOTE}" "${REMOTE_BIN}"
  printf '>> Installed %s\n' "${REMOTE_BIN}"
fi

ICON_SRC="${SCRIPT_DIR}/packaging/linux/svg-animator.svg"
ICON_DEST="${ICON_DIR}/svg-animator.svg"
if [ -f "${ICON_SRC}" ]; then
  run_cmd install -m 0644 "${ICON_SRC}" "${ICON_DEST}"
fi

MIME_SRC="${SCRIPT_DIR}/packaging/linux/svg-animator.xml"
MIME_DEST="${MIME_DIR}/svg-animator.xml"
if [ -f "${MIME_SRC}" ]; then
  run_cmd install -m 0644 "${MIME_SRC}" "${MIME_DEST}"
fi

for doc in LICENSE THIRD_PARTY_NOTICES.md Linux_Binary_Deployment_Guide.md; do
  if [ -f "${SCRIPT_DIR}/${doc}" ]; then
    run_cmd install -m 0644 "${SCRIPT_DIR}/${doc}" "${DOC_DIR}/${doc}"
  fi
done
if [ -d "${SCRIPT_DIR}/docs/installation" ]; then
  run_cmd mkdir -p "${DOC_DIR}/installation"
  for md in "${SCRIPT_DIR}"/docs/installation/*.md; do
    [ -f "${md}" ] || continue
    run_cmd install -m 0644 "${md}" "${DOC_DIR}/installation/$(basename "${md}")"
  done
fi

DESKTOP_DEST="${APP_DIR}/svg-animator.desktop"
DESKTOP_CONTENT="$(cat <<EOF
[Desktop Entry]
Type=Application
Name=SVG Animator Studio
GenericName=SVG Animation and Presentation Studio
Comment=Create animated SVG diagrams, Low-Load widgets, and interactive presentations
Exec="${MAIN_BIN}" --mode desktop %f
Icon=${ICON_DEST}
Terminal=false
Categories=Graphics;VectorGraphics;AudioVideo;Development;
MimeType=application/x-svg-animator-sva;
StartupNotify=false
Keywords=SVG;Animation;Diagram;Presentation;Vector;
EOF
)"

if [ "${DRY_RUN}" -eq 1 ]; then
  printf '[dry-run] Would write %s\n' "${DESKTOP_DEST}"
else
  printf '%s\n' "${DESKTOP_CONTENT}" > "${DESKTOP_DEST}"
  chmod 0644 "${DESKTOP_DEST}"
  printf '>> Installed desktop launcher: %s\n' "${DESKTOP_DEST}"

  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database -q "${APP_DIR}" 2>/dev/null || true
  fi
  if command -v update-mime-database >/dev/null 2>&1; then
    update-mime-database "${XDG_DATA}/mime" >/dev/null 2>&1 || true
  fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t -f "${XDG_DATA}/icons/hicolor" >/dev/null 2>&1 || true
  fi
  "${MAIN_BIN}" -version
fi

printf '>> SVG Animator Studio Desktop installation complete (non-root).\n'
printf '>> User projects live in: %s/svg-animator\n' "${XDG_DATA}"
printf '>> User settings live in: %s/svg-animator\n' "${XDG_CONFIG}"
printf '>> Launch from your application menu or run: %s --mode desktop\n' "${MAIN_BIN}"
