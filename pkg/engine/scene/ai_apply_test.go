package scene

import (
	"fmt"
	"strings"
	"testing"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
)

func TestApplyAIPlanAtomicUndoRedoAndSelectionEditing(t *testing.T) {
	s := NewScene()
	initialNode := s.CreateNode(Node{Shape: "rounded", Text: "Existing", X: 20, Y: 40, Width: 140, Height: 60}, nil, false)
	s.RecordHistory()
	baseRev := s.Revision()

	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Create Server node, connect flow, update selected node, add pulse & camera zoom",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"shape": "rounded", "text": "Server", "x": float64(70), "y": float64(40), "fill": "#0f172a", "stroke": "#22c55e"}},
			{Type: engineai.ActionFlowCreate, Params: map[string]any{"from": string(initialNode.ID), "to": "$ref:0", "color": "#38bdf8", "speed": float64(1.5)}},
			{Type: engineai.ActionNodeUpdate, Target: string(initialNode.ID), Params: map[string]any{"text": "Gateway Updated", "animation": "pulse-border"}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "pulse", "x": float64(70), "y": float64(40), "color": "#22c55e"}},
			{Type: engineai.ActionCameraUpdate, Params: map[string]any{"motion": "ken-burns", "startZoom": float64(1.0), "endZoom": float64(1.25), "camDuration": float64(5.0)}},
		},
	}

	// 1. Unapproved plan must be rejected
	if _, err := s.ApplyAIPlan(plan, baseRev, false); err == nil {
		t.Fatalf("expected unapproved plan to be rejected")
	}

	// 2. Approved plan applies atomically
	res, err := s.ApplyAIPlan(plan, baseRev, true)
	if err != nil {
		t.Fatalf("ApplyAIPlan failed: %v", err)
	}
	if !res.Applied || res.AppliedActions != 5 || res.NewRevision <= baseRev {
		t.Fatalf("unexpected ApplyAIPlan result: %+v", res)
	}
	if len(s.GetAllNodes()) != 2 || len(s.GetAllFlows()) != 1 || len(s.GetLiteEffects()) != 1 {
		t.Fatalf("expected 2 nodes, 1 flow, 1 lite effect; got %d/%d/%d", len(s.GetAllNodes()), len(s.GetAllFlows()), len(s.GetLiteEffects()))
	}
	if s.GetNode(initialNode.ID).Text != "Gateway Updated" {
		t.Fatalf("selection-aware node update did not apply")
	}
	if s.GetCamera().Motion != "ken-burns" {
		t.Fatalf("camera update did not apply")
	}

	// 3. Single Undo restores complete prior state
	if _, err := s.UndoHistory(); err != nil {
		t.Fatalf("UndoHistory failed: %v", err)
	}
	if len(s.GetAllNodes()) != 1 || len(s.GetAllFlows()) != 0 || len(s.GetLiteEffects()) != 0 {
		t.Fatalf("Undo did not restore prior scene: nodes=%d flows=%d lites=%d", len(s.GetAllNodes()), len(s.GetAllFlows()), len(s.GetLiteEffects()))
	}
	if s.GetNode(initialNode.ID).Text != "Existing" {
		t.Fatalf("Undo did not restore original node text, got %q", s.GetNode(initialNode.ID).Text)
	}

	// 4. Single Redo reapplies exact approved changes
	if _, err := s.RedoHistory(); err != nil {
		t.Fatalf("RedoHistory failed: %v", err)
	}
	if len(s.GetAllNodes()) != 2 || len(s.GetAllFlows()) != 1 || s.GetNode(initialNode.ID).Text != "Gateway Updated" {
		t.Fatalf("Redo did not reapply exact approved changes")
	}
}

func TestApplyAIPlanStaleRevisionAndAtomicRollback(t *testing.T) {
	s := NewScene()
	s.CreateNode(Node{Shape: "rounded", Text: "N1", X: 10, Y: 10}, nil, false)
	staleRev := s.Revision()

	// User makes a newer edit
	s.CreateNode(Node{Shape: "rounded", Text: "UserEdit", X: 30, Y: 30}, nil, false)

	validPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Add N3",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"text": "N3"}},
		},
	}

	// Stale plan must be rejected without touching the scene
	if _, err := s.ApplyAIPlan(validPlan, staleRev, true); err == nil {
		t.Fatalf("expected stale plan to be rejected")
	}
	if len(s.GetAllNodes()) != 2 {
		t.Fatalf("stale plan must not mutate scene")
	}

	// Mid-plan failure must roll back earlier actions atomically
	failingPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Create node then delete missing node",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"text": "ShouldRollBack"}},
			{Type: engineai.ActionNodeDelete, Target: "nonexistent-node-999"},
		},
	}
	if _, err := s.ApplyAIPlan(failingPlan, s.Revision(), true); err == nil {
		t.Fatalf("expected failing plan to return error")
	}
	if len(s.GetAllNodes()) != 2 {
		t.Fatalf("atomic rollback failed: expected 2 nodes, got %d", len(s.GetAllNodes()))
	}
}

func TestApplyAIPlanStage21M3EditablePresentationAndUndoRedo(t *testing.T) {
	s := NewScene()
	s.RecordHistory()
	baseRev := s.Revision()

	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Generate 3-slide editable animated architecture presentation",
		Actions: []engineai.Action{
			{Type: engineai.ActionCanvasUpdate, Params: map[string]any{"width": float64(1280), "height": float64(720), "bgColor": "#0f172a"}},
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"shape": "rounded", "text": "Edge Ingress", "x": float64(20), "y": float64(50), "stroke": "#38bdf8"}},
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"shape": "rounded", "text": "Core Engine", "x": float64(50), "y": float64(50), "stroke": "#a855f7", "animation": "pulse-border"}},
			{Type: engineai.ActionFlowCreate, Params: map[string]any{"from": "$ref:1", "to": "$ref:2", "color": "#38bdf8", "speed": float64(1.8)}},
			{Type: engineai.ActionPresentationConfigure, Params: map[string]any{"title": "Architecture Overview", "enabled": true, "showCaptions": true, "defaultHoldDur": float64(4.0), "replaceExistingSlides": true}},
			{Type: engineai.ActionPresentationSlideAdd, Params: map[string]any{"title": "Overview", "notes": "Full architecture", "transitionType": "crossfade", "transitionDur": float64(1.0), "holdDur": float64(3.5), "camera": map[string]any{"mode": "overview", "x": float64(50), "y": float64(50), "zoom": float64(1.0)}}},
			{Type: engineai.ActionPresentationSlideAdd, Params: map[string]any{"title": "Edge Ingress", "notes": "Traffic entry", "transitionType": "camera-fly", "transitionDur": float64(1.2), "holdDur": float64(4.0), "opticalPreset": "spotlight-target", "spotlightTarget": "$ref:1", "camera": map[string]any{"mode": "target", "targetType": "node", "targetId": "$ref:1", "zoom": float64(1.5)}}},
			{Type: engineai.ActionPresentationSlideAdd, Params: map[string]any{"title": "Core Engine", "notes": "Processing stage", "transitionType": "zoom-fade", "transitionDur": float64(1.0), "holdDur": float64(4.0), "camera": map[string]any{"mode": "target", "targetType": "node", "targetId": "$ref:2", "zoom": float64(1.6)}}},
		},
	}

	val := engineai.ValidatePlan(plan)
	if !val.Valid || val.PresentationPreview == nil || val.PresentationPreview.SlideCount != 3 {
		t.Fatalf("expected valid 3-slide presentation preview, got %+v", val)
	}

	res, err := s.ApplyAIPlan(plan, baseRev, true)
	if err != nil {
		t.Fatalf("ApplyAIPlan(presentation) failed: %v", err)
	}
	if !res.Applied || res.AppliedActions != 8 {
		t.Fatalf("unexpected apply result: %+v", res)
	}

	pres := s.GetPresentation()
	if !pres.Enabled || pres.Title != "Architecture Overview" || len(pres.Slides) != 3 {
		t.Fatalf("unexpected applied presentation: %+v", pres)
	}
	if pres.Slides[1].Camera.TargetID == "$ref:1" || pres.Slides[1].Camera.TargetID == "" {
		t.Fatalf("expected $ref:1 to resolve to real node ID, got %q", pres.Slides[1].Camera.TargetID)
	}

	// Single Undo must remove all 3 slides and created SVG objects atomically
	if _, err := s.UndoHistory(); err != nil {
		t.Fatalf("UndoHistory failed: %v", err)
	}
	if len(s.GetPresentation().Slides) != 0 || len(s.GetAllNodes()) != 0 {
		t.Fatalf("Undo did not revert generated presentation cleanly: slides=%d nodes=%d", len(s.GetPresentation().Slides), len(s.GetAllNodes()))
	}

	// Single Redo must restore all 3 slides and created SVG objects
	if _, err := s.RedoHistory(); err != nil {
		t.Fatalf("RedoHistory failed: %v", err)
	}
	if len(s.GetPresentation().Slides) != 3 || len(s.GetAllNodes()) != 2 {
		t.Fatalf("Redo did not restore generated presentation: slides=%d nodes=%d", len(s.GetPresentation().Slides), len(s.GetAllNodes()))
	}
}

func TestApplyAIPlan_PreservesNodeColorsAndAnimation(t *testing.T) {
	s := NewScene()
	n1 := s.CreateNode(Node{
		Shape: "rounded", Text: "Target", X: 25, Y: 50, Width: 150, Height: 68,
		Fill: "#1e293b", Stroke: "#38bdf8", TextColor: "#f8fafc",
	}, nil, false)
	n2 := s.CreateNode(Node{
		Shape: "rounded", Text: "Untouched", X: 75, Y: 50, Width: 150, Height: 68,
		Fill: "#0f172a", Stroke: "#94a3b8", TextColor: "#f8fafc",
	}, nil, false)

	if n1.Fill != "#1e293b" || n1.FillColor != "#1e293b" || n1.Stroke != "#38bdf8" || n1.StrokeColor != "#38bdf8" {
		t.Fatalf("CreateNode failed to preserve Fill/Stroke on n1: %+v", n1)
	}
	if n2.Fill != "#0f172a" || n2.Stroke != "#94a3b8" {
		t.Fatalf("CreateNode failed to preserve Fill/Stroke on n2: %+v", n2)
	}

	baseRev := s.Revision()
	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Update n1 colors and animation, create n3 with custom colors",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeUpdate, Target: string(n1.ID), Params: map[string]any{"fill": "#312e81", "stroke": "#ef4444", "animation": "pulse-border", "animDur": 1.8}},
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"shape": "pill", "text": "Alert", "x": 50.0, "y": 25.0, "fill": "#064e3b", "stroke": "#22c55e", "animation": "glow"}},
		},
	}
	if _, err := s.ApplyAIPlan(plan, baseRev, true); err != nil {
		t.Fatalf("ApplyAIPlan failed: %v", err)
	}

	got1 := s.GetNode(n1.ID)
	if got1.Fill != "#312e81" || got1.FillColor != "#312e81" || got1.Stroke != "#ef4444" || got1.StrokeColor != "#ef4444" || got1.Anim != "pulse-border" || got1.Animation != "pulse-border" {
		t.Fatalf("ActionNodeUpdate did not sync FillColor/StrokeColor/Anim: %+v", got1)
	}
	got2 := s.GetNode(n2.ID)
	if got2.Fill != "#0f172a" || got2.Stroke != "#94a3b8" || got2.Text != "Untouched" {
		t.Fatalf("Unselected node n2 was altered: %+v", got2)
	}
	nodes := s.GetAllNodes()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}
	n3 := nodes[2]
	if n3.Fill != "#064e3b" || n3.FillColor != "#064e3b" || n3.Stroke != "#22c55e" || n3.StrokeColor != "#22c55e" || n3.Anim != "glow" {
		t.Fatalf("ActionNodeCreate did not preserve custom colors/anim: %+v", n3)
	}
}

func TestApplyAIPlan_Stage31D_LiteCreateGaugeFullParamsAndBounds(t *testing.T) {
	// 1. Canonical 240x240 gauge-lite plan
	s := NewScene()
	s.RecordHistory()
	baseRev := s.Revision()
	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Create 240x240 circular CPU gauge",
		Actions: []engineai.Action{
			{Type: engineai.ActionCanvasUpdate, Description: "Set 240x240 canvas", Params: map[string]any{"width": 240.0, "height": 240.0, "bgColor": "#0b1222"}},
			{Type: engineai.ActionLiteCreate, Description: "Create CORE CPU gauge", Params: map[string]any{
				"kind": "gauge-lite", "variant": "ring", "name": "core-cpu",
				"value": 74.0, "minValue": 0.0, "maxValue": 100.0, "unit": "%",
				"labelText": "CORE CPU", "color": "#f5c542", "bgColor": "#1e293b",
				"strokeWidth": 12.0, "showGuide": true,
				"x": 120.0, "y": 120.0, "width": 200.0, "height": 200.0,
			}},
		},
	}
	res, err := s.ApplyAIPlan(plan, baseRev, true)
	if err != nil {
		t.Fatalf("ApplyAIPlan(canonical gauge) failed: %v", err)
	}
	if !res.Applied || res.AppliedActions != 2 {
		t.Fatalf("unexpected apply result: %+v", res)
	}
	if cv := s.Canvas(); cv.Width != 240 || cv.Height != 240 {
		t.Fatalf("expected canvas 240x240, got %.0fx%.0f", cv.Width, cv.Height)
	}
	lites := s.GetLiteEffects()
	if len(lites) != 1 {
		t.Fatalf("expected 1 lite effect, got %d", len(lites))
	}
	g := lites[0]
	if g.Kind != "gauge-lite" || g.Variant != "ring" || g.Value == nil || *g.Value != 74 {
		t.Fatalf("gauge value/variant mismatch: %+v", g)
	}
	if g.LabelText != "CORE CPU" || g.Color != "#f5c542" || g.BgColor != "#1e293b" {
		t.Fatalf("gauge label/colours dropped: label=%q color=%q bgColor=%q", g.LabelText, g.Color, g.BgColor)
	}
	if g.X != 120 || g.Y != 120 || g.Width != 200 || g.Height != 200 {
		t.Fatalf("unexpected gauge geometry: (%v,%v) %vx%v", g.X, g.Y, g.Width, g.Height)
	}
	svgOut, err := s.CompileSVG(SVGCompileOptions{})
	if err != nil {
		t.Fatalf("CompileSVG failed: %v", err)
	}
	for _, want := range []string{"74%", "CORE CPU", "#f5c542", "#1e293b"} {
		if !strings.Contains(svgOut, want) {
			t.Fatalf("expected compiled SVG to contain %q, got:\n%s", want, svgOut)
		}
	}

	// Undo/Redo parity
	if _, err := s.UndoHistory(); err != nil {
		t.Fatalf("UndoHistory failed: %v", err)
	}
	if len(s.GetLiteEffects()) != 0 || s.Canvas().Width != 1280 {
		t.Fatalf("Undo did not revert gauge + canvas cleanly")
	}
	if _, err := s.RedoHistory(); err != nil {
		t.Fatalf("RedoHistory failed: %v", err)
	}
	if len(s.GetLiteEffects()) != 1 || s.Canvas().Width != 240 {
		t.Fatalf("Redo did not restore gauge + canvas cleanly")
	}

	// 2. LLM-dialect payload matching live Ollama output (x:50, y:50, width:240, height:240, label, fillColor)
	s2 := NewScene() // default 1280x720
	s2.RecordHistory()
	llmPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Ollama-style gauge",
		Actions: []engineai.Action{
			{Type: engineai.ActionLiteCreate, Params: map[string]any{
				"kind": "gauge-lite", "variant": "circular",
				"label": "CORE CPU", "value": 74.0,
				"color": "#0f172a", "fillColor": "#fbbf24",
				"width": 240.0, "height": 240.0, "x": 50.0, "y": 50.0,
			}},
		},
	}
	if _, err := s2.ApplyAIPlan(llmPlan, s2.Revision(), true); err != nil {
		t.Fatalf("ApplyAIPlan(ollama dialect) failed: %v", err)
	}
	g2 := s2.GetLiteEffects()[0]
	if g2.Variant != "ring" || g2.Value == nil || *g2.Value != 74 || g2.LabelText != "CORE CPU" {
		t.Fatalf("Ollama dialect fields not mapped properly: %+v", g2)
	}
	if g2.Color != "#fbbf24" || g2.BgColor != "#0f172a" {
		t.Fatalf("Ollama track/fill colours not mapped properly: color=%q bgColor=%q", g2.Color, g2.BgColor)
	}
	if g2.X != 640 || g2.Y != 360 {
		t.Fatalf("expected percent-confused x=50,y=50 with 240x240 to center on 1280x720 at (640,360), got (%.1f,%.1f)", g2.X, g2.Y)
	}
}

func TestApplyAIPlan_Stage31D_LiteCreateWidgetsButtonAndRollback(t *testing.T) {
	s := NewScene()
	s.RecordHistory()

	// Compact 120x25 animated button + text-lite + radar-lite + oscilloscope-lite
	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Widgets suite",
		Actions: []engineai.Action{
			{Type: engineai.ActionCanvasUpdate, Params: map[string]any{"width": 120.0, "height": 25.0}},
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"shape": "pill", "text": "Fleet Sanctum", "x": 50.0, "y": 50.0, "width": 116.0, "height": 21.0}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "perimeter-tracer", "x": 60.0, "y": 12.0, "width": 116.0, "height": 21.0, "color": "#fbbf24", "speed": 2.0}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "text-lite", "text": "ONLINE", "variant": "pill", "color": "#22c55e", "fontSize": 12.0}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "radar-lite", "variant": "multi", "rings": 4.0, "color": "#38bdf8", "period": 1.8}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "oscilloscope-lite", "variant": "ecg", "playbackMode": "animated", "color": "#22c55e", "speed": 1.5}},
		},
	}
	if _, err := s.ApplyAIPlan(plan, s.Revision(), true); err != nil {
		t.Fatalf("ApplyAIPlan(widgets suite) failed: %v", err)
	}
	lites := s.GetLiteEffects()
	if len(lites) != 4 {
		t.Fatalf("expected 4 lite effects, got %d", len(lites))
	}
	// Verify compact button perimeter-tracer kept its exact pixel coords (60,12) on 120x25 canvas
	if lites[0].X != 60 || lites[0].Y != 12 {
		t.Fatalf("expected compact tracer at (60,12), got (%v,%v)", lites[0].X, lites[0].Y)
	}
	if lites[1].Kind != "text-lite" || lites[1].LabelText != "ONLINE" || lites[1].FontSize != 12 {
		t.Fatalf("text-lite params dropped: %+v", lites[1])
	}
	if lites[2].Kind != "radar-lite" || lites[2].Rings != 4 {
		t.Fatalf("radar-lite params dropped: %+v", lites[2])
	}
	if lites[3].Kind != "oscilloscope-lite" || lites[3].Variant != "ecg" || lites[3].PlaybackMode != "animated" {
		t.Fatalf("oscilloscope-lite params dropped: %+v", lites[3])
	}

	// Small 80x80 pulse at percent-like (50,50) + speed mapping + coordUnit:percent + text-lite pill opacity
	sSmall := NewScene()
	sSmall.RecordHistory()
	edgePlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Reviewer edge cases",
		Actions: []engineai.Action{
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "pulse", "x": 50.0, "y": 50.0, "width": 80.0, "height": 80.0, "speed": 1.6}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "text-lite", "variant": "Pill", "text": "OK"}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "flash", "coordUnit": "percent", "x": 25.0, "y": 50.0, "speed": 2.5}},
		},
	}
	if _, err := sSmall.ApplyAIPlan(edgePlan, sSmall.Revision(), true); err != nil {
		t.Fatalf("ApplyAIPlan(edgePlan) failed: %v", err)
	}
	edgeLites := sSmall.GetLiteEffects()
	if edgeLites[0].X != 640 || edgeLites[0].Y != 360 || edgeLites[0].Period != 1.6 {
		t.Fatalf("expected 80x80 pulse centered at (640,360) with Period=1.6, got (%v,%v) Period=%v", edgeLites[0].X, edgeLites[0].Y, edgeLites[0].Period)
	}
	if edgeLites[1].Variant != "pill" || edgeLites[1].BgOpacity == nil || *edgeLites[1].BgOpacity == 0 {
		t.Fatalf("expected text-lite pill to preserve lowercase variant & non-zero default bgOpacity, got %+v", edgeLites[1])
	}
	if edgeLites[2].X != 320 || edgeLites[2].Y != 360 || edgeLites[2].RepeatInterval != 2.5 {
		t.Fatalf("expected flash at percent (25,50)->(320,360) with RepeatInterval=2.5, got (%v,%v) RI=%v", edgeLites[2].X, edgeLites[2].Y, edgeLites[2].RepeatInterval)
	}

	// Unsupported gauge variant mid-plan must fail and roll back prior actions atomically
	revBefore := s.Revision()
	badPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Bad lite variant rollback",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"text": "Temp"}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{"kind": "gauge-lite", "variant": "unsupported-gauge"}},
		},
	}
	if _, err := s.ApplyAIPlan(badPlan, revBefore, true); err == nil {
		t.Fatalf("expected invalid gauge variant to fail and roll back")
	}
	if len(s.GetAllNodes()) != 1 || len(s.GetLiteEffects()) != 4 {
		t.Fatalf("atomic rollback failed after invalid lite.create: nodes=%d lites=%d", len(s.GetAllNodes()), len(s.GetLiteEffects()))
	}
}

func TestApplyAIPlan_Stage31D_ButtonAndNetworkStatusWidgets(t *testing.T) {
	// Test 2 — 240x64 animated button with pixel-confused node center & color aliases
	sBtn := NewScene()
	sBtn.RecordHistory()
	btnPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Create 240x64 animated menu button",
		Actions: []engineai.Action{
			{Type: engineai.ActionCanvasUpdate, Params: map[string]any{"width": 240.0, "height": 64.0, "bgColor": "#0b1222"}},
			{Type: engineai.ActionNodeCreate, Params: map[string]any{
				"shape": "pill", "label": "FLEET STATUS",
				"x": 120.0, "y": 32.0, "width": 220.0, "height": 48.0,
				"fillColor": "#0f172a", "strokeColor": "#f5c542", "textColor": "#f5c542", "anim": "pulse-border",
			}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{
				"kind": "perimeter-tracer", "x": 120.0, "y": 32.0, "width": 220.0, "height": 48.0, "color": "#f5c542", "speed": 2.0,
			}},
		},
	}
	if _, err := sBtn.ApplyAIPlan(btnPlan, sBtn.Revision(), true); err != nil {
		t.Fatalf("ApplyAIPlan(animated button) failed: %v", err)
	}
	nodes := sBtn.GetAllNodes()
	if len(nodes) != 1 || nodes[0].X != 50 || nodes[0].Y != 32 {
		t.Fatalf("expected node x converted from 120px to 50%% and y=32%%, got %+v", nodes)
	}
	if nodes[0].Fill != "#0f172a" || nodes[0].Stroke != "#f5c542" || nodes[0].Animation != "pulse-border" {
		t.Fatalf("node color/anim aliases dropped: %+v", nodes[0])
	}

	// Object-form animation emitted by local LLMs (e.g. {"type":"pulse","speed":1.5}) must also normalize
	sAnim := NewScene()
	sAnim.RecordHistory()
	objAnimPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Object animation form",
		Actions: []engineai.Action{
			{Type: engineai.ActionNodeCreate, Params: map[string]any{
				"shape": "pill", "text": "BTN", "animation": map[string]any{"type": "pulse", "speed": 1.5},
			}},
		},
	}
	if _, err := sAnim.ApplyAIPlan(objAnimPlan, sAnim.Revision(), true); err != nil {
		t.Fatalf("ApplyAIPlan(object animation) failed: %v", err)
	}
	if n := sAnim.GetAllNodes()[0]; n.Animation != "pulse-border" || n.AnimDur != 1.5 {
		t.Fatalf("expected object animation normalized to pulse-border (1.5s), got %q (%v)", n.Animation, n.AnimDur)
	}
	btnSVG, err := sBtn.CompileSVG(SVGCompileOptions{})
	if err != nil {
		t.Fatalf("CompileSVG(button) failed: %v", err)
	}
	if !strings.Contains(btnSVG, "FLEET STATUS") || !strings.Contains(btnSVG, "#f5c542") {
		t.Fatalf("expected button label & gold colour in SVG:\n%s", btnSVG)
	}

	// Test 3 — Compact 240x80 network status widget (text-lite + animated green indicator)
	sNet := NewScene()
	sNet.RecordHistory()
	netPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Create 240x80 network status widget",
		Actions: []engineai.Action{
			{Type: engineai.ActionCanvasUpdate, Params: map[string]any{"width": 240.0, "height": 80.0, "bgColor": "#0b1222"}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{
				"kind": "text-lite", "variant": "pill", "text": "NET: ONLINE",
				"color": "#f8fafc", "bgColor": "#0f172a", "borderColor": "#22c55e",
				"fontSize": 16.0, "x": 140.0, "y": 40.0, "width": 160.0, "height": 42.0,
			}},
			{Type: engineai.ActionLiteCreate, Params: map[string]any{
				"kind": "radar-lite", "variant": "multi", "rings": 3.0,
				"color": "#22c55e", "period": 1.6, "x": 36.0, "y": 40.0, "width": 36.0, "height": 36.0,
			}},
		},
	}
	if _, err := sNet.ApplyAIPlan(netPlan, sNet.Revision(), true); err != nil {
		t.Fatalf("ApplyAIPlan(network status widget) failed: %v", err)
	}
	netSVG, err := sNet.CompileSVG(SVGCompileOptions{})
	if err != nil {
		t.Fatalf("CompileSVG(net status) failed: %v", err)
	}
	if !strings.Contains(netSVG, "NET: ONLINE") || !strings.Contains(netSVG, "#22c55e") {
		t.Fatalf("expected status text and green colour in SVG:\n%s", netSVG)
	}

	// Test 4 helper — ValidateNode failure rolls back atomically
	revBefore := sNet.Revision()
	badNodePlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Negative node width rollback",
		Actions: []engineai.Action{
			{Type: engineai.ActionCanvasUpdate, Params: map[string]any{"width": 500.0, "height": 500.0}},
			{Type: engineai.ActionNodeCreate, Params: map[string]any{"text": "Broken", "width": -50.0}},
		},
	}
	if _, err := sNet.ApplyAIPlan(badNodePlan, revBefore, true); err == nil {
		t.Fatalf("expected negative node width to fail ValidateNode and roll back")
	}
	if sNet.Canvas().Width != 240 || len(sNet.GetAllNodes()) != 0 {
		t.Fatalf("expected atomic rollback to preserve 240x80 canvas and 0 nodes")
	}
}

func TestApplyAIPlan_Stage34AppletInvokeHookAndRollback(t *testing.T) {
	s := NewScene()
	s.RecordHistory()
	baseRev := s.Revision()

	// Register temporary deterministic invoker for isolated scene unit test
	RegisterAIAppletInvoker(func(sc *Scene, rawParams map[string]any) (string, error) {
		aid, _ := rawParams["appletId"].(string)
		if aid == "fail-applet" {
			return "", fmt.Errorf("simulated applet failure")
		}
		n1 := sc.CreateNode(Node{Name: "card", Shape: "rounded", X: 50, Y: 50, Width: 200, Height: 200}, nil, false)
		n2 := sc.CreateNode(Node{Name: "badge", Shape: "pill", X: 50, Y: 80, Width: 100, Height: 30}, nil, false)
		grp, err := sc.CreateGroup("ai-applet", []GroupMember{{Type: SelectionNode, ID: n1.ID}, {Type: SelectionNode, ID: n2.ID}})
		if err != nil {
			return "", err
		}
		return string(grp.ID), nil
	})
	t.Cleanup(func() { RegisterAIAppletInvoker(nil) })

	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Invoke applet via AI proposal",
		Actions: []engineai.Action{
			{Type: engineai.ActionAppletInvoke, Params: map[string]any{"appletId": "cpu-server-status"}},
		},
	}
	res, err := s.ApplyAIPlan(plan, baseRev, true)
	if err != nil || !res.Applied || len(s.GetAllGroups()) != 1 {
		t.Fatalf("expected ApplyAIPlan applet.invoke success, err=%v groups=%d", err, len(s.GetAllGroups()))
	}

	// Single-step undo cleanly reverts the created group
	if _, err := s.UndoHistory(); err != nil {
		t.Fatalf("UndoHistory failed: %v", err)
	}
	if len(s.GetAllGroups()) != 0 || len(s.GetAllNodes()) != 0 {
		t.Fatalf("expected undo to clear AI applet group, got groups=%d nodes=%d", len(s.GetAllGroups()), len(s.GetAllNodes()))
	}

	// Failed applet.invoke rolls back preceding canvas change atomically
	revFailBefore := s.Revision()
	badPlan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       "Canvas + failing applet",
		Actions: []engineai.Action{
			{Type: engineai.ActionCanvasUpdate, Params: map[string]any{"width": 320.0, "height": 320.0}},
			{Type: engineai.ActionAppletInvoke, Params: map[string]any{"appletId": "fail-applet"}},
		},
	}
	if _, err := s.ApplyAIPlan(badPlan, revFailBefore, true); err == nil {
		t.Fatalf("expected failing applet.invoke to fail ApplyAIPlan")
	}
	if s.Canvas().Width == 320.0 || len(s.GetAllNodes()) != 0 {
		t.Fatalf("expected atomic rollback on failed applet.invoke")
	}
}
