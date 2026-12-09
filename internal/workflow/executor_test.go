package workflow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func buildTestWorkflowWorkspace(t *testing.T, approvalRequired bool) *Workspace {
	t.Helper()
	root := t.TempDir()
	ws, err := InitWorkspace(root)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	t.Cleanup(func() { _ = ws.Close() })

	// Clean vector SVG icon asset
	iconSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48"><circle cx="24" cy="24" r="18" fill="none" stroke="#38bdf8" stroke-width="3"/><path d="M14 24 L34 24 M24 14 L24 34" stroke="#f59e0b" stroke-width="3"/></svg>`
	if err := os.WriteFile(filepath.Join(root, "assets", "router-icon.svg"), []byte(iconSVG), 0o644); err != nil {
		t.Fatalf("write icon asset: %v", err)
	}

	masterYAML := `schemaVersion: "1.0.0"
approvalRequired: ` + map[bool]string{true: "true", false: "false"}[approvalRequired] + `
project:
  id: "ws4-test-proj"
  name: "WS4 Test Project"
  version: "1.0.0"
theme:
  name: "fantasy-sci-fi"
  version: "1.0.0"
  palette:
    bg: "#070b14"
    panel: "#0f172a"
    accent: "#38bdf8"
    gold: "#f59e0b"
    text: "#e2e8f0"
  typography:
    fontFamily: "Inter, sans-serif"
assets:
  - id: "router-icon"
    path: "router-icon.svg"
    category: "icon"
subprojects:
  - id: "components"
    name: "Component Library"
    stages:
      - id: "define-hex"
        name: "Define Hex Gauge"
        scriptRef: "scripts/define_hex.yaml"
        failurePolicy: "stop"
  - id: "widgets"
    name: "Instances & Exports"
    dependsOn: ["components"]
    stages:
      - id: "instantiate-and-export"
        name: "Instantiate and Export"
        scriptRef: "scripts/widgets.yaml"
        dependsOn: ["components/define-hex"]
        failurePolicy: "continue"
`
	if err := os.WriteFile(filepath.Join(root, "master.yaml"), []byte(masterYAML), 0o644); err != nil {
		t.Fatalf("write master.yaml: %v", err)
	}

	defineHexYAML := `schemaVersion: "1.0.0"
id: "define-hex-script"
name: "Define Hex Gauge Component"
version: "1.0.0"
tasks:
  - id: "canvas"
    name: "Setup Component Canvas"
    skill: "canvas.configure"
    params:
      width: 240
      height: 240
      bgColor: "${theme.palette.bg}"
      duration: 6
  - id: "hex-frame"
    name: "Hex Outer Frame"
    skill: "primitive.create"
    dependsOn: ["canvas"]
    params:
      slot: "hex-frame"
      name: "Hex Frame"
      kind: "regular-polygon"
      sides: 6
      width: 168
      height: 168
      cornerRadius: 6
      x: 50
      y: 50
      fill: "${theme.palette.panel}"
      stroke: "${theme.palette.accent}"
      strokeWidth: 3
  - id: "inner-ring"
    name: "Inner Ring"
    skill: "primitive.create"
    dependsOn: ["hex-frame"]
    params:
      slot: "inner-ring"
      name: "Inner Ring"
      kind: "ring"
      width: 120
      height: 120
      innerRatio: 0.82
      x: 50
      y: 50
      fill: "${theme.palette.gold}"
  - id: "status-label"
    name: "Status Label"
    skill: "lite.create"
    dependsOn: ["inner-ring"]
    params:
      kind: "text-lite"
      slot: "status-label"
      name: "Status Label"
      text: "CORE-RTR"
      x: 50
      y: 50
      color: "${theme.palette.text}"
      fontSize: 16
  - id: "assemble-hex"
    name: "Assemble Hex Gauge"
    skill: "assembly.create"
    dependsOn: ["status-label"]
    params:
      name: "hex-gauge-asm"
      slots: ["hex-frame", "inner-ring", "status-label"]
  - id: "define-hex-comp"
    name: "Define network.hex-status-gauge"
    skill: "component.define"
    dependsOn: ["assemble-hex"]
    params:
      assembly: "hex-gauge-asm"
      namespace: "network"
      name: "hex-status-gauge"
      qualifiedName: "network.hex-status-gauge"
      version: "1.0.0"
      baseWidthPx: 240
      baseHeightPx: 240
      parameters:
        - name: "label"
          type: "string"
          default: "NODE"
          bindings:
            - slot: "status-label"
              property: "text"
        - name: "ringColor"
          type: "color"
          default: "#38bdf8"
          bindings:
            - slot: "hex-frame"
              property: "stroke"
`
	if err := os.WriteFile(filepath.Join(root, "scripts", "define_hex.yaml"), []byte(defineHexYAML), 0o644); err != nil {
		t.Fatalf("write define_hex.yaml: %v", err)
	}

	widgetsYAML := `schemaVersion: "1.0.0"
id: "widgets-script"
name: "Instantiate and Export Widgets"
version: "1.0.0"
tasks:
  - id: "setup-canvas"
    name: "Widget Canvas"
    skill: "canvas.configure"
    params:
      width: 320
      height: 240
      bgColor: "${theme.palette.bg}"
      duration: 6
  - id: "place-icon"
    name: "Place Router Icon"
    skill: "asset.place_svg"
    dependsOn: ["setup-canvas"]
    assetRefs: ["router-icon"]
    params:
      assetId: "router-icon"
      name: "router-icon-img"
      x: 15
      y: 20
      width: 48
      height: 48
  - id: "bool-a"
    name: "Boolean Base A"
    skill: "primitive.create"
    dependsOn: ["setup-canvas"]
    params:
      slot: "bool-a"
      name: "Bool A"
      kind: "rect"
      x: 30
      y: 50
      width: 60
      height: 40
      fill: "#1e293b"
  - id: "bool-b"
    name: "Boolean Base B"
    skill: "primitive.create"
    dependsOn: ["bool-a"]
    params:
      slot: "bool-b"
      name: "Bool B"
      kind: "circle"
      x: 42
      y: 50
      width: 48
      height: 48
      fill: "#38bdf8"
  - id: "bool-union"
    name: "Boolean Union"
    skill: "primitive.boolean"
    dependsOn: ["bool-b"]
    params:
      slot: "bool-union"
      name: "Composite Badge"
      op: "union"
      targetA: "bool-a"
      targetB: "bool-b"
  - id: "inst-hex-1"
    name: "Instantiate Hex Gauge 1"
    skill: "component.instantiate"
    dependsOn: ["setup-canvas"]
    outputPath: "hex-gauge-01.svg"
    params:
      component: "network.hex-status-gauge"
      instanceName: "hex-gauge-01"
      x: 65
      y: 50
      standalone: true
      overrides:
        label: "EDGE-01"
        ringColor: "#22c55e"
    validations:
      - type: "dt_safe_svg"
  - id: "conditional-skip"
    name: "Skipped When Off"
    skill: "node.create"
    dependsOn: ["setup-canvas"]
    when:
      field: "capability.ffmpeg"
      operator: "equals"
      value: true
    params:
      name: "OnlyIfFFmpeg"
      shape: "circle"
      x: 80
      y: 80
  - id: "save-sva"
    name: "Save SVA"
    skill: "project.save_sva"
    dependsOn: ["inst-hex-1", "bool-union", "place-icon"]
    outputPath: "widgets.sva"
    params:
      projectName: "WS4 Widgets"
  - id: "export-dt-svg"
    name: "Export DT SVG"
    skill: "export.dt_svg"
    dependsOn: ["inst-hex-1", "bool-union"]
    outputPath: "widgets-dt.svg"
    validations:
      - type: "dt_safe_svg"
  - id: "export-dtpack"
    name: "Export DT Pack"
    skill: "export.dtpack"
    dependsOn: ["export-dt-svg"]
    outputPath: "widgets.dtpack"
    params:
      sceneKey: "ws4-widgets"
      sceneTitle: "WS4 Widgets Scene"
      svgFilename: "ws4-widgets.svg"
  - id: "export-widget-zip"
    name: "Export Widget Package"
    skill: "export.widget_package"
    dependsOn: ["inst-hex-1"]
    outputPath: "ws4-widget.zip"
    params:
      widgetName: "ws4-widget"
`
	if err := os.WriteFile(filepath.Join(root, "scripts", "widgets.yaml"), []byte(widgetsYAML), 0o644); err != nil {
		t.Fatalf("write widgets.yaml: %v", err)
	}
	return ws
}

func TestExecuteWorkspace_FullPipelineAndApprovalGate(t *testing.T) {
	ws := buildTestWorkflowWorkspace(t, true)

	// 1. Approval gate must block execution when Approved == false
	if _, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Approved: false}); err == nil || !strings.Contains(err.Error(), "APPROVAL_REQUIRED") {
		t.Fatalf("expected APPROVAL_REQUIRED error, got %v", err)
	}

	// 2. Approved execution with capability.ffmpeg=false must run all skills & skip conditional task
	res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		Approved:      true,
		EngineVersion: "1.3.0-stage22-test",
		Capabilities:  map[string]bool{"ffmpeg": false},
	})
	if err != nil {
		t.Fatalf("ExecuteWorkspace failed: %v", err)
	}
	if res.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("expected run status completed, got %q (error: %s)", res.Run.Status, res.Run.ErrorSummary)
	}
	if res.ManifestPath == "" {
		t.Fatalf("expected output manifest path to be populated")
	}

	statusByTask := map[string]enginewf.TaskStatus{}
	for _, tr := range res.TaskResults {
		statusByTask[tr.TaskKey] = tr.Status
	}
	if statusByTask["widgets/instantiate-and-export/conditional-skip"] != enginewf.StatusSkipped {
		t.Fatalf("expected conditional-skip task to be skipped, got %q", statusByTask["widgets/instantiate-and-export/conditional-skip"])
	}
	for _, mustPass := range []string{
		"components/define-hex/define-hex-comp",
		"widgets/instantiate-and-export/place-icon",
		"widgets/instantiate-and-export/bool-union",
		"widgets/instantiate-and-export/inst-hex-1",
		"widgets/instantiate-and-export/save-sva",
		"widgets/instantiate-and-export/export-dt-svg",
		"widgets/instantiate-and-export/export-dtpack",
		"widgets/instantiate-and-export/export-widget-zip",
	} {
		if statusByTask[mustPass] != enginewf.StatusCompleted {
			t.Fatalf("expected %s to complete, got %q", mustPass, statusByTask[mustPass])
		}
	}

	// Verify saved component is discoverable as a dynamic skill component.use:network.hex-status-gauge
	skills := ws.ListEffectiveSkills()
	foundDyn := false
	for _, sk := range skills {
		if sk.ID == "component.use:network.hex-status-gauge" {
			foundDyn = true
			break
		}
	}
	if !foundDyn {
		t.Fatalf("expected dynamic skill component.use:network.hex-status-gauge in effective skill list")
	}
}

func TestExecuteWorkspace_PauseResumeCancelAndRecoverInterrupted(t *testing.T) {
	ws := buildTestWorkflowWorkspace(t, false)
	ctrl := NewRunController()
	ctrl.Pause()

	done := make(chan struct {
		res *ExecuteResult
		err error
	}, 1)
	go func() {
		res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
			Approved:   true,
			Controller: ctrl,
		})
		done <- struct {
			res *ExecuteResult
			err error
		}{res: res, err: err}
	}()

	time.Sleep(40 * time.Millisecond)
	ctrl.Cancel()

	select {
	case out := <-done:
		if out.res == nil || out.res.Run.Status != enginewf.StatusCancelled {
			t.Fatalf("expected cancelled status, got res=%+v err=%v", out.res, out.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for cancelled execution")
	}

	// Simulate an interrupted running record left by a crash and verify RecoverInterruptedRuns()
	now := time.Now().UTC().Format(time.RFC3339)
	if err := ws.Store.CreateRun(enginewf.ExecutionRunRecord{
		RunID:      "run-crashed-1",
		ProjectID:  "ws4-test-proj",
		Scope:      "full",
		Status:     enginewf.StatusRunning,
		StartedAt:  now,
		TotalTasks: 3,
	}); err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	recovered, err := ws.Store.RecoverInterruptedRuns()
	if err != nil {
		t.Fatalf("RecoverInterruptedRuns: %v", err)
	}
	if recovered != 1 {
		t.Fatalf("expected 1 interrupted run recovered, got %d", recovered)
	}
	rec, err := ws.Store.GetRun("run-crashed-1")
	if err != nil || rec.Status != enginewf.StatusPaused {
		t.Fatalf("expected recovered run to have status paused (resumable), got %+v err=%v", rec, err)
	}
}

func TestExecuteWorkspace_RejectsMaliciousSVGAssetAndSymlink(t *testing.T) {
	ws := buildTestWorkflowWorkspace(t, false)

	// Overwrite icon with XSS script tag
	badIcon := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><script>alert(1)</script><rect width="24" height="24"/></svg>`
	if err := os.WriteFile(filepath.Join(ws.RootDir, "assets", "router-icon.svg"), []byte(badIcon), 0o644); err != nil {
		t.Fatalf("write malicious icon: %v", err)
	}

	res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Approved: true})
	if err != nil {
		t.Fatalf("ExecuteWorkspace unexpected top-level err: %v", err)
	}
	foundFailed := false
	for _, tr := range res.TaskResults {
		if tr.TaskKey == "widgets/instantiate-and-export/place-icon" {
			if tr.Status != enginewf.StatusFailed {
				t.Fatalf("expected malicious SVG asset task to fail, got %q", tr.Status)
			}
			foundFailed = true
		}
	}
	if !foundFailed {
		t.Fatalf("did not find place-icon task record")
	}

	// Verify ReadRegularFileSafe rejects symlinks
	secretFile := filepath.Join(t.TempDir(), "secret.txt")
	_ = os.WriteFile(secretFile, []byte("secret"), 0o600)
	linkPath := filepath.Join(ws.RootDir, "assets", "evil-link.svg")
	if err := os.Symlink(secretFile, linkPath); err == nil {
		if _, err := ReadRegularFileSafe(filepath.Join(ws.RootDir, "assets"), linkPath); err == nil {
			t.Fatalf("expected ReadRegularFileSafe to reject symlink escape")
		}
	}
}

func TestComponentDefine_RejectsUnknownParamDefFields(t *testing.T) {
	ws := buildTestWorkflowWorkspace(t, false)
	badScript := `schemaVersion: "1.0.0"
id: "define-hex-bad"
name: "Bad ParamDef Test"
version: "1.0.0"
tasks:
  - id: "canvas"
    skill: "canvas.configure"
    params: { width: 240, height: 240, bgColor: "#070b14" }
  - id: "hex-frame"
    skill: "primitive.create"
    dependsOn: ["canvas"]
    params: { slot: "hex-frame", kind: "regular-polygon", sides: 6, width: 160, height: 160 }
  - id: "asm"
    skill: "assembly.create"
    dependsOn: ["hex-frame"]
    params: { name: "bad-asm", slots: ["hex-frame"] }
  - id: "def"
    skill: "component.define"
    dependsOn: ["asm"]
    params:
      assembly: "bad-asm"
      namespace: "network"
      name: "bad-gauge"
      parameters:
        - name: "ringColor"
          type: "color"
          slot: "hex-frame"
          property: "stroke"
`
	if err := os.WriteFile(filepath.Join(ws.RootDir, "scripts", "define_hex.yaml"), []byte(badScript), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Approved: true})
	if err == nil || !strings.Contains(err.Error(), "INVALID_PARAM_DEF") {
		t.Fatalf("expected INVALID_PARAM_DEF error on unknown ComponentParamDef keys, got err=%v res=%+v", err, res)
	}
}
