#!/usr/bin/env bash
set -Eeuo pipefail

# Non-destructive Linux server install/upgrade helper for SVG Animator Studio.
# Atomically replaces only the svg-animator executable; never overwrites
# studio_library.db, config.json, or user project data.

usage() {
  cat <<'EOF'
Usage: install-linux-server.sh --binary <path-to-svg-animator> [--target <install-path>] [--restart-systemd <unit>]

Examples:
  ./install-linux-server.sh --binary ./svg-animator --target /usr/local/bin/svg-animator
  ./install-linux-server.sh --binary ./svg-animator --target /home/nigel/svg-animator
EOF
}

BINARY_SRC=""
TARGET_PATH="/usr/local/bin/svg-animator"
SYSTEMD_UNIT=""

while [ $# -gt 0 ]; do
  case "$1" in
    --binary) BINARY_SRC="${2:-}"; shift 2 ;;
    --target) TARGET_PATH="${2:-}"; shift 2 ;;
    --restart-systemd) SYSTEMD_UNIT="${2:-}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage; exit 1 ;;
  esac
done

if [ -z "${BINARY_SRC}" ] || [ ! -f "${BINARY_SRC}" ]; then
  echo "[ERROR] --binary must point to an existing svg-animator executable." >&2
  exit 1
fi

TARGET_DIR="$(dirname "${TARGET_PATH}")"
mkdir -p "${TARGET_DIR}"

TMP_DEST="${TARGET_PATH}.new.$$"
install -m 0755 "${BINARY_SRC}" "${TMP_DEST}"
mv -f "${TMP_DEST}" "${TARGET_PATH}"

echo ">> Atomically installed ${TARGET_PATH}"
"${TARGET_PATH}" -version || true

if [ -n "${SYSTEMD_UNIT}" ] && command -v systemctl >/dev/null 2>&1; then
  echo ">> Restarting systemd unit: ${SYSTEMD_UNIT}"
  systemctl restart "${SYSTEMD_UNIT}"
fi

echo ">> User databases (studio_library.db) and config.json were not modified."
