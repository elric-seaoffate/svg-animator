#!/usr/bin/env bash
set -Eeuo pipefail

# Non-root user-level Linux Desktop uninstaller for SVG Animator Studio.
# Removes installed binaries, desktop launcher, icon, and MIME registration.
# Preserves saved projects and settings by default unless --purge-data is passed.

BIN_DIR="${HOME}/.local/bin"
XDG_DATA="${XDG_DATA_HOME:-${HOME}/.local/share}"
XDG_CONFIG="${XDG_CONFIG_HOME:-${HOME}/.config}"
XDG_CACHE="${XDG_CACHE_HOME:-${HOME}/.cache}"
PURGE_DATA=0
DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: uninstall-linux-desktop.sh [OPTIONS]

Options:
  --bin-dir <dir>   User binary directory (default: ~/.local/bin)
  --purge-data      Also permanently delete saved projects, config, and cache
  --dry-run         Print planned actions without removing files
  -h, --help        Show this help message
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
    --bin-dir) BIN_DIR="${2:-}"; shift 2 ;;
    --purge-data) PURGE_DATA=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "[ERROR] Unknown argument: $1" >&2; usage; exit 1 ;;
  esac
done

APP_DIR="${XDG_DATA}/applications"
ICON_DEST="${XDG_DATA}/icons/hicolor/scalable/apps/svg-animator.svg"
MIME_DEST="${XDG_DATA}/mime/packages/svg-animator.xml"
DESKTOP_DEST="${APP_DIR}/svg-animator.desktop"
DOC_DIR="${XDG_DATA}/svg-animator-docs"

run_cmd rm -f "${BIN_DIR}/svg-animator" "${BIN_DIR}/sva-remote" "${DESKTOP_DEST}" "${ICON_DEST}" "${MIME_DEST}"
run_cmd rm -rf "${DOC_DIR}"

if [ "${DRY_RUN}" -eq 0 ]; then
  if command -v update-desktop-database >/dev/null 2>&1 && [ -d "${APP_DIR}" ]; then
    update-desktop-database -q "${APP_DIR}" 2>/dev/null || true
  fi
  if command -v update-mime-database >/dev/null 2>&1 && [ -d "${XDG_DATA}/mime" ]; then
    update-mime-database "${XDG_DATA}/mime" >/dev/null 2>&1 || true
  fi
fi

if [ "${PURGE_DATA}" -eq 1 ]; then
  printf '>> Removing user data, config, and cache (--purge-data requested)...\n'
  run_cmd rm -rf "${XDG_DATA}/svg-animator" "${XDG_CONFIG}/svg-animator" "${XDG_CACHE}/svg-animator"
else
  printf '>> Removed SVG Animator Studio binaries and desktop launcher.\n'
  printf '>> Preserved user projects and settings:\n'
  printf '>>   Data   : %s/svg-animator\n' "${XDG_DATA}"
  printf '>>   Config : %s/svg-animator\n' "${XDG_CONFIG}"
  printf '>>   Cache  : %s/svg-animator\n' "${XDG_CACHE}"
fi
