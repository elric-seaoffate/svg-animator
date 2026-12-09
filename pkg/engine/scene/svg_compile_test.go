package scene

import (
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

func TestCompileSVG_StandardAndDTSafeMode(t *testing.T) {
	s := NewScene()
	s.SetCanvas(CanvasConfig{Width: 640, Height: 360, BgColor: "#070b14", Duration: 6})

	// Parametric hexagonal body + polygonal perimeter tracer + gauge-lite + sanitized inline SVG icon
	hexNode := s.CreateNode(Node{
		Name: "hex-body", X: 30, Y: 50, Width: 180, Height: 180,
		Fill: "#0f172a", Stroke: "#38bdf8", StrokeWidth: 3,
		Primitive: &geometry.PrimitiveSpec{Kind: "regular-polygon", Sides: 6},
	}, nil, false)
	panelNode := s.CreateNode(Node{
		Name: "hud-panel", X: 72, Y: 50, Width: 240, Height: 140,
		Fill: "#111827", Stroke: "#22c55e", Text: "CORE ROUTER",
		Primitive: &geometry.PrimitiveSpec{Kind: "notched-panel", ChamferTL: 16, ChamferBR: 16, NotchDepth: 10, NotchWidth: 60},
	}, nil, false)

	val := 78.0
	minV, maxV := 0.0, 100.0
	_ = s.CreateLiteEffect(LiteEffect{
		Name: "hex-gauge", Kind: "gauge-lite", Variant: "ring",
		X: 192, Y: 180, Width: 110, Height: 110, Color: "#38bdf8", Opacity: 1,
		Value: &val, MinValue: &minV, MaxValue: &maxV, Unit: "%", LabelText: "CPU",
	})
	_ = s.CreateLiteEffect(LiteEffect{
		Name: "hex-tracer", Kind: "perimeter-tracer", Variant: "polygon", Sides: 6,
		X: 192, Y: 180, Width: 184, Height: 184, Color: "#38bdf8", StrokeWidth: 3, Speed: 2.2, Opacity: 1,
	})

	// Sanitized inline SVG icon
	s.CreateImage(Image{
		Name: "router-icon", X: 72, Y: 25, Width: 40, Height: 40, Opacity: 1,
		Mime: "image/svg+xml",
		Metadata: map[string]any{
			"inlineSvg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect id="box" x="8" y="20" width="48" height="24" rx="4" fill="#38bdf8"/></svg>`,
		},
	})

	// Boolean union node
	b1 := s.CreateNode(Node{Name: "b1", X: 50, Y: 85, Width: 60, Height: 40, Primitive: &geometry.PrimitiveSpec{Kind: "rect"}}, nil, false)
	b2 := s.CreateNode(Node{Name: "b2", X: 53, Y: 85, Width: 60, Height: 40, Primitive: &geometry.PrimitiveSpec{Kind: "rect"}}, nil, false)
	unionNode, err := s.ComposeNodesBoolean("union", b1.ID, b2.ID, "merged-bar")
	if err != nil || unionNode.Primitive == nil || !strings.Contains(unionNode.Primitive.PathD, "M ") {
		t.Fatalf("ComposeNodesBoolean failed: node=%+v err=%v", unionNode, err)
	}
	_ = hexNode
	_ = panelNode

	svgStr, err := s.CompileSVG(SVGCompileOptions{DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG(DTSafeMode) failed: %v", err)
	}
	if err := ValidateDTSafeSceneSVG([]byte(svgStr)); err != nil {
		t.Fatalf("ValidateDTSafeSceneSVG rejected compiled SVG: %v", err)
	}
	for _, want := range []string{"prefers-reduced-motion", `data-reduced-motion="true"`, "hex-body", "hud-panel", "hex-tracer", "78%", "CORE ROUTER"} {
		if !strings.Contains(svgStr, want) {
			t.Fatalf("compiled SVG missing expected element/token %q", want)
		}
	}
}

func TestValidateDTSafeSceneSVG_RejectsUnsafeConstructs(t *testing.T) {
	badCases := []string{
		`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><rect onclick="evil()"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><rect><animate attributeName="x" to="10" dur="1s"/></rect></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><style>.a { background: url(https://evil.example/x); }</style></svg>`,
		`<!DOCTYPE svg [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><svg xmlns="http://www.w3.org/2000/svg"/>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><image href="data:image/svg+xml;base64,PHN2Zz4="/></svg>`,
	}
	for i, bad := range badCases {
		if err := ValidateDTSafeSceneSVG([]byte(bad)); err == nil {
			t.Fatalf("badCase[%d] was unexpectedly accepted by ValidateDTSafeSceneSVG: %s", i, bad)
		}
	}
}
