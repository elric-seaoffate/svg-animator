package sva

import (
	"encoding/json"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

func TestStage19M2_PresentationSVARoundTrip(t *testing.T) {
	payload := map[string]any{
		"version": "1.2.0",
		"canvas":  map[string]any{"width": 1280, "height": 720, "duration": 10.0, "playbackMode": "once"},
		"nodes": []scene.Node{
			{ID: "1", Shape: "rounded", Text: "Gateway", X: 30, Y: 40, Width: 150, Height: 70},
		},
		"presentation": scene.PresentationConfig{
			Enabled:        true,
			Title:          "Architecture Walkthrough",
			AutoPlay:       true,
			LoopDeck:       false,
			ShowCaptions:   true,
			DefaultHoldDur: 3.5,
			ActiveSlideID:  "slide-2",
			Slides: []scene.PresentationSlide{
				{
					ID:               "slide-1",
					Title:            "Overview",
					Notes:            "Global topology",
					TransitionType:   "cut",
					HoldDuration:     2.5,
					Camera:           scene.PresentationCameraView{Mode: "overview", X: 50, Y: 50, Zoom: 1.0},
					HiddenTargets:    []string{},
					RevealedTargets:  []string{"node-1"},
				},
				{
					ID:               "slide-2",
					Title:            "Gateway Focus",
					Notes:            "Spotlight ingress",
					TransitionType:   "camera-fly",
					TransitionDur:    1.4,
					TransitionEasing: "cinematic",
					HoldDuration:     4.0,
					TimelineMode:     "range",
					StartTime:        1.0,
					EndTime:          5.0,
					Camera:           scene.PresentationCameraView{Mode: "target", TargetType: "node", TargetID: "1", X: 30, Y: 40, Zoom: 2.2, Roll: -5},
					OpticalPreset:    "spotlight-target",
					SpotlightTarget:  "node-1",
					HiddenTargets:    []string{"group-2"},
				},
			},
		},
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	proj, err := BuildProjectFromStudioState("PresDeck", "Stage 19-M2", raw)
	if err != nil {
		t.Fatalf("BuildProjectFromStudioState: %v", err)
	}
	svaBytes, err := Encode(proj)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	dec, err := Decode(svaBytes)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	p := dec.Scene.Presentation
	if !p.Enabled || p.Title != "Architecture Walkthrough" || len(p.Slides) != 2 || p.Slides[1].TransitionEasing != "cinematic" || p.Slides[1].SpotlightTarget != "node-1" || len(p.Slides[1].HiddenTargets) != 1 {
		t.Fatalf("presentation SVA round-trip mismatch: %+v", p)
	}
}
