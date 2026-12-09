package scene

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// ParametricComponentOpts configures creating or revising a Level-3 parametric Component Definition.
type ParametricComponentOpts struct {
	ComponentID         string              `json:"componentId,omitempty"`
	Namespace           string              `json:"namespace,omitempty"`
	Name                string              `json:"name"`
	QualifiedName       string              `json:"qualifiedName,omitempty"`
	Version             string              `json:"version,omitempty"`
	Description         string              `json:"description,omitempty"`
	Category            string              `json:"category,omitempty"`
	Tags                []string            `json:"tags,omitempty"`
	BaseWidthPx         float64             `json:"baseWidthPx,omitempty"`
	BaseHeightPx        float64             `json:"baseHeightPx,omitempty"`
	ComponentParameters []ComponentParamDef `json:"componentParameters,omitempty"`
}

// CreateAssembly constructs a Level-2 named Assembly (persistent Group) with stable named slots
// and optional relative layout anchors, validating that every referenced member exists in the Scene.
func (s *Scene) CreateAssembly(name string, slots map[string]GroupMember, anchors map[string]AssemblyAnchor) (Group, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return Group{}, errors.New("assembly name cannot be empty")
	}
	if len(slots) == 0 {
		return Group{}, errors.New("assembly requires at least one named slot")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	slotNames := make([]string, 0, len(slots))
	for k := range slots {
		slotNames = append(slotNames, k)
	}
	sort.Strings(slotNames)

	members := make([]GroupMember, 0, len(slotNames))
	slotsCopy := make(map[string]GroupMember, len(slotNames))
	seen := make(map[string]bool)

	for _, slotName := range slotNames {
		m := slots[slotName]
		if !s.objectExistsLocked(m.Type, m.ID) {
			return Group{}, fmt.Errorf("assembly slot %q references missing %s %q", slotName, m.Type, m.ID)
		}
		slotsCopy[slotName] = m
		mk := string(m.Type) + ":" + string(m.ID)
		if !seen[mk] {
			seen[mk] = true
			members = append(members, m)
		}
	}

	var anchorsCopy map[string]AssemblyAnchor
	if len(anchors) > 0 {
		anchorsCopy = make(map[string]AssemblyAnchor, len(anchors))
		for k, v := range anchors {
			if v.Slot == "" {
				v.Slot = k
			}
			anchorsCopy[k] = v
		}
	}

	grpID := s.nextGroupID()
	grp := Group{
		ID:            grpID,
		Name:          cleanName,
		Members:       members,
		Slots:         slotsCopy,
		LayoutAnchors: anchorsCopy,
		VersionPolicy: "follow_compatible",
	}
	s.groups[grpID] = grp
	s.groupIDs = append(s.groupIDs, grpID)
	s.ensureLayersInitializedLocked()
	s.coalesceGroupMembersInLayersLocked(grp)
	s.revision++
	if s.history != nil {
		s.history.Record(s.getSnapshotLocked(), s.selection)
	}
	return DeepCopyGroup(grp), nil
}

// DefineParametricComponent promotes a Level-2 Assembly (Group) into a versioned Level-3 Component Definition
// (CompositeDef) with typed exposed parameters, named slot bindings, and deterministic SHA-256 content hash.
func (s *Scene) DefineParametricComponent(groupID StringID, opts ParametricComponentOpts) (CompositeDef, error) {
	qName := strings.TrimSpace(opts.QualifiedName)
	ns := strings.TrimSpace(opts.Namespace)
	name := strings.TrimSpace(opts.Name)
	if qName == "" {
		if ns != "" && name != "" {
			qName = ns + "." + name
		} else {
			qName = name
		}
	}
	if name == "" {
		name = qName
	}
	if qName == "" {
		return CompositeDef{}, errors.New("component name or qualifiedName is required")
	}

	// Validate parameter definitions (strict types, no executable expressions)
	for i, p := range opts.ComponentParameters {
		if strings.TrimSpace(p.Name) == "" {
			return CompositeDef{}, fmt.Errorf("componentParameters[%d] requires a non-empty name", i)
		}
		switch strings.ToLower(strings.TrimSpace(p.Type)) {
		case "string", "number", "integer", "boolean", "color", "enum":
		default:
			return CompositeDef{}, fmt.Errorf("component parameter %q has unsupported type %q", p.Name, p.Type)
		}
		if p.Min != nil && p.Max != nil && *p.Min > *p.Max {
			return CompositeDef{}, fmt.Errorf("component parameter %q min (%v) > max (%v)", p.Name, *p.Min, *p.Max)
		}
	}

	// Capture member->slot mapping order from the source assembly group
	s.mu.RLock()
	srcGrp, ok := s.groups[groupID]
	if !ok {
		s.mu.RUnlock()
		return CompositeDef{}, fmt.Errorf("assembly group %q not found", groupID)
	}
	memberSlotNames := make([]string, len(srcGrp.Members))
	for i, m := range srcGrp.Members {
		for sName, sm := range srcGrp.Slots {
			if sm.Type == m.Type && sm.ID == m.ID {
				memberSlotNames[i] = sName
				break
			}
		}
	}
	// Reuse ComponentID if a definition with this QualifiedName already exists
	compID := strings.TrimSpace(opts.ComponentID)
	if compID == "" {
		for _, existing := range s.composites {
			if strings.EqualFold(existing.QualifiedName, qName) && existing.ComponentID != "" {
				compID = existing.ComponentID
				break
			}
		}
	}
	s.mu.RUnlock()

	def, err := s.CreateComponentFromSelection(nil, groupID, ComponentCreateOptions{
		ComponentID: compID,
		Version:     opts.Version,
		Name:        name,
		Description: opts.Description,
		Category:    opts.Category,
		Tags:        opts.Tags,
	})
	if err != nil {
		return CompositeDef{}, err
	}

	cw, ch := s.Canvas().Width, s.Canvas().Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}
	baseW := opts.BaseWidthPx
	if baseW <= 0 {
		baseW = math.Max(16, (def.WidthPct/100.0)*cw)
	}
	baseH := opts.BaseHeightPx
	if baseH <= 0 {
		baseH = math.Max(16, (def.HeightPct/100.0)*ch)
	}

	s.mu.Lock()
	stored := s.composites[def.ID]
	stored.Namespace = ns
	stored.QualifiedName = qName
	stored.BaseWidthPx = baseW
	stored.BaseHeightPx = baseH
	stored.AuthorCanvasW = cw
	stored.AuthorCanvasH = ch
	stored.SlotOrder = memberSlotNames
	stored.ComponentParameters = append([]ComponentParamDef(nil), opts.ComponentParameters...)
	stored.ContentHash = ComputeComponentContentHash(stored)
	s.composites[def.ID] = stored
	out := DeepCopyCompositeDef(stored)
	s.revision++
	s.mu.Unlock()

	return out, nil
}

// FindComponentByNameOrID looks up a CompositeDef by QualifiedName, ComponentID, local ID, or Name.
func (s *Scene) FindComponentByNameOrID(key string) (CompositeDef, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	target := strings.TrimSpace(key)
	for _, c := range s.composites {
		if c.QualifiedName == target || c.ComponentID == target || string(c.ID) == target || strings.EqualFold(c.Name, target) {
			return DeepCopyCompositeDef(c), true
		}
	}
	return CompositeDef{}, false
}

// ValidateComponentOverrides checks per-instance override values against the component's typed parameter schemas.
func ValidateComponentOverrides(def CompositeDef, overrides map[string]any) (map[string]any, error) {
	resolved := make(map[string]any, len(def.ComponentParameters))
	paramByName := make(map[string]ComponentParamDef, len(def.ComponentParameters))
	for _, p := range def.ComponentParameters {
		paramByName[p.Name] = p
		if p.Default != nil {
			resolved[p.Name] = p.Default
		}
	}
	for k, v := range overrides {
		p, ok := paramByName[k]
		if !ok {
			return nil, fmt.Errorf("unknown component parameter %q for component %q", k, def.QualifiedName)
		}
		if err := validateParamDefValue(p, v); err != nil {
			return nil, err
		}
		resolved[k] = v
	}
	return resolved, nil
}

func validateParamDefValue(p ComponentParamDef, v any) error {
	if v == nil {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(p.Type)) {
	case "string", "color":
		if _, ok := v.(string); !ok {
			return fmt.Errorf("parameter %q must be a string", p.Name)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("parameter %q must be a boolean", p.Name)
		}
	case "enum":
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("enum parameter %q must be a string", p.Name)
		}
		if len(p.Options) > 0 {
			found := false
			for _, opt := range p.Options {
				if opt == s {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("parameter %q value %q not in allowed options %v", p.Name, s, p.Options)
			}
		}
	case "number", "integer":
		num, ok := anyToFloat(v)
		if !ok || math.IsNaN(num) || math.IsInf(num, 0) {
			return fmt.Errorf("parameter %q must be a number", p.Name)
		}
		if p.Min != nil && num < *p.Min {
			return fmt.Errorf("parameter %q value %v is below minimum %v", p.Name, num, *p.Min)
		}
		if p.Max != nil && num > *p.Max {
			return fmt.Errorf("parameter %q value %v exceeds maximum %v", p.Name, num, *p.Max)
		}
	}
	return nil
}

// InstantiateParametricComponent creates a concrete Level-4 Component Instance at (xPct, yPct),
// remaps all named Slots to the newly cloned member objects, persists explicit InstanceOverrides,
// and applies all bound structural & visual properties deterministically.
func (s *Scene) InstantiateParametricComponent(qualifiedOrCompID, instanceName string, xPct, yPct float64, overrides map[string]any) (Group, error) {
	def, found := s.FindComponentByNameOrID(qualifiedOrCompID)
	if !found {
		return Group{}, fmt.Errorf("component %q not found in scene", qualifiedOrCompID)
	}
	resolved, err := ValidateComponentOverrides(def, overrides)
	if err != nil {
		return Group{}, err
	}

	offX := xPct - def.CenterXPct
	offY := yPct - def.CenterYPct
	grp, _, err := s.InstantiateComponent(def.ComponentID, instanceName, offX, offY, 1.0, 1.0)
	if err != nil {
		return Group{}, err
	}

	// Remap Slots from SlotOrder onto the newly instantiated group's concrete members
	// and align pixel-based LiteEffects relative to the placed instance centre on the target canvas.
	cw, ch := s.Canvas().Width, s.Canvas().Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}
	targetCenterX := (xPct / 100.0) * cw
	targetCenterY := (yPct / 100.0) * ch

	// Compute authored LiteEffect centroid from exact authoring canvas dimensions
	var authoredLiteCenterX, authoredLiteCenterY float64
	if def.AuthorCanvasW > 0 && def.AuthorCanvasH > 0 {
		authoredLiteCenterX = (def.CenterXPct / 100.0) * def.AuthorCanvasW
		authoredLiteCenterY = (def.CenterYPct / 100.0) * def.AuthorCanvasH
	} else if len(def.Payload.LiteEffects) > 0 {
		authoredLiteCenterX = def.Payload.LiteEffects[0].X
		authoredLiteCenterY = def.Payload.LiteEffects[0].Y
	}

	s.mu.Lock()
	stored := s.groups[grp.ID]
	stored.Slots = make(map[string]GroupMember, len(def.SlotOrder))
	liteIdx := 0
	for i, sName := range def.SlotOrder {
		if sName != "" && i < len(stored.Members) {
			stored.Slots[sName] = stored.Members[i]
		}
	}
	for _, m := range stored.Members {
		if m.Type == SelectionLite && liteIdx < len(def.Payload.LiteEffects) {
			if le, ok := s.liteEffects[m.ID]; ok {
				orig := def.Payload.LiteEffects[liteIdx]
				le.X = targetCenterX + (orig.X - authoredLiteCenterX)
				le.Y = targetCenterY + (orig.Y - authoredLiteCenterY)
				s.liteEffects[m.ID] = le
			}
			liteIdx++
		}
	}
	stored.InstanceOverrides = deepCopyMetadata(overrides)
	if stored.InstanceOverrides == nil {
		stored.InstanceOverrides = map[string]any{}
	}
	if stored.VersionPolicy == "" {
		stored.VersionPolicy = "follow_compatible"
	}
	s.groups[grp.ID] = stored
	s.mu.Unlock()

	if err := s.applyParametricBindings(grp.ID, def, resolved); err != nil {
		return Group{}, err
	}

	s.mu.RLock()
	out := DeepCopyGroup(s.groups[grp.ID])
	s.mu.RUnlock()
	return out, nil
}

// ApplyInstanceOverrides merges new per-instance overrides onto a single Component Instance
// without altering any sibling instances or the master Component Definition.
func (s *Scene) ApplyInstanceOverrides(groupID StringID, overrides map[string]any) (Group, error) {
	s.mu.RLock()
	grp, ok := s.groups[groupID]
	s.mu.RUnlock()
	if !ok {
		return Group{}, fmt.Errorf("component instance group %q not found", groupID)
	}
	def, found := s.FindComponentByNameOrID(grp.ComponentID)
	if !found {
		return Group{}, fmt.Errorf("component definition %q not found", grp.ComponentID)
	}

	mergedOverrides := deepCopyMetadata(grp.InstanceOverrides)
	if mergedOverrides == nil {
		mergedOverrides = make(map[string]any)
	}
	for k, v := range overrides {
		mergedOverrides[k] = v
	}
	resolved, err := ValidateComponentOverrides(def, mergedOverrides)
	if err != nil {
		return Group{}, err
	}

	s.mu.Lock()
	st := s.groups[groupID]
	st.InstanceOverrides = mergedOverrides
	s.groups[groupID] = st
	s.mu.Unlock()

	if err := s.applyParametricBindings(groupID, def, resolved); err != nil {
		return Group{}, err
	}
	s.RecordHistory()

	s.mu.RLock()
	out := DeepCopyGroup(s.groups[groupID])
	s.mu.RUnlock()
	return out, nil
}

// UpgradeComponentInstances upgrades all non-pinned instances of a component in the scene to newDef
// (e.g. v1.0.0 -> v1.1.0 with newly added decorative slots), preserving every instance's position,
// display name, InstanceID, and explicit InstanceOverrides!
func (s *Scene) UpgradeComponentInstances(qualifiedOrCompID string, newDef CompositeDef, force bool) ([]Group, ComponentUpgradeReport, error) {
	oldDef, hasOld := s.FindComponentByNameOrID(qualifiedOrCompID)
	if !hasOld {
		oldDef = CompositeDef{Version: "1.0.0"}
	}
	report := CheckComponentUpgradeCompatibility(oldDef, newDef)
	if !report.Compatible && !force {
		return nil, report, fmt.Errorf("incompatible component upgrade (%s -> %s): %s", report.OldVersion, report.NewVersion, strings.Join(report.BreakingChanges, "; "))
	}

	imported, err := s.ImportLibraryComponent(newDef)
	if err != nil {
		return nil, report, err
	}

	// Collect all matching non-pinned instance groups
	cw, ch := s.Canvas().Width, s.Canvas().Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}

	type targetInst struct {
		groupID    StringID
		name       string
		instanceID string
		cx, cy     float64
		overrides  map[string]any
	}
	var targets []targetInst
	s.mu.RLock()
	for _, gid := range s.groupIDs {
		g, ok := s.groups[gid]
		if !ok {
			continue
		}
		matches := (g.ComponentID != "" && g.ComponentID == imported.ComponentID) ||
			(oldDef.ComponentID != "" && g.ComponentID == oldDef.ComponentID)
		if !matches || strings.EqualFold(g.VersionPolicy, "pinned") {
			continue
		}
		targets = append(targets, targetInst{
			groupID:    g.ID,
			name:       g.Name,
			instanceID: g.InstanceID,
			overrides:  deepCopyMetadata(g.InstanceOverrides),
		})
	}
	s.mu.RUnlock()

	for i := range targets {
		minX, minY, maxX, maxY, bErr := s.ComputeGroupBounds(targets[i].groupID, cw, ch)
		if bErr == nil {
			targets[i].cx = (minX + maxX) / 2.0
			targets[i].cy = (minY + maxY) / 2.0
		} else {
			targets[i].cx, targets[i].cy = 50, 50
		}
	}

	upgraded := make([]Group, 0, len(targets))
	for _, t := range targets {
		_ = s.DeleteGroup(t.groupID, true)
		newGrp, err := s.InstantiateParametricComponent(imported.ComponentID, t.name, t.cx, t.cy, t.overrides)
		if err != nil {
			return upgraded, report, err
		}
		s.mu.Lock()
		if st, ok := s.groups[newGrp.ID]; ok {
			if t.instanceID != "" {
				st.InstanceID = t.instanceID
			}
			s.groups[newGrp.ID] = st
			newGrp = DeepCopyGroup(st)
		}
		s.mu.Unlock()
		upgraded = append(upgraded, newGrp)
	}

	s.RecordHistory()
	return upgraded, report, nil
}

func (s *Scene) applyParametricBindings(groupID StringID, def CompositeDef, resolved map[string]any) error {
	// 1. Handle whole-component width/height scaling first if bound to "component"
	var targetW, targetH float64
	for _, p := range def.ComponentParameters {
		val, ok := resolved[p.Name]
		if !ok {
			continue
		}
		for _, b := range p.Bindings {
			if b.Slot == "component" {
				if b.Property == "width" {
					if num, ok := anyToFloat(val); ok && num > 0 {
						targetW = num
					}
				}
				if b.Property == "height" {
					if num, ok := anyToFloat(val); ok && num > 0 {
						targetH = num
					}
				}
			}
		}
	}
	if (targetW > 0 && def.BaseWidthPx > 0) || (targetH > 0 && def.BaseHeightPx > 0) {
		sx, sy := 1.0, 1.0
		if targetW > 0 && def.BaseWidthPx > 0 {
			sx = targetW / def.BaseWidthPx
		}
		if targetH > 0 && def.BaseHeightPx > 0 {
			sy = targetH / def.BaseHeightPx
		}
		if math.Abs(sx-1.0) > 0.001 || math.Abs(sy-1.0) > 0.001 {
			s.scaleGroupMembers(groupID, sx, sy)
		}
	}

	// 2. Apply slot-level structural & visual bindings
	s.mu.Lock()
	defer s.mu.Unlock()

	grp, ok := s.groups[groupID]
	if !ok {
		return fmt.Errorf("group %q not found", groupID)
	}

	for _, p := range def.ComponentParameters {
		val, exists := resolved[p.Name]
		if !exists || val == nil {
			continue
		}
		for _, b := range p.Bindings {
			if b.Slot == "component" {
				continue
			}
			member, hasSlot := grp.Slots[b.Slot]
			if !hasSlot {
				continue
			}
			s.applyMemberBindingLocked(member, b.Property, val)
		}
	}
	s.revision++
	return nil
}

func (s *Scene) applyMemberBindingLocked(member GroupMember, prop string, val any) {
	switch member.Type {
	case SelectionNode:
		n, ok := s.nodes[member.ID]
		if !ok {
			return
		}
		switch prop {
		case "sides":
			if num, ok := anyToFloat(val); ok && n.Primitive != nil {
				sides := int(math.Round(num))
				if sides >= 3 && sides <= 64 {
					n.Primitive.Sides = sides
				}
			}
		case "width":
			if num, ok := anyToFloat(val); ok && num >= 8 {
				n.Width = num
			}
		case "height":
			if num, ok := anyToFloat(val); ok && num >= 8 {
				n.Height = num
			}
		case "fill", "color":
			if str, ok := val.(string); ok {
				n.Fill = str
				n.FillColor = str
			}
		case "stroke":
			if str, ok := val.(string); ok {
				n.Stroke = str
				n.StrokeColor = str
			}
		case "text":
			if str, ok := val.(string); ok {
				n.Text = str
				n.Label = str
			}
		case "opacity":
			if num, ok := anyToFloat(val); ok {
				n.Opacity = math.Max(0, math.Min(1, num))
			}
		case "visible":
			if b, ok := val.(bool); ok {
				cp := b
				n.Visible = &cp
			}
		case "play":
			if b, ok := val.(bool); ok {
				cp := b
				n.Play = &cp
			}
		}
		s.nodes[member.ID] = n

	case SelectionLite:
		le, ok := s.liteEffects[member.ID]
		if !ok {
			return
		}
		switch prop {
		case "sides":
			if num, ok := anyToFloat(val); ok {
				sides := int(math.Round(num))
				if sides >= 3 && sides <= 64 {
					le.Sides = sides
				}
			}
		case "value":
			if num, ok := anyToFloat(val); ok {
				cp := num
				le.Value = &cp
			}
		case "minValue", "min":
			if num, ok := anyToFloat(val); ok {
				cp := num
				le.MinValue = &cp
			}
		case "maxValue", "max":
			if num, ok := anyToFloat(val); ok {
				cp := num
				le.MaxValue = &cp
			}
		case "unit":
			if str, ok := val.(string); ok {
				le.Unit = str
			}
		case "text", "labelText":
			if str, ok := val.(string); ok {
				le.LabelText = str
			}
		case "color", "stroke":
			if str, ok := val.(string); ok {
				le.Color = str
			}
		case "bgColor":
			if str, ok := val.(string); ok {
				le.BgColor = str
			}
		case "speed", "duration":
			if num, ok := anyToFloat(val); ok && num > 0 {
				le.Speed = num
				le.Period = num
			}
		case "play":
			if b, ok := val.(bool); ok {
				cp := b
				le.Play = &cp
			}
		case "visible":
			if b, ok := val.(bool); ok {
				cp := b
				le.Visible = &cp
			}
		case "opacity":
			if num, ok := anyToFloat(val); ok {
				le.Opacity = math.Max(0, math.Min(1, num))
			}
		}
		s.liteEffects[member.ID] = le

	case SelectionGlow:
		g, ok := s.glows[member.ID]
		if !ok {
			return
		}
		switch prop {
		case "color":
			if str, ok := val.(string); ok {
				g.Color = str
			}
		case "visible":
			if b, ok := val.(bool); ok {
				cp := b
				g.Visible = &cp
			}
		case "play":
			if b, ok := val.(bool); ok {
				cp := b
				g.Play = &cp
			}
		case "opacity":
			if num, ok := anyToFloat(val); ok {
				g.Opacity = math.Max(0, math.Min(1, num))
			}
		}
		s.glows[member.ID] = g
	}
}

func anyToFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	default:
		return 0, false
	}
}
