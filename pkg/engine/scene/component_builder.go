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
	ComponentID         string                     `json:"componentId,omitempty"`
	Namespace           string                     `json:"namespace,omitempty"`
	Name                string                     `json:"name"`
	QualifiedName       string                     `json:"qualifiedName,omitempty"`
	Version             string                     `json:"version,omitempty"`
	Description         string                     `json:"description,omitempty"`
	Category            string                     `json:"category,omitempty"`
	Tags                []string                   `json:"tags,omitempty"`
	BaseWidthPx         float64                    `json:"baseWidthPx,omitempty"`
	BaseHeightPx        float64                    `json:"baseHeightPx,omitempty"`
	ComponentParameters []ComponentParamDef        `json:"componentParameters,omitempty"`
	LayoutAnchors       map[string]AssemblyAnchor  `json:"layoutAnchors,omitempty"`
	ChildComponents     []NestedComponentSlot      `json:"childComponents,omitempty"`
	AnimationPresets    []ComponentAnimationPreset `json:"animationPresets,omitempty"`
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
	s.recordHistoryIfEnabledLocked()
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

	// Capture member->slot mapping order & layout anchors safely under RLock
	s.mu.RLock()
	rawSrcGrp, ok := s.groups[groupID]
	if !ok {
		s.mu.RUnlock()
		return CompositeDef{}, fmt.Errorf("assembly group %q not found", groupID)
	}
	srcGrp := DeepCopyGroup(rawSrcGrp)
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

	// Copy layout anchors from source group plus any explicit opts overrides
	mergedAnchors := make(map[string]AssemblyAnchor)
	for k, a := range srcGrp.LayoutAnchors {
		mergedAnchors[k] = a
	}
	for k, a := range opts.LayoutAnchors {
		if a.Slot == "" {
			a.Slot = k
		}
		mergedAnchors[k] = a
	}

	s.mu.Lock()
	stored, exists := s.composites[def.ID]
	if !exists {
		s.mu.Unlock()
		return CompositeDef{}, fmt.Errorf("component definition %q not found", def.ID)
	}
	stored.Namespace = ns
	stored.QualifiedName = qName
	stored.BaseWidthPx = baseW
	stored.BaseHeightPx = baseH
	stored.AuthorCanvasW = cw
	stored.AuthorCanvasH = ch
	stored.SlotOrder = memberSlotNames
	if len(opts.ComponentParameters) > 0 {
		stored.ComponentParameters = make([]ComponentParamDef, len(opts.ComponentParameters))
		for i, p := range opts.ComponentParameters {
			pCopy := p
			pCopy.Default = deepCopyAny(p.Default)
			pCopy.Min = deepCopyFloatPtr(p.Min)
			pCopy.Max = deepCopyFloatPtr(p.Max)
			if len(p.Options) > 0 {
				pCopy.Options = append([]string(nil), p.Options...)
			}
			if len(p.Bindings) > 0 {
				pCopy.Bindings = append([]ComponentSlotBinding(nil), p.Bindings...)
			}
			stored.ComponentParameters[i] = pCopy
		}
	} else {
		stored.ComponentParameters = nil
	}
	if len(mergedAnchors) > 0 {
		stored.LayoutAnchors = mergedAnchors
	}
	if len(opts.AnimationPresets) > 0 {
		stored.AnimationPresets = make([]ComponentAnimationPreset, len(opts.AnimationPresets))
		for i, ap := range opts.AnimationPresets {
			apCopy := ap
			if len(ap.Actions) > 0 {
				apCopy.Actions = append([]ComponentSlotAnimAction(nil), ap.Actions...)
			}
			stored.AnimationPresets[i] = apCopy
		}
	}
	stored.ContentHash = ComputeComponentContentHash(stored)
	s.composites[def.ID] = stored
	out := DeepCopyCompositeDef(stored)
	s.revision++
	s.mu.Unlock()

	for _, child := range opts.ChildComponents {
		updatedDef, cErr := s.AttachNestedChildComponent(out.ComponentID, child)
		if cErr != nil {
			return CompositeDef{}, cErr
		}
		out = updatedDef
	}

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
	childSlots := make(map[string]bool, len(def.ChildComponents))
	for _, cc := range def.ChildComponents {
		childSlots[cc.Slot] = true
	}
	for k, v := range overrides {
		// Allow dotted nested child slot overrides ("childSlot.paramName") validated when child is instantiated
		if dot := strings.Index(k, "."); dot > 0 && childSlots[k[:dot]] {
			resolved[k] = v
			continue
		}
		if k == "animationState" {
			if _, ok := v.(string); !ok {
				return nil, fmt.Errorf("parameter %q must be a string", k)
			}
			resolved[k] = v
			continue
		}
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
// remaps all named Slots to the newly cloned member objects, materializes any nested ChildComponents
// (up to MaxComponentNestingDepth), persists explicit InstanceOverrides, and applies all bound properties deterministically.
func (s *Scene) InstantiateParametricComponent(qualifiedOrCompID, instanceName string, xPct, yPct float64, overrides map[string]any) (Group, error) {
	return s.instantiateParametricComponentDepth(qualifiedOrCompID, instanceName, xPct, yPct, overrides, 0)
}

func (s *Scene) instantiateParametricComponentDepth(qualifiedOrCompID, instanceName string, xPct, yPct float64, overrides map[string]any, depth int) (Group, error) {
	if depth > MaxComponentNestingDepth {
		return Group{}, fmt.Errorf("component nesting depth exceeded maximum (%d)", MaxComponentNestingDepth)
	}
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

	var errResurrect error
	var storedName string
	func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		stored, exists := s.groups[grp.ID]
		if !exists {
			errResurrect = fmt.Errorf("group %q was concurrently removed during instantiation", grp.ID)
			return
		}
		storedName = stored.Name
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
		if len(def.LayoutAnchors) > 0 {
			stored.LayoutAnchors = make(map[string]AssemblyAnchor, len(def.LayoutAnchors))
			for k, a := range def.LayoutAnchors {
				stored.LayoutAnchors[k] = a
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
	}()
	if errResurrect != nil {
		return Group{}, errResurrect
	}

	if err := s.applyParametricBindings(grp.ID, def, resolved); err != nil {
		return Group{}, err
	}

	// Materialize nested ChildComponents (Stage 23)
	if len(def.ChildComponents) > 0 {
		childIDs := make([]StringID, 0, len(def.ChildComponents))
		for _, cc := range def.ChildComponents {
			childOv := deepCopyMetadata(cc.DefaultOverrides)
			if childOv == nil {
				childOv = make(map[string]any)
			}
			// Apply parent -> child parameter forwarding
			for childParam, parentParam := range cc.ParamBindings {
				if pVal, ok := resolved[parentParam]; ok {
					childOv[childParam] = pVal
				}
			}
			// Apply explicit dotted overrides ("childSlot.paramName") with highest precedence
			prefix := cc.Slot + "."
			for k, v := range overrides {
				if strings.HasPrefix(k, prefix) {
					childOv[strings.TrimPrefix(k, prefix)] = v
				}
			}

			childXPct := ((targetCenterX + cc.X) / cw) * 100.0
			childYPct := ((targetCenterY + cc.Y) / ch) * 100.0
			childName := fmt.Sprintf("%s-%s", defaultNonEmpty(storedName, string(grp.ID)), cc.Slot)
			childGrp, cErr := s.instantiateParametricComponentDepth(cc.ComponentRef, childName, childXPct, childYPct, childOv, depth+1)
			if cErr != nil {
				return Group{}, fmt.Errorf("instantiating nested child %q (%s): %w", cc.Slot, cc.ComponentRef, cErr)
			}
			if cc.Width >= 16 && cc.Height >= 16 {
				if resized, rErr := s.ResizeComponentInstance(childGrp.ID, cc.Width, cc.Height); rErr == nil {
					childGrp = resized
				}
			}
			s.mu.Lock()
			if cg, ok := s.groups[childGrp.ID]; ok {
				cg.ParentGroupID = grp.ID
				if cg.Metadata == nil {
					cg.Metadata = make(map[string]any)
				}
				cg.Metadata["nestedSlot"] = cc.Slot
				s.groups[childGrp.ID] = cg
			}
			s.mu.Unlock()
			childIDs = append(childIDs, childGrp.ID)
		}
		s.mu.Lock()
		if pg, ok := s.groups[grp.ID]; ok {
			pg.ChildGroupIDs = childIDs
			s.groups[grp.ID] = pg
		}
		s.mu.Unlock()
	}

	// Apply active animation state if explicitly provided in overrides
	if animState, ok := resolved["animationState"].(string); ok && strings.TrimSpace(animState) != "" {
		if _, aErr := s.SetComponentInstanceAnimationState(grp.ID, animState); aErr != nil {
			return Group{}, aErr
		}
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

	mergedOverrides := deepCopyMetadata(grp.InstanceOverrides)
	if mergedOverrides == nil {
		mergedOverrides = make(map[string]any)
	}
	for k, v := range overrides {
		mergedOverrides[k] = deepCopyAny(v)
	}
	resolved, err := ValidateComponentOverrides(def, mergedOverrides)
	if err != nil {
		return Group{}, err
	}

	if err := s.applyParametricBindings(groupID, def, resolved); err != nil {
		return Group{}, err
	}

	var updatedGrp Group
	var notFound bool
	func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		st, stillExists := s.groups[groupID]
		if !stillExists {
			notFound = true
			return
		}
		st.InstanceOverrides = deepCopyMetadata(mergedOverrides)
		s.groups[groupID] = st
		updatedGrp = DeepCopyGroup(st)
	}()
	if notFound {
		return Group{}, fmt.Errorf("component instance group %q not found", groupID)
	}
	_ = updatedGrp

	// Forward updated ParamBindings and dotted child overrides to concrete nested child instances (Stage 23)
	if len(def.ChildComponents) > 0 && len(grp.ChildGroupIDs) > 0 {
		for _, cid := range grp.ChildGroupIDs {
			s.mu.RLock()
			rawCG, cok := s.groups[cid]
			var cg Group
			if cok {
				cg = DeepCopyGroup(rawCG)
			}
			s.mu.RUnlock()
			if !cok || cg.Metadata == nil {
				continue
			}
			slotName, _ := cg.Metadata["nestedSlot"].(string)
			for _, cc := range def.ChildComponents {
				if cc.Slot != slotName {
					continue
				}
				childDelta := make(map[string]any)
				for childParam, parentParam := range cc.ParamBindings {
					if _, changed := overrides[parentParam]; changed {
						childDelta[childParam] = resolved[parentParam]
					}
				}
				prefix := cc.Slot + "."
				for k, v := range overrides {
					if strings.HasPrefix(k, prefix) {
						childDelta[strings.TrimPrefix(k, prefix)] = v
					}
				}
				if len(childDelta) > 0 {
					if _, cErr := s.ApplyInstanceOverrides(cid, childDelta); cErr != nil {
						return Group{}, cErr
					}
				}
			}
		}
	}

	if animState, ok := overrides["animationState"].(string); ok && strings.TrimSpace(animState) != "" {
		if _, aErr := s.SetComponentInstanceAnimationState(groupID, animState); aErr != nil {
			return Group{}, aErr
		}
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
		groupID       StringID
		parentGroupID StringID
		nestedSlot    string
		childGroupIDs []StringID
		name          string
		instanceID    string
		animState     string
		cx, cy        float64
		curW, curH    float64
		overrides     map[string]any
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
		nSlot := ""
		var curW, curH float64
		if g.Metadata != nil {
			if sStr, ok := g.Metadata["nestedSlot"].(string); ok {
				nSlot = sStr
			}
			if wv, ok := anyToFloat(g.Metadata["currentWidthPx"]); ok {
				curW = wv
			}
			if hv, ok := anyToFloat(g.Metadata["currentHeightPx"]); ok {
				curH = hv
			}
		}
		targets = append(targets, targetInst{
			groupID:       g.ID,
			parentGroupID: g.ParentGroupID,
			nestedSlot:    nSlot,
			childGroupIDs: append([]StringID(nil), g.ChildGroupIDs...),
			name:          g.Name,
			instanceID:    g.InstanceID,
			animState:     g.ActiveAnimationState,
			curW:          curW,
			curH:          curH,
			overrides:     deepCopyMetadata(g.InstanceOverrides),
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
		// Cleanly delete any nested child groups owned by this target before re-instantiating
		for _, oldChildID := range t.childGroupIDs {
			_ = s.DeleteGroup(oldChildID, true)
		}
		_ = s.DeleteGroup(t.groupID, true)
		newGrp, err := s.InstantiateParametricComponent(imported.ComponentID, t.name, t.cx, t.cy, t.overrides)
		if err != nil {
			return upgraded, report, err
		}
		if t.curW >= 16 && t.curH >= 16 {
			if resized, rErr := s.ResizeComponentInstance(newGrp.ID, t.curW, t.curH); rErr == nil {
				newGrp = resized
			}
		}
		if t.animState != "" {
			if styled, aErr := s.SetComponentInstanceAnimationState(newGrp.ID, t.animState); aErr == nil {
				newGrp = styled
			}
		}
		s.mu.Lock()
		if st, ok := s.groups[newGrp.ID]; ok {
			if t.instanceID != "" {
				st.InstanceID = t.instanceID
			}
			if t.parentGroupID != "" {
				st.ParentGroupID = t.parentGroupID
				if st.Metadata == nil {
					st.Metadata = make(map[string]any)
				}
				if t.nestedSlot != "" {
					st.Metadata["nestedSlot"] = t.nestedSlot
				}
				// Re-link parent's ChildGroupIDs slice from old t.groupID -> newGrp.ID
				if pg, pok := s.groups[t.parentGroupID]; pok {
					replaced := false
					for idx, cid := range pg.ChildGroupIDs {
						if cid == t.groupID {
							pg.ChildGroupIDs[idx] = newGrp.ID
							replaced = true
							break
						}
					}
					if !replaced {
						pg.ChildGroupIDs = append(pg.ChildGroupIDs, newGrp.ID)
					}
					s.groups[t.parentGroupID] = pg
				}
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
		// ADV-B-08: Atomically read currentWidthPx/currentHeightPx and claim the new target dimensions
		// under a single s.mu.Lock() so concurrent ApplyInstanceOverrides calls cannot both compute sx > 1 and double-scale.
		sx, sy := 1.0, 1.0
		func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			curGrp, ok := s.groups[groupID]
			if !ok {
				return
			}
			curW := def.BaseWidthPx
			curH := def.BaseHeightPx
			if curGrp.Metadata != nil {
				if cw, ok := anyToFloat(curGrp.Metadata["currentWidthPx"]); ok && cw > 0 {
					curW = cw
				}
				if ch, ok := anyToFloat(curGrp.Metadata["currentHeightPx"]); ok && ch > 0 {
					curH = ch
				}
			}
			if targetW > 0 && curW > 0 {
				sx = targetW / curW
			}
			if targetH > 0 && curH > 0 {
				sy = targetH / curH
			}
			if curGrp.Metadata == nil {
				curGrp.Metadata = make(map[string]any)
			}
			if targetW > 0 {
				curGrp.Metadata["currentWidthPx"] = targetW
			}
			if targetH > 0 {
				curGrp.Metadata["currentHeightPx"] = targetH
			}
			s.groups[groupID] = curGrp
		}()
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
