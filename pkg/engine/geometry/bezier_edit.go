package geometry

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ValidateBezierAnchors checks editable Bézier anchors for finite coordinates and safety ceilings.
func ValidateBezierAnchors(anchors []BezierAnchor) error {
	if len(anchors) < 2 {
		return errors.New("bezier path requires at least 2 anchors")
	}
	if len(anchors) > MaxPrimitivePoints {
		return fmt.Errorf("bezier anchors count %d exceeds limit %d", len(anchors), MaxPrimitivePoints)
	}
	for i, a := range anchors {
		vals := []float64{a.X, a.Y, a.InX, a.InY, a.OutX, a.OutY}
		for _, v := range vals {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 100000 {
				return fmt.Errorf("bezier anchor[%d] contains non-finite or out-of-range coordinate %v", i, v)
			}
		}
	}
	return nil
}

// CompileBezierAnchorsPathD deterministically compiles editable cubic Bézier anchors into an SVG path `d` string.
func CompileBezierAnchorsPathD(anchors []BezierAnchor, closed bool) string {
	if len(anchors) < 2 {
		return ""
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("M %s %s", formatCoord(anchors[0].X), formatCoord(anchors[0].Y)))
	for i := 1; i < len(anchors); i++ {
		prev := anchors[i-1]
		curr := anchors[i]
		b.WriteString(fmt.Sprintf(" C %s %s %s %s %s %s",
			formatCoord(prev.OutX), formatCoord(prev.OutY),
			formatCoord(curr.InX), formatCoord(curr.InY),
			formatCoord(curr.X), formatCoord(curr.Y)))
	}
	if closed {
		last := anchors[len(anchors)-1]
		first := anchors[0]
		b.WriteString(fmt.Sprintf(" C %s %s %s %s %s %s Z",
			formatCoord(last.OutX), formatCoord(last.OutY),
			formatCoord(first.InX), formatCoord(first.InY),
			formatCoord(first.X), formatCoord(first.Y)))
	}
	return b.String()
}

// ConvertSegmentsToAnchors promotes legacy StartX/StartY + Segments into editable BezierAnchor points.
func ConvertSegmentsToAnchors(spec PrimitiveSpec) []BezierAnchor {
	if len(spec.Anchors) >= 2 {
		out := make([]BezierAnchor, len(spec.Anchors))
		copy(out, spec.Anchors)
		return out
	}
	anchors := []BezierAnchor{{
		X: spec.StartX, Y: spec.StartY,
		InX: spec.StartX, InY: spec.StartY,
		OutX: spec.StartX, OutY: spec.StartY,
	}}
	for _, seg := range spec.Segments {
		prev := &anchors[len(anchors)-1]
		st := strings.ToUpper(strings.TrimSpace(seg.Type))
		switch st {
		case "C":
			prev.OutX, prev.OutY = seg.CX1, seg.CY1
			anchors = append(anchors, BezierAnchor{
				X: seg.X, Y: seg.Y,
				InX: seg.CX2, InY: seg.CY2,
				OutX: seg.X, OutY: seg.Y,
			})
		case "Q":
			// Degree-elevate quadratic Q(P0, Q1, P2) to cubic C(P0, C1, C2, P2)
			c1x := prev.X + (2.0/3.0)*(seg.CX1-prev.X)
			c1y := prev.Y + (2.0/3.0)*(seg.CY1-prev.Y)
			c2x := seg.X + (2.0/3.0)*(seg.CX1-seg.X)
			c2y := seg.Y + (2.0/3.0)*(seg.CY1-seg.Y)
			prev.OutX, prev.OutY = c1x, c1y
			anchors = append(anchors, BezierAnchor{
				X: seg.X, Y: seg.Y,
				InX: c2x, InY: c2y,
				OutX: seg.X, OutY: seg.Y,
			})
		default:
			prev.OutX, prev.OutY = prev.X, prev.Y
			anchors = append(anchors, BezierAnchor{
				X: seg.X, Y: seg.Y,
				InX: seg.X, InY: seg.Y,
				OutX: seg.X, OutY: seg.Y,
			})
		}
	}
	return anchors
}

// MirrorSmoothAnchor enforces tangent symmetry when Smooth is enabled on an anchor.
func MirrorSmoothAnchor(a BezierAnchor) BezierAnchor {
	if !a.Smooth {
		return a
	}
	dx := a.OutX - a.X
	dy := a.OutY - a.Y
	a.InX = a.X - dx
	a.InY = a.Y - dy
	return a
}

// AddBezierAnchor inserts a validated anchor at index idx (or appends if idx < 0 or >= len).
func AddBezierAnchor(spec *PrimitiveSpec, idx int, anchor BezierAnchor) error {
	if spec == nil {
		return errors.New("primitive spec is nil")
	}
	anchors := ConvertSegmentsToAnchors(*spec)
	if len(anchors)+1 > MaxPrimitivePoints {
		return fmt.Errorf("bezier anchors count exceeds limit %d", MaxPrimitivePoints)
	}
	anchor = MirrorSmoothAnchor(anchor)
	if idx < 0 || idx >= len(anchors) {
		anchors = append(anchors, anchor)
	} else {
		anchors = append(anchors, BezierAnchor{})
		copy(anchors[idx+1:], anchors[idx:])
		anchors[idx] = anchor
	}
	if err := ValidateBezierAnchors(anchors); err != nil {
		return err
	}
	spec.Kind = "bezier"
	spec.Anchors = anchors
	spec.Segments = nil
	spec.PathD = CompileBezierAnchorsPathD(anchors, spec.Closed)
	return nil
}

// UpdateBezierAnchor edits an existing Bézier anchor and its control handles in place.
func UpdateBezierAnchor(spec *PrimitiveSpec, idx int, anchor BezierAnchor) error {
	if spec == nil {
		return errors.New("primitive spec is nil")
	}
	anchors := ConvertSegmentsToAnchors(*spec)
	if idx < 0 || idx >= len(anchors) {
		return fmt.Errorf("bezier anchor index %d out of range [0, %d)", idx, len(anchors))
	}
	anchors[idx] = MirrorSmoothAnchor(anchor)
	if err := ValidateBezierAnchors(anchors); err != nil {
		return err
	}
	spec.Kind = "bezier"
	spec.Anchors = anchors
	spec.Segments = nil
	spec.PathD = CompileBezierAnchorsPathD(anchors, spec.Closed)
	return nil
}

// RemoveBezierAnchor deletes an anchor while keeping at least 2 valid anchors.
func RemoveBezierAnchor(spec *PrimitiveSpec, idx int) error {
	if spec == nil {
		return errors.New("primitive spec is nil")
	}
	anchors := ConvertSegmentsToAnchors(*spec)
	if len(anchors) <= 2 {
		return errors.New("cannot remove anchor: bezier path requires at least 2 anchors")
	}
	if idx < 0 || idx >= len(anchors) {
		return fmt.Errorf("bezier anchor index %d out of range [0, %d)", idx, len(anchors))
	}
	anchors = append(anchors[:idx], anchors[idx+1:]...)
	spec.Kind = "bezier"
	spec.Anchors = anchors
	spec.Segments = nil
	spec.PathD = CompileBezierAnchorsPathD(anchors, spec.Closed)
	return nil
}

// ToggleBezierClosed toggles whether an editable Bézier path is closed and recompiles PathD.
func ToggleBezierClosed(spec *PrimitiveSpec, closed bool) error {
	if spec == nil {
		return errors.New("primitive spec is nil")
	}
	anchors := ConvertSegmentsToAnchors(*spec)
	if err := ValidateBezierAnchors(anchors); err != nil {
		return err
	}
	spec.Kind = "bezier"
	spec.Anchors = anchors
	spec.Segments = nil
	spec.Closed = closed
	spec.PathD = CompileBezierAnchorsPathD(anchors, closed)
	return nil
}
