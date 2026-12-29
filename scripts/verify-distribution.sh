#!/usr/bin/env bash
set -Eeuo pipefail

# Supply-chain integrity, archive hygiene, licensing, and public-hostname leak verifier
# for SVG Animator Studio distribution artifacts.

DIST_DIR="${1:-}"
if [ -z "${DIST_DIR}" ] || [ ! -d "${DIST_DIR}" ]; then
  echo "Usage: verify-distribution.sh <distribution-output-dir>" >&2
  exit 1
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

FAILS=0
fail() {
  echo "[FAIL] $*" >&2
  FAILS=$((FAILS + 1))
}
pass() {
  echo "[PASS] $*"
}

echo "============================================================"
echo " SVG Animator Studio — Distribution Hygiene & Integrity Check"
echo "   Directory: ${DIST_DIR}"
echo "============================================================"

# 1. Verify SHA256SUMS.txt
if [ -f "${DIST_DIR}/SHA256SUMS.txt" ]; then
  if (cd "${DIST_DIR}" && sha256sum -c SHA256SUMS.txt); then
    pass "SHA256SUMS.txt verified cleanly"
  else
    fail "SHA256SUMS.txt checksum mismatch"
  fi
else
  fail "SHA256SUMS.txt missing in ${DIST_DIR}"
fi

# 2. Verify BUILD-METADATA.json if present
if [ -f "${DIST_DIR}/BUILD-METADATA.json" ]; then
  if python3 - "${DIST_DIR}/BUILD-METADATA.json" <<'PY'
import json, sys
with open(sys.argv[1], "r", encoding="utf-8") as f:
    meta = json.load(f)
for k in ("version", "gitCommit", "buildDate", "goVersion", "wasmSha256"):
    if not meta.get(k):
        raise SystemExit(f"missing metadata key: {k}")
PY
  then
    pass "BUILD-METADATA.json schema verified"
  else
    fail "BUILD-METADATA.json invalid or missing required fields"
  fi
fi

# Forbidden artifact paths (runtime secrets, databases, private keys, live state)
check_file_list() {
  local label="$1"
  local list_file="$2"
  local bad
  bad="$(grep -Ei '(^|/)(\.env|.*\.db|.*\.db-wal|.*\.db-shm|config\.json|workflow_tokens\.json|studio_users\.json|ai_config\.json|instance\.lock|.*\.key|.*\.pem|render_workspace/)' "${list_file}" || true)"
  if [ -n "${bad}" ]; then
    fail "${label} contains forbidden runtime/secret file(s): ${bad}"
  else
    pass "${label} has zero forbidden runtime/secret/database files"
  fi
}

# Scan extracted text documentation/config/scripts for internal lab hostnames or private paths
scan_public_text() {
  local label="$1"
  local dir="$2"
  local hits
  hits="$(python3 - "${dir}" <<'PY'
import os, re, sys
root = sys.argv[1]
pattern = re.compile(
    r'(blackgrape|kiwiberry|hazelnut|raisin|quince|elderberry|echo4svg\.seaoffate\.net|e3animator\.seaoffate\.net|/home/nigel|192\.168\.100\.|192\.168\.111\.)',
    re.IGNORECASE,
)
exts = {'.md', '.txt', '.json', '.service', '.desktop', '.xml', '.sh', '.ps1', '.yaml', '.yml', '.iss'}
findings = []
for dp, _, fns in os.walk(root):
    for fn in fns:
        _, ext = os.path.splitext(fn)
        if ext.lower() not in exts and fn not in ('LICENSE', 'control', 'postinst', 'postrm'):
            continue
        p = os.path.join(dp, fn)
        try:
            with open(p, 'r', encoding='utf-8', errors='ignore') as f:
                for i, line in enumerate(f, 1):
                    m = pattern.search(line)
                    if m:
                        rel = os.path.relpath(p, root)
                        findings.append(f"{rel}:{i}: {m.group(0)}")
        except OSError:
            pass
if findings:
    print("\n".join(findings[:20]))
PY
)"
  if [ -n "${hits}" ]; then
    fail "${label} contains private lab hostname/IP/path reference(s):\n${hits}"
  else
    pass "${label} text files contain zero private lab hostname/IP leaks"
  fi
}

# 3. Inspect all .tar.gz archives
for arc in "${DIST_DIR}"/*.tar.gz; do
  [ -f "${arc}" ] || continue
  base="$(basename "${arc}")"
  list_f="${TMP_DIR}/${base}.list"
  tar -tzf "${arc}" > "${list_f}"
  check_file_list "${base}" "${list_f}"
  if ! grep -q '/LICENSE$' "${list_f}" || ! grep -q '/THIRD_PARTY_NOTICES.md$' "${list_f}"; then
    fail "${base} missing LICENSE or THIRD_PARTY_NOTICES.md"
  else
    pass "${base} includes LICENSE and THIRD_PARTY_NOTICES.md"
  fi
  if ! grep -q '/docs/installation/README.md$' "${list_f}"; then
    fail "${base} missing bundled docs/installation/README.md"
  else
    pass "${base} includes bundled installation manual (docs/installation/)"
  fi
  ext_dir="${TMP_DIR}/ext-${base}"
  mkdir -p "${ext_dir}"
  tar -xzf "${arc}" -C "${ext_dir}"
  scan_public_text "${base}" "${ext_dir}"
done

# 4. Inspect all .zip archives (excluding skill bundle which is docs/schemas)
for zf in "${DIST_DIR}"/*.zip; do
  [ -f "${zf}" ] || continue
  base="$(basename "${zf}")"
  list_f="${TMP_DIR}/${base}.list"
  python3 - "${zf}" "${list_f}" "${TMP_DIR}/ext-${base}" <<'PY'
import os, sys, zipfile
zp, lf, outd = sys.argv[1], sys.argv[2], sys.argv[3]
os.makedirs(outd, exist_ok=True)
with zipfile.ZipFile(zp, 'r') as z:
    raw_names = z.namelist()
    norm_names = [n.replace('\\', '/') for n in raw_names]
    with open(lf, 'w', encoding='utf-8') as f:
        f.write('\n'.join(norm_names) + '\n')
    for orig_n, norm_n in zip(raw_names, norm_names):
        if norm_n.endswith('/'):
            continue
        if any(norm_n.lower().endswith(e) for e in ('.md', '.txt', '.json', '.yaml', '.yml', '.sh', '.ps1')) or os.path.basename(norm_n) == 'LICENSE':
            dest = os.path.join(outd, *norm_n.split('/'))
            os.makedirs(os.path.dirname(dest), exist_ok=True)
            with open(dest, 'wb') as outf:
                outf.write(z.read(orig_n))
PY
  check_file_list "${base}" "${list_f}"
  if [[ "${base}" != svg-animator-skill-* ]]; then
    if ! grep -Eq '(^|/)LICENSE$' "${list_f}" || ! grep -Eq '(^|/)THIRD_PARTY_NOTICES\.md$' "${list_f}"; then
      fail "${base} missing LICENSE or THIRD_PARTY_NOTICES.md"
    else
      pass "${base} includes LICENSE and THIRD_PARTY_NOTICES.md"
    fi
    if ! grep -Eq '(^|/)docs/installation/README\.md$' "${list_f}"; then
      fail "${base} missing bundled docs/installation/README.md"
    else
      pass "${base} includes bundled installation manual (docs/installation/)"
    fi
    scan_public_text "${base}" "${TMP_DIR}/ext-${base}"
  else
    if ! grep -q 'SKILL.md' "${list_f}" || ! grep -q 'manifest.json' "${list_f}"; then
      fail "${base} missing SKILL.md or manifest.json"
    else
      pass "${base} contains SKILL.md and manifest.json"
    fi
    scan_public_text "${base}" "${TMP_DIR}/ext-${base}"
  fi
done

# 5. Inspect .deb packages
if command -v dpkg-deb >/dev/null 2>&1; then
  for deb in "${DIST_DIR}"/*.deb; do
    [ -f "${deb}" ] || continue
    base="$(basename "${deb}")"
    list_f="${TMP_DIR}/${base}.list"
    dpkg-deb -I "${deb}" >/dev/null || fail "${base} dpkg-deb -I failed"
    dpkg-deb -c "${deb}" | awk '{print $6}' > "${list_f}"
    check_file_list "${base}" "${list_f}"
    if ! grep -q './usr/bin/svg-animator$' "${list_f}" || ! grep -q './lib/systemd/system/svg-animator.service$' "${list_f}" || ! grep -q './usr/share/doc/svg-animator/installation/README.md$' "${list_f}" || ! grep -q './usr/share/doc/svg-animator/LICENSE$' "${list_f}" || ! grep -q './usr/share/doc/svg-animator/THIRD_PARTY_NOTICES.md$' "${list_f}"; then
      fail "${base} missing /usr/bin/svg-animator, systemd service, licence notices, or bundled installation manual"
    else
      pass "${base} Debian package layout, licence notices, and bundled installation manual verified"
    fi
    ext_dir="${TMP_DIR}/ext-${base}"
    mkdir -p "${ext_dir}"
    dpkg-deb -R "${deb}" "${ext_dir}"
    scan_public_text "${base}" "${ext_dir}"
  done
fi

if [ "${FAILS}" -gt 0 ]; then
  echo "============================================================"
  echo " DISTRIBUTION VERIFICATION FAILED (${FAILS} failure(s))"
  echo "============================================================"
  exit 1
fi

echo "============================================================"
echo " DISTRIBUTION VERIFICATION PASSED (0 failures)"
echo "============================================================"
