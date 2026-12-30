package scene

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// PresentationSlideTiming describes one slide's deterministic window on the unified presentation timeline.
type PresentationSlideTiming struct {
	SlideID         string  `json:"slideId"`
	SlideIndex      int     `json:"slideIndex"`
	TransitionStart float64 `json:"transitionStart"`
	TransitionEnd   float64 `json:"transitionEnd"`
	HoldStart       float64 `json:"holdStart"`
	HoldEnd         float64 `json:"holdEnd"`
	EffectiveHold   float64 `json:"effectiveHold"`
	EffectiveTrans  float64 `json:"effectiveTrans"`
}

// PresentationEvalResult is the deterministic evaluated state of a presentation at a given timestamp.
type PresentationEvalResult struct {
	HasSlides          bool                    `json:"hasSlides"`
	Time               float64                 `json:"time"`
	TotalDuration      float64                 `json:"totalDuration"`
	ActiveSlideIndex   int                     `json:"activeSlideIndex"`
	ActiveSlideID      string                  `json:"activeSlideId"`
	ActiveSlideTitle   string                  `json:"activeSlideTitle"`
	ActiveSlideNotes   string                  `json:"activeSlideNotes,omitempty"`
	PrevSlideIndex     int                     `json:"prevSlideIndex"`
	InTransition       bool                    `json:"inTransition"`
	TransitionType     string                  `json:"transitionType"`
	TransitionProgress float64                 `json:"transitionProgress"`
	LocalSlideTime     float64                 `json:"localSlideTime"`
	SceneAnimTime      float64                 `json:"sceneAnimTime"`
	CamX               float64                 `json:"camX"`
	CamY               float64                 `json:"camY"`
	CamZoom            float64                 `json:"camZoom"`
	CamRoll            float64                 `json:"camRoll"`
	CamTransform       string                  `json:"camTransform"`
	OpticalPreset      string                  `json:"opticalPreset,omitempty"`
	SpotlightTarget    string                  `json:"spotlightTarget,omitempty"`
	SpotlightX         float64                 `json:"spotlightX"`
	SpotlightY         float64                 `json:"spotlightY"`
	HasSpotlightCoords bool                    `json:"hasSpotlightCoords"`
	HiddenTargets      []string                `json:"hiddenTargets,omitempty"`
	RevealedTargets    []string                `json:"revealedTargets,omitempty"`
	MissingTargets     []string                `json:"missingTargets,omitempty"`
	Schedule           []PresentationSlideTiming `json:"schedule,omitempty"`
}

func DefaultPresentationConfig() PresentationConfig {
	return PresentationConfig{
		Enabled:        false,
		Title:          "",
		AutoPlay:       false,
		LoopDeck:       false,
		ShowCaptions:   true,
		DefaultHoldDur: 3.0,
		ActiveSlideID:  "",
		Slides:         []PresentationSlide{},
	}
}

func DeepCopyPresentation(p PresentationConfig) PresentationConfig {
	out := p
	if p.DefaultHoldDur <= 0 {
		out.DefaultHoldDur = 3.0
	}
	if p.Slides != nil {
		out.Slides = make([]PresentationSlide, len(p.Slides))
		for i, sl := range p.Slides {
			slCopy := sl
			if sl.HiddenTargets != nil {
				slCopy.HiddenTargets = make([]string, len(sl.HiddenTargets))
				copy(slCopy.HiddenTargets, sl.HiddenTargets)
			}
			if sl.RevealedTargets != nil {
				slCopy.RevealedTargets = make([]string, len(sl.RevealedTargets))
				copy(slCopy.RevealedTargets, sl.RevealedTargets)
			}
			out.Slides[i] = slCopy
		}
	} else {
		out.Slides = []PresentationSlide{}
	}
	return out
}

func normalizePresentationSlide(sl *PresentationSlide, fallbackTitle string) {
	if strings.TrimSpace(sl.Title) == "" {
		sl.Title = fallbackTitle
	}
	switch strings.ToLower(strings.TrimSpace(sl.TransitionType)) {
	case "", "camera-fly":
		sl.TransitionType = "camera-fly"
	case "crossfade", "fade":
		sl.TransitionType = "crossfade"
	case "slide-left":
		sl.TransitionType = "slide-left"
	case "slide-up":
		sl.TransitionType = "slide-up"
	case "zoom-fade":
		sl.TransitionType = "zoom-fade"
	case "cut":
		sl.TransitionType = "cut"
	default:
		sl.TransitionType = "camera-fly"
	}

	if sl.TransitionType == "cut" {
		sl.TransitionDur = 0
	} else {
		if sl.TransitionDur <= 0 {
			sl.TransitionDur = 1.2
		}
		if sl.TransitionDur < 0.1 {
			sl.TransitionDur = 0.1
		}
		if sl.TransitionDur > 10.0 {
			sl.TransitionDur = 10.0
		}
		sl.TransitionDur = math.Round(sl.TransitionDur*100.0) / 100.0
	}

	switch strings.ToLower(strings.TrimSpace(sl.TransitionEasing)) {
	case "", "ease-in-out":
		sl.TransitionEasing = "ease-in-out"
	case "cinematic", "linear", "whip":
		sl.TransitionEasing = strings.ToLower(strings.TrimSpace(sl.TransitionEasing))
	default:
		sl.TransitionEasing = "ease-in-out"
	}

	if sl.HoldDuration < 0 {
		sl.HoldDuration = 0
	}
	if sl.HoldDuration > 300 {
		sl.HoldDuration = 300
	}
	sl.HoldDuration = math.Round(sl.HoldDuration*100.0) / 100.0

	switch strings.ToLower(strings.TrimSpace(sl.TimelineMode)) {
	case "", "continuous":
		sl.TimelineMode = "continuous"
	case "range", "timestamp":
		sl.TimelineMode = strings.ToLower(strings.TrimSpace(sl.TimelineMode))
	default:
		sl.TimelineMode = "continuous"
	}
	if sl.StartTime < 0 {
		sl.StartTime = 0
	}
	if sl.EndTime < 0 {
		sl.EndTime = 0
	}

	switch strings.ToLower(strings.TrimSpace(sl.Camera.Mode)) {
	case "", "custom":
		sl.Camera.Mode = "custom"
	case "inherit", "target", "overview":
		sl.Camera.Mode = strings.ToLower(strings.TrimSpace(sl.Camera.Mode))
	default:
		sl.Camera.Mode = "custom"
	}

	if sl.Camera.Mode == "overview" {
		sl.Camera.X = 50
		sl.Camera.Y = 50
		sl.Camera.Zoom = 1.0
		sl.Camera.Roll = 0
	} else {
		if sl.Camera.Zoom <= 0 {
			sl.Camera.Zoom = 1.0
		}
		if sl.Camera.Zoom < 0.25 {
			sl.Camera.Zoom = 0.25
		}
		if sl.Camera.Zoom > 10.0 {
			sl.Camera.Zoom = 10.0
		}
		if sl.Camera.X == 0 && sl.Camera.Y == 0 && sl.Camera.Mode != "target" {
			sl.Camera.X = 50
			sl.Camera.Y = 50
		}
		sl.Camera.X = math.Max(-50, math.Min(150, sl.Camera.X))
		sl.Camera.Y = math.Max(-50, math.Min(150, sl.Camera.Y))
		sl.Camera.Roll = math.Max(-180, math.Min(180, sl.Camera.Roll))
	}

	switch strings.ToLower(strings.TrimSpace(sl.OpticalPreset)) {
	case "", "none", "spotlight-target", "tilt-shift", "vignette", "bloom":
		sl.OpticalPreset = strings.ToLower(strings.TrimSpace(sl.OpticalPreset))
	default:
		sl.OpticalPreset = ""
	}
}

func (s *Scene) nextPresentationSlideIDLocked() string {
	for _, sl := range s.presentation.Slides {
		if strings.HasPrefix(sl.ID, "slide-") {
			if n, err := strconv.ParseInt(strings.TrimPrefix(sl.ID, "slide-"), 10, 64); err == nil && n > s.presentationSlideCounter {
				s.presentationSlideCounter = n
			}
		}
	}
	s.presentationSlideCounter++
	return fmt.Sprintf("slide-%d", s.presentationSlideCounter)
}

func (s *Scene) GetPresentation() PresentationConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return DeepCopyPresentation(s.presentation)
}

func (s *Scene) UpdatePresentation(cfg PresentationConfig) (PresentationConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := DeepCopyPresentation(cfg)
	if next.DefaultHoldDur <= 0 {
		next.DefaultHoldDur = 3.0
	}
	if next.DefaultHoldDur > 120 {
		next.DefaultHoldDur = 120
	}
	seen := make(map[string]bool, len(next.Slides))
	for i := range next.Slides {
		if strings.TrimSpace(next.Slides[i].ID) == "" || seen[next.Slides[i].ID] {
			next.Slides[i].ID = s.nextPresentationSlideIDLocked()
		}
		seen[next.Slides[i].ID] = true
		normalizePresentationSlide(&next.Slides[i], fmt.Sprintf("Slide %d", i+1))
	}
	if len(next.Slides) == 0 {
		next.ActiveSlideID = ""
	} else if next.ActiveSlideID == "" || !seen[next.ActiveSlideID] {
		next.ActiveSlideID = next.Slides[0].ID
	}

	s.presentation = next
	s.revision++
	return DeepCopyPresentation(s.presentation), nil
}

func deepCopyPresentationSlide(sl PresentationSlide) PresentationSlide {
	cp := sl
	if len(sl.HiddenTargets) > 0 {
		cp.HiddenTargets = append([]string(nil), sl.HiddenTargets...)
	}
	if len(sl.RevealedTargets) > 0 {
		cp.RevealedTargets = append([]string(nil), sl.RevealedTargets...)
	}
	return cp
}

func (s *Scene) AddPresentationSlide(sl PresentationSlide) (PresentationSlide, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if strings.TrimSpace(sl.ID) == "" {
		sl.ID = s.nextPresentationSlideIDLocked()
	} else {
		for _, existing := range s.presentation.Slides {
			if existing.ID == sl.ID {
				sl.ID = s.nextPresentationSlideIDLocked()
				break
			}
		}
	}
	idx := len(s.presentation.Slides) + 1
	sl = deepCopyPresentationSlide(sl)
	normalizePresentationSlide(&sl, fmt.Sprintf("Slide %d", idx))
	s.presentation.Slides = append(s.presentation.Slides, sl)
	s.presentation.Enabled = true
	s.presentation.ActiveSlideID = sl.ID
	if s.presentation.DefaultHoldDur <= 0 {
		s.presentation.DefaultHoldDur = 3.0
	}
	s.revision++
	return deepCopyPresentationSlide(sl), nil
}

func (s *Scene) UpdatePresentationSlide(id string, sl PresentationSlide) (PresentationSlide, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.presentation.Slides {
		if s.presentation.Slides[i].ID == id {
			sl = deepCopyPresentationSlide(sl)
			sl.ID = id
			normalizePresentationSlide(&sl, fmt.Sprintf("Slide %d", i+1))
			s.presentation.Slides[i] = sl
			s.revision++
			return deepCopyPresentationSlide(sl), nil
		}
	}
	return PresentationSlide{}, fmt.Errorf("presentation slide not found: %s", id)
}

func (s *Scene) DeletePresentationSlide(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.presentation.Slides {
		if s.presentation.Slides[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("presentation slide not found: %s", id)
	}
	// Non-destructive: only removes slide from storyboard, never deletes shared scene objects
	s.presentation.Slides = append(s.presentation.Slides[:idx], s.presentation.Slides[idx+1:]...)
	if s.presentation.ActiveSlideID == id {
		if len(s.presentation.Slides) == 0 {
			s.presentation.ActiveSlideID = ""
		} else if idx < len(s.presentation.Slides) {
			s.presentation.ActiveSlideID = s.presentation.Slides[idx].ID
		} else {
			s.presentation.ActiveSlideID = s.presentation.Slides[len(s.presentation.Slides)-1].ID
		}
	}
	s.revision++
	return nil
}

func (s *Scene) DuplicatePresentationSlide(id string) (PresentationSlide, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.presentation.Slides {
		if s.presentation.Slides[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return PresentationSlide{}, fmt.Errorf("presentation slide not found: %s", id)
	}

	orig := s.presentation.Slides[idx]
	dup := orig
	dup.ID = s.nextPresentationSlideIDLocked()
	dup.Title = orig.Title + " (Copy)"
	if orig.HiddenTargets != nil {
		dup.HiddenTargets = append([]string(nil), orig.HiddenTargets...)
	}
	if orig.RevealedTargets != nil {
		dup.RevealedTargets = append([]string(nil), orig.RevealedTargets...)
	}

	insertAt := idx + 1
	slides := make([]PresentationSlide, 0, len(s.presentation.Slides)+1)
	slides = append(slides, s.presentation.Slides[:insertAt]...)
	slides = append(slides, dup)
	slides = append(slides, s.presentation.Slides[insertAt:]...)
	s.presentation.Slides = slides
	s.presentation.ActiveSlideID = dup.ID
	s.revision++
	return deepCopyPresentationSlide(dup), nil
}

func (s *Scene) ReorderPresentationSlides(orderedIDs []string) ([]PresentationSlide, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(orderedIDs) == 0 {
		return nil, errors.New("orderedIDs cannot be empty")
	}
	byID := make(map[string]PresentationSlide, len(s.presentation.Slides))
	for _, sl := range s.presentation.Slides {
		byID[sl.ID] = sl
	}

	reordered := make([]PresentationSlide, 0, len(s.presentation.Slides))
	used := make(map[string]bool, len(s.presentation.Slides))
	for _, id := range orderedIDs {
		if sl, ok := byID[id]; ok && !used[id] {
			reordered = append(reordered, sl)
			used[id] = true
		}
	}
	for _, sl := range s.presentation.Slides {
		if !used[sl.ID] {
			reordered = append(reordered, sl)
		}
	}

	s.presentation.Slides = reordered
	s.revision++
	return DeepCopyPresentation(s.presentation).Slides, nil
}

// GeneratePresentationFromCameraStops converts Stage 18-M2 multi-stop Camera Rig stops into storyboard slides.
func (s *Scene) GeneratePresentationFromCameraStops() (PresentationConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	stops := s.camera.Stops
	if len(stops) == 0 {
		// Fall back to creating 2 slides from start/end camera framing
		sl1 := PresentationSlide{
			ID:               s.nextPresentationSlideIDLocked(),
			Title:            "Slide 1: Opening View",
			TransitionType:   "cut",
			TransitionDur:    0,
			TransitionEasing: "ease-in-out",
			HoldDuration:     3.0,
			TimelineMode:     "continuous",
			Camera: PresentationCameraView{
				Mode: "custom",
				X:    s.camera.StartX,
				Y:    s.camera.StartY,
				Zoom: math.Max(1.0, s.camera.StartZoom),
				Roll: s.camera.StartRoll,
			},
		}
		normalizePresentationSlide(&sl1, "Slide 1: Opening View")
		sl2 := PresentationSlide{
			ID:               s.nextPresentationSlideIDLocked(),
			Title:            "Slide 2: Focus View",
			TransitionType:   "camera-fly",
			TransitionDur:    1.5,
			TransitionEasing: "ease-in-out",
			HoldDuration:     3.0,
			TimelineMode:     "continuous",
			Camera: PresentationCameraView{
				Mode: "custom",
				X:    s.camera.EndX,
				Y:    s.camera.EndY,
				Zoom: math.Max(1.0, s.camera.EndZoom),
				Roll: s.camera.EndRoll,
			},
		}
		normalizePresentationSlide(&sl2, "Slide 2: Focus View")
		s.presentation.Slides = []PresentationSlide{sl1, sl2}
		s.presentation.Enabled = true
		s.presentation.ActiveSlideID = sl1.ID
		if s.presentation.DefaultHoldDur <= 0 {
			s.presentation.DefaultHoldDur = 3.0
		}
		s.revision++
		return DeepCopyPresentation(s.presentation), nil
	}

	slides := make([]PresentationSlide, 0, len(stops))
	for i, st := range stops {
		title := strings.TrimSpace(st.Name)
		if title == "" {
			title = fmt.Sprintf("Slide %d", i+1)
		}
		mode := "custom"
		if st.TargetType != "" && st.TargetType != "coords" && st.TargetID != "" {
			mode = "target"
		}
		transType := "camera-fly"
		transDur := st.TravelDuration
		if i == 0 {
			transType = "cut"
			transDur = 0
		} else if transDur <= 0 {
			transDur = 1.2
		}
		sl := PresentationSlide{
			ID:               s.nextPresentationSlideIDLocked(),
			Title:            title,
			TransitionType:   transType,
			TransitionDur:    transDur,
			TransitionEasing: st.Easing,
			HoldDuration:     st.HoldDuration,
			TimelineMode:     "continuous",
			Camera: PresentationCameraView{
				Mode:       mode,
				TargetType: st.TargetType,
				TargetID:   st.TargetID,
				X:          st.X,
				Y:          st.Y,
				Zoom:       st.Zoom,
				Roll:       st.Roll,
			},
		}
		normalizePresentationSlide(&sl, title)
		slides = append(slides, sl)
	}
	s.presentation.Slides = slides
	s.presentation.Enabled = true
	s.presentation.ActiveSlideID = slides[0].ID
	if s.presentation.DefaultHoldDur <= 0 {
		s.presentation.DefaultHoldDur = 3.0
	}
	s.revision++
	return DeepCopyPresentation(s.presentation), nil
}

// SyncPresentationToCameraJourney compiles storyboard slide framings into Stage 18-M2 Camera.Stops.
func (s *Scene) SyncPresentationToCameraJourney() (CameraConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.presentation.Slides) < 2 {
		return CameraConfig{}, errors.New("at least 2 presentation slides required to sync to multi-stop camera journey")
	}
	defaultHold := s.presentation.DefaultHoldDur
	if defaultHold <= 0 {
		defaultHold = 3.0
	}

	maxStops := len(s.presentation.Slides)
	if maxStops > 16 {
		maxStops = 16
	}
	stops := make([]CameraStop, 0, maxStops)
	totalDur := 0.0
	for i := 0; i < maxStops; i++ {
		sl := s.presentation.Slides[i]
		hold := sl.HoldDuration
		if hold <= 0 {
			hold = defaultHold
		}
		travel := sl.TransitionDur
		if i == 0 {
			travel = 0
		} else if travel <= 0 {
			travel = 0.1
		}
		totalDur += travel + hold
		tType := sl.Camera.TargetType
		tID := sl.Camera.TargetID
		if sl.Camera.Mode != "target" {
			tType = "coords"
			tID = ""
		}
		stops = append(stops, CameraStop{
			ID:             fmt.Sprintf("stop-%d", i+1),
			Name:           sl.Title,
			TargetType:     tType,
			TargetID:       tID,
			X:              sl.Camera.X,
			Y:              sl.Camera.Y,
			Zoom:           math.Max(1.0, sl.Camera.Zoom),
			Roll:           sl.Camera.Roll,
			HoldDuration:   hold,
			TravelDuration: travel,
			Easing:         sl.TransitionEasing,
		})
	}

	s.camera.Motion = "multi-stop"
	s.camera.Stops = stops
	if totalDur > 0 {
		s.camera.Duration = math.Round(totalDur*100.0) / 100.0
	}
	s.revision++
	return DeepCopyCamera(s.camera), nil
}

// resolveCanonicalTargetCenterLocked resolves a canonical target (e.g. "node-2", "group-1", "lite-3", "image-1")
// or (targetType, targetID) to percentage coordinates [0..100]. Returns (x, y, true) if found.
func (s *Scene) resolveCanonicalTargetCenterLocked(targetType, targetID string, canvasW, canvasH float64) (float64, float64, bool) {
	if canvasW <= 0 {
		canvasW = float64(s.canvas.Width)
		if canvasW <= 0 {
			canvasW = 1280
		}
	}
	if canvasH <= 0 {
		canvasH = float64(s.canvas.Height)
		if canvasH <= 0 {
			canvasH = 720
		}
	}

	tType := strings.ToLower(strings.TrimSpace(targetType))
	tID := strings.TrimSpace(targetID)
	if tType == "" && strings.Contains(tID, "-") {
		parts := strings.SplitN(tID, "-", 2)
		switch parts[0] {
		case "node", "group", "lite", "image", "glow", "ripple", "flow":
			tType = parts[0]
			if tType != "group" && tType != "image" {
				tID = parts[1]
			}
		}
	}

	var selType SelectionType
	switch tType {
	case "node":
		selType = SelectionNode
	case "image":
		selType = SelectionImage
	case "lite":
		selType = SelectionLite
	case "glow":
		selType = SelectionGlow
	case "ripple":
		selType = SelectionRipple
	case "flow":
		selType = SelectionFlow
	case "group":
		selType = SelectionGroup
	default:
		return 50, 50, false
	}

	if b, ok := s.getItemPixelBoundsLocked(SelectionItem{Type: selType, ID: StringID(tID)}, canvasW, canvasH); ok {
		return (b.cx() / canvasW) * 100.0, (b.cy() / canvasH) * 100.0, true
	}
	// Try prefixed ID fallback (e.g. "group-1" vs "1", "image-1" vs "1")
	if tType == "group" && !strings.HasPrefix(tID, "group-") {
		if b, ok := s.getItemPixelBoundsLocked(SelectionItem{Type: SelectionGroup, ID: StringID("group-" + tID)}, canvasW, canvasH); ok {
			return (b.cx() / canvasW) * 100.0, (b.cy() / canvasH) * 100.0, true
		}
	}
	if tType == "image" && !strings.HasPrefix(tID, "image-") {
		if b, ok := s.getItemPixelBoundsLocked(SelectionItem{Type: SelectionImage, ID: StringID("image-" + tID)}, canvasW, canvasH); ok {
			return (b.cx() / canvasW) * 100.0, (b.cy() / canvasH) * 100.0, true
		}
	}
	return 50, 50, false
}

func presentationEase(easing string, t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	switch easing {
	case "linear":
		return t
	case "cinematic":
		// Smooth quintic ease-in-out
		if t < 0.5 {
			return 16 * t * t * t * t * t
		}
		return 1 - math.Pow(-2*t+2, 5)/2
	case "whip":
		// Fast middle acceleration
		if t < 0.5 {
			return 4 * t * t * t
		}
		return 1 - math.Pow(-2*t+2, 3)/2
	default:
		// Standard cubic ease-in-out
		if t < 0.5 {
			return 2 * t * t
		}
		return 1 - math.Pow(-2*t+2, 2)/2
	}
}

// CompilePresentationTimeline builds the deterministic non-overlapping schedule for all slides.
func CompilePresentationTimeline(cfg PresentationConfig) ([]PresentationSlideTiming, float64) {
	if len(cfg.Slides) == 0 {
		return nil, 0
	}
	defHold := cfg.DefaultHoldDur
	if defHold <= 0 {
		defHold = 3.0
	}
	schedule := make([]PresentationSlideTiming, len(cfg.Slides))
	cursor := 0.0
	for i, sl := range cfg.Slides {
		effTrans := sl.TransitionDur
		if i == 0 || sl.TransitionType == "cut" {
			effTrans = 0
		} else if effTrans < 0.1 {
			effTrans = 0.1
		}
		effHold := sl.HoldDuration
		if effHold <= 0 {
			effHold = defHold
		}
		tStart := cursor
		tEnd := tStart + effTrans
		hStart := tEnd
		hEnd := hStart + effHold
		schedule[i] = PresentationSlideTiming{
			SlideID:         sl.ID,
			SlideIndex:      i,
			TransitionStart: math.Round(tStart*1000.0) / 1000.0,
			TransitionEnd:   math.Round(tEnd*1000.0) / 1000.0,
			HoldStart:       math.Round(hStart*1000.0) / 1000.0,
			HoldEnd:         math.Round(hEnd*1000.0) / 1000.0,
			EffectiveHold:   math.Round(effHold*1000.0) / 1000.0,
			EffectiveTrans:  math.Round(effTrans*1000.0) / 1000.0,
		}
		cursor = hEnd
	}
	return schedule, math.Round(cursor*1000.0) / 1000.0
}

// EvaluatePresentationAtTime deterministically evaluates the active slide, camera framing,
// transition progress, optical spotlight, visibility overrides, and missing target warnings at timeSec.
func (s *Scene) EvaluatePresentationAtTime(timeSec, canvasW, canvasH float64) PresentationEvalResult {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if canvasW <= 0 {
		canvasW = float64(s.canvas.Width)
		if canvasW <= 0 {
			canvasW = 1280
		}
	}
	if canvasH <= 0 {
		canvasH = float64(s.canvas.Height)
		if canvasH <= 0 {
			canvasH = 720
		}
	}

	cfg := s.presentation
	if len(cfg.Slides) == 0 {
		return PresentationEvalResult{HasSlides: false, Time: timeSec}
	}

	schedule, totalDur := CompilePresentationTimeline(cfg)
	t := timeSec
	if t < 0 {
		t = 0
	}
	if totalDur > 0 {
		if cfg.LoopDeck {
			t = math.Mod(t, totalDur)
		} else if t > totalDur {
			t = totalDur
		}
	}

	// Resolve each slide's camera coordinates cleanly, retaining last valid position if a target is missing
	type resolvedCam struct {
		x, y, zoom, roll float64
		missingTarget    string
	}
	resolved := make([]resolvedCam, len(cfg.Slides))
	lastX, lastY, lastZoom, lastRoll := 50.0, 50.0, 1.0, 0.0
	for i, sl := range cfg.Slides {
		rc := resolvedCam{
			x:    sl.Camera.X,
			y:    sl.Camera.Y,
			zoom: sl.Camera.Zoom,
			roll: sl.Camera.Roll,
		}
		if rc.zoom <= 0 {
			rc.zoom = 1.0
		}
		if sl.Camera.Mode == "overview" {
			rc.x, rc.y, rc.zoom, rc.roll = 50, 50, 1.0, 0
		} else if sl.Camera.Mode == "inherit" {
			rc.x, rc.y, rc.zoom, rc.roll = lastX, lastY, lastZoom, lastRoll
		} else if sl.Camera.Mode == "target" && sl.Camera.TargetID != "" {
			if tx, ty, ok := s.resolveCanonicalTargetCenterLocked(sl.Camera.TargetType, sl.Camera.TargetID, canvasW, canvasH); ok {
				rc.x, rc.y = tx, ty
			} else {
				// Non-destructive fallback: retain last valid camera position and warn
				rc.x, rc.y = lastX, lastY
				rc.missingTarget = fmt.Sprintf("%s:%s", sl.Camera.TargetType, sl.Camera.TargetID)
			}
		}
		lastX, lastY, lastZoom, lastRoll = rc.x, rc.y, rc.zoom, rc.roll
		resolved[i] = rc
	}

	activeIdx := len(schedule) - 1
	for i, win := range schedule {
		if t < win.HoldEnd || i == len(schedule)-1 {
			activeIdx = i
			break
		}
	}
	prevIdx := activeIdx
	if activeIdx > 0 {
		prevIdx = activeIdx - 1
	}

	win := schedule[activeIdx]
	sl := cfg.Slides[activeIdx]
	inTrans := activeIdx > 0 && win.EffectiveTrans > 0 && t < win.TransitionEnd
	rawProgress := 1.0
	if inTrans {
		rawProgress = (t - win.TransitionStart) / win.EffectiveTrans
		if rawProgress < 0 {
			rawProgress = 0
		}
		if rawProgress > 1 {
			rawProgress = 1
		}
	}
	eased := presentationEase(sl.TransitionEasing, rawProgress)

	fromCam := resolved[prevIdx]
	toCam := resolved[activeIdx]
	camX := fromCam.x + (toCam.x-fromCam.x)*eased
	camY := fromCam.y + (toCam.y-fromCam.y)*eased
	camZoom := fromCam.zoom + (toCam.zoom-fromCam.zoom)*eased
	camRoll := fromCam.roll + (toCam.roll-fromCam.roll)*eased

	clamp := true
	if s.camera.ClampToCanvas != nil {
		clamp = *s.camera.ClampToCanvas
	}
	_, _, _, camTransform := ComputeCameraTransformWithBounds(canvasW, canvasH, camX, camY, camZoom, camRoll, clamp)

	localTime := math.Max(0, t-win.HoldStart)
	sceneAnimTime := t
	switch sl.TimelineMode {
	case "timestamp":
		sceneAnimTime = sl.StartTime
	case "range":
		span := sl.EndTime - sl.StartTime
		if span > 0 {
			if localTime >= span {
				sceneAnimTime = sl.EndTime
			} else {
				sceneAnimTime = sl.StartTime + localTime
			}
		} else {
			sceneAnimTime = sl.StartTime
		}
	}

	var missing []string
	if toCam.missingTarget != "" {
		missing = append(missing, toCam.missingTarget)
	}
	spotX, spotY, hasSpot := 50.0, 50.0, false
	if sl.SpotlightTarget != "" {
		if sx, sy, ok := s.resolveCanonicalTargetCenterLocked("", sl.SpotlightTarget, canvasW, canvasH); ok {
			spotX, spotY, hasSpot = sx, sy, true
		} else {
			missing = append(missing, sl.SpotlightTarget)
		}
	} else if sl.OpticalPreset == "spotlight-target" {
		spotX, spotY, hasSpot = camX, camY, true
	}

	return PresentationEvalResult{
		HasSlides:          true,
		Time:               math.Round(t*1000.0) / 1000.0,
		TotalDuration:      totalDur,
		ActiveSlideIndex:   activeIdx,
		ActiveSlideID:      sl.ID,
		ActiveSlideTitle:   sl.Title,
		ActiveSlideNotes:   sl.Notes,
		PrevSlideIndex:     prevIdx,
		InTransition:       inTrans,
		TransitionType:     sl.TransitionType,
		TransitionProgress: math.Round(rawProgress*10000.0) / 10000.0,
		LocalSlideTime:     math.Round(localTime*1000.0) / 1000.0,
		SceneAnimTime:      math.Round(sceneAnimTime*1000.0) / 1000.0,
		CamX:               math.Round(camX*1000.0) / 1000.0,
		CamY:               math.Round(camY*1000.0) / 1000.0,
		CamZoom:            math.Round(camZoom*1000.0) / 1000.0,
		CamRoll:            math.Round(camRoll*1000.0) / 1000.0,
		CamTransform:       camTransform,
		OpticalPreset:      sl.OpticalPreset,
		SpotlightTarget:    sl.SpotlightTarget,
		SpotlightX:         math.Round(spotX*100.0) / 100.0,
		SpotlightY:         math.Round(spotY*100.0) / 100.0,
		HasSpotlightCoords: hasSpot,
		HiddenTargets:      append([]string(nil), sl.HiddenTargets...),
		RevealedTargets:    append([]string(nil), sl.RevealedTargets...),
		MissingTargets:     missing,
		Schedule:           schedule,
	}
}
