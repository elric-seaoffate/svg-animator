package scene

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

// MoveNodes translates multiple specified nodes by deltaX and deltaY (in percentage of canvas).
// Updates connected flows in a single transaction and bumps scene revision once.
func (s *Scene) MoveNodes(nodeIDs []StringID, deltaX float64, deltaY float64) ([]Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(nodeIDs) == 0 {
		return nil, errors.New("no nodes specified to move")
	}

	for _, id := range nodeIDs {
		if s.getEffectiveLockedLocked(SelectionNode, id) {
			return nil, fmt.Errorf("cannot move locked node: %s", id)
		}
	}

	updated := make([]Node, 0, len(nodeIDs))
	seen := make(map[StringID]bool, len(nodeIDs))

	for _, id := range nodeIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		n, exists := s.nodes[id]
		if !exists {
			continue
		}

		n.X += deltaX
		n.Y += deltaY
		// Keep coordinates bounded to a reasonable range
		n.X = math.Max(-50.0, math.Min(150.0, n.X))
		n.Y = math.Max(-50.0, math.Min(150.0, n.Y))
		n.X = math.Round(n.X*1000.0) / 1000.0
		n.Y = math.Round(n.Y*1000.0) / 1000.0

		s.nodes[id] = n
		s.recalculateNodeConnectionsLocked(id)
		updated = append(updated, n)
	}

	if len(updated) == 0 {
		return nil, errors.New("none of the specified nodes exist")
	}

	s.revision++
	return updated, nil
}

// AlignNodes aligns multiple nodes to their collective bounding box.
// Supported modes:
//   - "align-left" / "left"
//   - "align-hcenter" / "hcenter"
//   - "align-right" / "right"
//   - "align-top" / "top"
//   - "align-vcenter" / "vcenter"
//   - "align-bottom" / "bottom"
func (s *Scene) AlignNodes(nodeIDs []StringID, mode string, canvasW float64, canvasH float64) ([]Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if canvasW <= 0 {
		canvasW = 1280.0
	}
	if canvasH <= 0 {
		canvasH = 720.0
	}

	// Validate eligible nodes
	seen := make(map[StringID]bool, len(nodeIDs))
	validNodes := make([]Node, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if n, exists := s.nodes[id]; exists {
			validNodes = append(validNodes, n)
		}
	}

	if len(validNodes) < 2 {
		return nil, errors.New("at least 2 nodes required for alignment")
	}

	for _, n := range validNodes {
		if s.getEffectiveLockedLocked(SelectionNode, n.ID) {
			return nil, fmt.Errorf("cannot align locked node: %s", n.ID)
		}
	}

	// Compute collective bounds in pixels
	var minLeft, maxRight, minTop, maxBottom float64
	for i, n := range validNodes {
		eff := s.GetNodeEffectiveProps(n)
		cx := (n.X / 100.0) * canvasW
		cy := (n.Y / 100.0) * canvasH
		w := eff.Width
		h := eff.Height
		l := cx - w/2.0
		r := cx + w/2.0
		t := cy - h/2.0
		b := cy + h/2.0

		if i == 0 {
			minLeft, maxRight = l, r
			minTop, maxBottom = t, b
		} else {
			if l < minLeft {
				minLeft = l
			}
			if r > maxRight {
				maxRight = r
			}
			if t < minTop {
				minTop = t
			}
			if b > maxBottom {
				maxBottom = b
			}
		}
	}

	midX := (minLeft + maxRight) / 2.0
	midY := (minTop + maxBottom) / 2.0

	normMode := strings.ToLower(strings.TrimSpace(mode))
	updated := make([]Node, 0, len(validNodes))

	for _, n := range validNodes {
		eff := s.GetNodeEffectiveProps(n)
		cx := (n.X / 100.0) * canvasW
		cy := (n.Y / 100.0) * canvasH
		w := eff.Width
		h := eff.Height

		switch normMode {
		case "align-left", "left":
			cx = minLeft + w/2.0
		case "align-hcenter", "hcenter", "center-h":
			cx = midX
		case "align-right", "right":
			cx = maxRight - w/2.0
		case "align-top", "top":
			cy = minTop + h/2.0
		case "align-vcenter", "vcenter", "center-v":
			cy = midY
		case "align-bottom", "bottom":
			cy = maxBottom - h/2.0
		default:
			return nil, errors.New("unsupported alignment mode: " + mode)
		}

		n.X = math.Round(((cx/canvasW)*100.0)*1000.0) / 1000.0
		n.Y = math.Round(((cy/canvasH)*100.0)*1000.0) / 1000.0

		s.nodes[n.ID] = n
		s.recalculateNodeConnectionsLocked(n.ID)
		updated = append(updated, n)
	}

	s.revision++
	return updated, nil
}

// DistributeNodes arranges multiple nodes with equal spacing between outer boundary objects.
// Supported modes:
//   - "distribute-horizontal" / "horizontal" / "distribute-h"
//   - "distribute-vertical" / "vertical" / "distribute-v"
func (s *Scene) DistributeNodes(nodeIDs []StringID, mode string, canvasW float64, canvasH float64) ([]Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if canvasW <= 0 {
		canvasW = 1280.0
	}
	if canvasH <= 0 {
		canvasH = 720.0
	}

	seen := make(map[StringID]bool, len(nodeIDs))
	validNodes := make([]Node, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if n, exists := s.nodes[id]; exists {
			validNodes = append(validNodes, n)
		}
	}

	if len(validNodes) < 3 {
		return nil, errors.New("at least 3 nodes required for distribution")
	}

	for _, n := range validNodes {
		if s.getEffectiveLockedLocked(SelectionNode, n.ID) {
			return nil, fmt.Errorf("cannot distribute locked node: %s", n.ID)
		}
	}

	normMode := strings.ToLower(strings.TrimSpace(mode))

	switch normMode {
	case "distribute-horizontal", "horizontal", "distribute-h":
		// Sort nodes by X center ascending (stable tie-breaker by ID)
		sort.SliceStable(validNodes, func(i, j int) bool {
			if math.Abs(validNodes[i].X-validNodes[j].X) > 0.001 {
				return validNodes[i].X < validNodes[j].X
			}
			return validNodes[i].ID < validNodes[j].ID
		})

		nFirst := validNodes[0]
		nLast := validNodes[len(validNodes)-1]
		effFirst := s.GetNodeEffectiveProps(nFirst)
		effLast := s.GetNodeEffectiveProps(nLast)

		leftBoundary := (nFirst.X/100.0)*canvasW - effFirst.Width/2.0
		rightBoundary := (nLast.X/100.0)*canvasW + effLast.Width/2.0
		totalSpan := rightBoundary - leftBoundary

		var totalWidth float64
		for _, n := range validNodes {
			eff := s.GetNodeEffectiveProps(n)
			totalWidth += eff.Width
		}

		totalGap := totalSpan - totalWidth
		gap := totalGap / float64(len(validNodes)-1)

		updated := make([]Node, 0, len(validNodes))
		currLeft := leftBoundary

		for i, n := range validNodes {
			eff := s.GetNodeEffectiveProps(n)
			w := eff.Width
			cx := currLeft + w/2.0
			currLeft += w + gap

			if i == 0 || i == len(validNodes)-1 {
				// Anchor nodes retain their exact bounds
				updated = append(updated, n)
				continue
			}

			n.X = math.Round(((cx/canvasW)*100.0)*1000.0) / 1000.0
			s.nodes[n.ID] = n
			s.recalculateNodeConnectionsLocked(n.ID)
			updated = append(updated, n)
		}

		s.revision++
		return updated, nil

	case "distribute-vertical", "vertical", "distribute-v":
		// Sort nodes by Y center ascending (stable tie-breaker by ID)
		sort.SliceStable(validNodes, func(i, j int) bool {
			if math.Abs(validNodes[i].Y-validNodes[j].Y) > 0.001 {
				return validNodes[i].Y < validNodes[j].Y
			}
			return validNodes[i].ID < validNodes[j].ID
		})

		nFirst := validNodes[0]
		nLast := validNodes[len(validNodes)-1]
		effFirst := s.GetNodeEffectiveProps(nFirst)
		effLast := s.GetNodeEffectiveProps(nLast)

		topBoundary := (nFirst.Y/100.0)*canvasH - effFirst.Height/2.0
		bottomBoundary := (nLast.Y/100.0)*canvasH + effLast.Height/2.0
		totalSpan := bottomBoundary - topBoundary

		var totalHeight float64
		for _, n := range validNodes {
			eff := s.GetNodeEffectiveProps(n)
			totalHeight += eff.Height
		}

		totalGap := totalSpan - totalHeight
		gap := totalGap / float64(len(validNodes)-1)

		updated := make([]Node, 0, len(validNodes))
		currTop := topBoundary

		for i, n := range validNodes {
			eff := s.GetNodeEffectiveProps(n)
			h := eff.Height
			cy := currTop + h/2.0
			currTop += h + gap

			if i == 0 || i == len(validNodes)-1 {
				// Anchor nodes retain their exact bounds
				updated = append(updated, n)
				continue
			}

			n.Y = math.Round(((cy/canvasH)*100.0)*1000.0) / 1000.0
			s.nodes[n.ID] = n
			s.recalculateNodeConnectionsLocked(n.ID)
			updated = append(updated, n)
		}

		s.revision++
		return updated, nil

	default:
		return nil, errors.New("unsupported distribution mode: " + mode)
	}
}

// itemPixelBounds represents an object's axis-aligned bounding box in canvas pixels.
type itemPixelBounds struct {
	item   SelectionItem
	left   float64
	top    float64
	right  float64
	bottom float64
}

func (b itemPixelBounds) width() float64  { return b.right - b.left }
func (b itemPixelBounds) height() float64 { return b.bottom - b.top }
func (b itemPixelBounds) cx() float64     { return (b.left + b.right) / 2.0 }
func (b itemPixelBounds) cy() float64     { return (b.top + b.bottom) / 2.0 }

func (s *Scene) getItemPixelBoundsLocked(item SelectionItem, canvasW, canvasH float64) (itemPixelBounds, bool) {
	if canvasW <= 0 {
		canvasW = float64(s.canvas.Width)
		if canvasW <= 0 {
			canvasW = 1280.0
		}
	}
	if canvasH <= 0 {
		canvasH = float64(s.canvas.Height)
		if canvasH <= 0 {
			canvasH = 720.0
		}
	}

	switch item.Type {
	case SelectionNode:
		n, exists := s.nodes[item.ID]
		if !exists {
			return itemPixelBounds{}, false
		}
		eff := s.GetNodeEffectiveProps(n)
		cx := (n.X / 100.0) * canvasW
		cy := (n.Y / 100.0) * canvasH
		hw := eff.Width / 2.0
		hh := eff.Height / 2.0
		return itemPixelBounds{item: item, left: cx - hw, top: cy - hh, right: cx + hw, bottom: cy + hh}, true

	case SelectionImage:
		img, exists := s.images[item.ID]
		if !exists {
			return itemPixelBounds{}, false
		}
		cx := (img.X / 100.0) * canvasW
		cy := (img.Y / 100.0) * canvasH
		hw := img.Width / 2.0
		hh := img.Height / 2.0
		return itemPixelBounds{item: item, left: cx - hw, top: cy - hh, right: cx + hw, bottom: cy + hh}, true

	case SelectionGlow:
		g, exists := s.glows[item.ID]
		if !exists {
			return itemPixelBounds{}, false
		}
		cx := (g.X / 100.0) * canvasW
		cy := (g.Y / 100.0) * canvasH
		hw := math.Max(16.0, g.Size)
		hh := hw
		if g.Shape == "custom" && g.CustomW > 0 && g.CustomH > 0 {
			scale := g.Scale
			if scale <= 0 {
				scale = 1.0
			}
			hw = (g.CustomW * scale) / 2.0
			hh = (g.CustomH * scale) / 2.0
		}
		return itemPixelBounds{item: item, left: cx - hw, top: cy - hh, right: cx + hw, bottom: cy + hh}, true

	case SelectionRipple:
		r, exists := s.ripples[item.ID]
		if !exists {
			return itemPixelBounds{}, false
		}
		cx := (r.X / 100.0) * canvasW
		cy := (r.Y / 100.0) * canvasH
		hitR := math.Max(20.0, r.OuterR)
		return itemPixelBounds{item: item, left: cx - hitR, top: cy - hitR, right: cx + hitR, bottom: cy + hitR}, true

	case SelectionFlow:
		f, exists := s.flows[item.ID]
		if !exists || len(f.Nodes) == 0 {
			return itemPixelBounds{}, false
		}
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, p := range f.Nodes {
			px := (p.X / 100.0) * canvasW
			py := (p.Y / 100.0) * canvasH
			if px < minX {
				minX = px
			}
			if px > maxX {
				maxX = px
			}
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
		return itemPixelBounds{item: item, left: minX, top: minY, right: maxX, bottom: maxY}, true

	case SelectionLite:
		le, exists := s.liteEffects[item.ID]
		if !exists {
			return itemPixelBounds{}, false
		}
		MigrateLegacyLiteEffect(&le)
		if le.Kind == "flow-lite" && len(le.Points) >= 2 {
			bounds, _ := geometry.ComputeFlowLiteBounds(le.Points, le.Bends, le.Curvature, canvasW, canvasH)
			return itemPixelBounds{item: item, left: bounds.MinX, top: bounds.MinY, right: bounds.MaxX, bottom: bounds.MaxY}, true
		}
		w := le.Width
		h := le.Height
		if w <= 0 {
			w = 56
		}
		if h <= 0 {
			h = 56
		}
		if le.Kind == "radar-lite" {
			rx := le.Width / 2.0
			ry := le.Height / 2.0
			if rx <= 0 {
				rx = 36
			}
			if ry <= 0 {
				ry = rx
			}
			return itemPixelBounds{item: item, left: le.X - rx, top: le.Y - ry, right: le.X + rx, bottom: le.Y + ry}, true
		}
		return itemPixelBounds{item: item, left: le.X - w/2.0, top: le.Y - h/2.0, right: le.X + w/2.0, bottom: le.Y + h/2.0}, true

	case SelectionGroup:
		grp, exists := s.groups[item.ID]
		if !exists || len(grp.Members) == 0 {
			return itemPixelBounds{}, false
		}
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		found := false
		for _, m := range grp.Members {
			if mb, ok := s.getItemPixelBoundsLocked(SelectionItem{Type: m.Type, ID: m.ID}, canvasW, canvasH); ok {
				found = true
				if mb.left < minX {
					minX = mb.left
				}
				if mb.top < minY {
					minY = mb.top
				}
				if mb.right > maxX {
					maxX = mb.right
				}
				if mb.bottom > maxY {
					maxY = mb.bottom
				}
			}
		}
		if !found {
			return itemPixelBounds{}, false
		}
		return itemPixelBounds{item: item, left: minX, top: minY, right: maxX, bottom: maxY}, true
	}

	return itemPixelBounds{}, false
}

func (s *Scene) isItemLockedForTransformLocked(item SelectionItem) bool {
	if item.Type == SelectionGroup {
		grp, exists := s.groups[item.ID]
		if !exists {
			return false
		}
		if grp.IsLocked() {
			return true
		}
		for _, m := range grp.Members {
			if s.getEffectiveLockedLocked(m.Type, m.ID) {
				return true
			}
		}
		return false
	}
	return s.getEffectiveLockedLocked(item.Type, item.ID)
}

func (s *Scene) translateItemPixelsLocked(item SelectionItem, dxPx, dyPx, canvasW, canvasH float64, movedNodes map[StringID]bool) bool {
	if math.Abs(dxPx) < 1e-9 && math.Abs(dyPx) < 1e-9 {
		return true
	}
	dxPct := (dxPx / canvasW) * 100.0
	dyPct := (dyPx / canvasH) * 100.0

	switch item.Type {
	case SelectionNode:
		n, exists := s.nodes[item.ID]
		if !exists {
			return false
		}
		n.X = math.Round(math.Max(-50.0, math.Min(150.0, n.X+dxPct))*1000.0) / 1000.0
		n.Y = math.Round(math.Max(-50.0, math.Min(150.0, n.Y+dyPct))*1000.0) / 1000.0
		s.nodes[item.ID] = n
		movedNodes[item.ID] = true
		return true

	case SelectionImage:
		img, exists := s.images[item.ID]
		if !exists {
			return false
		}
		img.X = math.Round(math.Max(-50.0, math.Min(150.0, img.X+dxPct))*1000.0) / 1000.0
		img.Y = math.Round(math.Max(-50.0, math.Min(150.0, img.Y+dyPct))*1000.0) / 1000.0
		s.images[item.ID] = img
		return true

	case SelectionGlow:
		g, exists := s.glows[item.ID]
		if !exists {
			return false
		}
		g.X = math.Round(math.Max(-50.0, math.Min(150.0, g.X+dxPct))*1000.0) / 1000.0
		g.Y = math.Round(math.Max(-50.0, math.Min(150.0, g.Y+dyPct))*1000.0) / 1000.0
		s.glows[item.ID] = g
		return true

	case SelectionRipple:
		r, exists := s.ripples[item.ID]
		if !exists {
			return false
		}
		r.X = math.Round(math.Max(-50.0, math.Min(150.0, r.X+dxPct))*1000.0) / 1000.0
		r.Y = math.Round(math.Max(-50.0, math.Min(150.0, r.Y+dyPct))*1000.0) / 1000.0
		s.ripples[item.ID] = r
		return true

	case SelectionFlow:
		f, exists := s.flows[item.ID]
		if !exists {
			return false
		}
		for i := range f.Nodes {
			f.Nodes[i].X = math.Round((f.Nodes[i].X+dxPct)*1000.0) / 1000.0
			f.Nodes[i].Y = math.Round((f.Nodes[i].Y+dyPct)*1000.0) / 1000.0
		}
		s.flows[item.ID] = f
		return true

	case SelectionLite:
		le, exists := s.liteEffects[item.ID]
		if !exists {
			return false
		}
		if le.Kind == "flow-lite" && len(le.Points) > 0 {
			for i := range le.Points {
				le.Points[i].X = math.Round((le.Points[i].X+dxPct)*1000.0) / 1000.0
				le.Points[i].Y = math.Round((le.Points[i].Y+dyPct)*1000.0) / 1000.0
			}
		} else {
			le.X = math.Round((le.X+dxPx)*100.0) / 100.0
			le.Y = math.Round((le.Y+dyPx)*100.0) / 100.0
		}
		s.liteEffects[item.ID] = le
		return true

	case SelectionGroup:
		grp, exists := s.groups[item.ID]
		if !exists {
			return false
		}
		memberNodes := make(map[StringID]bool)
		for _, m := range grp.Members {
			if m.Type == SelectionNode {
				memberNodes[m.ID] = true
			}
		}
		for _, m := range grp.Members {
			memberItem := SelectionItem{Type: m.Type, ID: m.ID}
			if m.Type == SelectionFlow {
				if f, ok := s.flows[m.ID]; ok {
					fromIn := f.FromNodeID != "" && memberNodes[f.FromNodeID]
					toIn := f.ToNodeID != "" && memberNodes[f.ToNodeID]
					if (fromIn && toIn) || (f.FromNodeID == "" && f.ToNodeID == "") {
						s.translateItemPixelsLocked(memberItem, dxPx, dyPx, canvasW, canvasH, movedNodes)
					}
				}
				continue
			}
			s.translateItemPixelsLocked(memberItem, dxPx, dyPx, canvasW, canvasH, movedNodes)
		}
		return true
	}

	return false
}

// MoveObjects translates any mixed set of unlocked scene objects by deltaXPct and deltaYPct (canvas percentage).
func (s *Scene) MoveObjects(items []SelectionItem, deltaXPct, deltaYPct, canvasW, canvasH float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(items) == 0 {
		return errors.New("no objects specified to move")
	}
	if canvasW <= 0 {
		canvasW = float64(s.canvas.Width)
		if canvasW <= 0 {
			canvasW = 1280.0
		}
	}
	if canvasH <= 0 {
		canvasH = float64(s.canvas.Height)
		if canvasH <= 0 {
			canvasH = 720.0
		}
	}

	seen := make(map[string]bool, len(items))
	unique := make([]SelectionItem, 0, len(items))
	for _, it := range items {
		key := string(it.Type) + ":" + string(it.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		if s.isItemLockedForTransformLocked(it) {
			return fmt.Errorf("cannot move locked %s: %s", it.Type, it.ID)
		}
		unique = append(unique, it)
	}

	dxPx := (deltaXPct / 100.0) * canvasW
	dyPx := (deltaYPct / 100.0) * canvasH
	movedNodes := make(map[StringID]bool)
	movedAny := false

	for _, it := range unique {
		if s.translateItemPixelsLocked(it, dxPx, dyPx, canvasW, canvasH, movedNodes) {
			movedAny = true
		}
	}
	if !movedAny {
		return errors.New("none of the specified objects exist")
	}

	for nID := range movedNodes {
		s.recalculateNodeConnectionsLocked(nID)
	}

	s.revision++
	return nil
}

// AlignObjects aligns any mixed set of 2+ unlocked scene objects to their collective bounding box.
func (s *Scene) AlignObjects(items []SelectionItem, mode string, canvasW, canvasH float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if canvasW <= 0 {
		canvasW = float64(s.canvas.Width)
		if canvasW <= 0 {
			canvasW = 1280.0
		}
	}
	if canvasH <= 0 {
		canvasH = float64(s.canvas.Height)
		if canvasH <= 0 {
			canvasH = 720.0
		}
	}

	seen := make(map[string]bool, len(items))
	boundsList := make([]itemPixelBounds, 0, len(items))
	for _, it := range items {
		key := string(it.Type) + ":" + string(it.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		if s.isItemLockedForTransformLocked(it) {
			return fmt.Errorf("cannot align locked %s: %s", it.Type, it.ID)
		}
		if b, ok := s.getItemPixelBoundsLocked(it, canvasW, canvasH); ok {
			boundsList = append(boundsList, b)
		}
	}

	if len(boundsList) < 2 {
		return errors.New("at least 2 unlocked objects required for alignment")
	}

	minLeft, maxRight := boundsList[0].left, boundsList[0].right
	minTop, maxBottom := boundsList[0].top, boundsList[0].bottom
	for _, b := range boundsList[1:] {
		if b.left < minLeft {
			minLeft = b.left
		}
		if b.right > maxRight {
			maxRight = b.right
		}
		if b.top < minTop {
			minTop = b.top
		}
		if b.bottom > maxBottom {
			maxBottom = b.bottom
		}
	}

	midX := (minLeft + maxRight) / 2.0
	midY := (minTop + maxBottom) / 2.0
	normMode := strings.ToLower(strings.TrimSpace(mode))
	movedNodes := make(map[StringID]bool)

	for _, b := range boundsList {
		var dxPx, dyPx float64
		switch normMode {
		case "align-left", "left":
			dxPx = minLeft - b.left
		case "align-hcenter", "hcenter", "center-h":
			dxPx = midX - b.cx()
		case "align-right", "right":
			dxPx = maxRight - b.right
		case "align-top", "top":
			dyPx = minTop - b.top
		case "align-vcenter", "vcenter", "center-v":
			dyPx = midY - b.cy()
		case "align-bottom", "bottom":
			dyPx = maxBottom - b.bottom
		default:
			return errors.New("unsupported alignment mode: " + mode)
		}
		s.translateItemPixelsLocked(b.item, dxPx, dyPx, canvasW, canvasH, movedNodes)
	}

	for nID := range movedNodes {
		s.recalculateNodeConnectionsLocked(nID)
	}

	s.revision++
	return nil
}

// DistributeObjects distributes any mixed set of 3+ unlocked scene objects with equal pixel gaps.
func (s *Scene) DistributeObjects(items []SelectionItem, mode string, canvasW, canvasH float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if canvasW <= 0 {
		canvasW = float64(s.canvas.Width)
		if canvasW <= 0 {
			canvasW = 1280.0
		}
	}
	if canvasH <= 0 {
		canvasH = float64(s.canvas.Height)
		if canvasH <= 0 {
			canvasH = 720.0
		}
	}

	seen := make(map[string]bool, len(items))
	boundsList := make([]itemPixelBounds, 0, len(items))
	for _, it := range items {
		key := string(it.Type) + ":" + string(it.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		if s.isItemLockedForTransformLocked(it) {
			return fmt.Errorf("cannot distribute locked %s: %s", it.Type, it.ID)
		}
		if b, ok := s.getItemPixelBoundsLocked(it, canvasW, canvasH); ok {
			boundsList = append(boundsList, b)
		}
	}

	if len(boundsList) < 3 {
		return errors.New("at least 3 unlocked objects required for distribution")
	}

	normMode := strings.ToLower(strings.TrimSpace(mode))
	movedNodes := make(map[StringID]bool)

	switch normMode {
	case "distribute-horizontal", "horizontal", "distribute-h", "h":
		sort.SliceStable(boundsList, func(i, j int) bool {
			if boundsList[i].cx() != boundsList[j].cx() {
				return boundsList[i].cx() < boundsList[j].cx()
			}
			return string(boundsList[i].item.ID) < string(boundsList[j].item.ID)
		})
		leftBoundary := boundsList[0].left
		rightBoundary := boundsList[len(boundsList)-1].right
		totalSpan := rightBoundary - leftBoundary
		var totalWidth float64
		for _, b := range boundsList {
			totalWidth += b.width()
		}
		gap := (totalSpan - totalWidth) / float64(len(boundsList)-1)
		currLeft := leftBoundary
		for i, b := range boundsList {
			targetLeft := currLeft
			currLeft += b.width() + gap
			if i == 0 || i == len(boundsList)-1 {
				continue
			}
			s.translateItemPixelsLocked(b.item, targetLeft-b.left, 0, canvasW, canvasH, movedNodes)
		}

	case "distribute-vertical", "vertical", "distribute-v", "v":
		sort.SliceStable(boundsList, func(i, j int) bool {
			if boundsList[i].cy() != boundsList[j].cy() {
				return boundsList[i].cy() < boundsList[j].cy()
			}
			return string(boundsList[i].item.ID) < string(boundsList[j].item.ID)
		})
		topBoundary := boundsList[0].top
		bottomBoundary := boundsList[len(boundsList)-1].bottom
		totalSpan := bottomBoundary - topBoundary
		var totalHeight float64
		for _, b := range boundsList {
			totalHeight += b.height()
		}
		gap := (totalSpan - totalHeight) / float64(len(boundsList)-1)
		currTop := topBoundary
		for i, b := range boundsList {
			targetTop := currTop
			currTop += b.height() + gap
			if i == 0 || i == len(boundsList)-1 {
				continue
			}
			s.translateItemPixelsLocked(b.item, 0, targetTop-b.top, canvasW, canvasH, movedNodes)
		}

	default:
		return errors.New("unsupported distribution mode: " + mode)
	}

	for nID := range movedNodes {
		s.recalculateNodeConnectionsLocked(nID)
	}

	s.revision++
	return nil
}
