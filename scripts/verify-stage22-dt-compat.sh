#!/usr/bin/env bash
set -euo pipefail

# Stage 22 WS-6 — Real Cross-Repo Digital Twin (0.5.0-rc1) Compatibility Verification
# Clones nigel/digital-twin READ-ONLY into /tmp/dt-stage22-verify, runs DT baseline tests,
# and executes real Go integration tests importing Stage 22 generated .dtpack and SVGs
# through DT's actual pkg/dtpack, dt-designer/internal/sceneexport, and dt-presenter/internal/web.
#
# ZERO modifications or pushes to nigel/digital-twin remotes.

ARTIFACTS_DIR="${1:-$(pwd)/testlab/stage22/e2e/artifacts}"
DT_CLONE_DIR="/tmp/dt-stage22-verify"
DT_REPO_URL="${DT_REPO_URL:-https://blackgrape.seaoffate.net/nigel/digital-twin.git}"

if [ ! -f "$ARTIFACTS_DIR/scifi-netmon.dtpack" ]; then
  echo "ERROR: $ARTIFACTS_DIR/scifi-netmon.dtpack not found. Run cmd/stage22-e2e-verify first." >&2
  exit 1
fi

echo "==> 1. Cloning nigel/digital-twin read-only into $DT_CLONE_DIR..."
rm -rf "$DT_CLONE_DIR"
git clone --depth 1 "$DT_REPO_URL" "$DT_CLONE_DIR"

echo "==> 2. Recording Digital Twin baseline commit & version..."
(cd "$DT_CLONE_DIR" && git log -1 --oneline && cat VERSION 2>/dev/null || true)

echo "==> 3. Running Digital Twin baseline unit tests (pkg/dtpack, dt-designer/internal/sceneexport, dt-presenter SVG validator)..."
(cd "$DT_CLONE_DIR" && go test ./pkg/dtpack/... && (cd dt-designer && go test ./internal/sceneexport/...) && (cd dt-presenter && go test -run 'TestValidate|TestSVG' ./internal/web/...))

echo "==> 4. Running real Go integration tests importing Stage 22 .dtpack & SVGs through DT packages..."
cat > "$DT_CLONE_DIR/dt-designer/internal/sceneexport/stage22_compat_verify_test.go" <<EOF
package sceneexport

import (
	"os"
	"path/filepath"
	"testing"

	"digital-twin/pkg/dtpack"
)

func TestStage22GeneratedDTPackImport(t *testing.T) {
	artDir := "$ARTIFACTS_DIR"
	packPath := filepath.Join(artDir, "scifi-netmon.dtpack")

	loaded, err := dtpack.LoadFile(packPath, nil)
	if err != nil {
		t.Fatalf("DT pkg/dtpack.LoadFile rejected Stage 22 .dtpack: %v", err)
	}
	if loaded.Descriptor.Format != "dt-pack-v1" || loaded.Descriptor.SchemaVersion != 1 {
		t.Fatalf("unexpected dtpack descriptor: %+v", loaded.Descriptor)
	}
	if len(loaded.SVGContent) == 0 || len(loaded.ManifestYAML) == 0 {
		t.Fatalf("loaded dtpack has empty SVG or manifest")
	}

	rawPack, err := os.ReadFile(packPath)
	if err != nil {
		t.Fatalf("read %s: %v", packPath, err)
	}
	imported, err := ImportPackage(rawPack)
	if err != nil {
		t.Fatalf("DT dt-designer sceneexport.ImportPackage rejected Stage 22 .dtpack: %v", err)
	}
	if imported.Scene.SceneKey != "scifi-netmon" {
		t.Fatalf("expected scene_key scifi-netmon, got %q", imported.Scene.SceneKey)
	}
	t.Logf("PASS: DT dtpack.LoadFile + sceneexport.ImportPackage verified scifi-netmon.dtpack (%d bytes SVG, title=%q)", len(loaded.SVGContent), imported.Scene.Title)
}
EOF

cat > "$DT_CLONE_DIR/dt-presenter/internal/web/stage22_svg_verify_test.go" <<EOF
package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStage22GeneratedSVGsPassDTPresenterValidator(t *testing.T) {
	artDir := "$ARTIFACTS_DIR"
	files := []string{
		"scifi-netmon-dt.svg",
		"hex-gauge-01.svg",
		"hex-gauge-07.svg",
		"router-status-widget.svg",
		"menu-dashboard.svg",
	}
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join(artDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		_, ids, err := ValidateAndExtractSVGWithAssets(raw, nil)
		if err != nil {
			t.Fatalf("DT dt-presenter ValidateAndExtractSVGWithAssets REJECTED %s: %v", name, err)
		}
		if len(ids) == 0 {
			t.Fatalf("DT dt-presenter extracted 0 object IDs from %s", name)
		}
		t.Logf("PASS: DT dt-presenter accepted %s (%d bytes, %d extractable object IDs)", name, len(raw), len(ids))
	}
}
EOF

(cd "$DT_CLONE_DIR/dt-designer" && go test -v -run TestStage22GeneratedDTPackImport ./internal/sceneexport/...)
(cd "$DT_CLONE_DIR/dt-presenter" && go test -v -run TestStage22GeneratedSVGsPassDTPresenterValidator ./internal/web/...)

echo "==> 5. Cleaning up temporary clone ($DT_CLONE_DIR)..."
rm -rf "$DT_CLONE_DIR"
echo "ALL REAL CROSS-REPO DIGITAL TWIN 0.5.0-rc1 COMPATIBILITY CHECKS PASSED!"
