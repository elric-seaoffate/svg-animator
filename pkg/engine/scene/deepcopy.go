package scene

import "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"

// deepCopyBoolPtr returns a new pointer with the copied boolean value.
func deepCopyBoolPtr(b *bool) *bool {
	if b == nil {
		return nil
	}
	v := *b
	return &v
}

// deepCopyAny recursively clones JSON-like maps and slices stored in extension metadata or default values.
func deepCopyAny(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case map[string]any:
		return deepCopyMetadata(val)
	case map[string]string:
		return deepCopyStringMap(val)
	case []any:
		cp := make([]any, len(val))
		for i, elem := range val {
			cp[i] = deepCopyAny(elem)
		}
		return cp
	case []string:
		return append([]string(nil), val...)
	case []float64:
		return append([]float64(nil), val...)
	case []int:
		return append([]int(nil), val...)
	default:
		return v
	}
}

// deepCopyMetadata returns a recursive deep copy of the metadata map (extension data).
func deepCopyMetadata(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	cp := make(map[string]any, len(m))
	for k, v := range m {
		cp[k] = deepCopyAny(v)
	}
	return cp
}

// deepCopyStringMap returns an isolated copy of a string->string map.
func deepCopyStringMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

// DeepCopyTheme creates an isolated deep copy of ThemeConfig.
func DeepCopyTheme(t *ThemeConfig) *ThemeConfig {
	if t == nil {
		return nil
	}
	return &ThemeConfig{
		Name:              t.Name,
		Version:           t.Version,
		Palette:           deepCopyStringMap(t.Palette),
		Typography:        deepCopyStringMap(t.Typography),
		Spacing:           deepCopyStringMap(t.Spacing),
		Radii:             deepCopyStringMap(t.Radii),
		AnimationDefaults: deepCopyStringMap(t.AnimationDefaults),
	}
}

// DeepCopyNode creates an isolated deep copy of a Node.
func DeepCopyNode(n Node) Node {
	cp := n
	cp.Play = deepCopyBoolPtr(n.Play)
	cp.Visible = deepCopyBoolPtr(n.Visible)
	cp.Metadata = deepCopyMetadata(n.Metadata)
	cp.TokenBindings = deepCopyStringMap(n.TokenBindings)
	if n.Primitive != nil {
		pr := *n.Primitive
		if n.Primitive.Points != nil {
			pr.Points = make([]geometry.Point, len(n.Primitive.Points))
			copy(pr.Points, n.Primitive.Points)
		}
		if n.Primitive.Segments != nil {
			pr.Segments = make([]geometry.BezierSegment, len(n.Primitive.Segments))
			copy(pr.Segments, n.Primitive.Segments)
		}
		if n.Primitive.Anchors != nil {
			pr.Anchors = make([]geometry.BezierAnchor, len(n.Primitive.Anchors))
			copy(pr.Anchors, n.Primitive.Anchors)
		}
		if n.Primitive.BooleanSource != nil {
			bs := *n.Primitive.BooleanSource
			pr.BooleanSource = &bs
		}
		cp.Primitive = &pr
	}
	return cp
}

// DeepCopyFlow creates an isolated deep copy of a Flow.
func DeepCopyFlow(f Flow) Flow {
	cp := f
	if f.Nodes != nil {
		cp.Nodes = make([]geometry.Point, len(f.Nodes))
		copy(cp.Nodes, f.Nodes)
	}
	cp.Play = deepCopyBoolPtr(f.Play)
	cp.Visible = deepCopyBoolPtr(f.Visible)
	cp.Metadata = deepCopyMetadata(f.Metadata)
	return cp
}

// DeepCopyGlow creates an isolated deep copy of a Glow.
func DeepCopyGlow(g Glow) Glow {
	cp := g
	cp.Play = deepCopyBoolPtr(g.Play)
	cp.Visible = deepCopyBoolPtr(g.Visible)
	cp.Metadata = deepCopyMetadata(g.Metadata)
	return cp
}

// DeepCopyRipple creates an isolated deep copy of a Ripple.
func DeepCopyRipple(r Ripple) Ripple {
	cp := r
	cp.Play = deepCopyBoolPtr(r.Play)
	cp.Visible = deepCopyBoolPtr(r.Visible)
	cp.Metadata = deepCopyMetadata(r.Metadata)
	return cp
}

// DeepCopyGroupPropertyMapping creates an isolated deep copy of a GroupPropertyMapping.
func DeepCopyGroupPropertyMapping(m GroupPropertyMapping) GroupPropertyMapping {
	cp := m
	cp.Default = deepCopyAny(m.Default)
	cp.Min = deepCopyFloatPtr(m.Min)
	cp.Max = deepCopyFloatPtr(m.Max)
	cp.Step = deepCopyFloatPtr(m.Step)
	if m.Options != nil {
		cp.Options = make([]string, len(m.Options))
		copy(cp.Options, m.Options)
	}
	if m.Targets != nil {
		cp.Targets = make([]GroupTargetBinding, len(m.Targets))
		copy(cp.Targets, m.Targets)
	}
	return cp
}

// DeepCopyGroup creates an isolated deep copy of a Group.
func DeepCopyGroup(g Group) Group {
	cp := g
	if g.Members != nil {
		cp.Members = make([]GroupMember, len(g.Members))
		copy(cp.Members, g.Members)
	}
	if g.Slots != nil {
		cp.Slots = make(map[string]GroupMember, len(g.Slots))
		for k, v := range g.Slots {
			cp.Slots[k] = v
		}
	}
	if g.LayoutAnchors != nil {
		cp.LayoutAnchors = make(map[string]AssemblyAnchor, len(g.LayoutAnchors))
		for k, v := range g.LayoutAnchors {
			cp.LayoutAnchors[k] = v
		}
	}
	cp.InstanceOverrides = deepCopyMetadata(g.InstanceOverrides)
	if g.ChildGroupIDs != nil {
		cp.ChildGroupIDs = append([]StringID(nil), g.ChildGroupIDs...)
	}
	if g.Mappings != nil {
		cp.Mappings = make([]GroupPropertyMapping, len(g.Mappings))
		for i, m := range g.Mappings {
			cp.Mappings[i] = DeepCopyGroupPropertyMapping(m)
		}
	}
	cp.Visible = deepCopyBoolPtr(g.Visible)
	cp.Metadata = deepCopyMetadata(g.Metadata)
	return cp
}

// DeepCopyImage creates an isolated deep copy of an Image.
func DeepCopyImage(img Image) Image {
	cp := img
	if img.Crop != nil {
		c := *img.Crop
		cp.Crop = &c
	}
	if img.Clip != nil {
		c := *img.Clip
		cp.Clip = &c
	}
	if img.CropVersions != nil {
		cp.CropVersions = make([]CropVersion, len(img.CropVersions))
		copy(cp.CropVersions, img.CropVersions)
	}
	cp.Visible = deepCopyBoolPtr(img.Visible)
	cp.Metadata = deepCopyMetadata(img.Metadata)
	return cp
}

// DeepCopyBackground creates an isolated deep copy of BackgroundConfig.
func DeepCopyBackground(bg *BackgroundConfig) *BackgroundConfig {
	if bg == nil {
		return nil
	}
	cp := *bg
	if bg.Crop != nil {
		c := *bg.Crop
		cp.Crop = &c
	}
	if bg.CropVersions != nil {
		cp.CropVersions = make([]BackgroundCropVersion, len(bg.CropVersions))
		copy(cp.CropVersions, bg.CropVersions)
	}
	return &cp
}

// DeepCopyLayerEntry creates an isolated deep copy of a LayerEntry.
func DeepCopyLayerEntry(l LayerEntry) LayerEntry {
	cp := l
	cp.Visible = deepCopyBoolPtr(l.Visible)
	cp.Locked = deepCopyBoolPtr(l.Locked)
	return cp
}

// DeepCopySelection creates an isolated deep copy of SelectionState.
func DeepCopySelection(sel SelectionState) SelectionState {
	cp := sel
	if sel.Items != nil {
		cp.Items = make([]SelectionItem, len(sel.Items))
		copy(cp.Items, sel.Items)
	}
	return cp
}

func deepCopyFloatPtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// DeepCopyLiteEffect creates an isolated deep copy of a LiteEffect.
func DeepCopyLiteEffect(l LiteEffect) LiteEffect {
	cp := l
	cp.Metadata = deepCopyMetadata(l.Metadata)
	cp.MaintainAspectRatio = deepCopyBoolPtr(l.MaintainAspectRatio)
	cp.ShowGuide = deepCopyBoolPtr(l.ShowGuide)
	cp.Visible = deepCopyBoolPtr(l.Visible)
	cp.Value = deepCopyFloatPtr(l.Value)
	cp.MinValue = deepCopyFloatPtr(l.MinValue)
	cp.MaxValue = deepCopyFloatPtr(l.MaxValue)
	cp.WarnThreshold = deepCopyFloatPtr(l.WarnThreshold)
	cp.CritThreshold = deepCopyFloatPtr(l.CritThreshold)
	cp.BgOpacity = deepCopyFloatPtr(l.BgOpacity)
	cp.WordWrap = deepCopyBoolPtr(l.WordWrap)
	cp.LockOnOff = deepCopyBoolPtr(l.LockOnOff)
	cp.TypeRepeat = deepCopyBoolPtr(l.TypeRepeat)
	cp.Play = deepCopyBoolPtr(l.Play)
	cp.TokenBindings = deepCopyStringMap(l.TokenBindings)
	if l.Thresholds != nil {
		cp.Thresholds = make([]GaugeThresholdBand, len(l.Thresholds))
		copy(cp.Thresholds, l.Thresholds)
	}
	if l.Points != nil {
		cp.Points = make([]geometry.Point, len(l.Points))
		copy(cp.Points, l.Points)
	}
	if l.Bends != nil {
		cp.Bends = make([]float64, len(l.Bends))
		copy(cp.Bends, l.Bends)
	}
	return cp
}

// DeepCopyClipboardPayload creates an isolated deep copy of a ClipboardPayload.
func DeepCopyClipboardPayload(p ClipboardPayload) ClipboardPayload {
	cp := p
	if p.Nodes != nil {
		cp.Nodes = make([]Node, len(p.Nodes))
		for i, n := range p.Nodes {
			cp.Nodes[i] = DeepCopyNode(n)
		}
	}
	if p.Flows != nil {
		cp.Flows = make([]Flow, len(p.Flows))
		for i, f := range p.Flows {
			cp.Flows[i] = DeepCopyFlow(f)
		}
	}
	if p.Glows != nil {
		cp.Glows = make([]Glow, len(p.Glows))
		for i, g := range p.Glows {
			cp.Glows[i] = DeepCopyGlow(g)
		}
	}
	if p.Ripples != nil {
		cp.Ripples = make([]Ripple, len(p.Ripples))
		for i, r := range p.Ripples {
			cp.Ripples[i] = DeepCopyRipple(r)
		}
	}
	if p.Images != nil {
		cp.Images = make([]Image, len(p.Images))
		for i, img := range p.Images {
			cp.Images[i] = DeepCopyImage(img)
		}
	}
	if p.LiteEffects != nil {
		cp.LiteEffects = make([]LiteEffect, len(p.LiteEffects))
		for i, le := range p.LiteEffects {
			cp.LiteEffects[i] = DeepCopyLiteEffect(le)
		}
	}
	if p.Groups != nil {
		cp.Groups = make([]Group, len(p.Groups))
		for i, g := range p.Groups {
			cp.Groups[i] = DeepCopyGroup(g)
		}
	}
	if p.Parameters != nil {
		cp.Parameters = DeepCopyWidgetParameters(p.Parameters)
	}
	return cp
}

// DeepCopyCompositeDef creates an isolated deep copy of a CompositeDef.
func DeepCopyCompositeDef(c CompositeDef) CompositeDef {
	cp := c
	cp.Payload = DeepCopyClipboardPayload(c.Payload)
	if c.Mappings != nil {
		cp.Mappings = make([]GroupPropertyMapping, len(c.Mappings))
		for i, m := range c.Mappings {
			cp.Mappings[i] = DeepCopyGroupPropertyMapping(m)
		}
	}
	if c.Tags != nil {
		cp.Tags = append([]string(nil), c.Tags...)
	}
	if c.Parameters != nil {
		cp.Parameters = DeepCopyWidgetParameters(c.Parameters)
	}
	if c.Dependencies != nil {
		cp.Dependencies = append([]ComponentDepRef(nil), c.Dependencies...)
	}
	if c.SlotOrder != nil {
		cp.SlotOrder = append([]string(nil), c.SlotOrder...)
	}
	if c.LayoutAnchors != nil {
		cp.LayoutAnchors = make(map[string]AssemblyAnchor, len(c.LayoutAnchors))
		for k, v := range c.LayoutAnchors {
			cp.LayoutAnchors[k] = v
		}
	}
	if c.ChildComponents != nil {
		cp.ChildComponents = make([]NestedComponentSlot, len(c.ChildComponents))
		for i, ch := range c.ChildComponents {
			chCopy := ch
			if ch.Anchor != nil {
				a := *ch.Anchor
				chCopy.Anchor = &a
			}
			chCopy.ParamBindings = deepCopyStringMap(ch.ParamBindings)
			chCopy.DefaultOverrides = deepCopyMetadata(ch.DefaultOverrides)
			cp.ChildComponents[i] = chCopy
		}
	}
	if c.AnimationPresets != nil {
		cp.AnimationPresets = make([]ComponentAnimationPreset, len(c.AnimationPresets))
		for i, ap := range c.AnimationPresets {
			apCopy := ap
			if ap.Actions != nil {
				apCopy.Actions = make([]ComponentSlotAnimAction, len(ap.Actions))
				for j, act := range ap.Actions {
					actCopy := act
					actCopy.Play = deepCopyBoolPtr(act.Play)
					actCopy.Speed = deepCopyFloatPtr(act.Speed)
					actCopy.Opacity = deepCopyFloatPtr(act.Opacity)
					apCopy.Actions[j] = actCopy
				}
			}
			cp.AnimationPresets[i] = apCopy
		}
	}
	if c.ComponentParameters != nil {
		cp.ComponentParameters = make([]ComponentParamDef, len(c.ComponentParameters))
		for i, p := range c.ComponentParameters {
			pCopy := p
			pCopy.Default = deepCopyAny(p.Default)
			pCopy.Min = deepCopyFloatPtr(p.Min)
			pCopy.Max = deepCopyFloatPtr(p.Max)
			if p.Options != nil {
				pCopy.Options = append([]string(nil), p.Options...)
			}
			if p.Bindings != nil {
				pCopy.Bindings = append([]ComponentSlotBinding(nil), p.Bindings...)
			}
			cp.ComponentParameters[i] = pCopy
		}
	}
	return cp
}

// DeepCopyCamera creates an isolated deep copy of CameraConfig.
func DeepCopyCamera(c CameraConfig) CameraConfig {
	cp := c
	cp.ClampToCanvas = deepCopyBoolPtr(c.ClampToCanvas)
	if c.Stops != nil {
		cp.Stops = make([]CameraStop, len(c.Stops))
		copy(cp.Stops, c.Stops)
	}
	return cp
}

// DeepCopyOptical creates an isolated deep copy of OpticalConfig.
func DeepCopyOptical(opt OpticalConfig) OpticalConfig {
	cp := opt
	if opt.Stops != nil {
		cp.Stops = make([]OpticalStop, len(opt.Stops))
		copy(cp.Stops, opt.Stops)
	}
	if opt.Coord != nil {
		coordCopy := *opt.Coord
		cp.Coord = &coordCopy
	}
	return cp
}

// DeepCopySnapshot creates a complete, deeply isolated copy of a Snapshot.
func DeepCopySnapshot(snap Snapshot) Snapshot {
	cp := snap
	cp.Background = DeepCopyBackground(snap.Background)
	cp.Camera = DeepCopyCamera(snap.Camera)
	cp.Optical = DeepCopyOptical(snap.Optical)
	cp.Presentation = DeepCopyPresentation(snap.Presentation)
	cp.Theme = DeepCopyTheme(snap.Theme)

	if snap.Nodes != nil {
		cp.Nodes = make([]Node, len(snap.Nodes))
		for i, n := range snap.Nodes {
			cp.Nodes[i] = DeepCopyNode(n)
		}
	} else {
		cp.Nodes = make([]Node, 0)
	}

	if snap.Flows != nil {
		cp.Flows = make([]Flow, len(snap.Flows))
		for i, f := range snap.Flows {
			cp.Flows[i] = DeepCopyFlow(f)
		}
	} else {
		cp.Flows = make([]Flow, 0)
	}

	if snap.Glows != nil {
		cp.Glows = make([]Glow, len(snap.Glows))
		for i, g := range snap.Glows {
			cp.Glows[i] = DeepCopyGlow(g)
		}
	} else {
		cp.Glows = make([]Glow, 0)
	}

	if snap.Ripples != nil {
		cp.Ripples = make([]Ripple, len(snap.Ripples))
		for i, r := range snap.Ripples {
			cp.Ripples[i] = DeepCopyRipple(r)
		}
	} else {
		cp.Ripples = make([]Ripple, 0)
	}

	if snap.Groups != nil {
		cp.Groups = make([]Group, len(snap.Groups))
		for i, g := range snap.Groups {
			cp.Groups[i] = DeepCopyGroup(g)
		}
	} else {
		cp.Groups = make([]Group, 0)
	}

	if snap.Composites != nil {
		cp.Composites = make([]CompositeDef, len(snap.Composites))
		for i, c := range snap.Composites {
			cp.Composites[i] = DeepCopyCompositeDef(c)
		}
	} else {
		cp.Composites = make([]CompositeDef, 0)
	}

	if snap.Images != nil {
		cp.Images = make([]Image, len(snap.Images))
		for i, img := range snap.Images {
			cp.Images[i] = DeepCopyImage(img)
		}
	} else {
		cp.Images = make([]Image, 0)
	}

	if snap.LiteEffects != nil {
		cp.LiteEffects = make([]LiteEffect, len(snap.LiteEffects))
		for i, le := range snap.LiteEffects {
			cp.LiteEffects[i] = DeepCopyLiteEffect(le)
		}
	} else {
		cp.LiteEffects = make([]LiteEffect, 0)
	}

	if snap.Layers != nil {
		cp.Layers = make([]LayerEntry, len(snap.Layers))
		for i, l := range snap.Layers {
			cp.Layers[i] = DeepCopyLayerEntry(l)
		}
	} else {
		cp.Layers = make([]LayerEntry, 0)
	}

	if snap.Parameters != nil {
		cp.Parameters = DeepCopyWidgetParameters(snap.Parameters)
	} else {
		cp.Parameters = make([]WidgetParameter, 0)
	}

	return cp
}

// DeepCopyWidgetParameter returns an isolated deep copy of a WidgetParameter including
// its pointer constraints (Min/Max/Step), Options slice, Default value, and Targets bindings slice.
func DeepCopyWidgetParameter(p WidgetParameter) WidgetParameter {
	pCopy := p
	pCopy.Default = deepCopyAny(p.Default)
	if p.Min != nil {
		v := *p.Min
		pCopy.Min = &v
	}
	if p.Max != nil {
		v := *p.Max
		pCopy.Max = &v
	}
	if p.Step != nil {
		v := *p.Step
		pCopy.Step = &v
	}
	if p.Options != nil {
		pCopy.Options = append([]string(nil), p.Options...)
	}
	if p.Targets != nil {
		pCopy.Targets = make([]WidgetTargetBinding, len(p.Targets))
		for i, tb := range p.Targets {
			tbCopy := tb
			tbCopy.Value = deepCopyAny(tb.Value)
			pCopy.Targets[i] = tbCopy
		}
	}
	return pCopy
}

// DeepCopyWidgetParameters returns a deep-copied slice of WidgetParameter definitions.
func DeepCopyWidgetParameters(params []WidgetParameter) []WidgetParameter {
	if params == nil {
		return nil
	}
	out := make([]WidgetParameter, len(params))
	for i, p := range params {
		out[i] = DeepCopyWidgetParameter(p)
	}
	return out
}
