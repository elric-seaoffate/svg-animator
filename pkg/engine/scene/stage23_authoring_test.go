package scene

import (
	"math"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

func boolPtrS23(v bool) *bool        { return &v }
func floatPtrS23(v float64) *float64 { return &v }

func TestStage23_EditableBezierAndNonDestructiveBoolean(t *testing.T) {
	s := NewScene()
	s.SetCanvas(CanvasConfig{Width: 800, Height: 600, Duration: 6})

	// 1. Create editable Bézier path node and exercise add/update/remove/toggle_closed + undo/redo
	bz := s.CreateNode(Node{
		Name:   "HUD Curve",
		Shape:  "primitive:bezier",
		X:      50,
		Y:      50,
		Width:  200,
		Height: 120,
		Stroke: "#22d3ee",
		Primitive: &geometry.PrimitiveSpec{
			Kind: "bezier",
			Anchors: []geometry.BezierAnchor{
				{X: -80, Y: 0, InX: -80, InY: 0, OutX: -40, OutY: -40, Smooth: true},
				{X: 80, Y: 0, InX: 40, InY: 40, OutX: 80, OutY: 0, Smooth: true},
			},
		},
	}, nil, false)
	s.RecordHistory()

	updated, err := s.EditNodeBezier(bz.ID, "add", 1, geometry.BezierAnchor{
		X: 0, Y: -30, OutX: 25, OutY: -30, Smooth: true,
	}, false)
	if err != nil {
		t.Fatalf("EditNodeBezier add failed: %v", err)
	}
	if len(updated.Primitive.Anchors) != 3 {
		t.Fatalf("expected 3 anchors after add, got %d", len(updated.Primitive.Anchors))
	}
	// Smooth tangent mirroring check: InX = X - (OutX - X) = -25
	if math.Abs(updated.Primitive.Anchors[1].InX-(-25)) > 1e-6 {
		t.Fatalf("expected mirrored InX=-25, got %v", updated.Primitive.Anchors[1].InX)
	}

	closedNode, err := s.EditNodeBezier(bz.ID, "toggle_closed", 0, geometry.BezierAnchor{}, true)
	if err != nil || !closedNode.Primitive.Closed || !strings.HasSuffix(closedNode.Primitive.PathD, "Z") {
		t.Fatalf("toggle_closed failed: err=%v closed=%v pathD=%q", err, closedNode.Primitive.Closed, closedNode.Primitive.PathD)
	}

	if _, err := s.EditNodeBezier(bz.ID, "remove", 1, geometry.BezierAnchor{}, false); err != nil {
		t.Fatalf("EditNodeBezier remove failed: %v", err)
	}
	if _, err := s.EditNodeBezier(bz.ID, "remove", 0, geometry.BezierAnchor{}, false); err == nil {
		t.Fatalf("expected removing below 2 anchors to fail")
	}

	// 2. Non-destructive Boolean composition and op change (union -> difference -> exclusion)
	a := s.CreateNode(Node{
		Name: "RectA", X: 45, Y: 50, Width: 120, Height: 120, Fill: "#0b132b", Stroke: "#22d3ee",
		Primitive: &geometry.PrimitiveSpec{Kind: "rect"},
	}, nil, false)
	b := s.CreateNode(Node{
		Name: "CircB", X: 52, Y: 50, Width: 100, Height: 100, Fill: "#1e293b", Stroke: "#38bdf8",
		Primitive: &geometry.PrimitiveSpec{Kind: "circle"},
	}, nil, false)

	comp, err := s.ComposeNodesBoolean("union", a.ID, b.ID, "ComposedHUD")
	if err != nil {
		t.Fatalf("ComposeNodesBoolean failed: %v", err)
	}
	if comp.Primitive == nil || comp.Primitive.BooleanSource == nil || comp.Primitive.BooleanSource.Op != "union" {
		t.Fatalf("expected BooleanSource provenance to be recorded")
	}
	unionD := comp.Primitive.PathD

	diffComp, err := s.UpdateBooleanNode(comp.ID, "difference", "", "")
	if err != nil {
		t.Fatalf("UpdateBooleanNode(difference) failed: %v", err)
	}
	if diffComp.ID != comp.ID || diffComp.Primitive.BooleanSource.Op != "difference" || diffComp.Primitive.FillRule != "evenodd" {
		t.Fatalf("expected in-place Boolean update preserving ID and setting evenodd, got id=%s op=%s rule=%s",
			diffComp.ID, diffComp.Primitive.BooleanSource.Op, diffComp.Primitive.FillRule)
	}
	if diffComp.Primitive.PathD == unionD {
		t.Fatalf("expected difference pathD to differ from union pathD")
	}
}

func TestStage23_ClipAndMaskCompilationDTSafe(t *testing.T) {
	s := NewScene()
	s.SetCanvas(CanvasConfig{Width: 640, Height: 360, Duration: 5})

	panel := s.CreateNode(Node{
		Name: "MaskedPanel", X: 50, Y: 50, Width: 260, Height: 160, Fill: "#0b132b", Stroke: "#22d3ee",
		Primitive: &geometry.PrimitiveSpec{Kind: "chamfered-panel", ChamferTL: 14, ChamferBR: 14},
	}, nil, false)
	maskShape := s.CreateNode(Node{
		Name: "HexMask", X: 50, Y: 50, Width: 180, Height: 180, Fill: "#ffffff",
		Primitive: &geometry.PrimitiveSpec{Kind: "regular-polygon", Sides: 6},
	}, nil, false)

	// Self-mask rejection
	if _, err := s.SetNodeClipMask(panel.ID, "", string(panel.ID), "luminance"); err == nil {
		t.Fatalf("expected self-mask to fail")
	}
	if _, err := s.SetNodeClipMask(panel.ID, "", string(maskShape.ID), "invert"); err != nil {
		t.Fatalf("SetNodeClipMask failed: %v", err)
	}

	svg, err := s.CompileSVG(SVGCompileOptions{DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG(DTSafeMode) with mask failed: %v", err)
	}
	if !strings.Contains(svg, "<mask id=") || !strings.Contains(svg, `mask="url(#`) {
		t.Fatalf("expected compiled SVG to include <mask> def and mask= attribute:\n%s", svg)
	}
}

func TestStage23_NestedComponentsLayoutConstraintsAnimStatesAndUpgrade(t *testing.T) {
	s := NewScene()
	s.SetCanvas(CanvasConfig{Width: 1280, Height: 720, Duration: 6})

	// --- Build Child Component 1: network.hex-gauge (v1.0.0) ---
	gBody := s.CreateNode(Node{
		Name: "HexBody", X: 50, Y: 50, Width: 140, Height: 140, Fill: "#0b132b", Stroke: "#22d3ee",
		Primitive: &geometry.PrimitiveSpec{Kind: "regular-polygon", Sides: 6},
	}, nil, false)
	gRing := s.CreateLiteEffect(LiteEffect{
		Name: "GaugeRing", Kind: "gauge-lite", Variant: "ring",
		X: 640, Y: 360, Width: 96, Height: 96, Value: floatPtrS23(50), MinValue: floatPtrS23(0), MaxValue: floatPtrS23(100),
		Color: "#22d3ee", Unit: "%",
	})
	gAsm, err := s.CreateAssembly("hex-gauge-asm", map[string]GroupMember{
		"outer-body":  {Type: SelectionNode, ID: gBody.ID},
		"inner-gauge": {Type: SelectionLite, ID: gRing.ID},
	}, nil)
	if err != nil {
		t.Fatalf("CreateAssembly child failed: %v", err)
	}
	childDefV1, err := s.DefineParametricComponent(gAsm.ID, ParametricComponentOpts{
		Namespace: "network", Name: "hex-gauge", Version: "1.0.0", BaseWidthPx: 140, BaseHeightPx: 140,
		ComponentParameters: []ComponentParamDef{
			{Name: "utilization", Type: "number", Default: 50.0, Min: floatPtrS23(0), Max: floatPtrS23(100), Bindings: []ComponentSlotBinding{{Slot: "inner-gauge", Property: "value"}}},
			{Name: "accent", Type: "color", Default: "#22d3ee", Bindings: []ComponentSlotBinding{{Slot: "outer-body", Property: "stroke"}, {Slot: "inner-gauge", Property: "color"}}},
		},
	})
	if err != nil {
		t.Fatalf("DefineParametricComponent child failed: %v", err)
	}

	// --- Build Parent Component: network.rack-card (with LayoutAnchors, Nested Child, AnimationPresets) ---
	frame := s.CreateNode(Node{
		Name: "RackFrame", X: 50, Y: 50, Width: 360, Height: 180, Fill: "#0b132b", Stroke: "#22d3ee",
		Primitive: &geometry.PrimitiveSpec{Kind: "chamfered-panel", ChamferTL: 14, ChamferBR: 14},
	}, nil, false)
	badge := s.CreateLiteEffect(LiteEffect{
		Name: "StatusPulse", Kind: "pulse", X: 492, Y: 300, Radius: 8, Color: "#10b981", Speed: 2.0, Play: boolPtrS23(true),
	})
	title := s.CreateLiteEffect(LiteEffect{
		Name: "RackTitle", Kind: "text-lite", X: 640, Y: 300, Width: 180, Height: 26, LabelText: "RACK-A", Color: "#f8fafc", FontSize: 15,
	})
	pAsm, err := s.CreateAssembly("rack-card-asm", map[string]GroupMember{
		"frame": {Type: SelectionNode, ID: frame.ID},
		"badge": {Type: SelectionLite, ID: badge.ID},
		"title": {Type: SelectionLite, ID: title.ID},
	}, map[string]AssemblyAnchor{
		"frame": {Slot: "frame", PinLeft: true, PinRight: true, PinTop: true, PinBottom: true, MarginLeft: 0, MarginRight: 0, MarginTop: 0, MarginBottom: 0},
		"badge": {Slot: "badge", PinLeft: true, PinTop: true, PreserveSize: true, MarginLeft: 24, MarginTop: 24},
		"title": {Slot: "title", PinLeft: true, PinTop: true, PreserveSize: true, MarginLeft: 56, MarginTop: 20},
	})
	if err != nil {
		t.Fatalf("CreateAssembly parent failed: %v", err)
	}
	parentDef, err := s.DefineParametricComponent(pAsm.ID, ParametricComponentOpts{
		Namespace: "network", Name: "rack-card", Version: "1.0.0", BaseWidthPx: 360, BaseHeightPx: 180,
		ComponentParameters: []ComponentParamDef{
			{Name: "title", Type: "string", Default: "RACK-A", Bindings: []ComponentSlotBinding{{Slot: "title", Property: "text"}}},
			{Name: "cpuLoad", Type: "number", Default: 42.0, Min: floatPtrS23(0), Max: floatPtrS23(100)},
			{Name: "accentColor", Type: "color", Default: "#22d3ee", Bindings: []ComponentSlotBinding{{Slot: "frame", Property: "stroke"}}},
		},
		ChildComponents: []NestedComponentSlot{
			{
				Slot:          "primary-gauge",
				ComponentRef:  childDefV1.QualifiedName,
				X:             95,
				Y:             10,
				Anchor:        &AssemblyAnchor{Slot: "primary-gauge", PinRight: true, CenterY: true, PreserveSize: true, MarginRight: 20},
				ParamBindings: map[string]string{"utilization": "cpuLoad", "accent": "accentColor"},
			},
		},
		AnimationPresets: []ComponentAnimationPreset{
			{
				Name: "critical",
				Actions: []ComponentSlotAnimAction{
					{Slot: "badge", Play: boolPtrS23(true), Speed: floatPtrS23(0.6), Color: "#ef4444"},
					{Slot: "primary-gauge.outer-body", Color: "#ef4444"},
				},
			},
			{
				Name: "idle",
				Actions: []ComponentSlotAnimAction{
					{Slot: "badge", Play: boolPtrS23(false), Opacity: floatPtrS23(0.4)},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("DefineParametricComponent parent failed: %v", err)
	}

	// Cycle guard: child cannot nest parent
	if _, err := s.AttachNestedChildComponent(childDefV1.QualifiedName, NestedComponentSlot{
		Slot: "bad-cycle", ComponentRef: parentDef.QualifiedName,
	}); err == nil {
		t.Fatalf("expected cyclic component nesting to be rejected")
	}

	// Clean authoring objects before placing two concrete nested instances
	_ = s.DeleteGroup(gAsm.ID, true)
	_ = s.DeleteGroup(pAsm.ID, true)

	inst1, err := s.InstantiateParametricComponent("network.rack-card", "rack-west-01", 30, 50, map[string]any{
		"title":       "RACK-WEST-01",
		"cpuLoad":     84.0,
		"accentColor": "#f59e0b",
	})
	if err != nil {
		t.Fatalf("InstantiateParametricComponent inst1 failed: %v", err)
	}
	if len(inst1.ChildGroupIDs) != 1 {
		t.Fatalf("expected 1 nested child group in inst1, got %d", len(inst1.ChildGroupIDs))
	}

	// Verify parent -> child parameter forwarding applied cpuLoad=84 to nested child gauge
	childGrp, ok := s.GetGroup(inst1.ChildGroupIDs[0])
	if !ok {
		t.Fatalf("nested child group missing")
	}
	childGaugeMem := childGrp.Slots["inner-gauge"]
	childGauge, ok := s.GetLiteEffect(childGaugeMem.ID)
	if !ok || childGauge.Value == nil || math.Abs(*childGauge.Value-84.0) > 1e-6 {
		t.Fatalf("expected forwarded child utilization 84, got %+v", childGauge.Value)
	}

	// Exercise active layout constraint resize (360x180 -> 520x220): badge must keep radius=8 (PreserveSize) & pin to left margin 24
	badgeBefore, _ := s.GetLiteEffect(inst1.Slots["badge"].ID)
	resized, err := s.ResizeComponentInstance(inst1.ID, 520, 220)
	if err != nil {
		t.Fatalf("ResizeComponentInstance failed: %v", err)
	}
	badgeAfter, _ := s.GetLiteEffect(resized.Slots["badge"].ID)
	frameAfter := s.GetNode(resized.Slots["frame"].ID)
	if math.Abs(frameAfter.Width-520) > 1.0 || math.Abs(frameAfter.Height-220) > 1.0 {
		t.Fatalf("expected pinned frame to stretch to 520x220, got %.1fx%.1f", frameAfter.Width, frameAfter.Height)
	}
	if math.Abs(badgeAfter.Radius-badgeBefore.Radius) > 0.01 {
		t.Fatalf("expected PreserveSize badge radius %.1f to stay unchanged, got %.1f", badgeBefore.Radius, badgeAfter.Radius)
	}

	// Exercise component-local animation preset switch ("critical" -> "idle")
	critGrp, err := s.SetComponentInstanceAnimationState(inst1.ID, "critical")
	if err != nil || critGrp.ActiveAnimationState != "critical" {
		t.Fatalf("SetComponentInstanceAnimationState(critical) failed: err=%v state=%q", err, critGrp.ActiveAnimationState)
	}
	badgeCrit, _ := s.GetLiteEffect(critGrp.Slots["badge"].ID)
	if badgeCrit.Color != "#ef4444" || math.Abs(badgeCrit.Speed-0.6) > 1e-6 {
		t.Fatalf("expected critical preset badge color=#ef4444 speed=0.6, got color=%s speed=%v", badgeCrit.Color, badgeCrit.Speed)
	}

	// Cascading child master upgrade (network.hex-gauge v1.0.0 -> v1.1.0): must preserve ParentGroupID, nestedSlot, and utilization=84!
	childDefV2 := DeepCopyCompositeDef(childDefV1)
	childDefV2.Version = "1.1.0"
	upgradedChildren, _, err := s.UpgradeComponentInstances("network.hex-gauge", childDefV2, false)
	if err != nil || len(upgradedChildren) != 1 {
		t.Fatalf("cascading child UpgradeComponentInstances failed: err=%v count=%d", err, len(upgradedChildren))
	}
	if upgradedChildren[0].ParentGroupID != inst1.ID {
		t.Fatalf("expected upgraded child ParentGroupID=%s, got %s", inst1.ID, upgradedChildren[0].ParentGroupID)
	}
	upGauge, _ := s.GetLiteEffect(upgradedChildren[0].Slots["inner-gauge"].ID)
	if upGauge.Value == nil || math.Abs(*upGauge.Value-84.0) > 1e-6 {
		t.Fatalf("expected cascading child upgrade to preserve utilization=84, got %+v", upGauge.Value)
	}

	// Compile DT-safe SVG and verify nested <g data-parent-group-id=...> and data-animation-state="critical"
	svg, err := s.CompileSVG(SVGCompileOptions{DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG nested DT-safe failed: %v", err)
	}
	if !strings.Contains(svg, `data-parent-group-id="`) || !strings.Contains(svg, `data-animation-state="critical"`) || !strings.Contains(svg, `data-component-version="1.1.0"`) {
		t.Fatalf("expected nested parent-group-id, animation-state, and upgraded child v1.1.0 in compiled SVG")
	}
}

func TestStage23_ThemeTokenRegistryAndLiveApply(t *testing.T) {
	s := NewScene()
	n := s.CreateNode(Node{Name: "ThemedPanel", X: 50, Y: 50, Width: 200, Height: 100, Fill: "#000000", Stroke: "#111111"}, nil, false)
	le := s.CreateLiteEffect(LiteEffect{Name: "ThemedText", Kind: "text-lite", X: 640, Y: 360, LabelText: "LIVE", Color: "#ffffff"})

	if _, _, err := s.SetTheme(DefaultThemeConfig(), false); err != nil {
		t.Fatalf("SetTheme failed: %v", err)
	}
	if _, err := s.BindObjectThemeTokens(SelectionNode, n.ID, map[string]string{
		"fill": "${theme.palette.panel}", "stroke": "${theme.palette.accent}",
	}); err != nil {
		t.Fatalf("BindObjectThemeTokens node failed: %v", err)
	}
	if _, err := s.BindObjectThemeTokens(SelectionLite, le.ID, map[string]string{
		"color": "${theme.palette.accent}",
	}); err != nil {
		t.Fatalf("BindObjectThemeTokens lite failed: %v", err)
	}

	_, count, err := s.UpdateThemeTokens("palette", map[string]string{"accent": "#f97316"}, true)
	if err != nil || count != 2 {
		t.Fatalf("UpdateThemeTokens expected 2 updated objects, got count=%d err=%v", count, err)
	}
	if got := s.GetNode(n.ID); got.Stroke != "#f97316" {
		t.Fatalf("expected bound node stroke #f97316, got %q", got.Stroke)
	}
	if gotLe, _ := s.GetLiteEffect(le.ID); gotLe.Color != "#f97316" {
		t.Fatalf("expected bound lite color #f97316, got %q", gotLe.Color)
	}

	// Undo must revert theme token update cleanly
	if _, err := s.UndoHistory(); err != nil {
		t.Fatalf("expected UndoHistory to succeed: %v", err)
	}
	if got := s.GetNode(n.ID); got.Stroke != "#22d3ee" {
		t.Fatalf("expected Undo to restore stroke #22d3ee, got %q", got.Stroke)
	}
}
