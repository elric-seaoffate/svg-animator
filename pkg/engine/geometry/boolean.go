package geometry

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type dirSeg struct {
	a Point
	b Point
}

// ComposePolygons performs deterministic pure-Go 2D polygon Boolean operations
// ("union", "difference", "intersection", "exclusion") on two simple closed polygons
// and returns the resulting closed contour rings plus a deterministic SVG compound path `d`.
func ComposePolygons(op string, polyA, polyB []Point) ([][]Point, string, error) {
	op = strings.ToLower(strings.TrimSpace(op))
	switch op {
	case "union", "difference", "intersection", "exclusion":
	default:
		return nil, "", fmt.Errorf("unsupported boolean operation %q (expected union, difference, intersection, or exclusion)", op)
	}
	if len(polyA) < 3 || len(polyB) < 3 {
		return nil, "", fmt.Errorf("boolean operation %q requires two closed polygons with >= 3 vertices each", op)
	}
	if len(polyA)+len(polyB) > MaxBooleanVertices {
		return nil, "", fmt.Errorf("combined vertex count %d exceeds safety limit %d", len(polyA)+len(polyB), MaxBooleanVertices)
	}

	for _, pt := range polyA {
		if math.IsNaN(pt.X) || math.IsInf(pt.X, 0) || math.IsNaN(pt.Y) || math.IsInf(pt.Y, 0) {
			return nil, "", fmt.Errorf("boolean operation %q received non-finite vertex in polygon A", op)
		}
	}
	for _, pt := range polyB {
		if math.IsNaN(pt.X) || math.IsInf(pt.X, 0) || math.IsNaN(pt.Y) || math.IsInf(pt.Y, 0) {
			return nil, "", fmt.Errorf("boolean operation %q received non-finite vertex in polygon B", op)
		}
	}

	a := ensureCCW(cleanPolygon(polyA))
	b := ensureCCW(cleanPolygon(polyB))
	if len(a) < 3 || len(b) < 3 {
		return nil, "", fmt.Errorf("boolean operation %q requires two non-degenerate polygons with >= 3 distinct vertices each", op)
	}

	segsA := splitPolygonAgainst(a, b)
	segsB := splitPolygonAgainst(b, a)

	var kept []dirSeg
	switch op {
	case "union":
		for _, s := range segsA {
			mid := midpoint(s.a, s.b)
			if !pointStrictlyInside(mid, b) {
				kept = append(kept, s)
			}
		}
		for _, s := range segsB {
			mid := midpoint(s.a, s.b)
			if !pointInsideOrOnEdge(mid, a) {
				kept = append(kept, s)
			}
		}

	case "intersection":
		for _, s := range segsA {
			mid := midpoint(s.a, s.b)
			if pointInsideOrOnEdge(mid, b) {
				kept = append(kept, s)
			}
		}
		for _, s := range segsB {
			mid := midpoint(s.a, s.b)
			if pointStrictlyInside(mid, a) {
				kept = append(kept, s)
			}
		}

	case "difference":
		for _, s := range segsA {
			mid := midpoint(s.a, s.b)
			if !pointInsideOrOnEdge(mid, b) {
				kept = append(kept, s)
			}
		}
		for _, s := range segsB {
			mid := midpoint(s.a, s.b)
			if pointStrictlyInside(mid, a) {
				// Reverse B's edge inside A so hole/cutout follows consistent orientation
				kept = append(kept, dirSeg{a: s.b, b: s.a})
			}
		}

	case "exclusion":
		// Symmetric difference (A XOR B) = (A - B) U (B - A)
		for _, s := range segsA {
			mid := midpoint(s.a, s.b)
			if !pointInsideOrOnEdge(mid, b) {
				kept = append(kept, s)
			} else if pointStrictlyInside(mid, b) {
				kept = append(kept, dirSeg{a: s.b, b: s.a})
			}
		}
		for _, s := range segsB {
			mid := midpoint(s.a, s.b)
			if !pointInsideOrOnEdge(mid, a) {
				kept = append(kept, s)
			} else if pointStrictlyInside(mid, a) {
				kept = append(kept, dirSeg{a: s.b, b: s.a})
			}
		}
	}

	loops := stitchDirectedSegments(kept)
	if len(loops) == 0 {
		// Handle disjoint/fully-contained edge cases cleanly
		switch op {
		case "union":
			if pointStrictlyInside(a[0], b) {
				loops = [][]Point{b}
			} else if pointStrictlyInside(b[0], a) {
				loops = [][]Point{a}
			} else {
				loops = [][]Point{a, b}
			}
		case "difference":
			if pointStrictlyInside(b[0], a) {
				loops = [][]Point{a, reversePoints(b)}
			} else if !pointStrictlyInside(a[0], b) {
				loops = [][]Point{a}
			}
		case "intersection":
			if pointStrictlyInside(a[0], b) {
				loops = [][]Point{a}
			} else if pointStrictlyInside(b[0], a) {
				loops = [][]Point{b}
			}
		case "exclusion":
			loops = [][]Point{a, b}
		}
	}

	return loops, PolygonsToSVGPathD(loops), nil
}

// PolygonsToSVGPathD formats one or more closed polygon contours as a deterministic SVG compound path `d`.
func PolygonsToSVGPathD(loops [][]Point) string {
	var parts []string
	for _, loop := range loops {
		if len(loop) < 3 {
			continue
		}
		var b strings.Builder
		for i, p := range loop {
			if i == 0 {
				b.WriteString(fmt.Sprintf("M %s %s", formatCoord(p.X), formatCoord(p.Y)))
			} else {
				b.WriteString(fmt.Sprintf(" L %s %s", formatCoord(p.X), formatCoord(p.Y)))
			}
		}
		b.WriteString(" Z")
		parts = append(parts, b.String())
	}
	return strings.Join(parts, " ")
}

// PolygonSignedArea returns positive area for CCW polygons (in standard math coordinates).
func PolygonSignedArea(pts []Point) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		sum += pts[i].X*pts[j].Y - pts[j].X*pts[i].Y
	}
	return sum * 0.5
}

func ensureCCW(pts []Point) []Point {
	cp := append([]Point(nil), pts...)
	if PolygonSignedArea(cp) < 0 {
		return reversePoints(cp)
	}
	return cp
}

func reversePoints(pts []Point) []Point {
	n := len(pts)
	out := make([]Point, n)
	for i := 0; i < n; i++ {
		out[i] = pts[n-1-i]
	}
	return out
}

func cleanPolygon(pts []Point) []Point {
	var out []Point
	for _, p := range pts {
		if len(out) == 0 || math.Hypot(p.X-out[len(out)-1].X, p.Y-out[len(out)-1].Y) > 1e-6 {
			out = append(out, p)
		}
	}
	if len(out) > 1 && math.Hypot(out[0].X-out[len(out)-1].X, out[0].Y-out[len(out)-1].Y) <= 1e-6 {
		out = out[:len(out)-1]
	}
	return out
}

func midpoint(a, b Point) Point {
	return Point{X: (a.X + b.X) * 0.5, Y: (a.Y + b.Y) * 0.5}
}

func splitPolygonAgainst(src, other []Point) []dirSeg {
	var out []dirSeg
	n := len(src)
	m := len(other)
	for i := 0; i < n; i++ {
		p1 := src[i]
		p2 := src[(i+1)%n]
		ts := []float64{0, 1}
		for j := 0; j < m; j++ {
			q1 := other[j]
			q2 := other[(j+1)%m]
			if t, ok := segmentIntersectionParam(p1, p2, q1, q2); ok {
				ts = append(ts, t)
			}
			// Also split if an endpoint of other lies directly on segment p1-p2
			if t, ok := pointOnSegmentParam(q1, p1, p2); ok {
				ts = append(ts, t)
			}
		}
		sort.Float64s(ts)
		uniq := []float64{ts[0]}
		for _, t := range ts[1:] {
			if t-uniq[len(uniq)-1] > 1e-6 {
				uniq = append(uniq, t)
			}
		}
		for k := 0; k+1 < len(uniq); k++ {
			a := lerpPt(p1, p2, uniq[k])
			b := lerpPt(p1, p2, uniq[k+1])
			if math.Hypot(b.X-a.X, b.Y-a.Y) > 1e-5 {
				out = append(out, dirSeg{a: a, b: b})
			}
		}
	}
	return out
}

func lerpPt(a, b Point, t float64) Point {
	return Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
}

func segmentIntersectionParam(p1, p2, q1, q2 Point) (float64, bool) {
	rx, ry := p2.X-p1.X, p2.Y-p1.Y
	sx, sy := q2.X-q1.X, q2.Y-q1.Y
	denom := rx*sy - ry*sx
	if math.Abs(denom) < 1e-9 {
		return 0, false
	}
	qpx, qpy := q1.X-p1.X, q1.Y-p1.Y
	t := (qpx*sy - qpy*sx) / denom
	u := (qpx*ry - qpy*rx) / denom
	if t > 1e-6 && t < 1.0-1e-6 && u >= -1e-6 && u <= 1.0+1e-6 {
		return t, true
	}
	return 0, false
}

func pointOnSegmentParam(p, a, b Point) (float64, bool) {
	dx, dy := b.X-a.X, b.Y-a.Y
	lenSq := dx*dx + dy*dy
	if lenSq < 1e-12 {
		return 0, false
	}
	cross := math.Abs((p.X-a.X)*dy - (p.Y-a.Y)*dx)
	if cross/math.Sqrt(lenSq) > 1e-5 {
		return 0, false
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / lenSq
	if t > 1e-6 && t < 1.0-1e-6 {
		return t, true
	}
	return 0, false
}

func pointOnPolygonEdge(p Point, poly []Point) bool {
	n := len(poly)
	for i := 0; i < n; i++ {
		a := poly[i]
		b := poly[(i+1)%n]
		if math.Hypot(p.X-a.X, p.Y-a.Y) < 1e-5 {
			return true
		}
		if _, ok := pointOnSegmentParam(p, a, b); ok {
			return true
		}
	}
	return false
}

func pointInPolygonRay(p Point, poly []Point) bool {
	inside := false
	n := len(poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := poly[i].X, poly[i].Y
		xj, yj := poly[j].X, poly[j].Y
		if (yi > p.Y) != (yj > p.Y) {
			xInt := xi + (p.Y-yi)*(xj-xi)/(yj-yi)
			if p.X < xInt {
				inside = !inside
			}
		}
	}
	return inside
}

func pointStrictlyInside(p Point, poly []Point) bool {
	if pointOnPolygonEdge(p, poly) {
		return false
	}
	return pointInPolygonRay(p, poly)
}

func pointInsideOrOnEdge(p Point, poly []Point) bool {
	if pointOnPolygonEdge(p, poly) {
		return true
	}
	return pointInPolygonRay(p, poly)
}

func stitchDirectedSegments(segs []dirSeg) [][]Point {
	if len(segs) == 0 {
		return nil
	}
	used := make([]bool, len(segs))
	var loops [][]Point
	const eps = 1e-3

	for start := 0; start < len(segs); start++ {
		if used[start] {
			continue
		}
		used[start] = true
		loop := []Point{segs[start].a, segs[start].b}
		origin := segs[start].a
		curr := segs[start].b

		for step := 0; step < len(segs); step++ {
			if math.Hypot(curr.X-origin.X, curr.Y-origin.Y) <= eps {
				break
			}
			bestIdx := -1
			bestDist := eps
			for i := 0; i < len(segs); i++ {
				if used[i] {
					continue
				}
				d := math.Hypot(segs[i].a.X-curr.X, segs[i].a.Y-curr.Y)
				if d <= bestDist {
					bestDist = d
					bestIdx = i
				}
			}
			if bestIdx < 0 {
				break
			}
			used[bestIdx] = true
			curr = segs[bestIdx].b
			if math.Hypot(curr.X-origin.X, curr.Y-origin.Y) > eps {
				loop = append(loop, curr)
			}
		}
		if len(loop) >= 3 && math.Hypot(curr.X-origin.X, curr.Y-origin.Y) <= eps {
			loops = append(loops, cleanPolygon(loop))
		}
	}
	return loops
}
