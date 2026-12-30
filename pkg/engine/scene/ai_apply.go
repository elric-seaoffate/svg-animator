package scene

import (
	"fmt"
	"math"
	"strings"
	"sync"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

var (
	aiAppletInvokerMu sync.RWMutex
	aiAppletInvokerFn func(s *Scene, rawParams map[string]any) (string, error)
)

// RegisterAIAppletInvoker registers the compiled Go applet dispatcher used by ApplyAIPlan
// without introducing a circular package import between scene and applets.
func RegisterAIAppletInvoker(fn func(s *Scene, rawParams map[string]any) (string, error)) {
	aiAppletInvokerMu.Lock()
	aiAppletInvokerFn = fn
	aiAppletInvokerMu.Unlock()
}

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
	beforeSel := s.GetSelection()
	var beforeUndo, beforeRedo []HistoryEntry
	if s.history != nil {
		s.history.mu.RLock()
		beforeUndo = append([]HistoryEntry(nil), s.history.undoStack...)
		beforeRedo = append([]HistoryEntry(nil), s.history.redoStack...)
		s.history.mu.RUnlock()
	}
	createdIDs := make(map[string]string)

	s.mu.Lock()
	prevSuppressed := s.historySuppressed
	s.historySuppressed = true
	s.mu.Unlock()
	var restoreOnce sync.Once
	restoreSuppressed := func() {
		restoreOnce.Do(func() {
			s.mu.Lock()
			s.historySuppressed = prevSuppressed
			s.mu.Unlock()
		})
	}
	committed := false
	defer func() {
		if !committed {
			restoreSuppressed()
			s.SetFromSnapshot(beforeSnap)
			s.mu.Lock()
			s.restoreSelectionLocked(beforeSel)
			s.mu.Unlock()
			if s.history != nil {
				s.history.mu.Lock()
				s.history.undoStack = beforeUndo
				s.history.redoStack = beforeRedo
				s.history.mu.Unlock()
			}
		} else {
			restoreSuppressed()
		}
	}()

	for i, act := range plan.Actions {
		if err := s.executeAIAction(i, act, createdIDs); err != nil {
			// Atomic rollback handled cleanly by defer (!committed)
			return ApplyAIPlanResult{}, fmt.Errorf("action %d (%s) failed, rolled back all changes: %w", i, act.Type, err)
		}
	}

	committed = true
	restoreSuppressed()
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
		fill := strParam(p, "fill", strParam(p, "fillColor", strParam(p, "bgColor", strParam(p, "color", "#1e293b"))))
		stroke := strParam(p, "stroke", strParam(p, "strokeColor", strParam(p, "borderColor", "#38bdf8")))
		anim, animDurFromObj := extractNodeAnimationParam(p)
		animDur := floatParam(p, "animDur", animDurFromObj)
		txt := strParam(p, "text", strParam(p, "label", strParam(p, "labelText", "Node")))
		nx := floatParam(p, "x", 50)
		ny := floatParam(p, "y", 50)
		cv := s.Canvas()
		cw, ch := cv.Width, cv.Height
		if cw <= 0 {
			cw = 1280
		}
		if ch <= 0 {
			ch = 720
		}
		if nx > 100 {
			nx = (nx / cw) * 100.0
		}
		if ny > 100 {
			ny = (ny / ch) * 100.0
		}
		nx = math.Max(0, math.Min(100, nx))
		ny = math.Max(0, math.Min(100, ny))
		n := Node{
			Shape:       strParam(p, "shape", "rounded"),
			Name:        strParam(p, "name", ""),
			Text:        txt,
			Label:       txt,
			X:           nx,
			Y:           ny,
			Width:       floatParam(p, "width", 160),
			Height:      floatParam(p, "height", 72),
			Fill:        fill,
			FillColor:   fill,
			Stroke:      stroke,
			StrokeColor: stroke,
			TextColor:   strParam(p, "textColor", "#f8fafc"),
			StrokeWidth: floatParam(p, "strokeWidth", 0),
			FontSize:    floatParam(p, "fontSize", 0),
			Anim:        anim,
			Animation:   anim,
			AnimDur:     animDur,
			Opacity:     floatParam(p, "opacity", 1.0),
			Rotation:    floatParam(p, "rotation", 0),
		}
		if err := ValidateNode(&n); err != nil {
			return fmt.Errorf("invalid node create: %w", err)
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
		if v, ok := p["labelText"].(string); ok {
			updated.Label = v
			updated.Text = v
		}
		if v, ok := p["shape"].(string); ok {
			updated.Shape = v
		}
		cvUpd := s.Canvas()
		ucw, uch := cvUpd.Width, cvUpd.Height
		if ucw <= 0 {
			ucw = 1280
		}
		if uch <= 0 {
			uch = 720
		}
		if v, ok := toFloat(p["x"]); ok {
			if v > 100 {
				v = (v / ucw) * 100.0
			}
			updated.X = math.Max(0, math.Min(100, v))
		}
		if v, ok := toFloat(p["y"]); ok {
			if v > 100 {
				v = (v / uch) * 100.0
			}
			updated.Y = math.Max(0, math.Min(100, v))
		}
		if v, ok := toFloat(p["width"]); ok {
			updated.Width = v
		}
		if v, ok := toFloat(p["height"]); ok {
			updated.Height = v
		}
		if v, ok := p["fill"].(string); ok {
			updated.Fill = v
			updated.FillColor = v
		} else if v, ok := p["fillColor"].(string); ok {
			updated.Fill = v
			updated.FillColor = v
		} else if v, ok := p["bgColor"].(string); ok {
			updated.Fill = v
			updated.FillColor = v
		} else if v, ok := p["color"].(string); ok {
			updated.Fill = v
			updated.FillColor = v
		}
		if v, ok := p["stroke"].(string); ok {
			updated.Stroke = v
			updated.StrokeColor = v
		} else if v, ok := p["strokeColor"].(string); ok {
			updated.Stroke = v
			updated.StrokeColor = v
		} else if v, ok := p["borderColor"].(string); ok {
			updated.Stroke = v
			updated.StrokeColor = v
		}
		if v, ok := p["textColor"].(string); ok {
			updated.TextColor = v
		}
		if v, d := extractNodeAnimationParam(p); v != "" {
			updated.Animation = v
			updated.Anim = v
			if d > 0 {
				updated.AnimDur = d
			}
		}
		if v, ok := toFloat(p["animDur"]); ok {
			updated.AnimDur = v
		}
		if v, ok := toFloat(p["opacity"]); ok {
			updated.Opacity = v
		}
		if v, ok := toFloat(p["rotation"]); ok {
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
		return s.executeLiteCreateAIAction(refKey, p, createdIDs)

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

	case engineai.ActionAppletInvoke:
		aiAppletInvokerMu.RLock()
		fn := aiAppletInvokerFn
		aiAppletInvokerMu.RUnlock()
		if fn == nil {
			return fmt.Errorf("compiled Go applet dispatcher is not initialized")
		}
		gid, err := fn(s, p)
		if err != nil {
			return err
		}
		if gid != "" {
			createdIDs[refKey] = gid
		}
		return nil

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
			if !isFiniteFloat(v) || v < MinCanvasDimension || v > engineai.MaxCanvasDimension {
				return fmt.Errorf("invalid canvas width %.1f (must be between %.0f and %.0f)", v, MinCanvasDimension, engineai.MaxCanvasDimension)
			}
			cv.Width = v
		}
		if v, ok := p["height"].(float64); ok {
			if !isFiniteFloat(v) || v < MinCanvasDimension || v > engineai.MaxCanvasDimension {
				return fmt.Errorf("invalid canvas height %.1f (must be between %.0f and %.0f)", v, MinCanvasDimension, engineai.MaxCanvasDimension)
			}
			cv.Height = v
		}
		if v, ok := p["bgColor"].(string); ok && strings.TrimSpace(v) != "" {
			cv.BgColor = v
		}
		if v, ok := p["pattern"].(string); ok && strings.TrimSpace(v) != "" {
			cv.Pattern = v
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
	if v, ok := toFloat(p[key]); ok {
		return v
	}
	return def
}

func extractNodeAnimationParam(p map[string]any) (string, float64) {
	normalizeAnim := func(s string) string {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "":
			return ""
		case "pulse", "pulse-border", "pulseborder":
			return "pulse-border"
		case "breathe", "breath":
			return "breathe"
		case "float", "hover":
			return "float"
		case "glow":
			return "glow"
		case "none":
			return "none"
		default:
			return strings.TrimSpace(s)
		}
	}
	for _, key := range []string{"animation", "anim"} {
		switch v := p[key].(type) {
		case string:
			return normalizeAnim(v), 0
		case map[string]any:
			name := normalizeAnim(strParam(v, "type", strParam(v, "kind", strParam(v, "name", ""))))
			dur := floatParam(v, "dur", floatParam(v, "animDur", floatParam(v, "speed", 0)))
			return name, dur
		}
	}
	return "", 0
}

func (s *Scene) executeLiteCreateAIAction(refKey string, p map[string]any, createdIDs map[string]string) error {
	kind := strings.TrimSpace(strParam(p, "kind", "pulse"))
	switch kind {
	case "perimeter-tracer", "pulse", "flash", "flow-lite", "radar-lite", "gauge-lite", "oscilloscope-lite", "text-lite":
	default:
		return fmt.Errorf("unsupported lite effect kind %q", kind)
	}

	cv := s.Canvas()
	cw, ch := cv.Width, cv.Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}

	variant := strings.ToLower(strings.TrimSpace(strParam(p, "variant", strParam(p, "gaugeStyle", strParam(p, "waveform", strParam(p, "style", ""))))))
	if kind == "gauge-lite" && variant != "" {
		switch variant {
		case "circular", "circle", "donut", "radial", "arc":
			variant = "ring"
		case "horizontal", "bar", "progress":
			variant = "hbar"
		case "vertical":
			variant = "vbar"
		}
	}

	radius, hasRadius := toFloat(p["radius"])
	w, hasW := toFloat(p["width"])
	h, hasH := toFloat(p["height"])
	if hasW && w <= 0 {
		return fmt.Errorf("lite.create width must be positive (got %.2f)", w)
	}
	if hasH && h <= 0 {
		return fmt.Errorf("lite.create height must be positive (got %.2f)", h)
	}
	if !hasW || !hasH {
		switch kind {
		case "gauge-lite":
			defSize := math.Max(MinCanvasDimension, math.Min(180, math.Min(cw, ch)*0.85))
			if hasRadius && radius > 0 {
				defSize = radius * 2
			}
			if !hasW {
				if hasH {
					w = h
				} else {
					w = defSize
				}
			}
			if !hasH {
				if hasW {
					h = w
				} else {
					h = defSize
				}
			}
		case "radar-lite", "pulse":
			defSize := 140.0
			if hasRadius && radius > 0 {
				defSize = radius * 2
			}
			if !hasW {
				w = defSize
			}
			if !hasH {
				h = defSize
			}
		case "text-lite":
			if !hasW {
				w = math.Min(220, cw)
			}
			if !hasH {
				h = math.Min(56, ch)
			}
		default:
			if !hasW {
				w = 140
			}
			if !hasH {
				h = 60
			}
		}
	}

	rawX, hasX := toFloat(p["x"])
	rawY, hasY := toFloat(p["y"])
	x, y := cw/2.0, ch/2.0
	if hasX {
		x = rawX
	}
	if hasY {
		y = rawY
	}
	if strings.EqualFold(strParam(p, "coordUnit", ""), "percent") {
		if hasX {
			x = (rawX / 100.0) * cw
		}
		if hasY {
			y = (rawY / 100.0) * ch
		}
	} else if hasX && hasY && rawX >= 0 && rawX <= 100 && rawY >= 0 && rawY <= 100 && (cw >= 200 || ch >= 200) && ((rawX == 50 && rawY == 50) || rawX-w/2.0 < 0 || rawY-h/2.0 < 0) {
		// LLMs sometimes emit canvas percentages (e.g. 50, 50 for center) instead of pixels;
		// convert to canvas pixels when centered at (50,50) or when raw pixels would clip top/left.
		x = (rawX / 100.0) * cw
		y = (rawY / 100.0) * ch
	}

	// Keep newly AI-created objects inside canvas bounds so they remain visible on the stage.
	if w <= cw {
		x = math.Max(w/2.0, math.Min(cw-w/2.0, x))
	} else {
		x = cw / 2.0
	}
	if h <= ch {
		y = math.Max(h/2.0, math.Min(ch-h/2.0, y))
	} else {
		y = ch / 2.0
	}

	color := strings.TrimSpace(strParam(p, "color", strParam(p, "accentColor", "")))
	bgColor := strings.TrimSpace(strParam(p, "bgColor", strParam(p, "trackColor", strParam(p, "backgroundColor", ""))))
	fillColor := strings.TrimSpace(strParam(p, "fillColor", ""))
	if kind == "gauge-lite" && bgColor == "" && fillColor != "" && color != "" && !strings.EqualFold(fillColor, color) {
		// Handle common LLM output where `color` holds the dark track colour and `fillColor` holds the bright arc fill.
		bgColor = color
		color = fillColor
	} else if color == "" && fillColor != "" {
		color = fillColor
	}
	if color == "" {
		color = "#38bdf8"
	}

	labelText := ""
	if v, ok := p["labelText"].(string); ok {
		labelText = v
	} else if v, ok := p["label"].(string); ok {
		labelText = v
	} else if v, ok := p["text"].(string); ok {
		labelText = v
	}

	le := LiteEffect{
		Kind:      kind,
		Name:      strParam(p, "name", ""),
		Variant:   variant,
		Sides:     int(floatParam(p, "sides", 0)),
		X:         x,
		Y:         y,
		Width:     w,
		Height:    h,
		Radius:    math.Max(0, radius),
		Color:     color,
		BgColor:   bgColor,
		Speed:     floatParam(p, "speed", 2.0),
		LabelText: labelText,
	}
	if le.Speed <= 0 {
		le.Speed = 2.0
	}
	created := s.CreateLiteEffect(le)

	patch := make(map[string]any, len(p)+8)
	for k, v := range p {
		patch[k] = v
	}
	patch["kind"] = kind
	if variant != "" {
		patch["variant"] = variant
	}
	patch["x"] = x
	patch["y"] = y
	patch["width"] = w
	patch["height"] = h
	patch["color"] = color
	if bgColor != "" {
		patch["bgColor"] = bgColor
	}
	if labelText != "" {
		patch["labelText"] = labelText
		if kind == "text-lite" {
			patch["text"] = labelText
		}
	}
	if _, hasShowGuide := patch["showGuide"]; !hasShowGuide {
		if sv, ok := p["showValue"].(bool); ok {
			patch["showGuide"] = sv
		}
	}
	if kind == "pulse" || kind == "flash" {
		if sp, hasSp := toFloat(p["speed"]); hasSp && sp > 0 {
			if _, hasPeriod := patch["period"]; !hasPeriod {
				patch["period"] = sp
			}
			if kind == "flash" {
				if _, hasRI := patch["repeatInterval"]; !hasRI {
					patch["repeatInterval"] = math.Max(0.2, math.Min(60.0, sp))
				}
			}
		}
	}

	if _, err := s.UpdateLiteEffect(created.ID, patch); err != nil {
		return err
	}
	createdIDs[refKey] = string(created.ID)
	return nil
}
