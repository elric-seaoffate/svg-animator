package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

// MaxComponentNestingDepth bounds recursive nested component instantiation against infinite recursion or DoS.
const MaxComponentNestingDepth = 6

// EditNodeBezier performs authoritative Bézier anchor CRUD ("add", "update", "remove", "toggle_closed", "convert")
// on an existing node's PrimitiveSpec, recording an undoable history snapshot.
func (s *Scene) EditNodeBezier(nodeID StringID, action string, index int, anchor geometry.BezierAnchor, closed bool) (Node, error) {
	s.mu.Lock()
	n, ok := s.nodes[nodeID]
	if !ok {
		s.mu.Unlock()
		return Node{}, fmt.Errorf("node %q not found", nodeID)
	}
	if n.Primitive == nil {
		// Initialize a default editable 2-anchor Bézier curve sized to the node
		hw := math.Max(20, n.Width*0.5)
		n.Primitive = &geometry.PrimitiveSpec{
			Kind: "bezier",
			Anchors: []geometry.BezierAnchor{
				{X: -hw, Y: 0, InX: -hw, InY: 0, OutX: -hw * 0.4, OutY: -hw * 0.5, Smooth: true},
				{X: hw, Y: 0, InX: hw * 0.4, InY: hw * 0.5, OutX: hw, OutY: 0, Smooth: true},
			},
		}
	}
	specCopy := *n.Primitive
	var err error
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "add":
		err = geometry.AddBezierAnchor(&specCopy, index, anchor)
	case "update":
		err = geometry.UpdateBezierAnchor(&specCopy, index, anchor)
	case "remove":
		err = geometry.RemoveBezierAnchor(&specCopy, index)
	case "toggle_closed":
		err = geometry.ToggleBezierClosed(&specCopy, closed)
	case "convert":
		anchors := geometry.ConvertSegmentsToAnchors(specCopy)
		if err = geometry.ValidateBezierAnchors(anchors); err == nil {
			specCopy.Kind = "bezier"
			specCopy.Anchors = anchors
			specCopy.Segments = nil
			specCopy.PathD = geometry.CompileBezierAnchorsPathD(anchors, specCopy.Closed)
		}
	default:
		s.mu.Unlock()
		return Node{}, fmt.Errorf("unsupported bezier action %q (expected add, update, remove, toggle_closed, or convert)", action)
	}
	if err != nil {
		s.mu.Unlock()
		return Node{}, err
	}
	n.Primitive = &specCopy
	n.Shape = "primitive:bezier"
	s.nodes[nodeID] = n
	s.revision++
	out := DeepCopyNode(n)
	s.mu.Unlock()
	s.RecordHistory()
	return out, nil
}

// UpdateBooleanNode non-destructively edits an existing Boolean-composed node (changing op or re-evaluating
// from source nodes A & B) while preserving the node's ID, styling, bindings, and group membership.
func (s *Scene) UpdateBooleanNode(nodeID StringID, op string, nodeAID, nodeBID StringID) (Node, error) {
	existing := s.GetNode(nodeID)
	if existing == nil {
		return Node{}, fmt.Errorf("boolean node %q not found", nodeID)
	}
	if op == "" && existing.Primitive != nil && existing.Primitive.BooleanSource != nil {
		op = existing.Primitive.BooleanSource.Op
	}
	if nodeAID == "" && existing.Primitive != nil && existing.Primitive.BooleanSource != nil {
		nodeAID = StringID(existing.Primitive.BooleanSource.NodeAID)
	}
	if nodeBID == "" && existing.Primitive != nil && existing.Primitive.BooleanSource != nil {
		nodeBID = StringID(existing.Primitive.BooleanSource.NodeBID)
	}
	if nodeAID == "" || nodeBID == "" {
		return Node{}, errors.New("UpdateBooleanNode requires nodeAId and nodeBId (or existing BooleanSource provenance)")
	}
	if nodeAID == nodeID || nodeBID == nodeID {
		return Node{}, errors.New("boolean node cannot reference itself as an operand")
	}

	na := s.GetNode(nodeAID)
	if na == nil {
		return Node{}, fmt.Errorf("source node A %q not found", nodeAID)
	}
	nb := s.GetNode(nodeBID)
	if nb == nil {
		return Node{}, fmt.Errorf("source node B %q not found", nodeBID)
	}

	cw, ch := s.Canvas().Width, s.Canvas().Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}

	polyA, err := sampleNodeWorldPoly(*na, cw, ch)
	if err != nil {
		return Node{}, fmt.Errorf("sampling node A: %w", err)
	}
	polyB, err := sampleNodeWorldPoly(*nb, cw, ch)
	if err != nil {
		return Node{}, fmt.Errorf("sampling node B: %w", err)
	}

	loops, _, err := geometry.ComposePolygons(op, polyA, polyB)
	if err != nil {
		return Node{}, err
	}
	if len(loops) == 0 {
		return Node{}, fmt.Errorf("boolean %q produced empty geometry", op)
	}

	minX, maxX := loops[0][0].X, loops[0][0].X
	minY, maxY := loops[0][0].Y, loops[0][0].Y
	for _, loop := range loops {
		for _, p := range loop {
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
	}
	cx, cy := (minX+maxX)*0.5, (minY+maxY)*0.5
	w, h := math.Max(8, maxX-minX), math.Max(8, maxY-minY)
	localLoops := make([][]geometry.Point, len(loops))
	for i, loop := range loops {
		localLoops[i] = make([]geometry.Point, len(loop))
		for j, p := range loop {
			localLoops[i][j] = geometry.Point{X: p.X - cx, Y: p.Y - cy}
		}
	}
	localD := geometry.PolygonsToSVGPathD(localLoops)
	fillRule := "nonzero"
	if strings.EqualFold(op, "difference") || strings.EqualFold(op, "exclusion") {
		fillRule = "evenodd"
	}

	s.mu.Lock()
	n, ok := s.nodes[nodeID]
	if !ok {
		s.mu.Unlock()
		return Node{}, fmt.Errorf("boolean node %q disappeared", nodeID)
	}
	n.Shape = "path"
	n.X = (cx / cw) * 100.0
	n.Y = (cy / ch) * 100.0
	n.Width = w
	n.Height = h
	n.Primitive = &geometry.PrimitiveSpec{
		Kind:     "path",
		PathD:    localD,
		FillRule: fillRule,
		BooleanSource: &geometry.BooleanSourceSpec{
			Op:      strings.ToLower(strings.TrimSpace(op)),
			NodeAID: string(nodeAID),
			NodeBID: string(nodeBID),
		},
	}
	s.nodes[nodeID] = n
	s.revision++
	out := DeepCopyNode(n)
	s.mu.Unlock()
	s.RecordHistory()
	return out, nil
}

// SetNodeClipMask pairs or clears ClipTargetID and MaskTargetID (+ MaskMode) on an existing node with cycle guards.
func (s *Scene) SetNodeClipMask(nodeID StringID, clipTargetID, maskTargetID, maskMode string) (Node, error) {
	mode := strings.ToLower(strings.TrimSpace(maskMode))
	switch mode {
	case "", "luminance", "alpha", "invert":
	default:
		return Node{}, fmt.Errorf("unsupported maskMode %q (expected luminance, alpha, or invert)", maskMode)
	}
	clipID := strings.TrimSpace(clipTargetID)
	maskID := strings.TrimSpace(maskTargetID)

	s.mu.Lock()
	n, ok := s.nodes[nodeID]
	if !ok {
		s.mu.Unlock()
		return Node{}, fmt.Errorf("node %q not found", nodeID)
	}
	hasClipMaskCycleLocked := func(startID StringID) bool {
		visited := map[StringID]bool{nodeID: true}
		stack := []StringID{startID}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if cur == nodeID {
				return true
			}
			if visited[cur] {
				continue
			}
			visited[cur] = true
			if cn, ok := s.nodes[cur]; ok {
				if cn.ClipTargetID != "" {
					stack = append(stack, StringID(cn.ClipTargetID))
				}
				if cn.MaskTargetID != "" {
					stack = append(stack, StringID(cn.MaskTargetID))
				}
			}
		}
		return false
	}
	if clipID != "" {
		if StringID(clipID) == nodeID {
			s.mu.Unlock()
			return Node{}, errors.New("node cannot clip itself")
		}
		if _, exists := s.nodes[StringID(clipID)]; !exists {
			s.mu.Unlock()
			return Node{}, fmt.Errorf("clip target node %q not found", clipID)
		}
		if hasClipMaskCycleLocked(StringID(clipID)) {
			s.mu.Unlock()
			return Node{}, fmt.Errorf("clip target %q creates a circular clip/mask cycle", clipID)
		}
	}
	if maskID != "" {
		if StringID(maskID) == nodeID {
			s.mu.Unlock()
			return Node{}, errors.New("node cannot mask itself")
		}
		if _, exists := s.nodes[StringID(maskID)]; !exists {
			s.mu.Unlock()
			return Node{}, fmt.Errorf("mask target node %q not found", maskID)
		}
		if hasClipMaskCycleLocked(StringID(maskID)) {
			s.mu.Unlock()
			return Node{}, fmt.Errorf("mask target %q creates a circular clip/mask cycle", maskID)
		}
	}
	n.ClipTargetID = clipID
	n.MaskTargetID = maskID
	if maskID != "" {
		if mode == "" {
			mode = "luminance"
		}
		n.MaskMode = mode
	} else {
		n.MaskMode = ""
	}
	s.nodes[nodeID] = n
	s.revision++
	out := DeepCopyNode(n)
	s.mu.Unlock()
	s.RecordHistory()
	return out, nil
}

// AttachNestedChildComponent embeds a reusable child ComponentDef inside a parent ComponentDef,
// enforcing acyclic DAG validation and MaxComponentNestingDepth.
func (s *Scene) AttachNestedChildComponent(parentKey string, child NestedComponentSlot) (CompositeDef, error) {
	slotName := strings.TrimSpace(child.Slot)
	if slotName == "" {
		return CompositeDef{}, errors.New("nested child slot name is required")
	}
	childRef := strings.TrimSpace(child.ComponentRef)
	if childRef == "" {
		return CompositeDef{}, errors.New("nested child componentRef is required")
	}

	parentDef, ok := s.FindComponentByNameOrID(parentKey)
	if !ok {
		return CompositeDef{}, fmt.Errorf("parent component %q not found", parentKey)
	}
	childDef, ok := s.FindComponentByNameOrID(childRef)
	if !ok {
		return CompositeDef{}, fmt.Errorf("child component %q not found", childRef)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.validateNestedComponentDAGLocked(parentDef.ComponentID, childDef.ComponentID, 1); err != nil {
		return CompositeDef{}, err
	}

	stored, exists := s.composites[parentDef.ID]
	if !exists {
		return CompositeDef{}, fmt.Errorf("parent component %q disappeared", parentDef.ID)
	}

	// Replace existing child slot with same name or append cleanly
	replaced := false
	child.Slot = slotName
	if childDef.QualifiedName != "" {
		child.ComponentRef = childDef.QualifiedName
	} else {
		child.ComponentRef = childDef.ComponentID
	}
	for i := range stored.ChildComponents {
		if stored.ChildComponents[i].Slot == slotName {
			stored.ChildComponents[i] = child
			replaced = true
			break
		}
	}
	if !replaced {
		stored.ChildComponents = append(stored.ChildComponents, child)
	}

	// Maintain Dependencies list without duplicates
	depFound := false
	for i := range stored.Dependencies {
		if stored.Dependencies[i].ComponentID == childDef.ComponentID {
			stored.Dependencies[i].Version = childDef.Version
			depFound = true
			break
		}
	}
	if !depFound {
		stored.Dependencies = append(stored.Dependencies, ComponentDepRef{
			ComponentID: childDef.ComponentID,
			Version:     childDef.Version,
		})
	}
	stored.ContentHash = ComputeComponentContentHash(stored)
	s.composites[parentDef.ID] = stored
	s.revision++
	return DeepCopyCompositeDef(stored), nil
}

func (s *Scene) validateNestedComponentDAGLocked(parentCompID, candidateChildCompID string, depth int) error {
	if depth > MaxComponentNestingDepth {
		return fmt.Errorf("component nesting depth exceeds maximum allowed (%d)", MaxComponentNestingDepth)
	}
	if parentCompID != "" && parentCompID == candidateChildCompID {
		return fmt.Errorf("cyclic component dependency detected: %q cannot nest itself", parentCompID)
	}
	// Find child definition and check its descendants recursively
	for _, c := range s.composites {
		if c.ComponentID == candidateChildCompID || c.QualifiedName == candidateChildCompID || string(c.ID) == candidateChildCompID {
			for _, sub := range c.ChildComponents {
				subCompID := sub.ComponentRef
				for _, sc := range s.composites {
					if sc.QualifiedName == sub.ComponentRef || sc.ComponentID == sub.ComponentRef || string(sc.ID) == sub.ComponentRef {
						subCompID = sc.ComponentID
						break
					}
				}
				if err := s.validateNestedComponentDAGLocked(parentCompID, subCompID, depth+1); err != nil {
					return err
				}
			}
			break
		}
	}
	return nil
}

// SetComponentLayoutAnchors updates the active layout anchors on a Component Definition.
func (s *Scene) SetComponentLayoutAnchors(compKey string, anchors map[string]AssemblyAnchor) (CompositeDef, error) {
	def, ok := s.FindComponentByNameOrID(compKey)
	if !ok {
		return CompositeDef{}, fmt.Errorf("component %q not found", compKey)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, exists := s.composites[def.ID]
	if !exists {
		return CompositeDef{}, fmt.Errorf("component %q disappeared", def.ID)
	}
	if stored.LayoutAnchors == nil {
		stored.LayoutAnchors = make(map[string]AssemblyAnchor, len(anchors))
	}
	for k, a := range anchors {
		if a.Slot == "" {
			a.Slot = k
		}
		stored.LayoutAnchors[k] = a
	}
	stored.ContentHash = ComputeComponentContentHash(stored)
	s.composites[def.ID] = stored
	s.revision++
	return DeepCopyCompositeDef(stored), nil
}

// ResizeComponentInstance resizes a Component Instance to (targetWidthPx, targetHeightPx),
// actively evaluating AssemblyAnchor layout constraints (pinning, margins, size/aspect preservation)
// across all direct slots and nested child component instances.
func (s *Scene) ResizeComponentInstance(groupID StringID, targetWidthPx, targetHeightPx float64) (Group, error) {
	if !isFiniteFloat(targetWidthPx) || !isFiniteFloat(targetHeightPx) || targetWidthPx < 16 || targetHeightPx < 16 || targetWidthPx > 8192 || targetHeightPx > 8192 {
		return Group{}, fmt.Errorf("invalid target component dimensions (%.1f x %.1f): must be within [16, 8192]", targetWidthPx, targetHeightPx)
	}

	s.mu.RLock()
	rawGrp, ok := s.groups[groupID]
	var grp Group
	if ok {
		grp = DeepCopyGroup(rawGrp)
	}
	s.mu.RUnlock()
	if !ok {
		return Group{}, fmt.Errorf("component instance group %q not found", groupID)
	}
	def, hasDef := s.FindComponentByNameOrID(grp.ComponentID)

	cw, ch := s.Canvas().Width, s.Canvas().Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}

	minX, minY, maxX, maxY, bErr := s.ComputeGroupBounds(groupID, cw, ch)
	if bErr != nil {
		return Group{}, bErr
	}
	oldCxPx := ((minX + maxX) * 0.5 / 100.0) * cw
	oldCyPx := ((minY + maxY) * 0.5 / 100.0) * ch
	oldWPx := math.Max(16, ((maxX-minX)/100.0)*cw)
	oldHPx := math.Max(16, ((maxY-minY)/100.0)*ch)
	if hasDef && def.BaseWidthPx > 0 && def.BaseHeightPx > 0 {
		// Use stored base dimensions if this is the first resize from authored baseline
		if grp.Metadata != nil {
			if bw, ok := anyToFloat(grp.Metadata["currentWidthPx"]); ok && bw >= 16 {
				oldWPx = bw
			}
			if bh, ok := anyToFloat(grp.Metadata["currentHeightPx"]); ok && bh >= 16 {
				oldHPx = bh
			}
		} else {
			oldWPx = def.BaseWidthPx
			oldHPx = def.BaseHeightPx
		}
	}

	sx := targetWidthPx / oldWPx
	sy := targetHeightPx / oldHPx

	// Collect merged anchors from group and component definition
	anchors := make(map[string]AssemblyAnchor)
	if hasDef {
		for k, a := range def.LayoutAnchors {
			anchors[k] = a
		}
	}
	for k, a := range grp.LayoutAnchors {
		anchors[k] = a
	}

	s.mu.Lock()
	st, stillExists := s.groups[groupID]
	if !stillExists {
		s.mu.Unlock()
		return Group{}, fmt.Errorf("component instance group %q not found", groupID)
	}
	slotByMember := make(map[string]string, len(st.Slots))
	for sName, m := range st.Slots {
		slotByMember[string(m.Type)+":"+string(m.ID)] = sName
	}

	newLeft := oldCxPx - targetWidthPx*0.5
	newRight := oldCxPx + targetWidthPx*0.5
	newTop := oldCyPx - targetHeightPx*0.5
	newBottom := oldCyPx + targetHeightPx*0.5

	applyAnchorBox := func(a AssemblyAnchor, curX, curY, curW, curH float64) (nx, ny, nw, nh float64) {
		nw, nh = curW, curH
		// Width calculation
		if a.PinLeft && a.PinRight {
			nw = math.Max(8, targetWidthPx-a.MarginLeft-a.MarginRight)
		} else if a.WidthRatio > 0 {
			nw = math.Max(8, targetWidthPx*a.WidthRatio)
		} else if !a.PreserveSize {
			if a.PreserveAspect {
				u := math.Min(sx, sy)
				nw = math.Max(8, curW*u)
			} else {
				nw = math.Max(8, curW*sx)
			}
		}
		// Height calculation
		if a.PinTop && a.PinBottom {
			nh = math.Max(8, targetHeightPx-a.MarginTop-a.MarginBottom)
		} else if a.HeightRatio > 0 {
			nh = math.Max(8, targetHeightPx*a.HeightRatio)
		} else if !a.PreserveSize {
			if a.PreserveAspect {
				u := math.Min(sx, sy)
				nh = math.Max(8, curH*u)
			} else {
				nh = math.Max(8, curH*sy)
			}
		}
		// X center calculation
		switch {
		case a.PinLeft && a.PinRight:
			nx = newLeft + a.MarginLeft + nw*0.5
		case a.PinLeft:
			nx = newLeft + a.MarginLeft + nw*0.5
		case a.PinRight:
			nx = newRight - a.MarginRight - nw*0.5
		case a.CenterX:
			nx = oldCxPx + a.XPctOffset*targetWidthPx*0.01
		default:
			nx = oldCxPx + (curX-oldCxPx)*sx
		}
		// Y center calculation
		switch {
		case a.PinTop && a.PinBottom:
			ny = newTop + a.MarginTop + nh*0.5
		case a.PinTop:
			ny = newTop + a.MarginTop + nh*0.5
		case a.PinBottom:
			ny = newBottom - a.MarginBottom - nh*0.5
		case a.CenterY:
			ny = oldCyPx + a.YPctOffset*targetHeightPx*0.01
		default:
			ny = oldCyPx + (curY-oldCyPx)*sy
		}
		return nx, ny, nw, nh
	}

	for _, m := range st.Members {
		slotName := slotByMember[string(m.Type)+":"+string(m.ID)]
		anchor, hasAnchor := anchors[slotName]
		switch m.Type {
		case SelectionNode:
			if n, ok := s.nodes[m.ID]; ok {
				curX, curY := (n.X/100.0)*cw, (n.Y/100.0)*ch
				if hasAnchor {
					nx, ny, nw, nh := applyAnchorBox(anchor, curX, curY, n.Width, n.Height)
					n.X, n.Y, n.Width, n.Height = (nx/cw)*100.0, (ny/ch)*100.0, nw, nh
				} else {
					n.X = ((oldCxPx + (curX-oldCxPx)*sx) / cw) * 100.0
					n.Y = ((oldCyPx + (curY-oldCyPx)*sy) / ch) * 100.0
					n.Width = math.Max(8, n.Width*sx)
					n.Height = math.Max(8, n.Height*sy)
				}
				s.nodes[m.ID] = n
			}
		case SelectionLite:
			if le, ok := s.liteEffects[m.ID]; ok {
				if hasAnchor {
					nx, ny, nw, nh := applyAnchorBox(anchor, le.X, le.Y, le.Width, le.Height)
					le.X, le.Y = nx, ny
					if le.Width > 0 {
						le.Width = nw
					}
					if le.Height > 0 {
						le.Height = nh
					}
					if le.Radius > 0 && !anchor.PreserveSize {
						le.Radius = math.Max(4, le.Radius*math.Min(sx, sy))
					}
				} else {
					le.X = oldCxPx + (le.X-oldCxPx)*sx
					le.Y = oldCyPx + (le.Y-oldCyPx)*sy
					if le.Width > 0 {
						le.Width = math.Max(8, le.Width*sx)
					}
					if le.Height > 0 {
						le.Height = math.Max(8, le.Height*sy)
					}
					if le.Radius > 0 {
						le.Radius = math.Max(4, le.Radius*math.Min(sx, sy))
					}
				}
				s.liteEffects[m.ID] = le
			}
		case SelectionImage:
			if im, ok := s.images[m.ID]; ok {
				curX, curY := (im.X/100.0)*cw, (im.Y/100.0)*ch
				if hasAnchor {
					nx, ny, nw, nh := applyAnchorBox(anchor, curX, curY, im.Width, im.Height)
					im.X, im.Y, im.Width, im.Height = (nx/cw)*100.0, (ny/ch)*100.0, nw, nh
				} else {
					im.X = ((oldCxPx + (curX-oldCxPx)*sx) / cw) * 100.0
					im.Y = ((oldCyPx + (curY-oldCyPx)*sy) / ch) * 100.0
					im.Width = math.Max(8, im.Width*sx)
					im.Height = math.Max(8, im.Height*sy)
				}
				s.images[m.ID] = im
			}
		case SelectionGlow:
			if gl, ok := s.glows[m.ID]; ok {
				curX, curY := (gl.X/100.0)*cw, (gl.Y/100.0)*ch
				if hasAnchor {
					nx, ny, _, _ := applyAnchorBox(anchor, curX, curY, gl.Size*2, gl.Size*2)
					gl.X, gl.Y = (nx/cw)*100.0, (ny/ch)*100.0
					if !anchor.PreserveSize {
						gl.Size = math.Max(4, gl.Size*math.Min(sx, sy))
					}
				} else {
					gl.X = ((oldCxPx + (curX-oldCxPx)*sx) / cw) * 100.0
					gl.Y = ((oldCyPx + (curY-oldCyPx)*sy) / ch) * 100.0
					gl.Size = math.Max(4, gl.Size*math.Min(sx, sy))
				}
				s.glows[m.ID] = gl
			}
		}
	}

	if st.Metadata == nil {
		st.Metadata = make(map[string]any)
	}
	st.Metadata["currentWidthPx"] = targetWidthPx
	st.Metadata["currentHeightPx"] = targetHeightPx
	childIDs := append([]StringID(nil), st.ChildGroupIDs...)
	s.groups[groupID] = st
	s.revision++
	s.mu.Unlock()

	// Reposition & optionally resize nested child component groups according to their anchors
	for _, cid := range childIDs {
		s.mu.RLock()
		rawCG, cok := s.groups[cid]
		var cg Group
		if cok {
			cg = DeepCopyGroup(rawCG)
		}
		s.mu.RUnlock()
		if !cok {
			continue
		}
		childSlot := ""
		if cg.Metadata != nil {
			if sStr, ok := cg.Metadata["nestedSlot"].(string); ok {
				childSlot = sStr
			}
		}
		var childAnchor *AssemblyAnchor
		if hasDef {
			for _, cc := range def.ChildComponents {
				if cc.Slot == childSlot && cc.Anchor != nil {
					aCopy := *cc.Anchor
					childAnchor = &aCopy
					break
				}
			}
		}
		if childAnchor == nil {
			if a, ok := anchors[childSlot]; ok {
				aCopy := a
				childAnchor = &aCopy
			}
		}
		cMinX, cMinY, cMaxX, cMaxY, cbErr := s.ComputeGroupBounds(cid, cw, ch)
		if cbErr != nil {
			continue
		}
		curCxPx := ((cMinX + cMaxX) * 0.5 / 100.0) * cw
		curCyPx := ((cMinY + cMaxY) * 0.5 / 100.0) * ch
		curW := math.Max(16, ((cMaxX-cMinX)/100.0)*cw)
		curH := math.Max(16, ((cMaxY-cMinY)/100.0)*ch)

		var targetCxPx, targetCyPx, targetCW, targetCH float64
		if childAnchor != nil {
			targetCxPx, targetCyPx, targetCW, targetCH = applyAnchorBox(*childAnchor, curCxPx, curCyPx, curW, curH)
		} else {
			targetCxPx = oldCxPx + (curCxPx-oldCxPx)*sx
			targetCyPx = oldCyPx + (curCyPx-oldCyPx)*sy
			targetCW = curW
			targetCH = curH
		}
		dxPct := ((targetCxPx - curCxPx) / cw) * 100.0
		dyPct := ((targetCyPx - curCyPx) / ch) * 100.0
		if math.Abs(dxPct) > 0.001 || math.Abs(dyPct) > 0.001 {
			s.translateGroupMembers(cid, dxPct, dyPct, cw, ch)
		}
		if (childAnchor == nil || !childAnchor.PreserveSize) && (math.Abs(targetCW-curW) > 1.0 || math.Abs(targetCH-curH) > 1.0) {
			_, _ = s.ResizeComponentInstance(cid, targetCW, targetCH)
		}
	}

	s.RecordHistory()
	s.mu.RLock()
	out := DeepCopyGroup(s.groups[groupID])
	s.mu.RUnlock()
	return out, nil
}

func (s *Scene) translateGroupMembers(groupID StringID, dxPct, dyPct, cw, ch float64) {
	dxPx := (dxPct / 100.0) * cw
	dyPx := (dyPct / 100.0) * ch
	s.mu.Lock()
	grp, ok := s.groups[groupID]
	if !ok {
		s.mu.Unlock()
		return
	}
	for _, m := range grp.Members {
		switch m.Type {
		case SelectionNode:
			if n, ok := s.nodes[m.ID]; ok {
				n.X += dxPct
				n.Y += dyPct
				s.nodes[m.ID] = n
			}
		case SelectionLite:
			if le, ok := s.liteEffects[m.ID]; ok {
				le.X += dxPx
				le.Y += dyPx
				s.liteEffects[m.ID] = le
			}
		case SelectionImage:
			if im, ok := s.images[m.ID]; ok {
				im.X += dxPct
				im.Y += dyPct
				s.images[m.ID] = im
			}
		case SelectionGlow:
			if gl, ok := s.glows[m.ID]; ok {
				gl.X += dxPct
				gl.Y += dyPct
				s.glows[m.ID] = gl
			}
		case SelectionRipple:
			if rp, ok := s.ripples[m.ID]; ok {
				rp.X += dxPct
				rp.Y += dyPct
				s.ripples[m.ID] = rp
			}
		}
	}
	childIDs := append([]StringID(nil), grp.ChildGroupIDs...)
	s.mu.Unlock()
	for _, cid := range childIDs {
		s.translateGroupMembers(cid, dxPct, dyPct, cw, ch)
	}
}

// DefineComponentAnimationPreset adds or updates a named component-local animation state preset on a ComponentDef.
func (s *Scene) DefineComponentAnimationPreset(compKey string, preset ComponentAnimationPreset) (CompositeDef, error) {
	pName := strings.TrimSpace(preset.Name)
	if pName == "" {
		return CompositeDef{}, errors.New("animation preset name is required")
	}
	if len(preset.Actions) == 0 {
		return CompositeDef{}, errors.New("animation preset requires at least one slot action")
	}
	for i, act := range preset.Actions {
		if strings.TrimSpace(act.Slot) == "" {
			return CompositeDef{}, fmt.Errorf("animation preset action[%d] requires a slot", i)
		}
		if act.Speed != nil && (*act.Speed <= 0 || *act.Speed > 60) {
			return CompositeDef{}, fmt.Errorf("animation preset action[%d] speed %v out of range (0, 60]", i, *act.Speed)
		}
		if act.Opacity != nil && (*act.Opacity < 0 || *act.Opacity > 1) {
			return CompositeDef{}, fmt.Errorf("animation preset action[%d] opacity %v out of range [0, 1]", i, *act.Opacity)
		}
		if act.PlaybackMode != "" {
			switch strings.ToLower(strings.TrimSpace(act.PlaybackMode)) {
			case "once", "loop", "pingpong":
			default:
				return CompositeDef{}, fmt.Errorf("animation preset action[%d] unsupported playbackMode %q", i, act.PlaybackMode)
			}
		}
	}

	def, ok := s.FindComponentByNameOrID(compKey)
	if !ok {
		return CompositeDef{}, fmt.Errorf("component %q not found", compKey)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, exists := s.composites[def.ID]
	if !exists {
		return CompositeDef{}, fmt.Errorf("component %q disappeared", def.ID)
	}
	preset.Name = pName
	replaced := false
	for i := range stored.AnimationPresets {
		if strings.EqualFold(stored.AnimationPresets[i].Name, pName) {
			stored.AnimationPresets[i] = preset
			replaced = true
			break
		}
	}
	if !replaced {
		stored.AnimationPresets = append(stored.AnimationPresets, preset)
	}
	stored.ContentHash = ComputeComponentContentHash(stored)
	s.composites[def.ID] = stored
	s.revision++
	return DeepCopyCompositeDef(stored), nil
}

// SetComponentInstanceAnimationState activates a named component-local animation preset on a placed instance,
// applying all play/speed/color/opacity/playbackMode actions across direct slots and nested child component slots.
func (s *Scene) SetComponentInstanceAnimationState(groupID StringID, stateName string) (Group, error) {
	targetState := strings.TrimSpace(stateName)
	if targetState == "" {
		return Group{}, errors.New("animation state name is required")
	}

	s.mu.RLock()
	rawGrp, ok := s.groups[groupID]
	var grp Group
	if ok {
		grp = DeepCopyGroup(rawGrp)
	}
	s.mu.RUnlock()
	if !ok {
		return Group{}, fmt.Errorf("component instance group %q not found", groupID)
	}
	def, found := s.FindComponentByNameOrID(grp.ComponentID)
	if !found {
		return Group{}, fmt.Errorf("component definition %q not found", grp.ComponentID)
	}

	var preset *ComponentAnimationPreset
	for i := range def.AnimationPresets {
		if strings.EqualFold(def.AnimationPresets[i].Name, targetState) {
			pCopy := def.AnimationPresets[i]
			preset = &pCopy
			break
		}
	}
	if preset == nil {
		return Group{}, fmt.Errorf("animation preset %q not defined on component %q", targetState, def.QualifiedName)
	}

	s.mu.Lock()
	st, stillExists := s.groups[groupID]
	if !stillExists {
		s.mu.Unlock()
		return Group{}, fmt.Errorf("component instance group %q not found", groupID)
	}
	for _, act := range preset.Actions {
		// Check dotted nested child slot target ("childSlot.innerSlot")
		if dot := strings.Index(act.Slot, "."); dot > 0 {
			childSlot := act.Slot[:dot]
			innerSlot := act.Slot[dot+1:]
			for _, cid := range st.ChildGroupIDs {
				cg, cok := s.groups[cid]
				if !cok || cg.Metadata == nil {
					continue
				}
				if cs, _ := cg.Metadata["nestedSlot"].(string); cs == childSlot {
					if m, has := cg.Slots[innerSlot]; has {
						s.applySlotAnimActionLocked(m, act)
					}
				}
			}
			continue
		}
		if m, has := st.Slots[act.Slot]; has {
			s.applySlotAnimActionLocked(m, act)
		} else {
			// Check if act.Slot matches an entire nested child component slot (apply to all its members)
			for _, cid := range st.ChildGroupIDs {
				cg, cok := s.groups[cid]
				if !cok || cg.Metadata == nil {
					continue
				}
				if cs, _ := cg.Metadata["nestedSlot"].(string); cs == act.Slot {
					for _, cm := range cg.Members {
						s.applySlotAnimActionLocked(cm, act)
					}
				}
			}
		}
	}
	st.ActiveAnimationState = preset.Name
	s.groups[groupID] = st
	s.revision++
	out := DeepCopyGroup(st)
	s.mu.Unlock()

	s.RecordHistory()
	return out, nil
}

func (s *Scene) applySlotAnimActionLocked(m GroupMember, act ComponentSlotAnimAction) {
	switch m.Type {
	case SelectionLite:
		if le, ok := s.liteEffects[m.ID]; ok {
			if act.Play != nil {
				v := *act.Play
				le.Play = &v
			}
			if act.Speed != nil {
				le.Speed = *act.Speed
			}
			if act.Color != "" {
				le.Color = act.Color
			}
			if act.Opacity != nil {
				le.Opacity = *act.Opacity
			}
			if act.PlaybackMode != "" {
				le.PlaybackMode = strings.ToLower(strings.TrimSpace(act.PlaybackMode))
			}
			s.liteEffects[m.ID] = le
		}
	case SelectionNode:
		if n, ok := s.nodes[m.ID]; ok {
			if act.Play != nil {
				v := *act.Play
				n.Play = &v
			}
			if act.Speed != nil {
				n.AnimDur = *act.Speed
			}
			if act.Color != "" {
				n.Stroke = act.Color
				n.StrokeColor = act.Color
			}
			if act.Opacity != nil {
				n.Opacity = *act.Opacity
			}
			s.nodes[m.ID] = n
		}
	case SelectionGlow:
		if gl, ok := s.glows[m.ID]; ok {
			if act.Play != nil {
				v := *act.Play
				gl.Play = &v
			}
			if act.Speed != nil {
				gl.Duration = *act.Speed
			}
			if act.Color != "" {
				gl.Color = act.Color
			}
			if act.Opacity != nil {
				gl.Opacity = *act.Opacity
			}
			s.glows[m.ID] = gl
		}
	}
}
