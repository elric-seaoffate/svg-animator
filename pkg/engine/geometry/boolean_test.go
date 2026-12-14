package geometry

import (
	"math"
	"strings"
	"testing"
)

func TestComposePolygonsAllBooleanOps(t *testing.T) {
	// Two overlapping 100x100 squares: A = [0..100, 0..100], B = [50..150, 0..100]
	// Intersection area = 50*100 = 5000; Union area = 150*100 = 15000; Difference area = 50*100 = 5000
	sqA := []Point{{0, 0}, {100, 0}, {100, 100}, {0, 100}}
	sqB := []Point{{50, 0}, {150, 0}, {150, 100}, {50, 100}}

	for _, tc := range []struct {
		op        string
		wantArea  float64
		wantLoops int
	}{
		{"union", 15000, 1},
		{"intersection", 5000, 1},
		{"difference", 5000, 1},
		{"exclusion", 10000, 2},
	} {
		loops, pathD, err := ComposePolygons(tc.op, sqA, sqB)
		if err != nil {
			t.Fatalf("ComposePolygons(%s) error: %v", tc.op, err)
		}
		if len(loops) != tc.wantLoops {
			t.Fatalf("ComposePolygons(%s) loops=%d, want %d (d=%s)", tc.op, len(loops), tc.wantLoops, pathD)
		}
		if !strings.Contains(pathD, "M ") || !strings.Contains(pathD, " Z") {
			t.Fatalf("ComposePolygons(%s) produced invalid pathD: %q", tc.op, pathD)
		}
		totalArea := 0.0
		for _, lp := range loops {
			totalArea += math.Abs(PolygonSignedArea(lp))
		}
		if math.Abs(totalArea-tc.wantArea) > 25.0 {
			t.Fatalf("ComposePolygons(%s) totalArea=%.1f, want %.1f", tc.op, totalArea, tc.wantArea)
		}
	}
}

func TestComposePolygonsRejectsOversizedInputs(t *testing.T) {
	big := make([]Point, 1500)
	for i := range big {
		big[i] = Point{X: float64(i), Y: float64(i % 10)}
	}
	if _, _, err := ComposePolygons("union", big, big); err == nil {
		t.Fatal("expected vertex ceiling rejection when combined vertices > MaxBooleanVertices")
	}
}
