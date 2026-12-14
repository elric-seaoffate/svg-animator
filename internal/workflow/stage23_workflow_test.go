package workflow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage23_MacroSkillsNestedComponentsLayoutMaskAndCascadingRerun(t *testing.T) {
	if n := len(enginewf.ListSkills("")); n < 36 {
		t.Fatalf("expected >= 36 built-in skills with Stage 23 additions, got %d", n)
	}

	root := t.TempDir()
	ws, err := InitWorkspace(root)
	if err != nil {
		t.Fatalf("OpenWorkspace: %v", err)
	}
	defer ws.Close()

	masterYAML := `schemaVersion: "1.0.0"
project:
  id: s23-nested-test
  name: Stage 23 Nested Sci-Fi Test
  version: "1.0.0"
theme:
  name: Aether Dark
  version: "1.0.0"
  palette:
    bg: "#050914"
    panel: "#0b132b"
    accent: "#22d3ee"
    alert: "#ef4444"
    text: "#f8fafc"
approvalRequired: false
subprojects:
  - id: comps
    name: Component Definitions
    stages:
      - id: child-gauge
        name: Define Child Gauge
        scriptRef: scripts/child_gauge.yaml
      - id: parent-rack
        name: Define Parent Rack Panel
        dependsOn: [comps/child-gauge]
        scriptRef: scripts/parent_rack.yaml
  - id: outputs
    name: Placed Widgets
    stages:
      - id: instances
        name: Instantiate Nested & Standalone
        dependsOn: [comps/parent-rack]
        scriptRef: scripts/instances.yaml
`

	childGaugeV1 := `schemaVersion: "1.0.0"
id: child-gauge-script
name: Child Hex Gauge v1.0.0
version: "1.0.0"
tasks:
  - id: cg-canvas
    name: Canvas
    skill: canvas.configure
    params: { width: 160, height: 160, bgColor: "${theme.palette.bg}" }
  - id: cg-body
    name: Hex Body
    skill: primitive.create
    dependsOn: [cg-canvas]
    params: { kind: regular-polygon, sides: 6, slot: outer-body, x: 50, y: 50, width: 136, height: 136, fill: "${theme.palette.panel}", stroke: "${theme.palette.accent}", strokeWidth: 2 }
  - id: cg-ring
    name: Inner Gauge
    skill: lite.create
    dependsOn: [cg-body]
    params: { kind: gauge-lite, gaugeStyle: ring, slot: inner-gauge, x: 50, y: 50, width: 92, height: 92, value: 55, minValue: 0, maxValue: 100, unit: "%", color: "${theme.palette.accent}" }
  - id: cg-asm
    name: Assemble Child
    skill: assembly.create
    dependsOn: [cg-ring]
    params: { name: child-hex-asm, slots: [outer-body, inner-gauge] }
  - id: cg-def
    name: Define Child Component
    skill: component.define
    dependsOn: [cg-asm]
    params:
      assembly: child-hex-asm
      namespace: network
      name: s23-hex-gauge
      version: "1.0.0"
      baseWidthPx: 160
      baseHeightPx: 160
      parameters:
        - name: utilization
          type: number
          default: 55
          min: 0
          max: 100
          bindings: [{ slot: inner-gauge, property: value }]
        - name: accent
          type: color
          default: "#22d3ee"
          bindings: [{ slot: outer-body, property: stroke }, { slot: inner-gauge, property: color }]
`

	parentRack := `schemaVersion: "1.0.0"
id: parent-rack-script
name: Parent Rack Card
version: "1.0.0"
tasks:
  - id: pr-canvas
    name: Canvas
    skill: canvas.configure
    params: { width: 380, height: 180, bgColor: "${theme.palette.bg}" }
  - id: pr-frame
    name: Rack Frame
    skill: primitive.create
    dependsOn: [pr-canvas]
    params: { kind: chamfered-panel, slot: frame, x: 50, y: 50, width: 360, height: 164, chamferTL: 14, chamferBR: 14, fill: "${theme.palette.panel}", stroke: "${theme.palette.accent}", strokeWidth: 2 }
  - id: pr-frame-tweak
    name: Update Frame Chamfer
    skill: primitive.update
    dependsOn: [pr-frame]
    params: { target: frame, chamferTL: 18, strokeWidth: 2.5 }
  - id: pr-curve
    name: Editable Bezier Trace
    skill: primitive.create
    dependsOn: [pr-frame-tweak]
    params:
      kind: bezier
      slot: accent-curve
      x: 34
      y: 72
      width: 150
      height: 40
      stroke: "${theme.palette.accent}"
      anchors:
        - { x: -60, y: 0, inX: -60, inY: 0, outX: -20, outY: -18, smooth: true }
        - { x: 60, y: 0, inX: 20, inY: 18, outX: 60, outY: 0, smooth: true }
  - id: pr-curve-edit
    name: Add Mid Bezier Anchor
    skill: primitive.bezier_edit
    dependsOn: [pr-curve]
    params:
      target: accent-curve
      action: add
      index: 1
      anchor: { x: 0, y: -12, outX: 16, outY: -12, smooth: true }
  - id: pr-badge
    name: Pulse Beacon
    skill: lite.create
    dependsOn: [pr-curve-edit]
    params: { kind: pulse, slot: beacon, x: 12, y: 24, radius: 7, color: "#10b981", speed: 2.0, play: true }
  - id: pr-title
    name: Rack Label
    skill: lite.create
    dependsOn: [pr-badge]
    params: { kind: text-lite, slot: title, x: 35, y: 24, width: 170, height: 26, text: "RACK-01", color: "${theme.palette.text}", fontSize: 15 }
  - id: pr-asm
    name: Assemble Parent Rack
    skill: assembly.create
    dependsOn: [pr-title]
    params:
      name: rack-panel-asm
      slots: [frame, accent-curve, beacon, title]
      anchors:
        frame: { pinLeft: true, pinRight: true, pinTop: true, pinBottom: true, marginLeft: 0, marginRight: 0, marginTop: 0, marginBottom: 0 }
        beacon: { pinLeft: true, pinTop: true, preserveSize: true, marginLeft: 24, marginTop: 22 }
        title: { pinLeft: true, pinTop: true, preserveSize: true, marginLeft: 56, marginTop: 18 }
  - id: pr-def
    name: Define Parent Component
    skill: component.define
    dependsOn: [pr-asm]
    params:
      assembly: rack-panel-asm
      namespace: network
      name: s23-rack-panel
      version: "1.0.0"
      baseWidthPx: 360
      baseHeightPx: 164
      parameters:
        - name: title
          type: string
          default: "RACK-01"
          bindings: [{ slot: title, property: text }]
        - name: cpuLoad
          type: number
          default: 55
          min: 0
          max: 100
        - name: accentColor
          type: color
          default: "#22d3ee"
          bindings: [{ slot: frame, property: stroke }]
  - id: pr-nest
    name: Nest Child Hex Gauge Inside Rack Panel
    skill: component.nest_child
    dependsOn: [pr-def]
    params:
      parent: network.s23-rack-panel
      slot: primary-gauge
      childComponent: network.s23-hex-gauge
      x: 100
      y: 0
      width: 120
      height: 120
      anchor: { pinRight: true, centerY: true, preserveSize: true, marginRight: 18 }
      paramBindings: { utilization: cpuLoad, accent: accentColor }
  - id: pr-anim
    name: Define Critical Animation Preset
    skill: component.define_anim_preset
    dependsOn: [pr-nest]
    params:
      component: network.s23-rack-panel
      name: critical
      actions:
        - { slot: beacon, play: true, speed: 0.5, color: "#ef4444" }
        - { slot: primary-gauge.outer-body, color: "#ef4444" }
`

	instances := `schemaVersion: "1.0.0"
id: instances-script
name: Placed Nested Instances & Standalone Mask Demo
version: "1.0.0"
tasks:
  - id: rack-alpha
    name: Render Resized Nested Rack Alpha (Critical State)
    skill: component.use:network.s23-rack-panel
    outputPath: rack-alpha.svg
    params:
      instanceName: rack-alpha
      standalone: true
      width: 480
      height: 200
      title: "ALPHA-CORE"
      cpuLoad: 91
      accentColor: "#f59e0b"
      animationState: "critical"
  - id: standalone-mask-canvas
    name: Standalone Mask Canvas
    skill: canvas.configure
    dependsOn: [rack-alpha]
    params: { width: 240, height: 140, bgColor: "#050914" }
  - id: mask-a
    name: Mask Subject
    skill: primitive.create
    dependsOn: [standalone-mask-canvas]
    params: { kind: rect, slot: subj, x: 50, y: 50, width: 180, height: 90, fill: "#22d3ee" }
  - id: mask-b
    name: Mask Cutout
    skill: primitive.create
    dependsOn: [mask-a]
    params: { kind: circle, slot: cut, x: 50, y: 50, width: 64, height: 64, fill: "#ffffff" }
  - id: mask-bool
    name: Boolean Union
    skill: primitive.boolean
    dependsOn: [mask-b]
    params: { op: union, targetA: subj, targetB: cut, name: bool-shape }
  - id: mask-bool-update
    name: Non-Destructive Switch To Difference
    skill: primitive.boolean_update
    dependsOn: [mask-bool]
    params: { target: bool-shape, op: difference }
  - id: mask-pair
    name: Apply Invert Mask
    skill: node.set_clip_mask
    dependsOn: [mask-bool-update]
    params: { target: bool-shape, maskTarget: cut, maskMode: invert }
  - id: mask-theme
    name: Update Scene Theme Tokens
    skill: theme.update_tokens
    dependsOn: [mask-pair]
    params: { category: palette, tokens: { accent: "#38bdf8" }, applyNow: true }
  - id: mask-export
    name: Export Masked DT-Safe SVG
    skill: export.dt_svg
    dependsOn: [mask-theme]
    outputPath: masked-unrelated.svg
`

	if err := os.WriteFile(filepath.Join(root, "master.yaml"), []byte(masterYAML), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"child_gauge.yaml": childGaugeV1,
		"parent_rack.yaml": parentRack,
		"instances.yaml":   instances,
	} {
		if err := os.WriteFile(filepath.Join(root, "scripts", name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Full initial run
	res1, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Scope: "full", Approved: true})
	if err != nil {
		t.Fatalf("ExecuteWorkspace full failed: %v", err)
	}
	if res1.Run.Status != enginewf.StatusCompleted || res1.Run.FailedTasks != 0 {
		t.Fatalf("expected completed run with 0 failures, got status=%s failed=%d err=%s", res1.Run.Status, res1.Run.FailedTasks, res1.Run.ErrorSummary)
	}

	rackV1Path := filepath.Join(root, "outputs", "outputs", "instances", "rack-alpha", "v1", "rack-alpha.svg")
	rackV1Bytes, err := os.ReadFile(rackV1Path)
	if err != nil {
		t.Fatalf("missing rack-alpha v1 SVG: %v", err)
	}
	rackV1 := string(rackV1Bytes)
	if !strings.Contains(rackV1, "ALPHA-CORE") || !strings.Contains(rackV1, `data-animation-state="critical"`) || !strings.Contains(rackV1, `data-parent-group-id="`) || !strings.Contains(rackV1, `data-component-version="1.0.0"`) {
		t.Fatalf("rack-alpha v1 missing nested/state/override markers")
	}

	maskPath := filepath.Join(root, "outputs", "outputs", "instances", "mask-export", "v1", "masked-unrelated.svg")
	maskBytes, err := os.ReadFile(maskPath)
	if err != nil {
		t.Fatalf("missing masked-unrelated.svg: %v", err)
	}
	if !strings.Contains(string(maskBytes), "<mask id=") {
		t.Fatalf("expected <mask id= in masked-unrelated.svg")
	}

	// 2. Revise ONLY child_gauge.yaml (v1.0.0 -> v1.1.0) and run cascading selective rerun on component:network.s23-hex-gauge
	childGaugeV2 := strings.ReplaceAll(childGaugeV1, `version: "1.0.0"`, `version: "1.1.0"`)
	if err := os.WriteFile(filepath.Join(root, "scripts", "child_gauge.yaml"), []byte(childGaugeV2), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReviseAndRerun(context.Background(), ws, ExecuteOptions{
		Scope: "stage:comps/child-gauge", Approved: true, SupersedeApproved: true,
	}); err != nil {
		t.Fatalf("rerun child-gauge def failed: %v", err)
	}
	rr, err := ReviseAndRerun(context.Background(), ws, ExecuteOptions{
		Scope: "component:network.s23-hex-gauge", Approved: true, SupersedeApproved: true,
	})
	if err != nil {
		t.Fatalf("cascading component rerun failed: %v", err)
	}
	if rr.Run.CompletedTasks != 1 || rr.Run.FailedTasks != 0 {
		t.Fatalf("expected cascading rerun to regenerate 1 nested parent rack instance only, got completed=%d failed=%d", rr.Run.CompletedTasks, rr.Run.FailedTasks)
	}

	rackV2Path := filepath.Join(root, "outputs", "outputs", "instances", "rack-alpha", "v2", "rack-alpha.svg")
	rackV2Bytes, err := os.ReadFile(rackV2Path)
	if err != nil {
		t.Fatalf("missing rack-alpha v2 SVG after cascading child upgrade: %v", err)
	}
	if !strings.Contains(string(rackV2Bytes), `data-component-version="1.1.0"`) || !strings.Contains(string(rackV2Bytes), "ALPHA-CORE") {
		t.Fatalf("expected rack-alpha v2 to contain upgraded child v1.1.0 and preserved ALPHA-CORE override")
	}
	// Confirm unrelated masked-unrelated.svg has NO v2 (100% untouched!)
	if _, err := os.Stat(filepath.Join(root, "outputs", "outputs", "instances", "mask-export", "v2")); !os.IsNotExist(err) {
		t.Fatalf("unrelated mask-export task must NOT be regenerated during component rerun")
	}
}
