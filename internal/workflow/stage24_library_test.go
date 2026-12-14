package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage24SharedLibraryCrossProjectAndDTTelemetry(t *testing.T) {
	workflowsRoot := t.TempDir()

	// Project A: Authors component & theme, publishes both to shared library "scifi-netmon-lib"
	wsADir := filepath.Join(workflowsRoot, "proj-author")
	wsA, err := InitWorkspace(wsADir)
	if err != nil {
		t.Fatalf("InitWorkspace A: %v", err)
	}
	defer wsA.Close()

	masterA := `schemaVersion: "1.0.0"
approvalRequired: false
project:
  id: "proj-author"
  name: "Shared Library Author"
  version: "1.0.0"
theme:
  name: "aether-dark"
  version: "1.0.0"
  palette:
    bg: "#060b16"
    accent: "#22d3ee"
    text: "#e2e8f0"
subprojects:
  - id: "author"
    name: "Author Components"
    stages:
      - id: "publish"
        name: "Define and Publish"
        scriptRef: "scripts/publish.yaml"
`
	childA := `schemaVersion: "1.0.0"
id: "publish-script"
name: "Author and Publish Shared Gauge"
version: "1.0.0"
tasks:
  - id: "canvas"
    name: "Setup Canvas"
    skill: "canvas.configure"
    params:
      width: 240
      height: 240
      bgColor: "${theme.palette.bg}"
  - id: "hex-outer"
    name: "Hex Frame"
    skill: "primitive.create"
    dependsOn: ["canvas"]
    params:
      slot: "hex-outer"
      name: "Hex Outer"
      kind: "regular-polygon"
      sides: 6
      x: 50
      y: 50
      width: 160
      height: 160
      fill: "#0f172a"
      stroke: "${theme.palette.accent}"
      strokeWidth: 3
  - id: "assemble-gauge"
    name: "Assemble Hex Gauge Group"
    skill: "assembly.create"
    dependsOn: ["hex-outer"]
    params:
      name: "hex-gauge-asm"
      slots: ["hex-outer"]
  - id: "define-gauge"
    name: "Define Hex Gauge"
    skill: "component.define"
    dependsOn: ["assemble-gauge"]
    params:
      assembly: "hex-gauge-asm"
      namespace: "network"
      name: "hex-telemetry-gauge"
      version: "1.0.0"
      description: "Reusable hexagonal telemetry gauge"
      parameters:
        - name: "accentColor"
          type: "color"
          default: "#22d3ee"
          bindings:
            - slot: "hex-outer"
              property: "stroke"
  - id: "pub-gauge"
    name: "Publish Gauge to Shared Library"
    skill: "library.publish"
    dependsOn: ["define-gauge"]
    params:
      library: "scifi-netmon-lib"
      component: "network.hex-telemetry-gauge"
      version: "1.0.0"
  - id: "pub-theme"
    name: "Publish Theme to Shared Library"
    skill: "library.publish_theme"
    dependsOn: ["pub-gauge"]
    params:
      library: "scifi-netmon-lib"
      name: "aether-dark"
      version: "1.0.0"
`
	if err := os.WriteFile(filepath.Join(wsADir, "master.yaml"), []byte(masterA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsADir, "scripts", "publish.yaml"), []byte(childA), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ExecuteWorkspace(context.Background(), wsA, ExecuteOptions{Approved: true}); err != nil {
		t.Fatalf("ExecuteWorkspace A failed: %v", err)
	}

	// Project B: Completely independent consumer project with ZERO primitive definitions!
	wsBDir := filepath.Join(workflowsRoot, "proj-consumer")
	wsB, err := InitWorkspace(wsBDir)
	if err != nil {
		t.Fatalf("InitWorkspace B: %v", err)
	}
	defer wsB.Close()

	masterB := `schemaVersion: "1.0.0"
approvalRequired: false
project:
  id: "proj-consumer"
  name: "Shared Library Consumer"
  version: "1.0.0"
subprojects:
  - id: "dashboard"
    name: "Dashboard"
    stages:
      - id: "assemble"
        name: "Import and Assemble"
        scriptRef: "scripts/assemble.yaml"
`
	childB := `schemaVersion: "1.0.0"
id: "assemble-script"
name: "Import Shared Gauge and Export"
version: "1.0.0"
tasks:
  - id: "canvas"
    name: "Canvas"
    skill: "canvas.configure"
    params:
      width: 480
      height: 260
      bgColor: "#060b16"
  - id: "imp-theme"
    name: "Import Aether Dark Theme"
    skill: "library.import_theme"
    dependsOn: ["canvas"]
    params:
      library: "scifi-netmon-lib"
      theme: "aether-dark"
      version: "1.0.0"
  - id: "imp-gauge"
    name: "Import Shared Hex Gauge"
    skill: "library.import"
    dependsOn: ["imp-theme"]
    params:
      library: "scifi-netmon-lib"
      component: "network.hex-telemetry-gauge"
      version: "1.0.0"
      includeDependencies: true
  - id: "place-gauge"
    name: "Place Shared Hex Gauge Instance"
    skill: "component.instantiate"
    dependsOn: ["imp-gauge"]
    params:
      component: "network.hex-telemetry-gauge"
      version: "1.0.0"
      instanceName: "core-cpu-gauge"
      x: 50
      y: 50
      overrides:
        accentColor: "#f59e0b"
  - id: "export-svg"
    name: "Export Assembled SVG"
    skill: "export.svg"
    dependsOn: ["place-gauge"]
    outputPath: "outputs/assembled-gauge.svg"
  - id: "export-telemetry"
    name: "Export DT Telemetry Manifest"
    skill: "export.dt_telemetry_manifest"
    dependsOn: ["export-svg"]
    outputPath: "outputs/telemetry-bindings.json"
    params:
      sceneKey: "scifi-core-dashboard"
      sceneTitle: "Sci-Fi Core Telemetry"
`
	if err := os.WriteFile(filepath.Join(wsBDir, "master.yaml"), []byte(masterB), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsBDir, "scripts", "assemble.yaml"), []byte(childB), 0o644); err != nil {
		t.Fatal(err)
	}

	resB, err := ExecuteWorkspace(context.Background(), wsB, ExecuteOptions{Approved: true})
	if err != nil {
		t.Fatalf("ExecuteWorkspace B failed: %v", err)
	}
	if resB.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("expected completed consumer run, got %s", resB.Run.Status)
	}

	// Verify exported SVG contains overridden amber stroke from shared component
	svgRec, _ := wsB.Store.GetActiveTaskExecution("proj-consumer", "dashboard/assemble/export-svg")
	svgBytes, err := os.ReadFile(filepath.Join(wsBDir, filepath.FromSlash(svgRec.Outputs[0].Path)))
	if err != nil || !strings.Contains(string(svgBytes), "#f59e0b") {
		t.Fatalf("consumer SVG missing shared component override #f59e0b: err=%v", err)
	}

	// Verify DT Telemetry Binding Manifest
	tmRec, _ := wsB.Store.GetActiveTaskExecution("proj-consumer", "dashboard/assemble/export-telemetry")
	tmBytes, err := os.ReadFile(filepath.Join(wsBDir, filepath.FromSlash(tmRec.Outputs[0].Path)))
	if err != nil {
		t.Fatalf("read telemetry manifest: %v", err)
	}
	var manifest DTTelemetryManifest
	if err := json.Unmarshal(tmBytes, &manifest); err != nil {
		t.Fatalf("unmarshal telemetry manifest: %v", err)
	}
	if manifest.SchemaVersion != "dt-telemetry-bindings-v1" || !manifest.SafeSVGCompatible {
		t.Fatalf("unexpected telemetry manifest header: %+v", manifest)
	}
	if len(manifest.Instances) != 1 || manifest.Instances[0].ComponentName != "network.hex-telemetry-gauge" {
		t.Fatalf("expected 1 placed shared component instance in telemetry manifest, got %+v", manifest.Instances)
	}
}

func TestStage24SharedLibraryCompatibilityRestoreAndSecurity(t *testing.T) {
	libRoot := filepath.Join(t.TempDir(), "_libraries")
	store, err := NewSharedLibraryStore(libRoot)
	if err != nil {
		t.Fatal(err)
	}

	// Security: reject path traversal in library or component name
	if _, err := store.PublishComponent("../escape", "p", scene.CompositeDef{QualifiedName: "a.b", Version: "1.0.0"}, false); err == nil {
		t.Fatalf("expected error on path traversal library name")
	}
	if _, err := store.PublishComponent("valid-lib", "p", scene.CompositeDef{QualifiedName: "../evil", Version: "1.0.0"}, false); err == nil {
		t.Fatalf("expected error on path traversal component name")
	}

	defV1 := scene.CompositeDef{
		QualifiedName: "net.badge",
		Name:          "badge",
		Version:       "1.0.0",
		ComponentParameters: []scene.ComponentParamDef{
			{Name: "accent", Type: "color", Default: "#38bdf8"},
		},
	}
	if _, err := store.PublishComponent("ops-lib", "proj-1", defV1, false); err != nil {
		t.Fatalf("publish v1.0.0: %v", err)
	}

	// Compatible v1.1.0 (adds optional param)
	defV11 := defV1
	defV11.Version = "1.1.0"
	defV11.ComponentParameters = append([]scene.ComponentParamDef{}, defV1.ComponentParameters...)
	defV11.ComponentParameters = append(defV11.ComponentParameters, scene.ComponentParamDef{Name: "label", Type: "string", Default: "OK"})
	pub11, err := store.PublishComponent("ops-lib", "proj-1", defV11, false)
	if err != nil {
		t.Fatalf("publish compatible v1.1.0: %v", err)
	}
	if pub11.CompatibilityReport == nil || !pub11.CompatibilityReport.Compatible {
		t.Fatalf("expected compatible upgrade report for v1.1.0")
	}

	// Breaking v2.0.0 (removes accent param) -> blocked when force=false
	defV2 := scene.CompositeDef{
		QualifiedName: "net.badge",
		Name:          "badge",
		Version:       "2.0.0",
		ComponentParameters: []scene.ComponentParamDef{
			{Name: "label", Type: "string", Default: "OK"},
		},
	}
	if _, err := store.PublishComponent("ops-lib", "proj-1", defV2, false); err == nil || !strings.Contains(err.Error(), "INCOMPATIBLE_UPGRADE") {
		t.Fatalf("expected INCOMPATIBLE_UPGRADE when removing parameter without force, got: %v", err)
	}
	// Allowed with force=true
	if _, err := store.PublishComponent("ops-lib", "proj-1", defV2, true); err != nil {
		t.Fatalf("publish forced v2.0.0: %v", err)
	}

	// Restore active version back to v1.0.0 without deleting v1.1.0 or v2.0.0
	restored, err := store.RestoreComponentVersion("ops-lib", "net.badge", "1.0.0")
	if err != nil || restored.Version != "1.0.0" {
		t.Fatalf("RestoreComponentVersion failed: %+v, %v", restored, err)
	}
	libMeta, err := store.GetLibrary("ops-lib")
	if err != nil {
		t.Fatal(err)
	}
	if libMeta.Components["net.badge"].ActiveVersion != "1.0.0" || len(libMeta.Components["net.badge"].Versions) != 3 {
		t.Fatalf("expected active=1.0.0 and 3 preserved versions, got %+v", libMeta.Components["net.badge"])
	}

	// Tamper with v1.1.0 file on disk -> ImportComponent must reject hash mismatch!
	v11Path := filepath.Join(libRoot, "ops-lib", "components", "net.badge@1.1.0.json")
	if err := os.WriteFile(v11Path, []byte(`{"tampered":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ImportComponent("ops-lib", "net.badge", "1.1.0"); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("expected SHA-256 mismatch error on tampered library file, got: %v", err)
	}
}
