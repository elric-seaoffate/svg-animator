package scene

import (
	"fmt"
	"strings"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

// ApplyAIPlanResult reports the outcome of an atomic, undoable Stage 21-M2 plan execution.
type ApplyAIPlanResult struct {
	Applied          bool              `json:"applied"`
	AppliedActions   int               `json:"appliedActions"`
	PreviousRevision int64             `json:"previousRevision"`
	NewRevision      int64             `json:"newRevision"`
	CreatedIDs       map[string]string `json:"createdIds,omitempty"`
	Summary          string            `json:"summary"`
}

// ApplyAIPlan validates and executes a Stage 21 AI Plan atomically against the Go Scene.
//
// Safety invariants:
//  1. Explicit user approval (approved == true) is mandatory.
//  2. Full schema validation runs before any mutation.
//  3. If expectedRevision >= 0 and does not match s.Revision(), the stale plan is rejected.
//  4. Any action error rolls back the entire scene to its pre-plan snapshot (zero partial edits).
//  5. On success, a single HistoryManager snapshot is recorded so Undo restores the entire
//     pre-plan state and Redo reapplies the exact approved plan.
func (s *Scene) ApplyAIPlan(plan *engineai.Plan, expectedRevision int64, approved bool) (ApplyAIPlanResult, error) {
	if !approved {
		return ApplyAIPlanResult{}, fmt.Errorf("explicit user approval is required before applying an AI plan")
	}
	if plan == nil {
		return ApplyAIPlanResult{}, fmt.Errorf("AI plan is nil")
	}
	if plan.Mode != engineai.ModeProposal {
		return ApplyAIPlanResult{}, fmt.Errorf("only proposal plans can be applied (got mode %q)", plan.Mode)
	}
	val := engineai.ValidatePlan(plan)
	if !val.Valid {
		return ApplyAIPlanResult{}, fmt.Errorf("AI plan failed validation: %s", val.Errors[0].Message)
	}
	if len(plan.Actions) == 0 {
		return ApplyAIPlanResult{}, fmt.Errorf("AI plan contains no actions to apply")
	}

	// Serialize ApplyAIPlan executions so revision checks, multi-action execution,
	// and atomic rollback cannot interleave with concurrent AI plan writes (ARCH-014).
	s.aiApplyMu.Lock()
	defer s.aiApplyMu.Unlock()

	prevRev := s.Revision()
	if expectedRevision >= 0 && prevRev != expectedRevision {
		return ApplyAIPlanResult{}, fmt.Errorf("stale plan rejected: scene changed since proposal was generated (expected revision %d, current %d)", expectedRevision, prevRev)
	}

	// Always capture the exact pre-plan state in History (RecordHistory deduplicates identical top entries)
	s.RecordHistory()

	beforeSnap := s.GetSnapshot()
	createdIDs := make(map[string]string)

	for i, act := range plan.Actions {
		if err := s.executeAIAction(i, act, createdIDs); err != nil {
			// Atomic rollback: restore exact pre-plan snapshot
			s.SetFromSnapshot(beforeSnap)
			return ApplyAIPlanResult{}, fmt.Errorf("action %d (%s) failed, rolled back all changes: %w", i, act.Type, err)
		}
	}

	// Record a single atomic undoable history entry for the entire plan
	s.RecordHistory()

	return ApplyAIPlanResult{
		Applied:          true,
		AppliedActions:   len(plan.Actions),
		PreviousRevision: prevRev,
		NewRevision:      s.Revision(),
		CreatedIDs:       createdIDs,
		Summary:          plan.Summary,
	}, nil
}

func resolveAIRef(val string, createdIDs map[string]string) string {
	val = strings.TrimSpace(val)
	if strings.HasPrefix(val, "$ref:") {
		if mapped, ok := createdIDs[val]; ok {
			return mapped
		}
	}
	return val
}

func (s *Scene) executeAIAction(idx int, act engineai.Action, createdIDs map[string]string) error {
	refKey := fmt.Sprintf("$ref:%d", idx)
	p := act.Params
	if p == nil {
		p = map[string]any{}
	}

	switch act.Type {
	case engineai.ActionNodeCreate:
		fill := strParam(p, "fill", strParam(p, "color", "#1e293b"))
		stroke := strParam(p, "stroke", "#38bdf8")
		anim := strParam(p, "animation", "")
		txt := strParam(p, "text", strParam(p, "label", "Node"))
		n := Node{
			Shape:       strParam(p, "shape", "rounded"),
			Name:        strParam(p, "name", ""),
			Text:        txt,
			Label:       txt,
			X:           floatParam(p, "x", 50),
			Y:           floatParam(p, "y", 50),
			Width:       floatParam(p, "width", 160),
			Height:      floatParam(p, "height", 72),
			Fill:        fill,
			FillColor:   fill,
			Stroke:      stroke,
			StrokeColor: stroke,
			TextColor:   strParam(p, "textColor", "#f8fafc"),
			Anim:        anim,
			Animation:   anim,
			AnimDur:     floatParam(p, "animDur", 0),
			Opacity:     floatParam(p, "opacity", 1.0),
			Rotation:    floatParam(p, "rotation", 0),
		}
		created := s.CreateNode(n, nil, false)
		createdIDs[refKey] = string(created.ID)
		return nil

	case engineai.ActionNodeUpdate:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		existing := s.GetNode(tid)
		if existing == nil {
			return fmt.Errorf("node %q not found", tid)
		}
		updated := *existing
		if v, ok := p["name"].(string); ok {
			updated.Name = v
		}
		if v, ok := p["text"].(string); ok {
			updated.Text = v
			updated.Label = v
		}
		if v, ok := p["label"].(string); ok {
			updated.Label = v
			updated.Text = v
		}
		if v, ok := p["shape"].(string); ok {
			updated.Shape = v
		}
		if v, ok := p["x"].(float64); ok {
			updated.X = v
		}
		if v, ok := p["y"].(float64); ok {
			updated.Y = v
		}
		if v, ok := p["width"].(float64); ok {
			updated.Width = v
		}
		if v, ok := p["height"].(float64); ok {
			updated.Height = v
		}
		if v, ok := p["fill"].(string); ok {
			updated.Fill = v
			updated.FillColor = v
		} else if v, ok := p["color"].(string); ok {
			updated.Fill = v
			updated.FillColor = v
		}
		if v, ok := p["stroke"].(string); ok {
			updated.Stroke = v
			updated.StrokeColor = v
		}
		if v, ok := p["textColor"].(string); ok {
			updated.TextColor = v
		}
		if v, ok := p["animation"].(string); ok {
			updated.Animation = v
			updated.Anim = v
		}
		if v, ok := p["animDur"].(float64); ok {
			updated.AnimDur = v
		}
		if v, ok := p["opacity"].(float64); ok {
			updated.Opacity = v
		}
		if v, ok := p["rotation"].(float64); ok {
			updated.Rotation = v
		}
		if err := ValidateNode(&updated); err != nil {
			return fmt.Errorf("invalid node update for %q: %w", tid, err)
		}
		s.UpdateNode(updated)
		return nil

	case engineai.ActionNodeDelete:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		if !s.RemoveNode(tid) {
			return fmt.Errorf("node %q not found", tid)
		}
		return nil

	case engineai.ActionFlowCreate:
		sx := floatParam(p, "startX", 20)
		sy := floatParam(p, "startY", 50)
		ex := floatParam(p, "endX", 80)
		ey := floatParam(p, "endY", 50)
		f := Flow{
			Name:      strParam(p, "name", ""),
			Color:     strParam(p, "color", "#38bdf8"),
			Speed:     floatParam(p, "speed", 2.0),
			Delay:     floatParam(p, "delay", 0),
			LineWidth: floatParam(p, "lineWidth", floatParam(p, "strokeWidth", 3)),
			Opacity:   floatParam(p, "opacity", 1.0),
			ShowLine:  true,
			Nodes: []geometry.Point{
				{X: sx, Y: sy},
				{X: ex, Y: ey},
			},
		}
		if from := strParam(p, "from", ""); from != "" {
			f.FromNodeID = StringID(resolveAIRef(from, createdIDs))
		}
		if to := strParam(p, "to", ""); to != "" {
			f.ToNodeID = StringID(resolveAIRef(to, createdIDs))
		}
		created := s.CreateFlow(f)
		createdIDs[refKey] = string(created.ID)
		return nil

	case engineai.ActionFlowUpdate:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		existing := s.GetFlow(tid)
		if existing == nil {
			return fmt.Errorf("flow %q not found", tid)
		}
		updated := *existing
		if v, ok := p["name"].(string); ok {
			updated.Name = v
		}
		if v, ok := p["color"].(string); ok {
			updated.Color = v
		}
		if v, ok := p["speed"].(float64); ok {
			updated.Speed = v
		}
		if v, ok := p["delay"].(float64); ok {
			updated.Delay = v
		}
		if v, ok := p["lineWidth"].(float64); ok {
			updated.LineWidth = v
		}
		s.UpdateFlow(updated)
		return nil

	case engineai.ActionFlowDelete:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		if !s.RemoveFlow(tid) {
			return fmt.Errorf("flow %q not found", tid)
		}
		return nil

	case engineai.ActionGlowCreate:
		g := Glow{
			Name:     strParam(p, "name", ""),
			X:        floatParam(p, "x", 50),
			Y:        floatParam(p, "y", 50),
			Size:     floatParam(p, "size", floatParam(p, "radius", 40)),
			Color:    strParam(p, "color", "#38bdf8"),
			Opacity:  floatParam(p, "opacity", 0.85),
			Duration: floatParam(p, "dur", floatParam(p, "speed", 2.0)),
			Delay:    floatParam(p, "delay", 0),
			Playback: strParam(p, "playback", "pingpong"),
		}
		created := s.CreateGlow(g)
		createdIDs[refKey] = string(created.ID)
		return nil

	case engineai.ActionGlowUpdate:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		existing := s.GetGlow(tid)
		if existing == nil {
			return fmt.Errorf("glow %q not found", tid)
		}
		updated := *existing
		if v, ok := p["color"].(string); ok {
			updated.Color = v
		}
		if v, ok := p["size"].(float64); ok {
			updated.Size = v
		}
		if v, ok := p["dur"].(float64); ok {
			updated.Duration = v
		}
		s.UpdateGlow(updated)
		return nil

	case engineai.ActionGlowDelete:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		if !s.RemoveGlow(tid) {
			return fmt.Errorf("glow %q not found", tid)
		}
		return nil

	case engineai.ActionRippleCreate:
		r := Ripple{
			Name:     strParam(p, "name", ""),
			X:        floatParam(p, "x", 50),
			Y:        floatParam(p, "y", 50),
			InnerR:   floatParam(p, "innerR", 10),
			OuterR:   floatParam(p, "outerR", floatParam(p, "radius", 60)),
			Duration: floatParam(p, "dur", floatParam(p, "speed", 3.0)),
			Color:    strParam(p, "color", "#38bdf8"),
			Opacity:  floatParam(p, "opacity", 0.7),
		}
		created := s.CreateRipple(r)
		createdIDs[refKey] = string(created.ID)
		return nil

	case engineai.ActionRippleUpdate:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		existing := s.GetRipple(tid)
		if existing == nil {
			return fmt.Errorf("ripple %q not found", tid)
		}
		updated := *existing
		if v, ok := p["outerR"].(float64); ok {
			updated.OuterR = v
		}
		if v, ok := p["dur"].(float64); ok {
			updated.Duration = v
		}
		if v, ok := p["color"].(string); ok {
			updated.Color = v
		}
		s.UpdateRipple(updated)
		return nil

	case engineai.ActionRippleDelete:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		if !s.RemoveRipple(tid) {
			return fmt.Errorf("ripple %q not found", tid)
		}
		return nil

	case engineai.ActionLiteCreate:
		le := LiteEffect{
			Kind:      strParam(p, "kind", "pulse"),
			Name:      strParam(p, "name", ""),
			X:         floatParam(p, "x", 50),
			Y:         floatParam(p, "y", 50),
			Width:     floatParam(p, "width", 140),
			Height:    floatParam(p, "height", 60),
			Color:     strParam(p, "color", "#38bdf8"),
			Speed:     floatParam(p, "speed", 2.0),
			LabelText: strParam(p, "text", strParam(p, "labelText", "")),
		}
		created := s.CreateLiteEffect(le)
		createdIDs[refKey] = string(created.ID)
		return nil

	case engineai.ActionLiteUpdate:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		if _, err := s.UpdateLiteEffect(tid, p); err != nil {
			return err
		}
		return nil

	case engineai.ActionLiteDelete:
		tid := StringID(resolveAIRef(act.Target, createdIDs))
		if !s.DeleteLiteEffect(tid) {
			return fmt.Errorf("lite effect %q not found", tid)
		}
		return nil

	case engineai.ActionGroupCreate:
		rawMembers, _ := p["members"].([]any)
		var members []GroupMember
		for _, rm := range rawMembers {
			if mMap, ok := rm.(map[string]any); ok {
				mType := SelectionType(strParam(mMap, "type", "node"))
				mID := StringID(resolveAIRef(strParam(mMap, "id", ""), createdIDs))
				if mID != "" {
					members = append(members, GroupMember{Type: mType, ID: mID})
				}
			}
		}
		grp, err := s.CreateGroup(strParam(p, "name", "AI Group"), members)
		if err != nil {
			return err
		}
		createdIDs[refKey] = string(grp.ID)
		return nil

	case engineai.ActionGroupUpdate:
		gid := StringID(resolveAIRef(act.Target, createdIDs))
		if newName, ok := p["name"].(string); ok && strings.TrimSpace(newName) != "" {
			if _, err := s.RenameGroup(gid, newName); err != nil {
				return err
			}
		}
		dx, hasDX := p["deltaX"].(float64)
		dy, hasDY := p["deltaY"].(float64)
		if hasDX || hasDY {
			if err := s.MoveGroup(gid, dx, dy); err != nil {
				return err
			}
		}
		return nil

	case engineai.ActionGroupDelete:
		gid := StringID(resolveAIRef(act.Target, createdIDs))
		delMembers, _ := p["deleteMembers"].(bool)
		return s.DeleteGroup(gid, delMembers)

	case engineai.ActionCameraUpdate:
		cam := s.GetCamera()
		if v, ok := p["motion"].(string); ok {
			cam.Motion = v
		}
		if v, ok := p["startZoom"].(float64); ok {
			cam.StartZoom = v
		}
		if v, ok := p["endZoom"].(float64); ok {
			cam.EndZoom = v
		}
		if v, ok := p["camDuration"].(float64); ok {
			cam.Duration = v
		}
		if v, ok := p["camLoop"].(string); ok {
			cam.Loop = v
		}
		s.UpdateCamera(cam)
		return nil

	case engineai.ActionOpticsUpdate:
		opt := s.GetOptical()
		if v, ok := p["type"].(string); ok {
			opt.Type = v
		}
		if v, ok := p["startBlur"].(float64); ok {
			opt.StartBlur = v
		}
		if v, ok := p["endBlur"].(float64); ok {
			opt.EndBlur = v
		}
		s.UpdateOptical(opt)
		return nil

	case engineai.ActionCanvasUpdate:
		cv := s.Canvas()
		if v, ok := p["width"].(float64); ok {
			if v < MinCanvasDimension || v > 12000 {
				return fmt.Errorf("invalid canvas width %.1f (must be between %.0f and 12000)", v, MinCanvasDimension)
			}
			cv.Width = v
		}
		if v, ok := p["height"].(float64); ok {
			if v < MinCanvasDimension || v > 12000 {
				return fmt.Errorf("invalid canvas height %.1f (must be between %.0f and 12000)", v, MinCanvasDimension)
			}
			cv.Height = v
		}
		if v, ok := p["bgColor"].(string); ok {
			cv.BgColor = v
		}
		if v, ok := p["duration"].(float64); ok && v > 0 {
			cv.Duration = v
		}
		s.SetCanvas(cv)
		return nil

	case engineai.ActionPresentationConfigure:
		pres := s.GetPresentation()
		pres.Enabled = true
		if v, ok := p["enabled"].(bool); ok {
			pres.Enabled = v
		}
		if v, ok := p["title"].(string); ok {
			pres.Title = v
		}
		if v, ok := p["autoPlay"].(bool); ok {
			pres.AutoPlay = v
		}
		if v, ok := p["loopDeck"].(bool); ok {
			pres.LoopDeck = v
		}
		if v, ok := p["showCaptions"].(bool); ok {
			pres.ShowCaptions = v
		}
		if v, ok := p["defaultHoldDur"].(float64); ok && v > 0 {
			pres.DefaultHoldDur = v
		}
		if resetSlides, ok := p["replaceExistingSlides"].(bool); ok && resetSlides {
			pres.Slides = []PresentationSlide{}
		}
		if _, err := s.UpdatePresentation(pres); err != nil {
			return err
		}
		return nil

	case engineai.ActionPresentationSlideAdd:
		sl := parsePresentationSlideParams(p, createdIDs)
		created, err := s.AddPresentationSlide(sl)
		if err != nil {
			return err
		}
		createdIDs[refKey] = created.ID
		return nil

	case engineai.ActionPresentationSlideUpdate:
		sid := resolveAIRef(act.Target, createdIDs)
		sl := parsePresentationSlideParams(p, createdIDs)
		sl.ID = sid
		if _, err := s.UpdatePresentationSlide(sid, sl); err != nil {
			return err
		}
		return nil

	case engineai.ActionPresentationSlideDelete:
		sid := resolveAIRef(act.Target, createdIDs)
		return s.DeletePresentationSlide(sid)

	default:
		return fmt.Errorf("action type %q is not executable", act.Type)
	}
}

func parsePresentationSlideParams(p map[string]any, createdIDs map[string]string) PresentationSlide {
	sl := PresentationSlide{
		Title:            strParam(p, "title", "Slide"),
		Notes:            strParam(p, "notes", ""),
		TransitionType:   strParam(p, "transitionType", "camera-fly"),
		TransitionDur:    floatParam(p, "transitionDur", 1.0),
		TransitionEasing: strParam(p, "transitionEasing", "ease-in-out"),
		HoldDuration:     floatParam(p, "holdDur", 3.5),
		TimelineMode:     strParam(p, "timelineMode", "continuous"),
		OpticalPreset:    strParam(p, "opticalPreset", ""),
		SpotlightTarget:  resolveAIRef(strParam(p, "spotlightTarget", ""), createdIDs),
		Camera: PresentationCameraView{
			Mode: "overview",
			X:    50,
			Y:    50,
			Zoom: 1.0,
		},
	}
	if camMap, ok := p["camera"].(map[string]any); ok {
		if v, ok := camMap["mode"].(string); ok && v != "" {
			sl.Camera.Mode = v
		}
		if v, ok := camMap["targetType"].(string); ok {
			sl.Camera.TargetType = v
		}
		if v, ok := camMap["targetId"].(string); ok && v != "" {
			sl.Camera.TargetID = resolveAIRef(v, createdIDs)
		}
		if v, ok := camMap["x"].(float64); ok {
			sl.Camera.X = v
		}
		if v, ok := camMap["y"].(float64); ok {
			sl.Camera.Y = v
		}
		if v, ok := camMap["zoom"].(float64); ok && v > 0 {
			sl.Camera.Zoom = v
		}
	}
	return sl
}

func strParam(p map[string]any, key, def string) string {
	if v, ok := p[key].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func floatParam(p map[string]any, key string, def float64) float64 {
	if v, ok := p[key].(float64); ok {
		return v
	}
	return def
}
