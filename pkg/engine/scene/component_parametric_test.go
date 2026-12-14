package scene

import (
	"fmt"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

func buildHexStatusGaugeDefinition(t *testing.T, s *Scene, version string, includeDecorRing bool) CompositeDef {
	t.Helper()
	cw, ch := s.Canvas().Width, s.Canvas().Height
	cx, cy := cw*0.5, ch*0.5

	body := s.CreateNode(Node{
		Name: "hex-outer-body", X: 50, Y: 50, Width: 180, Height: 180,
		Fill: "#0f172a", Stroke: "#38bdf8", StrokeWidth: 3, Opacity: 1,
		Primitive: &geometry.PrimitiveSpec{Kind: "regular-polygon", Sides: 6},
	}, nil, false)

	val, minV, maxV := 50.0, 0.0, 100.0
	gauge := s.CreateLiteEffect(LiteEffect{
		Name: "hex-inner-gauge", Kind: "gauge-lite", Variant: "ring",
		X: cx, Y: cy, Width: 105, Height: 105, Color: "#38bdf8", Opacity: 1,
		Value: &val, MinValue: &minV, MaxValue: &maxV, Unit: "%",
	})
	label := s.CreateLiteEffect(LiteEffect{
		Name: "hex-label", Kind: "text-lite", Variant: "none",
		X: cx, Y: cy + 54, Width: 140, Height: 24, Color: "#f8fafc", FontSize: 13, Opacity: 1,
		LabelText: "NODE-01",
	})
	status := s.CreateLiteEffect(LiteEffect{
		Name: "hex-status-led", Kind: "pulse",
		X: cx, Y: cy - 58, Width: 18, Height: 18, Radius: 7, Color: "#22c55e", Period: 2.0, Opacity: 1,
	})
	tracer := s.CreateLiteEffect(LiteEffect{
		Name: "hex-outer-tracer", Kind: "perimeter-tracer", Variant: "polygon", Sides: 6,
		X: cx, Y: cy, Width: 186, Height: 186, Color: "#38bdf8", StrokeWidth: 3, Speed: 2.4, Opacity: 1,
	})
	glow := s.CreateGlow(Glow{
		Name: "hex-glow", X: 50, Y: 50, Size: 92, Color: "#38bdf8", Opacity: 0.55, Duration: 2.4,
	})

	slots := map[string]GroupMember{
		"outer-body":       {Type: SelectionNode, ID: body.ID},
		"inner-gauge":      {Type: SelectionLite, ID: gauge.ID},
		"label":            {Type: SelectionLite, ID: label.ID},
		"status-indicator": {Type: SelectionLite, ID: status.ID},
		"outer-tracer":     {Type: SelectionLite, ID: tracer.ID},
		"glow-effect":      {Type: SelectionGlow, ID: glow.ID},
	}

	if includeDecorRing {
		decor := s.CreateNode(Node{
			Name: "hex-decor-ring", X: 50, Y: 50, Width: 152, Height: 152,
			Fill: "#38bdf8", FillOpacity: 0.08, Stroke: "#38bdf8", StrokeWidth: 1.5, Opacity: 0.7,
			Primitive: &geometry.PrimitiveSpec{Kind: "ring", InnerRatio: 0.90},
		}, nil, false)
		slots["decor-ring"] = GroupMember{Type: SelectionNode, ID: decor.ID}
	}

	asm, err := s.CreateAssembly("hex-status-gauge-asm-"+version, slots, nil)
	if err != nil {
		t.Fatalf("CreateAssembly: %v", err)
	}

	minSides, maxSides := 3.0, 24.0
	minDim, maxDim := 60.0, 600.0
	minVal, maxVal := 0.0, 100.0
	minSpd, maxSpd := 0.3, 20.0
	def, err := s.DefineParametricComponent(asm.ID, ParametricComponentOpts{
		Namespace:     "network",
		Name:          "hex-status-gauge",
		QualifiedName: "network.hex-status-gauge",
		Version:       version,
		Description:   "Configurable polygonal sci-fi network telemetry gauge",
		Category:      "network-widgets",
		BaseWidthPx:   186,
		BaseHeightPx:  186,
		ComponentParameters: []ComponentParamDef{
			{Name: "sides", Type: "integer", Default: 6, Min: &minSides, Max: &maxSides, Bindings: []ComponentSlotBinding{{Slot: "outer-body", Property: "sides"}, {Slot: "outer-tracer", Property: "sides"}}},
			{Name: "width", Type: "number", Default: 186.0, Min: &minDim, Max: &maxDim, Bindings: []ComponentSlotBinding{{Slot: "component", Property: "width"}}},
			{Name: "height", Type: "number", Default: 186.0, Min: &minDim, Max: &maxDim, Bindings: []ComponentSlotBinding{{Slot: "component", Property: "height"}}},
			{Name: "labelText", Type: "string", Default: "NODE-01", Bindings: []ComponentSlotBinding{{Slot: "label", Property: "labelText"}}},
			{Name: "gaugeValue", Type: "number", Default: 50.0, Min: &minVal, Max: &maxVal, Bindings: []ComponentSlotBinding{{Slot: "inner-gauge", Property: "value"}}},
			{Name: "mainColor", Type: "color", Default: "#0f172a", Bindings: []ComponentSlotBinding{{Slot: "outer-body", Property: "fill"}}},
			{Name: "accentColor", Type: "color", Default: "#38bdf8", Bindings: []ComponentSlotBinding{{Slot: "outer-body", Property: "stroke"}, {Slot: "inner-gauge", Property: "color"}, {Slot: "outer-tracer", Property: "color"}, {Slot: "glow-effect", Property: "color"}}},
			{Name: "tracerDuration", Type: "number", Default: 2.4, Min: &minSpd, Max: &maxSpd, Bindings: []ComponentSlotBinding{{Slot: "outer-tracer", Property: "speed"}}},
			{Name: "glowEnabled", Type: "boolean", Default: true, Bindings: []ComponentSlotBinding{{Slot: "glow-effect", Property: "visible"}}},
			{Name: "animationEnabled", Type: "boolean", Default: true, Bindings: []ComponentSlotBinding{{Slot: "outer-tracer", Property: "play"}, {Slot: "status-indicator", Property: "play"}}},
		},
	})
	if err != nil {
		t.Fatalf("DefineParametricComponent(%s): %v", version, err)
	}
	return def
}

func TestParametricComponent_20InstancesUpgradeAndOverrideIsolation(t *testing.T) {
	// Author v1.0.0 in template scene, then instantiate 20 independent instances in dashboard scene
	authorScene := NewScene()
	authorScene.SetCanvas(CanvasConfig{Width: 1280, Height: 720, BgColor: "#070b14"})
	defV1 := buildHexStatusGaugeDefinition(t, authorScene, "1.0.0", false)

	dash := NewScene()
	dash.SetCanvas(CanvasConfig{Width: 1600, Height: 1000, BgColor: "#070b14"})
	if _, err := dash.ImportLibraryComponent(defV1); err != nil {
		t.Fatalf("ImportLibraryComponent v1: %v", err)
	}

	accents := []string{"#38bdf8", "#22c55e", "#f59e0b", "#ec4899", "#a855f7"}
	sidesList := []int{5, 6, 8, 6, 7}
	instanceIDs := make([]StringID, 0, 20)

	for i := 0; i < 20; i++ {
		col := float64(i%5)*18 + 14
		row := float64(i/5)*22 + 16
		grp, err := dash.InstantiateParametricComponent("network.hex-status-gauge", fmt.Sprintf("hex-gauge-%02d", i+1), col, row, map[string]any{
			"sides":            sidesList[i%len(sidesList)],
			"labelText":        fmt.Sprintf("SRV-%02d", i+1),
			"gaugeValue":       float64(10 + i*4),
			"accentColor":      accents[i%len(accents)],
			"glowEnabled":      i%2 == 0,
			"animationEnabled": i%3 != 0,
		})
		if err != nil {
			t.Fatalf("InstantiateParametricComponent #%d failed: %v", i+1, err)
		}
		instanceIDs = append(instanceIDs, grp.ID)
	}

	// Verify 20 distinct instances with exact custom bindings
	g7, _ := dash.GetGroup(instanceIDs[6])
	lbl7, ok7 := dash.GetLiteEffect(g7.Slots["label"].ID)
	if !ok7 || lbl7.LabelText != "SRV-07" {
		t.Fatalf("expected instance #7 label 'SRV-07', got %+v", lbl7)
	}

	// Author v1.1.0 with an extra decorative HUD ring slot and upgrade all 20 instances!
	authorV2 := NewScene()
	authorV2.SetCanvas(CanvasConfig{Width: 1280, Height: 720, BgColor: "#070b14"})
	defV2 := buildHexStatusGaugeDefinition(t, authorV2, "1.1.0", true)
	defV2.ComponentID = defV1.ComponentID

	upgraded, rep, err := dash.UpgradeComponentInstances("network.hex-status-gauge", defV2, false)
	if err != nil || !rep.Compatible || len(upgraded) != 20 {
		t.Fatalf("UpgradeComponentInstances failed: len=%d compat=%v err=%v", len(upgraded), rep.Compatible, err)
	}

	// Verify every upgraded instance gained "decor-ring" slot AND preserved its exact custom label/value/sides!
	for i, ug := range upgraded {
		if ug.ComponentVersion != "1.1.0" {
			t.Fatalf("instance %d not upgraded to 1.1.0: %s", i, ug.ComponentVersion)
		}
		if _, hasDecor := ug.Slots["decor-ring"]; !hasDecor {
			t.Fatalf("instance %d missing newly added decor-ring slot from v1.1.0", i)
		}
		lbl, _ := dash.GetLiteEffect(ug.Slots["label"].ID)
		gauge, _ := dash.GetLiteEffect(ug.Slots["inner-gauge"].ID)
		body := dash.GetNode(ug.Slots["outer-body"].ID)
		wantLabel := fmt.Sprintf("SRV-%02d", i+1)
		wantVal := float64(10 + i*4)
		wantSides := sidesList[i%len(sidesList)]
		if lbl.LabelText != wantLabel || *gauge.Value != wantVal || body.Primitive.Sides != wantSides {
			t.Fatalf("instance %d override lost after upgrade: got label=%q val=%v sides=%d (want %q %v %d)",
				i+1, lbl.LabelText, *gauge.Value, body.Primitive.Sides, wantLabel, wantVal, wantSides)
		}
	}

	// Modify ONLY instance #7 and prove instance #8 is completely untouched
	if _, err := dash.ApplyInstanceOverrides(upgraded[6].ID, map[string]any{"gaugeValue": 99.0, "labelText": "SRV-07-HOT"}); err != nil {
		t.Fatalf("ApplyInstanceOverrides: %v", err)
	}
	u7, _ := dash.GetGroup(upgraded[6].ID)
	u8, _ := dash.GetGroup(upgraded[7].ID)
	g7v, _ := dash.GetLiteEffect(u7.Slots["inner-gauge"].ID)
	l7v, _ := dash.GetLiteEffect(u7.Slots["label"].ID)
	if *g7v.Value != 99.0 || l7v.LabelText != "SRV-07-HOT" {
		t.Fatal("single-instance override did not apply to instance #7")
	}
	g8v, _ := dash.GetLiteEffect(u8.Slots["inner-gauge"].ID)
	l8v, _ := dash.GetLiteEffect(u8.Slots["label"].ID)
	if *g8v.Value != 38.0 || l8v.LabelText != "SRV-08" {
		t.Fatal("single-instance override unexpectedly mutated sibling instance #8")
	}

	// Verify compiled DT-safe SVG of all 20 upgraded instances validates cleanly
	svg, err := dash.CompileSVG(SVGCompileOptions{DTSafeMode: true})
	if err != nil {
		t.Fatalf("CompileSVG(20 instances, DTSafeMode): %v", err)
	}
	if !strings.Contains(svg, "SRV-07-HOT") || !strings.Contains(svg, "SRV-20") {
		t.Fatal("compiled 20-instance SVG missing expected instance labels")
	}
}
