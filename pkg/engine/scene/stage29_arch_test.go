package scene

import (
	"strings"
	"testing"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
)

func TestStage29Arch_ARCH004_ARCH015_CompileSVGIsolationTransparentAndFidelity(t *testing.T) {
	// 1. ARCH-004: WidgetIsolated invokes IsolateSVGWidget AND bgTransparent omits canvas-bg rect
	s := NewScene()
	s.SetCanvas(CanvasConfig{Width: 240, Height: 80, BgColor: "#0f172a", Transparent: true, BgTransparent: true})
	s.CreateNode(Node{
		Name: "btn", Shape: "rounded", X: 50, Y: 50, Width: 180, Height: 48,
		Fill: "#1d4ed8", FillColor: "#1d4ed8", Stroke: "#f5c542", StrokeColor: "#f5c542",
		Rotation: 15,
	}, nil, false)
	s.CreateRipple(Ripple{Name: "alert-ring", X: 50, Y: 50, OuterR: 40, Color: "#ff2244", Thick: 5.5, Opacity: 0.8})

	svgIso, err := s.CompileSVG(SVGCompileOptions{
		WidgetIsolated: true,
		InstancePrefix: "demo-w1",
		DTSafeMode:     true,
		IncludeBgRect:  true,
	})
	if err != nil {
		t.Fatalf("CompileSVG(WidgetIsolated+DTSafe) failed: %v", err)
	}
	if !strings.Contains(svgIso, `id="demo-w1"`) && !strings.Contains(svgIso, `demo-w1__`) {
		t.Fatalf("ARCH-004 REGRESSION: WidgetIsolated=true did not isolate SVG IDs:\n%s", svgIso)
	}
	if strings.Contains(svgIso, "canvas-bg") {
		t.Fatalf("ARCH-004 REGRESSION: transparent canvas still emitted canvas-bg rect:\n%s", svgIso)
	}
	// ARCH-015: Ripple honors custom Color and Thick
	if !strings.Contains(svgIso, `stroke="#ff2244"`) || !strings.Contains(svgIso, `stroke-width="5.50"`) {
		t.Fatalf("ARCH-015 REGRESSION: compiled ripple ignored custom Color/Thick:\n%s", svgIso)
	}

	// 2. ARCH-015: SanitizeInlineSVGFragment rewrites url(#...)
	inline := `<svg viewBox="0 0 24 24"><defs><linearGradient id="g1"><stop offset="0" stop-color="#fff"/></linearGradient></defs><rect width="24" height="24" fill="url(#g1)"/></svg>`
	sanitized, _, err := SanitizeInlineSVGFragment([]byte(inline), "ico1")
	if err != nil {
		t.Fatalf("SanitizeInlineSVGFragment: %v", err)
	}
	if !strings.Contains(sanitized, `id="ico1-g1"`) || !strings.Contains(sanitized, `fill="url(#ico1-g1)"`) {
		t.Fatalf("ARCH-015 REGRESSION: SanitizeInlineSVGFragment did not rewrite url(#g1):\n%s", sanitized)
	}

	// 3. ARCH-015: Clip def includes rotation & dtSafe rejects uppercase DATA: image
	s2 := NewScene()
	s2.SetCanvas(CanvasConfig{Width: 200, Height: 200, BgColor: "#111827"})
	clipNode := s2.CreateNode(Node{Name: "clipper", Shape: "rect", X: 50, Y: 50, Width: 80, Height: 80, Rotation: 30}, nil, false)
	s2.CreateNode(Node{Name: "clipped", Shape: "circle", X: 50, Y: 50, Width: 100, Height: 100, ClipTargetID: string(clipNode.ID)}, nil, false)
	s2.CreateImage(Image{Name: "upper-img", X: 50, Y: 50, Width: 40, Height: 40, Src: "DATA:image/png;base64,AAAA"})
	svg2, err := s2.CompileSVG(SVGCompileOptions{DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG s2: %v", err)
	}
	if !strings.Contains(svg2, "rotate(30)") {
		t.Fatalf("ARCH-015 REGRESSION: clipPath def omitted targetNode rotation:\n%s", svg2)
	}
	if strings.Contains(strings.ToLower(svg2), "data:image/png") {
		t.Fatalf("ARCH-015 REGRESSION: dtSafe emitted uppercase DATA: image URI:\n%s", svg2)
	}
}

func TestStage29Arch_ARCH009_ARCH010_ARCH014_SceneSafetyAndDeepCopy(t *testing.T) {
	// 1. ARCH-010: GetSnapshot deep-copies WidgetParameter slices & pointers
	s := NewScene()
	minV := 0.0
	maxV := 100.0
	if err := s.SetParameters([]WidgetParameter{{
		Name:     "cpu-level",
		Type:     "number",
		Default:  50.0,
		Target:   "root",
		Property: "value",
		Min:      &minV,
		Max:      &maxV,
		Options:  []string{"a", "b"},
		Targets:  []WidgetTargetBinding{{Target: "lite-1", Property: "value"}},
	}}); err != nil {
		t.Fatalf("SetParameters: %v", err)
	}
	snap := s.GetSnapshot()
	snap.Parameters[0].Targets[0].Property = "MUTATED"
	*snap.Parameters[0].Min = 999.0
	snap.Parameters[0].Options[0] = "MUTATED"

	live := s.GetParameters()
	if live[0].Targets[0].Property != "value" || *live[0].Min != 0.0 || live[0].Options[0] != "a" {
		t.Fatalf("ARCH-010 REGRESSION: mutating GetSnapshot().Parameters mutated live Scene state: %+v", live[0])
	}

	// 2. ARCH-014: ApplyAIPlan rejects invalid canvas dimensions (< MinCanvasDimension)
	_, err := s.ApplyAIPlan(&engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          "proposal",
		Summary:       "Bad canvas",
		Actions: []engineai.Action{{
			Type:   engineai.ActionCanvasUpdate,
			Params: map[string]any{"width": -10.0, "height": 5.0},
		}},
	}, -1, true)
	if err == nil {
		t.Fatal("ARCH-014 REGRESSION: ApplyAIPlan accepted negative/tiny canvas dimensions")
	}

	// 3. ARCH-009: CreateComponentFromSelection cycle detection leaves scene unmutated
	s3 := NewScene()
	n1 := s3.CreateNode(Node{Name: "n1", Shape: "rect", X: 20, Y: 20, Width: 40, Height: 40}, nil, false)
	n1b := s3.CreateNode(Node{Name: "n1b", Shape: "rect", X: 30, Y: 30, Width: 40, Height: 40}, nil, false)
	n2 := s3.CreateNode(Node{Name: "n2", Shape: "rect", X: 60, Y: 60, Width: 40, Height: 40}, nil, false)
	gChild, err := s3.CreateGroup("child-grp", []GroupMember{{Type: SelectionNode, ID: n1.ID}, {Type: SelectionNode, ID: n1b.ID}})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	// Mark gChild as belonging to component "comp-cycle"
	s3.mu.Lock()
	gc := s3.groups[gChild.ID]
	gc.ComponentID = "comp-cycle"
	gc.ComponentVersion = "1.0.0"
	s3.groups[gChild.ID] = gc
	s3.mu.Unlock()

	beforeGroupCount := len(s3.GetSnapshot().Groups)
	_, cycleErr := s3.CreateComponentFromSelection(
		[]SelectionItem{{Type: SelectionGroup, ID: gChild.ID}, {Type: SelectionNode, ID: n2.ID}},
		"",
		ComponentCreateOptions{Name: "Cycle", ComponentID: "comp-cycle", Version: "1.0.0"},
	)
	if cycleErr == nil {
		t.Fatal("expected cycle error from CreateComponentFromSelection")
	}
	afterGroupCount := len(s3.GetSnapshot().Groups)
	if afterGroupCount != beforeGroupCount {
		t.Fatalf("ARCH-009 REGRESSION: cycle error left orphaned wrapper group (%d -> %d)", beforeGroupCount, afterGroupCount)
	}
	if got, ok := s3.GetGroup(gChild.ID); ok && got.ParentGroupID != "" {
		t.Fatalf("ARCH-009 REGRESSION: cycle error left mutated ParentGroupID=%q on child group", got.ParentGroupID)
	}
}
