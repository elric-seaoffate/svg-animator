package geometry

import (
	"strings"
	"testing"
)

func TestDescribeAllParametricPrimitives(t *testing.T) {
	specs := []struct {
		name string
		spec PrimitiveSpec
	}{
		{"rect", PrimitiveSpec{Kind: "rect"}},
		{"rounded-rect", PrimitiveSpec{Kind: "rounded-rect", RX: 14}},
		{"circle", PrimitiveSpec{Kind: "circle"}},
		{"ellipse", PrimitiveSpec{Kind: "ellipse"}},
		{"line-arrow", PrimitiveSpec{Kind: "line", ArrowEnd: "triangle"}},
		{"polyline", PrimitiveSpec{Kind: "polyline", Points: []Point{{-60, -20}, {0, 25}, {60, -15}}, ArrowEnd: "diamond"}},
		{"hexagon", PrimitiveSpec{Kind: "regular-polygon", Sides: 6}},
		{"octagon-rounded", PrimitiveSpec{Kind: "regular-polygon", Sides: 8, CornerRadius: 10}},
		{"irregular-polygon", PrimitiveSpec{Kind: "irregular-polygon", Points: []Point{{-50, -30}, {40, -40}, {60, 30}, {-30, 45}}}},
		{"star-6", PrimitiveSpec{Kind: "star", Sides: 6, InnerRatio: 0.45}},
		{"arc", PrimitiveSpec{Kind: "arc", StartAngleDeg: -90, EndAngleDeg: 135}},
		{"sector", PrimitiveSpec{Kind: "sector", StartAngleDeg: -90, EndAngleDeg: 120}},
		{"ring", PrimitiveSpec{Kind: "ring", InnerRatio: 0.65}},
		{"annular-sector", PrimitiveSpec{Kind: "annular-sector", InnerRatio: 0.65, StartAngleDeg: -90, EndAngleDeg: 180}},
		{"chamfered-panel", PrimitiveSpec{Kind: "chamfered-panel", ChamferTL: 18, ChamferBR: 18}},
		{"notched-panel", PrimitiveSpec{Kind: "notched-panel", ChamferTL: 14, ChamferBR: 14, NotchDepth: 10, NotchWidth: 60}},
		{"bezier", PrimitiveSpec{Kind: "bezier", StartX: -60, StartY: 0, Segments: []BezierSegment{{Type: "Q", CX1: 0, CY1: -50, X: 60, Y: 0}}}},
		{"custom-path", PrimitiveSpec{Kind: "path", PathD: "M -40 -20 L 40 -20 L 20 20 L -20 20 Z"}},
		{"dodecahedron-2d", PrimitiveSpec{Kind: "projected-polyhedron", ProjectionKind: "dodecahedron-2d"}},
		{"cube-isometric-2d", PrimitiveSpec{Kind: "projected-polyhedron", ProjectionKind: "cube-isometric-2d"}},
	}

	for _, tc := range specs {
		t.Run(tc.name, func(t *testing.T) {
			desc, err := DescribePrimitive(tc.spec, 200, 140, "Label", "Sub", 14)
			if err != nil {
				t.Fatalf("DescribePrimitive(%s) failed: %v", tc.name, err)
			}
			if len(desc.Elements) == 0 {
				t.Fatalf("DescribePrimitive(%s) produced zero SVG elements", tc.name)
			}
			if desc.Bounds.Width <= 0 || desc.Bounds.Height <= 0 {
				t.Fatalf("DescribePrimitive(%s) invalid bounds: %+v", tc.name, desc.Bounds)
			}
		})
	}
}

func TestPrimitiveValidationSecurityCeilings(t *testing.T) {
	if err := ValidatePrimitiveSpec(PrimitiveSpec{Kind: "regular-polygon", Sides: 999}); err == nil {
		t.Fatal("expected sides=999 to be rejected")
	}
	if err := ValidatePrimitiveSpec(PrimitiveSpec{Kind: "path", PathD: "M 0 0 <script>alert(1)</script>"}); err == nil {
		t.Fatal("expected script injection inside pathD to be rejected")
	}
	if err := ValidatePrimitiveSpec(PrimitiveSpec{Kind: "path", PathD: strings.Repeat("L 1 1 ", 4000)}); err == nil {
		t.Fatal("expected oversized pathD (>16384 chars) to be rejected")
	}
	if err := ValidatePrimitiveSpec(PrimitiveSpec{Kind: "star", Sides: 5, InnerRatio: 1.5}); err == nil {
		t.Fatal("expected out-of-range star innerRatio to be rejected")
	}
}
