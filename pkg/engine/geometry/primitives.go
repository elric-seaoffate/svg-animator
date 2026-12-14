package geometry

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	MaxPrimitiveSides     = 64
	MinPrimitiveSides     = 3
	MaxPrimitivePoints    = 512
	MaxCustomPathBytes    = 16384
	MaxBooleanVertices    = 2048
)

// BezierSegment defines one quadratic (Q) or cubic (C) Bézier curve segment in local pixel coordinates.
type BezierSegment struct {
	Type string  `json:"type"` // "Q" or "C" or "L"
	CX1  float64 `json:"cx1,omitempty"`
	CY1  float64 `json:"cy1,omitempty"`
	CX2  float64 `json:"cx2,omitempty"`
	CY2  float64 `json:"cy2,omitempty"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// BezierAnchor defines an editable cubic Bézier anchor point with incoming/outgoing control handles (Stage 23).
type BezierAnchor struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	InX    float64 `json:"inX"`
	InY    float64 `json:"inY"`
	OutX   float64 `json:"outX"`
	OutY   float64 `json:"outY"`
	Smooth bool    `json:"smooth,omitempty"`
}

// BooleanSourceSpec records non-destructive 2D Boolean composition provenance so composed shapes remain editable (Stage 23).
type BooleanSourceSpec struct {
	Op      string `json:"op"`                // "union", "difference", "intersection", "exclusion"
	NodeAID string `json:"nodeAId,omitempty"` // Source node A ID
	NodeBID string `json:"nodeBId,omitempty"` // Source node B ID
}

// PrimitiveSpec defines a parametric 2D geometric shape evaluated authoritatively in Go.
// Every PrimitiveSpec compiles into deterministic SVG ShapeElement[] centered around (0, 0).
type PrimitiveSpec struct {
	Kind string `json:"kind"` // "rect","rounded-rect","circle","ellipse","line","polyline","regular-polygon","irregular-polygon","star","arc","sector","ring","annular-sector","chamfered-panel","notched-panel","bezier","path","projected-polyhedron"

	// Rounded rectangle / corner radius
	RX           float64 `json:"rx,omitempty"`
	RY           float64 `json:"ry,omitempty"`
	CornerRadius float64 `json:"cornerRadius,omitempty"`

	// Regular polygon & star
	Sides             int     `json:"sides,omitempty"`             // 3..64 (regular-polygon or star points)
	InnerRatio        float64 `json:"innerRatio,omitempty"`        // 0.1..0.95 (star inner radius or ring inner radius ratio)
	RotationOffsetDeg float64 `json:"rotationOffsetDeg,omitempty"` // default -90 (vertex at top)

	// Arcs, sectors & annular segments (degrees, 0 = right, -90 = top)
	StartAngleDeg float64 `json:"startAngleDeg,omitempty"`
	EndAngleDeg   float64 `json:"endAngleDeg,omitempty"`

	// Chamfered & notched sci-fi panels (pixel bevel lengths)
	ChamferTL  float64 `json:"chamferTL,omitempty"`
	ChamferTR  float64 `json:"chamferTR,omitempty"`
	ChamferBR  float64 `json:"chamferBR,omitempty"`
	ChamferBL  float64 `json:"chamferBL,omitempty"`
	NotchDepth float64 `json:"notchDepth,omitempty"`
	NotchWidth float64 `json:"notchWidth,omitempty"`

	// Lines, polylines, irregular polygons & Bézier curves
	Points     []Point         `json:"points,omitempty"`
	Closed     bool            `json:"closed,omitempty"`
	ArrowStart string          `json:"arrowStart,omitempty"` // "none","triangle","diamond","circle","bar"
	ArrowEnd   string          `json:"arrowEnd,omitempty"`
	StartX     float64         `json:"startX,omitempty"`
	StartY     float64         `json:"startY,omitempty"`
	Segments   []BezierSegment `json:"segments,omitempty"`
	Anchors    []BezierAnchor  `json:"anchors,omitempty"`

	// Arbitrary validated SVG path & non-destructive Boolean provenance
	PathD         string             `json:"pathD,omitempty"`
	FillRule      string             `json:"fillRule,omitempty"` // "nonzero" or "evenodd"
	BooleanSource *BooleanSourceSpec `json:"booleanSource,omitempty"`

	// Explicit 2D projected representation of 3D-inspired polyhedra (not a true 3D engine)
	ProjectionKind string  `json:"projectionKind,omitempty"` // "dodecahedron-2d","icosahedron-2d","cube-isometric-2d","octahedron-2d"
	ViewYawDeg     float64 `json:"viewYawDeg,omitempty"`
	ViewPitchDeg   float64 `json:"viewPitchDeg,omitempty"`
}

var (
	reValidSVGPathD = regexp.MustCompile(`^[MmLlHhVvCcSsQqTtAaZz0-9eE.,+\-\s]+$`)
	rePathNum       = regexp.MustCompile(`[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?`)
	allowedArrows   = map[string]bool{"": true, "none": true, "triangle": true, "diamond": true, "circle": true, "bar": true}
)

// ValidatePrimitiveSpec enforces strict type, geometric, and resource safety limits (SEC-05).
func ValidatePrimitiveSpec(spec PrimitiveSpec) error {
	kind := strings.ToLower(strings.TrimSpace(spec.Kind))
	if kind == "" {
		return errors.New("primitive kind is required")
	}
	if !allowedArrows[strings.ToLower(strings.TrimSpace(spec.ArrowStart))] {
		return fmt.Errorf("unsupported arrowStart %q", spec.ArrowStart)
	}
	if !allowedArrows[strings.ToLower(strings.TrimSpace(spec.ArrowEnd))] {
		return fmt.Errorf("unsupported arrowEnd %q", spec.ArrowEnd)
	}
	if len(spec.Points) > MaxPrimitivePoints {
		return fmt.Errorf("points count %d exceeds limit %d", len(spec.Points), MaxPrimitivePoints)
	}
	if len(spec.Segments) > MaxPrimitivePoints {
		return fmt.Errorf("bezier segments count %d exceeds limit %d", len(spec.Segments), MaxPrimitivePoints)
	}
	if len(spec.Anchors) > MaxPrimitivePoints {
		return fmt.Errorf("bezier anchors count %d exceeds limit %d", len(spec.Anchors), MaxPrimitivePoints)
	}

	switch kind {
	case "rect", "rounded-rect", "circle", "ellipse", "chamfered-panel", "notched-panel":
		return nil
	case "line":
		return nil
	case "polyline":
		if len(spec.Points) < 2 {
			return errors.New("polyline requires at least 2 points")
		}
		return nil
	case "regular-polygon":
		sides := spec.Sides
		if sides == 0 {
			sides = 6
		}
		if sides < MinPrimitiveSides || sides > MaxPrimitiveSides {
			return fmt.Errorf("regular-polygon sides %d must be between %d and %d", sides, MinPrimitiveSides, MaxPrimitiveSides)
		}
		return nil
	case "irregular-polygon":
		if len(spec.Points) < 3 {
			return errors.New("irregular-polygon requires at least 3 points")
		}
		return nil
	case "star":
		pts := spec.Sides
		if pts == 0 {
			pts = 5
		}
		if pts < MinPrimitiveSides || pts > MaxPrimitiveSides {
			return fmt.Errorf("star points %d must be between %d and %d", pts, MinPrimitiveSides, MaxPrimitiveSides)
		}
		if spec.InnerRatio != 0 && (spec.InnerRatio < 0.08 || spec.InnerRatio > 0.95) {
			return fmt.Errorf("star innerRatio %.3f must be within [0.08, 0.95]", spec.InnerRatio)
		}
		return nil
	case "arc", "sector":
		return nil
	case "ring", "annular-sector":
		if spec.InnerRatio != 0 && (spec.InnerRatio < 0.05 || spec.InnerRatio > 0.95) {
			return fmt.Errorf("%s innerRatio %.3f must be within [0.05, 0.95]", kind, spec.InnerRatio)
		}
		return nil
	case "bezier":
		if len(spec.Anchors) >= 2 {
			return ValidateBezierAnchors(spec.Anchors)
		}
		if len(spec.Segments) == 0 {
			return errors.New("bezier requires at least 1 segment or >= 2 editable anchors")
		}
		for i, seg := range spec.Segments {
			st := strings.ToUpper(strings.TrimSpace(seg.Type))
			if st != "Q" && st != "C" && st != "L" {
				return fmt.Errorf("bezier segment[%d] has unsupported type %q (expected Q, C, or L)", i, seg.Type)
			}
		}
		return nil
	case "path":
		d := strings.TrimSpace(spec.PathD)
		if d == "" {
			return errors.New("path primitive requires non-empty pathD")
		}
		if len(d) > MaxCustomPathBytes {
			return fmt.Errorf("pathD length %d exceeds limit %d", len(d), MaxCustomPathBytes)
		}
		if !reValidSVGPathD.MatchString(d) {
			return errors.New("pathD contains disallowed characters or commands (only M L H V C S Q T A Z and numbers permitted)")
		}
		return nil
	case "projected-polyhedron":
		pk := strings.ToLower(strings.TrimSpace(spec.ProjectionKind))
		if pk == "" {
			pk = "dodecahedron-2d"
		}
		switch pk {
		case "dodecahedron-2d", "icosahedron-2d", "cube-isometric-2d", "octahedron-2d":
			return nil
		default:
			return fmt.Errorf("unsupported projectionKind %q (expected dodecahedron-2d, icosahedron-2d, cube-isometric-2d, or octahedron-2d)", pk)
		}
	default:
		return fmt.Errorf("unsupported primitive kind %q", spec.Kind)
	}
}

// BuildRegularPolygonVertices returns N vertices centered at (0, 0) inscribed within width x height.
func BuildRegularPolygonVertices(sides int, width, height, rotOffsetDeg float64) []Point {
	if sides < MinPrimitiveSides {
		sides = 6
	}
	if sides > MaxPrimitiveSides {
		sides = MaxPrimitiveSides
	}
	rx := width / 2.0
	ry := height / 2.0
	pts := make([]Point, sides)
	baseRad := rotOffsetDeg * math.Pi / 180.0
	for i := 0; i < sides; i++ {
		ang := baseRad + (2.0*math.Pi*float64(i))/float64(sides)
		pts[i] = Point{
			X: rx * math.Cos(ang),
			Y: ry * math.Sin(ang),
		}
	}
	return pts
}

// BuildRegularPolygonPathD generates a closed SVG path string for an N-sided polygon centered at (cx, cy).
func BuildRegularPolygonPathD(sides int, cx, cy, width, height, rotOffsetDeg float64) string {
	verts := BuildRegularPolygonVertices(sides, width, height, rotOffsetDeg)
	var b strings.Builder
	for i, p := range verts {
		if i == 0 {
			b.WriteString(fmt.Sprintf("M %s %s", formatCoord(cx+p.X), formatCoord(cy+p.Y)))
		} else {
			b.WriteString(fmt.Sprintf(" L %s %s", formatCoord(cx+p.X), formatCoord(cy+p.Y)))
		}
	}
	b.WriteString(" Z")
	return b.String()
}

// BuildChamferedPanelVertices builds a chamfered / notched sci-fi panel centered at (0, 0).
func BuildChamferedPanelVertices(width, height, cTL, cTR, cBR, cBL, notchDepth, notchWidth float64) []Point {
	hw := width / 2.0
	hh := height / 2.0
	maxC := math.Min(hw, hh) * 0.48
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > maxC {
			return maxC
		}
		return v
	}
	cTL, cTR, cBR, cBL = clamp(cTL), clamp(cTR), clamp(cBR), clamp(cBL)

	var pts []Point
	pts = append(pts, Point{X: -hw + cTL, Y: -hh})
	if notchDepth > 0 && notchWidth > 0 {
		nw := math.Min(notchWidth, width*0.45) / 2.0
		nd := math.Min(notchDepth, hh*0.45)
		pts = append(pts,
			Point{X: -nw - nd*0.5, Y: -hh},
			Point{X: -nw, Y: -hh + nd},
			Point{X: nw, Y: -hh + nd},
			Point{X: nw + nd*0.5, Y: -hh},
		)
	}
	pts = append(pts, Point{X: hw - cTR, Y: -hh})
	if cTR > 0 {
		pts = append(pts, Point{X: hw, Y: -hh + cTR})
	}
	pts = append(pts, Point{X: hw, Y: hh - cBR})
	if cBR > 0 {
		pts = append(pts, Point{X: hw - cBR, Y: hh})
	}
	pts = append(pts, Point{X: -hw + cBL, Y: hh})
	if cBL > 0 {
		pts = append(pts, Point{X: -hw, Y: hh - cBL})
	}
	pts = append(pts, Point{X: -hw, Y: -hh + cTL})
	return pts
}

// DescribePrimitive computes deterministic SVG elements, bounding box, anchors, and text placement for any PrimitiveSpec.
func DescribePrimitive(spec PrimitiveSpec, width, height float64, rawText, rawSubtext string, fontSize float64) (ShapeGeometryDescription, error) {
	if err := ValidatePrimitiveSpec(spec); err != nil {
		return ShapeGeometryDescription{}, err
	}
	if width < 8 {
		width = 160
	}
	if height < 8 {
		height = 100
	}
	hw := width / 2.0
	hh := height / 2.0
	kind := strings.ToLower(strings.TrimSpace(spec.Kind))
	var elements []ShapeElement

	switch kind {
	case "rect":
		elements = []ShapeElement{{
			Type: "rect",
			Attributes: map[string]string{
				"x": formatCoord(-hw), "y": formatCoord(-hh),
				"width": formatCoord(width), "height": formatCoord(height),
			},
		}}

	case "rounded-rect":
		rx := spec.RX
		if rx <= 0 {
			rx = spec.CornerRadius
		}
		if rx <= 0 {
			rx = 12
		}
		ry := spec.RY
		if ry <= 0 {
			ry = rx
		}
		elements = []ShapeElement{{
			Type: "rect",
			Attributes: map[string]string{
				"x": formatCoord(-hw), "y": formatCoord(-hh),
				"width": formatCoord(width), "height": formatCoord(height),
				"rx": formatCoord(rx), "ry": formatCoord(ry),
			},
		}}

	case "circle":
		r := math.Min(hw, hh)
		elements = []ShapeElement{{
			Type: "circle",
			Attributes: map[string]string{
				"cx": "0", "cy": "0", "r": formatCoord(r),
			},
		}}

	case "ellipse":
		elements = []ShapeElement{{
			Type: "ellipse",
			Attributes: map[string]string{
				"cx": "0", "cy": "0", "rx": formatCoord(hw), "ry": formatCoord(hh),
			},
		}}

	case "line":
		x1, y1, x2, y2 := -hw, 0.0, hw, 0.0
		if len(spec.Points) >= 2 {
			x1, y1 = spec.Points[0].X, spec.Points[0].Y
			x2, y2 = spec.Points[1].X, spec.Points[1].Y
		}
		attrs := map[string]string{
			"x1": formatCoord(x1), "y1": formatCoord(y1),
			"x2": formatCoord(x2), "y2": formatCoord(y2),
			"fill": "none",
		}
		if spec.ArrowStart != "" && spec.ArrowStart != "none" {
			attrs["data-arrow-start"] = spec.ArrowStart
		}
		if spec.ArrowEnd != "" && spec.ArrowEnd != "none" {
			attrs["data-arrow-end"] = spec.ArrowEnd
		}
		elements = []ShapeElement{{Type: "line", Attributes: attrs}}

	case "polyline":
		attrs := map[string]string{"points": formatPointsAttr(spec.Points), "fill": "none"}
		if spec.ArrowStart != "" && spec.ArrowStart != "none" {
			attrs["data-arrow-start"] = spec.ArrowStart
		}
		if spec.ArrowEnd != "" && spec.ArrowEnd != "none" {
			attrs["data-arrow-end"] = spec.ArrowEnd
		}
		elemType := "polyline"
		if spec.Closed {
			elemType = "polygon"
			delete(attrs, "fill")
		}
		elements = []ShapeElement{{Type: elemType, Attributes: attrs}}

	case "regular-polygon":
		sides := spec.Sides
		if sides == 0 {
			sides = 6
		}
		rot := spec.RotationOffsetDeg
		if rot == 0 {
			rot = -90 // flat-side or pointed-top consistent default
		}
		verts := BuildRegularPolygonVertices(sides, width, height, rot)
		if spec.CornerRadius > 0 {
			elements = []ShapeElement{{
				Type:       "path",
				Attributes: map[string]string{"d": buildRoundedPolygonPath(verts, spec.CornerRadius)},
			}}
		} else {
			elements = []ShapeElement{{
				Type:       "polygon",
				Attributes: map[string]string{"points": formatPointsAttr(verts)},
			}}
		}

	case "irregular-polygon":
		elements = []ShapeElement{{
			Type:       "polygon",
			Attributes: map[string]string{"points": formatPointsAttr(spec.Points)},
		}}

	case "star":
		ptsCount := spec.Sides
		if ptsCount == 0 {
			ptsCount = 5
		}
		inner := spec.InnerRatio
		if inner <= 0 {
			inner = 0.45
		}
		rot := spec.RotationOffsetDeg
		if rot == 0 {
			rot = -90
		}
		verts := buildStarVertices(ptsCount, hw, hh, inner, rot)
		elements = []ShapeElement{{
			Type:       "polygon",
			Attributes: map[string]string{"points": formatPointsAttr(verts)},
		}}

	case "arc", "sector":
		startDeg := spec.StartAngleDeg
		endDeg := spec.EndAngleDeg
		if startDeg == 0 && endDeg == 0 {
			startDeg = -90
			endDeg = 180
		}
		closed := kind == "sector"
		d := buildArcOrSectorPath(hw, hh, startDeg, endDeg, closed)
		attrs := map[string]string{"d": d}
		if !closed {
			attrs["fill"] = "none"
		}
		elements = []ShapeElement{{Type: "path", Attributes: attrs}}

	case "ring", "annular-sector":
		inner := spec.InnerRatio
		if inner <= 0 {
			inner = 0.62
		}
		if kind == "ring" {
			d := buildFullRingPath(hw, hh, hw*inner, hh*inner)
			elements = []ShapeElement{{
				Type:       "path",
				Attributes: map[string]string{"d": d, "fill-rule": "evenodd"},
			}}
		} else {
			startDeg := spec.StartAngleDeg
			endDeg := spec.EndAngleDeg
			if startDeg == 0 && endDeg == 0 {
				startDeg = -90
				endDeg = 150
			}
			d := buildAnnularSectorPath(hw, hh, hw*inner, hh*inner, startDeg, endDeg)
			elements = []ShapeElement{{Type: "path", Attributes: map[string]string{"d": d}}}
		}

	case "chamfered-panel", "notched-panel":
		cTL, cTR, cBR, cBL := spec.ChamferTL, spec.ChamferTR, spec.ChamferBR, spec.ChamferBL
		if cTL == 0 && cTR == 0 && cBR == 0 && cBL == 0 {
			defC := math.Min(hw, hh) * 0.24
			cTL, cBR = defC, defC
			if kind == "chamfered-panel" {
				cTR, cBL = defC*0.5, defC*0.5
			}
		}
		nd, nw := spec.NotchDepth, spec.NotchWidth
		if kind == "notched-panel" && nd == 0 && nw == 0 {
			nd = math.Min(hh*0.18, 12)
			nw = math.Min(width*0.32, 72)
		}
		verts := BuildChamferedPanelVertices(width, height, cTL, cTR, cBR, cBL, nd, nw)
		elements = []ShapeElement{{
			Type:       "polygon",
			Attributes: map[string]string{"points": formatPointsAttr(verts)},
		}}

	case "bezier":
		var dStr string
		if len(spec.Anchors) >= 2 {
			dStr = CompileBezierAnchorsPathD(spec.Anchors, spec.Closed)
		} else {
			var b strings.Builder
			b.WriteString(fmt.Sprintf("M %s %s", formatCoord(spec.StartX), formatCoord(spec.StartY)))
			for _, seg := range spec.Segments {
				switch strings.ToUpper(strings.TrimSpace(seg.Type)) {
				case "Q":
					b.WriteString(fmt.Sprintf(" Q %s %s %s %s", formatCoord(seg.CX1), formatCoord(seg.CY1), formatCoord(seg.X), formatCoord(seg.Y)))
				case "C":
					b.WriteString(fmt.Sprintf(" C %s %s %s %s %s %s", formatCoord(seg.CX1), formatCoord(seg.CY1), formatCoord(seg.CX2), formatCoord(seg.CY2), formatCoord(seg.X), formatCoord(seg.Y)))
				default:
					b.WriteString(fmt.Sprintf(" L %s %s", formatCoord(seg.X), formatCoord(seg.Y)))
				}
			}
			if spec.Closed {
				b.WriteString(" Z")
			}
			dStr = b.String()
		}
		attrs := map[string]string{"d": dStr}
		if !spec.Closed {
			attrs["fill"] = "none"
		}
		elements = []ShapeElement{{Type: "path", Attributes: attrs}}

	case "path":
		attrs := map[string]string{"d": strings.TrimSpace(spec.PathD)}
		if spec.FillRule == "evenodd" || spec.FillRule == "nonzero" {
			attrs["fill-rule"] = spec.FillRule
		}
		elements = []ShapeElement{{Type: "path", Attributes: attrs}}

	case "projected-polyhedron":
		pk := strings.ToLower(strings.TrimSpace(spec.ProjectionKind))
		if pk == "" {
			pk = "dodecahedron-2d"
		}
		elements = buildProjectedPolyhedronElements(pk, hw, hh, spec.ViewYawDeg, spec.ViewPitchDeg)
	}

	bounds := ShapeBounds{MinX: -hw, MinY: -hh, MaxX: hw, MaxY: hh, Width: width, Height: height}
	if kind == "irregular-polygon" || kind == "polyline" {
		bounds = computePointsBounds(spec.Points, bounds)
	}
	anchors := ShapeAnchors{
		Top:    Point{X: (bounds.MinX + bounds.MaxX) / 2, Y: bounds.MinY},
		Bottom: Point{X: (bounds.MinX + bounds.MaxX) / 2, Y: bounds.MaxY},
		Left:   Point{X: bounds.MinX, Y: (bounds.MinY + bounds.MaxY) / 2},
		Right:  Point{X: bounds.MaxX, Y: (bounds.MinY + bounds.MaxY) / 2},
		Center: Point{X: (bounds.MinX + bounds.MaxX) / 2, Y: (bounds.MinY + bounds.MaxY) / 2},
	}

	return ShapeGeometryDescription{
		Shape:      "primitive:" + kind,
		Width:      bounds.Width,
		Height:     bounds.Height,
		HalfWidth:  bounds.Width / 2.0,
		HalfHeight: bounds.Height / 2.0,
		Bounds:     bounds,
		Anchors:    anchors,
		Elements:   elements,
		Text:       ComputeTextPlacement(rawText, rawSubtext, kind, bounds.Width, bounds.Height, fontSize),
	}, nil
}

// SamplePrimitivePolygon converts any closed PrimitiveSpec into a deterministic CCW 2D polygon ring
// centered at (0, 0) suitable for 2D Boolean composition.
func SamplePrimitivePolygon(spec PrimitiveSpec, width, height float64) ([]Point, error) {
	if err := ValidatePrimitiveSpec(spec); err != nil {
		return nil, err
	}
	if width < 8 {
		width = 160
	}
	if height < 8 {
		height = 100
	}
	hw, hh := width/2.0, height/2.0
	kind := strings.ToLower(strings.TrimSpace(spec.Kind))

	var pts []Point
	switch kind {
	case "rect", "rounded-rect":
		pts = []Point{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
	case "circle":
		r := math.Min(hw, hh)
		pts = BuildRegularPolygonVertices(32, r*2, r*2, -90)
	case "ellipse":
		pts = BuildRegularPolygonVertices(32, width, height, -90)
	case "regular-polygon":
		sides := spec.Sides
		if sides == 0 {
			sides = 6
		}
		rot := spec.RotationOffsetDeg
		if rot == 0 {
			rot = -90
		}
		pts = BuildRegularPolygonVertices(sides, width, height, rot)
	case "irregular-polygon":
		pts = append([]Point(nil), spec.Points...)
	case "star":
		sides := spec.Sides
		if sides == 0 {
			sides = 5
		}
		inner := spec.InnerRatio
		if inner <= 0 {
			inner = 0.45
		}
		rot := spec.RotationOffsetDeg
		if rot == 0 {
			rot = -90
		}
		pts = buildStarVertices(sides, hw, hh, inner, rot)
	case "chamfered-panel", "notched-panel":
		cTL, cTR, cBR, cBL := spec.ChamferTL, spec.ChamferTR, spec.ChamferBR, spec.ChamferBL
		if cTL == 0 && cTR == 0 && cBR == 0 && cBL == 0 {
			defC := math.Min(hw, hh) * 0.24
			cTL, cBR = defC, defC
			if kind == "chamfered-panel" {
				cTR, cBL = defC*0.5, defC*0.5
			}
		}
		pts = BuildChamferedPanelVertices(width, height, cTL, cTR, cBR, cBL, spec.NotchDepth, spec.NotchWidth)
	default:
		// Fallback bounding rectangle for open/path/projected forms
		pts = []Point{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
	}
	return ensureCCW(pts), nil
}

func formatPointsAttr(pts []Point) string {
	parts := make([]string, len(pts))
	for i, p := range pts {
		parts[i] = formatCoord(p.X) + "," + formatCoord(p.Y)
	}
	return strings.Join(parts, " ")
}

func buildStarVertices(numPoints int, rx, ry, innerRatio, rotOffsetDeg float64) []Point {
	total := numPoints * 2
	verts := make([]Point, total)
	baseRad := rotOffsetDeg * math.Pi / 180.0
	for i := 0; i < total; i++ {
		ang := baseRad + (math.Pi*float64(i))/float64(numPoints)
		rScale := 1.0
		if i%2 == 1 {
			rScale = innerRatio
		}
		verts[i] = Point{
			X: rx * rScale * math.Cos(ang),
			Y: ry * rScale * math.Sin(ang),
		}
	}
	return verts
}

func buildRoundedPolygonPath(verts []Point, radius float64) string {
	n := len(verts)
	if n < 3 {
		return ""
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		prev := verts[(i+n-1)%n]
		curr := verts[i]
		next := verts[(i+1)%n]
		v1x, v1y := prev.X-curr.X, prev.Y-curr.Y
		v2x, v2y := next.X-curr.X, next.Y-curr.Y
		l1 := math.Hypot(v1x, v1y)
		l2 := math.Hypot(v2x, v2y)
		r := math.Min(radius, math.Min(l1, l2)*0.45)
		p1 := Point{X: curr.X + (v1x/l1)*r, Y: curr.Y + (v1y/l1)*r}
		p2 := Point{X: curr.X + (v2x/l2)*r, Y: curr.Y + (v2y/l2)*r}
		if i == 0 {
			b.WriteString(fmt.Sprintf("M %s %s", formatCoord(p1.X), formatCoord(p1.Y)))
		} else {
			b.WriteString(fmt.Sprintf(" L %s %s", formatCoord(p1.X), formatCoord(p1.Y)))
		}
		b.WriteString(fmt.Sprintf(" Q %s %s %s %s", formatCoord(curr.X), formatCoord(curr.Y), formatCoord(p2.X), formatCoord(p2.Y)))
	}
	b.WriteString(" Z")
	return b.String()
}

func buildArcOrSectorPath(rx, ry, startDeg, endDeg float64, closed bool) string {
	sweep := endDeg - startDeg
	if math.Abs(sweep) >= 359.9 {
		sweep = 359.5
	}
	sRad := startDeg * math.Pi / 180.0
	eRad := (startDeg + sweep) * math.Pi / 180.0
	sx, sy := rx*math.Cos(sRad), ry*math.Sin(sRad)
	ex, ey := rx*math.Cos(eRad), ry*math.Sin(eRad)
	largeArc := 0
	if math.Abs(sweep) > 180 {
		largeArc = 1
	}
	sweepFlag := 1
	if sweep < 0 {
		sweepFlag = 0
	}
	if closed {
		return fmt.Sprintf("M 0 0 L %s %s A %s %s 0 %d %d %s %s Z",
			formatCoord(sx), formatCoord(sy), formatCoord(rx), formatCoord(ry), largeArc, sweepFlag, formatCoord(ex), formatCoord(ey))
	}
	return fmt.Sprintf("M %s %s A %s %s 0 %d %d %s %s",
		formatCoord(sx), formatCoord(sy), formatCoord(rx), formatCoord(ry), largeArc, sweepFlag, formatCoord(ex), formatCoord(ey))
}

func buildFullRingPath(rx, ry, irx, iry float64) string {
	return fmt.Sprintf("M %s 0 A %s %s 0 1 0 %s 0 A %s %s 0 1 0 %s 0 Z M %s 0 A %s %s 0 1 1 %s 0 A %s %s 0 1 1 %s 0 Z",
		formatCoord(rx), formatCoord(rx), formatCoord(ry), formatCoord(-rx), formatCoord(rx), formatCoord(ry), formatCoord(rx),
		formatCoord(irx), formatCoord(irx), formatCoord(iry), formatCoord(-irx), formatCoord(irx), formatCoord(iry), formatCoord(irx))
}

func buildAnnularSectorPath(rx, ry, irx, iry, startDeg, endDeg float64) string {
	sweep := endDeg - startDeg
	if math.Abs(sweep) >= 359.9 {
		return buildFullRingPath(rx, ry, irx, iry)
	}
	sRad := startDeg * math.Pi / 180.0
	eRad := (startDeg + sweep) * math.Pi / 180.0
	ox1, oy1 := rx*math.Cos(sRad), ry*math.Sin(sRad)
	ox2, oy2 := rx*math.Cos(eRad), ry*math.Sin(eRad)
	ix2, iy2 := irx*math.Cos(eRad), iry*math.Sin(eRad)
	ix1, iy1 := irx*math.Cos(sRad), iry*math.Sin(sRad)
	largeArc := 0
	if math.Abs(sweep) > 180 {
		largeArc = 1
	}
	sweepOuter, sweepInner := 1, 0
	if sweep < 0 {
		sweepOuter, sweepInner = 0, 1
	}
	return fmt.Sprintf("M %s %s A %s %s 0 %d %d %s %s L %s %s A %s %s 0 %d %d %s %s Z",
		formatCoord(ox1), formatCoord(oy1), formatCoord(rx), formatCoord(ry), largeArc, sweepOuter, formatCoord(ox2), formatCoord(oy2),
		formatCoord(ix2), formatCoord(iy2), formatCoord(irx), formatCoord(iry), largeArc, sweepInner, formatCoord(ix1), formatCoord(iy1))
}

// buildProjectedPolyhedronElements emits explicit 2D orthographic projections of 3D-inspired polyhedra.
// Clearly labelled as 2D SVG polygon faces (not a true 3D modelling engine).
func buildProjectedPolyhedronElements(kind string, rx, ry, yawDeg, pitchDeg float64) []ShapeElement {
	if yawDeg == 0 && pitchDeg == 0 {
		yawDeg, pitchDeg = 28, 22
	}
	type vec3 struct{ x, y, z float64 }
	rotate := func(v vec3) vec3 {
		yr := yawDeg * math.Pi / 180.0
		pr := pitchDeg * math.Pi / 180.0
		x1 := v.x*math.Cos(yr) + v.z*math.Sin(yr)
		z1 := -v.x*math.Sin(yr) + v.z*math.Cos(yr)
		y2 := v.y*math.Cos(pr) - z1*math.Sin(pr)
		z2 := v.y*math.Sin(pr) + z1*math.Cos(pr)
		return vec3{x1, y2, z2}
	}

	var verts []vec3
	var faces [][]int
	switch kind {
	case "cube-isometric-2d":
		s := 0.58
		verts = []vec3{{-s, -s, -s}, {s, -s, -s}, {s, s, -s}, {-s, s, -s}, {-s, -s, s}, {s, -s, s}, {s, s, s}, {-s, s, s}}
		faces = [][]int{{0, 1, 2, 3}, {4, 5, 6, 7}, {0, 1, 5, 4}, {2, 3, 7, 6}, {1, 2, 6, 5}, {0, 3, 7, 4}}
	case "octahedron-2d":
		verts = []vec3{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
		faces = [][]int{{0, 2, 4}, {2, 1, 4}, {1, 3, 4}, {3, 0, 4}, {2, 0, 5}, {1, 2, 5}, {3, 1, 5}, {0, 3, 5}}
	case "icosahedron-2d":
		phi := (1 + math.Sqrt(5)) / 2
		n := math.Hypot(1, phi)
		a, b := 1/n, phi/n
		verts = []vec3{
			{-a, b, 0}, {a, b, 0}, {-a, -b, 0}, {a, -b, 0},
			{0, -a, b}, {0, a, b}, {0, -a, -b}, {0, a, -b},
			{b, 0, -a}, {b, 0, a}, {-b, 0, -a}, {-b, 0, a},
		}
		faces = [][]int{
			{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
			{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
			{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		}
	default: // dodecahedron-2d: clean 2D projected front/outer pentagon faces
		outer := BuildRegularPolygonVertices(10, rx*2, ry*2, -90)
		inner := BuildRegularPolygonVertices(5, rx*1.12, ry*1.12, -90)
		elems := []ShapeElement{
			{Type: "polygon", Attributes: map[string]string{"points": formatPointsAttr(outer), "data-projection": "dodecahedron-2d-silhouette"}},
			{Type: "polygon", Attributes: map[string]string{"points": formatPointsAttr(inner), "fill": "none", "data-projection": "dodecahedron-2d-front-face"}},
		}
		for i := 0; i < 5; i++ {
			pIn := inner[i]
			pOut := outer[(i*2)%10]
			elems = append(elems, ShapeElement{
				Type: "line",
				Attributes: map[string]string{
					"x1": formatCoord(pIn.X), "y1": formatCoord(pIn.Y),
					"x2": formatCoord(pOut.X), "y2": formatCoord(pOut.Y),
					"fill": "none", "data-projection": "dodecahedron-2d-ridge",
				},
			})
		}
		return elems
	}

	rotVerts := make([]vec3, len(verts))
	for i, v := range verts {
		rotVerts[i] = rotate(v)
	}
	var elems []ShapeElement
	for fi, f := range faces {
		pts := make([]Point, len(f))
		zSum := 0.0
		for j, idx := range f {
			rv := rotVerts[idx]
			pts[j] = Point{X: rv.x * rx * 0.92, Y: rv.y * ry * 0.92}
			zSum += rv.z
		}
		if zSum/float64(len(f)) >= -0.25 {
			elems = append(elems, ShapeElement{
				Type: "polygon",
				Attributes: map[string]string{
					"points":          formatPointsAttr(pts),
					"data-projection": fmt.Sprintf("%s-face-%d", kind, fi),
				},
			})
		}
	}
	if len(elems) == 0 {
		elems = append(elems, ShapeElement{Type: "polygon", Attributes: map[string]string{"points": formatPointsAttr(BuildRegularPolygonVertices(6, rx*2, ry*2, -90))}})
	}
	return elems
}

func computePointsBounds(pts []Point, fallback ShapeBounds) ShapeBounds {
	if len(pts) == 0 {
		return fallback
	}
	minX, maxX := pts[0].X, pts[0].X
	minY, maxY := pts[0].Y, pts[0].Y
	for _, p := range pts[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	w := math.Max(1, maxX-minX)
	h := math.Max(1, maxY-minY)
	return ShapeBounds{MinX: minX, MinY: minY, MaxX: maxX, MaxY: maxY, Width: w, Height: h}
}

// ParsePathBounds estimates an axis-aligned bounding box from numeric coordinates in a validated SVG path string.
func ParsePathBounds(d string) (ShapeBounds, bool) {
	nums := rePathNum.FindAllString(d, -1)
	if len(nums) < 2 {
		return ShapeBounds{}, false
	}
	var pts []Point
	for i := 0; i+1 < len(nums); i += 2 {
		x, err1 := strconv.ParseFloat(nums[i], 64)
		y, err2 := strconv.ParseFloat(nums[i+1], 64)
		if err1 == nil && err2 == nil {
			pts = append(pts, Point{X: x, Y: y})
		}
	}
	if len(pts) == 0 {
		return ShapeBounds{}, false
	}
	return computePointsBounds(pts, ShapeBounds{}), true
}
