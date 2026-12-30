#!/usr/bin/env bash
set -Eeuo pipefail

# Administrator-invoked Linux server installer, upgrader, and uninstaller for SVG Animator Studio.
# - Safe by default: never overwrites studio_library.db, config.json, workflow_tokens.json, or studio_users.json.
# - Atomic binary replacement via temporary file + mv -f.
# - Generates conservative localhost_only config.json on first install via `svg-animator -init-config`.
# - Validates effective configuration with `-print-config` before starting/restarting systemd.

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

ACTION="install"
DRY_RUN=0
BINARY_SRC=""
REMOTE_SRC=""
SKILL_SRC=""
PREFIX="/usr/local"
BIN_DIR=""
TARGET_PATH=""
CONFIG_DIR="/etc/svg-animator"
DATA_DIR="/var/lib/svg-animator"
CACHE_DIR="/var/cache/svg-animator"
SERVICE_USER="svg-animator"
SERVICE_GROUP=""
SERVICE_NAME="svg-animator"
UNIT_DIR="/etc/systemd/system"
USE_SYSTEMD=1
CONTAINER_COMPAT="auto"
ENABLE_SERVICE=0
START_SERVICE=0
RESTART_SYSTEMD=""
PURGE_DATA=0

usage() {
  cat <<'EOF'
Usage: install-linux-server.sh [OPTIONS]

Actions (mutually exclusive; default: --install):
  --install                 Install binaries, directories, first-run config, and systemd unit
  --upgrade                 Atomically replace binaries and refresh unit; preserves config & DB
  --uninstall               Remove binaries and systemd unit; preserves config & DB by default

Options:
  --binary <path>           Path to svg-animator binary (auto-detected beside script if omitted)
  --sva-remote <path>       Path to sva-remote binary (auto-detected if present)
  --skill-bundle <path>     Path to svg-animator-skill-*.zip (optional, copied to <prefix>/share/svg-animator)
  --prefix <dir>            Installation prefix (default: /usr/local)
  --bin-dir <dir>           Binary install directory (default: <prefix>/bin)
  --target <path>           Legacy compatibility: atomic single-binary install to exact path
  --config-dir <dir>        Configuration directory (default: /etc/svg-animator)
  --data-dir <dir>          Persistent SQLite & workflow data directory (default: /var/lib/svg-animator)
  --cache-dir <dir>         Cache & temporary render workspace directory (default: /var/cache/svg-animator)
  --service-user <user>     Dedicated unprivileged service user (default: svg-animator)
  --service-group <group>   Service group (default: same as --service-user)
  --service-name <name>     systemd unit name without .service suffix (default: svg-animator)
  --unit-dir <dir>          systemd unit directory (default: /etc/systemd/system)
  --no-systemd              Skip systemd unit installation and systemctl operations
  --container-compat        Force container-safe systemd unit (omits mount-namespace directives that fail with 226/NAMESPACE in unprivileged LXC)
  --full-sandboxing         Force full bare-metal/VM systemd mount-namespace sandboxing
  --enable                  Run systemctl enable on the installed unit
  --start                   Start (on --install) or restart (on --upgrade) the systemd unit
  --restart-systemd <unit>  Legacy compatibility: restart named systemd unit after install
  --purge-data              With --uninstall only: also delete config, data, and cache directories
  --dry-run                 Print planned actions without modifying the filesystem or services
  -h, --help                Show this help message

Examples:
  # Standard server installation with systemd unit (localhost-only default)
  sudo ./install-linux-server.sh --install --enable --start

  # Non-destructive upgrade preserving config.json and studio_library.db
  sudo ./install-linux-server.sh --upgrade --start

  # Uninstall binaries and unit while keeping projects and config intact
  sudo ./install-linux-server.sh --uninstall
EOF
}

log() {
  printf '>> %s\n' "$*"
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
    --install) ACTION="install"; shift ;;
    --upgrade) ACTION="upgrade"; shift ;;
    --uninstall) ACTION="uninstall"; shift ;;
    --binary) BINARY_SRC="${2:-}"; shift 2 ;;
    --sva-remote) REMOTE_SRC="${2:-}"; shift 2 ;;
    --skill-bundle) SKILL_SRC="${2:-}"; shift 2 ;;
    --prefix) PREFIX="${2:-}"; shift 2 ;;
    --bin-dir) BIN_DIR="${2:-}"; shift 2 ;;
    --target) TARGET_PATH="${2:-}"; shift 2 ;;
    --config-dir) CONFIG_DIR="${2:-}"; shift 2 ;;
    --data-dir) DATA_DIR="${2:-}"; shift 2 ;;
    --cache-dir) CACHE_DIR="${2:-}"; shift 2 ;;
    --service-user) SERVICE_USER="${2:-}"; shift 2 ;;
    --service-group) SERVICE_GROUP="${2:-}"; shift 2 ;;
    --service-name) SERVICE_NAME="${2:-}"; shift 2 ;;
    --unit-dir) UNIT_DIR="${2:-}"; shift 2 ;;
    --no-systemd) USE_SYSTEMD=0; shift ;;
    --container-compat) CONTAINER_COMPAT="yes"; shift ;;
    --full-sandboxing) CONTAINER_COMPAT="no"; shift ;;
    --enable) ENABLE_SERVICE=1; shift ;;
    --start) START_SERVICE=1; shift ;;
    --restart-systemd) RESTART_SYSTEMD="${2:-}"; shift 2 ;;
    --purge-data) PURGE_DATA=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "[ERROR] Unknown argument: $1" >&2; usage; exit 1 ;;
  esac
done

if [ -z "${SERVICE_GROUP}" ]; then
  SERVICE_GROUP="${SERVICE_USER}"
fi

# Backward-compatible single-binary mode when --target is supplied explicitly
if [ -n "${TARGET_PATH}" ]; then
  if [ -z "${BINARY_SRC}" ] && [ -f "${SCRIPT_DIR}/svg-animator" ]; then
    BINARY_SRC="${SCRIPT_DIR}/svg-animator"
  fi
  if [ -z "${BINARY_SRC}" ] || [ ! -f "${BINARY_SRC}" ]; then
    echo "[ERROR] --binary must point to an existing svg-animator executable." >&2
    exit 1
  fi
  TARGET_DIR="$(dirname "${TARGET_PATH}")"
  run_cmd mkdir -p "${TARGET_DIR}"
  TMP_DEST="${TARGET_PATH}.new.$$"
  run_cmd install -m 0755 "${BINARY_SRC}" "${TMP_DEST}"
  run_cmd mv -f "${TMP_DEST}" "${TARGET_PATH}"
  log "Atomically installed ${TARGET_PATH}"
  if [ "${DRY_RUN}" -eq 0 ]; then
    "${TARGET_PATH}" -version || true
  fi
  if [ -n "${RESTART_SYSTEMD}" ] && command -v systemctl >/dev/null 2>&1; then
    log "Restarting systemd unit: ${RESTART_SYSTEMD}"
    run_cmd systemctl restart "${RESTART_SYSTEMD}"
  fi
  log "User databases (studio_library.db) and config.json were not modified."
  exit 0
fi

if [ -z "${BIN_DIR}" ]; then
  BIN_DIR="${PREFIX}/bin"
fi
SHARE_DIR="${PREFIX}/share/svg-animator"
MAIN_BIN="${BIN_DIR}/svg-animator"
REMOTE_BIN="${BIN_DIR}/sva-remote"
UNIT_FILE="${UNIT_DIR}/${SERVICE_NAME}.service"

# Uninstall workflow
if [ "${ACTION}" = "uninstall" ]; then
  log "Uninstalling SVG Animator Studio server (${SERVICE_NAME})..."
  if [ "${USE_SYSTEMD}" -eq 1 ] && command -v systemctl >/dev/null 2>&1; then
    if systemctl list-unit-files "${SERVICE_NAME}.service" >/dev/null 2>&1 || [ -f "${UNIT_FILE}" ]; then
      run_cmd systemctl stop "${SERVICE_NAME}.service" || true
      run_cmd systemctl disable "${SERVICE_NAME}.service" || true
    fi
  fi
  if [ -f "${UNIT_FILE}" ]; then
    run_cmd rm -f "${UNIT_FILE}"
    if [ "${USE_SYSTEMD}" -eq 1 ] && command -v systemctl >/dev/null 2>&1; then
      run_cmd systemctl daemon-reload || true
    fi
  fi
  run_cmd rm -f "${MAIN_BIN}" "${REMOTE_BIN}"
  if [ -d "${SHARE_DIR}" ]; then
    run_cmd rm -rf "${SHARE_DIR}"
  fi
  if [ "${PURGE_DATA}" -eq 1 ]; then
    for d in "${DATA_DIR}" "${CACHE_DIR}" "${CONFIG_DIR}"; do
      # REV-E-07: Canonicalize path (collapsing //, ., .., and symlinks) and block all critical system directories
      if command -v realpath >/dev/null 2>&1; then
        norm_d="$(realpath -m -- "${d}" 2>/dev/null || printf '%s' "${d}")"
      else
        norm_d="${d}"
        while [ "${norm_d}" != "/" ] && [ "${norm_d%/}" != "${norm_d}" ]; do
          norm_d="${norm_d%/}"
        done
      fi
      case "${norm_d}" in
        ""|"."|".."|"/"|"/bin"|"/sbin"|"/lib"|"/lib64"|"/boot"|"/dev"|"/proc"|"/sys"|"/run"|"/etc"|"/var"|"/var/lib"|"/var/cache"|"/usr"|"/usr/local"|"/opt"|"/srv"|"/home"|"/root"|"/tmp")
          echo "[ERROR] Refusing to purge unsafe directory path: '${d}' (resolved: '${norm_d}')" >&2
          exit 1
          ;;
      esac
    done
    log "Removing data, cache, and config directories (--purge-data requested)..."
    run_cmd rm -rf "${DATA_DIR}" "${CACHE_DIR}" "${CONFIG_DIR}"
  else
    log "Preserved user data and configuration:"
    log "  Config : ${CONFIG_DIR}"
    log "  Data   : ${DATA_DIR}"
    log "  Cache  : ${CACHE_DIR}"
    log "Re-run with --purge-data (or delete manually) only if you want to erase saved projects."
  fi
  log "Uninstall complete."
  exit 0
fi

# Auto-detect binaries from extracted release directory if not explicitly passed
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
if [ -z "${SKILL_SRC}" ]; then
  for candidate in "${SCRIPT_DIR}"/svg-animator-skill-*.zip; do
    if [ -f "${candidate}" ]; then
      SKILL_SRC="${candidate}"
      break
    fi
  done
fi

if [ -z "${BINARY_SRC}" ] || [ ! -f "${BINARY_SRC}" ]; then
  echo "[ERROR] svg-animator binary not found. Pass --binary <path> or run from an extracted release archive." >&2
  exit 1
fi

ensure_service_account() {
  if [ "${DRY_RUN}" -eq 1 ]; then
    log "[dry-run] Ensure unprivileged user/group ${SERVICE_USER}:${SERVICE_GROUP}"
    return 0
  fi
  if ! getent group "${SERVICE_GROUP}" >/dev/null 2>&1; then
    if command -v groupadd >/dev/null 2>&1; then
      groupadd --system "${SERVICE_GROUP}"
      log "Created system group: ${SERVICE_GROUP}"
    fi
  fi
  if ! id -u "${SERVICE_USER}" >/dev/null 2>&1; then
    if command -v useradd >/dev/null 2>&1; then
      local nologin="/usr/sbin/nologin"
      [ -x "${nologin}" ] || nologin="/sbin/nologin"
      [ -x "${nologin}" ] || nologin="/bin/false"
      useradd --system --gid "${SERVICE_GROUP}" --home-dir /nonexistent --no-create-home --shell "${nologin}" --comment "SVG Animator Studio Service" "${SERVICE_USER}"
      log "Created system user: ${SERVICE_USER}"
    else
      echo "[ERROR] Service user '${SERVICE_USER}' does not exist and useradd is unavailable." >&2
      exit 1
    fi
  fi
}

log "Installing SVG Animator Studio (${ACTION})..."
run_cmd mkdir -p "${BIN_DIR}" "${SHARE_DIR}" "${CONFIG_DIR}" "${DATA_DIR}" "${CACHE_DIR}"

# Atomic binary replacement
TMP_MAIN="${MAIN_BIN}.new.$$"
run_cmd install -m 0755 "${BINARY_SRC}" "${TMP_MAIN}"
run_cmd mv -f "${TMP_MAIN}" "${MAIN_BIN}"
log "Installed binary: ${MAIN_BIN}"

if [ -n "${REMOTE_SRC}" ] && [ -f "${REMOTE_SRC}" ]; then
  TMP_REMOTE="${REMOTE_BIN}.new.$$"
  run_cmd install -m 0755 "${REMOTE_SRC}" "${TMP_REMOTE}"
  run_cmd mv -f "${TMP_REMOTE}" "${REMOTE_BIN}"
  log "Installed remote CLI: ${REMOTE_BIN}"
fi

if [ -n "${SKILL_SRC}" ] && [ -f "${SKILL_SRC}" ]; then
  run_cmd install -m 0644 "${SKILL_SRC}" "${SHARE_DIR}/$(basename "${SKILL_SRC}")"
  log "Installed Agent Skill bundle: ${SHARE_DIR}/$(basename "${SKILL_SRC}")"
fi

for doc in LICENSE THIRD_PARTY_NOTICES.md Linux_Binary_Deployment_Guide.md; do
  if [ -f "${SCRIPT_DIR}/${doc}" ]; then
    run_cmd install -m 0644 "${SCRIPT_DIR}/${doc}" "${SHARE_DIR}/${doc}"
  fi
done
if [ -d "${SCRIPT_DIR}/docs/installation" ]; then
  run_cmd mkdir -p "${SHARE_DIR}/docs/installation"
  for md in "${SCRIPT_DIR}"/docs/installation/*.md; do
    [ -f "${md}" ] || continue
    run_cmd install -m 0644 "${md}" "${SHARE_DIR}/docs/installation/$(basename "${md}")"
  done
fi
for ex in config.server.example.json config.lan-example.json; do
  if [ -f "${SCRIPT_DIR}/packaging/linux/${ex}" ]; then
    run_cmd install -m 0644 "${SCRIPT_DIR}/packaging/linux/${ex}" "${SHARE_DIR}/${ex}"
  fi
done

if [ "${DRY_RUN}" -eq 0 ]; then
  "${MAIN_BIN}" -version
fi

# Generate conservative localhost_only config on first install (never overwrite existing config.json)
CONFIG_FILE="${CONFIG_DIR}/config.json"
if [ ! -f "${CONFIG_FILE}" ]; then
  log "Creating first-run localhost-only configuration at ${CONFIG_FILE}"
  run_cmd "${MAIN_BIN}" -init-config -config "${CONFIG_FILE}" -datadir "${DATA_DIR}"
else
  log "Preserving existing configuration: ${CONFIG_FILE}"
fi

# Validate configuration before touching systemd
if [ "${DRY_RUN}" -eq 0 ]; then
  log "Validating effective server configuration..."
  "${MAIN_BIN}" --mode server -config "${CONFIG_FILE}" -datadir "${DATA_DIR}" -print-config >/dev/null
  log "Configuration validated successfully."
fi

# Set directory permissions and ownership when running as root
if [ "$(id -u)" -eq 0 ] && [ "${USE_SYSTEMD}" -eq 1 ]; then
  ensure_service_account
  if [ "${DRY_RUN}" -eq 0 ]; then
    chown -R "${SERVICE_USER}:${SERVICE_GROUP}" "${DATA_DIR}" "${CACHE_DIR}" "${CONFIG_DIR}"
    chmod 0750 "${DATA_DIR}" "${CACHE_DIR}" "${CONFIG_DIR}"
    if [ -f "${CONFIG_FILE}" ]; then
      chmod 0640 "${CONFIG_FILE}"
    fi
  else
    log "[dry-run] chown -R ${SERVICE_USER}:${SERVICE_GROUP} ${DATA_DIR} ${CACHE_DIR} ${CONFIG_DIR}"
  fi
fi

# Install or refresh hardened systemd unit
if [ "${USE_SYSTEMD}" -eq 1 ]; then
  run_cmd mkdir -p "${UNIT_DIR}"
  USE_MOUNT_SANDBOX=1
  if [ "${CONTAINER_COMPAT}" = "yes" ]; then
    USE_MOUNT_SANDBOX=0
  elif [ "${CONTAINER_COMPAT}" = "auto" ]; then
    if command -v systemd-detect-virt >/dev/null 2>&1 && systemd-detect-virt --container --quiet 2>/dev/null; then
      USE_MOUNT_SANDBOX=0
      log "Detected container environment ($(systemd-detect-virt --container 2>/dev/null || echo container)); using container-safe systemd hardening (avoids 226/NAMESPACE in unprivileged LXC)."
    fi
  fi

  MOUNT_SANDBOX_BLOCK=""
  if [ "${USE_MOUNT_SANDBOX}" -eq 1 ]; then
    MOUNT_SANDBOX_BLOCK="$(cat <<EOF
# Writable state, cache, and configuration paths
ReadWritePaths=${DATA_DIR} ${CACHE_DIR} ${CONFIG_DIR}

# Filesystem & kernel mount-namespace hardening (bare-metal / VM hosts)
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectKernelLogs=true
ProtectControlGroups=true
ProtectClock=true
ProtectHostname=true
EOF
)"
  else
    MOUNT_SANDBOX_BLOCK="# Container-compatible mode: mount-namespace directives omitted to avoid 226/NAMESPACE in unprivileged LXC containers."
  fi

  UNIT_CONTENT="$(cat <<EOF
[Unit]
Description=SVG Animator Studio Web Server (${SERVICE_NAME})
Documentation=https://github.com/elric-seaoffate/svg-animator
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${SERVICE_USER}
Group=${SERVICE_GROUP}
EnvironmentFile=-/etc/default/${SERVICE_NAME}
Environment=CACHE_DIRECTORY=${CACHE_DIR}
WorkingDirectory=${DATA_DIR}
ExecStart=${MAIN_BIN} --mode server -config ${CONFIG_FILE}
Restart=on-failure
RestartSec=3
KillSignal=SIGTERM
TimeoutStopSec=20
StandardOutput=journal
StandardError=journal
SyslogIdentifier=${SERVICE_NAME}

${MOUNT_SANDBOX_BLOCK}

# Process hardening (works on bare-metal, VM, and unprivileged containers)
NoNewPrivileges=true
RestrictRealtime=true
RestrictSUIDSGID=true
LockPersonality=true
MemoryDenyWriteExecute=false
SystemCallArchitectures=native
CapabilityBoundingSet=
AmbientCapabilities=
UMask=0027

[Install]
WantedBy=multi-user.target
EOF
)"
  if [ "${DRY_RUN}" -eq 1 ]; then
    log "[dry-run] Would write hardened systemd unit to ${UNIT_FILE}"
  else
    printf '%s\n' "${UNIT_CONTENT}" > "${UNIT_FILE}"
    chmod 0644 "${UNIT_FILE}"
    log "Wrote hardened systemd unit: ${UNIT_FILE}"
  fi

  if command -v systemctl >/dev/null 2>&1; then
    run_cmd systemctl daemon-reload
    if [ "${ENABLE_SERVICE}" -eq 1 ]; then
      run_cmd systemctl enable "${SERVICE_NAME}.service"
    fi
    if [ -n "${RESTART_SYSTEMD}" ]; then
      run_cmd systemctl restart "${RESTART_SYSTEMD}"
    elif [ "${START_SERVICE}" -eq 1 ]; then
      if [ "${ACTION}" = "upgrade" ]; then
        run_cmd systemctl restart "${SERVICE_NAME}.service"
      else
        run_cmd systemctl start "${SERVICE_NAME}.service"
      fi
    fi
  else
    log "Note: systemctl not available in this environment; unit written to ${UNIT_FILE}."
  fi
fi

log "Completed ${ACTION} successfully."
log "  Binary     : ${MAIN_BIN}"
log "  Config     : ${CONFIG_FILE}"
log "  Data Dir   : ${DATA_DIR}"
log "  Cache Dir  : ${CACHE_DIR}"
if [ "${USE_SYSTEMD}" -eq 1 ]; then
  log "  Unit File  : ${UNIT_FILE}"
  if [ "${START_SERVICE}" -eq 0 ]; then
    log "Next steps:"
    log "  sudo systemctl enable --now ${SERVICE_NAME}.service"
    log "  sudo systemctl status ${SERVICE_NAME}.service"
    log "  sudo journalctl -u ${SERVICE_NAME}.service -f"
  fi
fi
