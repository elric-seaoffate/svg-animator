package sva

import (
	"encoding/json"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

func TestStage19M1_SVARoundTripStage18AndRotation(t *testing.T) {
	// Structured Camera, Optical, Frame, Composites, Node.Rotation, Image.Rotation
	// alongside conflicting legacy Controls keys to verify structured fields are authoritative.
	studioPayload := map[string]any{
		"version": "1.2.0",
		"canvas": map[string]any{
			"width":        1920,
			"height":       1080,
			"duration":     14.5,
			"playbackMode": "pingpong",
			"pattern":      "grid",
			"gridSize":     40,
			"bgColor":      "#10141c",
		},
		"camera": map[string]any{
			"motion":         "multi-stop",
			"duration":       14.5,
			"loop":           "pingpong",
			"startX":         25.0,
			"startY":         30.0,
			"startZoom":      1.35,
			"endX":           75.0,
			"endY":           70.0,
			"endZoom":        2.1,
			"startRoll":      -12.5,
			"endRoll":        18.0,
			"shakeIntensity": 0.45,
			"shakeFreq":      3.2,
			"shakeEnvelope":  "fade-out",
			"clampToCanvas":  true,
			"stops": []map[string]any{
				{"id": "stop-1", "label": "Overview", "x": 50, "y": 50, "zoom": 1.0, "holdDur": 1.5, "travelDur": 2.0},
				{"id": "stop-2", "label": "Detail", "x": 72, "y": 38, "zoom": 2.2, "roll": 8.0, "holdDur": 2.0, "travelDur": 1.8},
			},
		},
		"optical": map[string]any{
			"type":      "focus-pull",
			"startBlur": 14.0,
			"endBlur":   0.5,
			"focusDur":  6.5,
			"focusPosX": 64.0,
			"coord": map[string]any{
				"syncTiming": "camera-stops",
				"focalSpace": "camera-target",
			},
		},
		"frame": map[string]any{
			"frame":         true,
			"frameStyle":    "mahogany",
			"frameDepth":    36.0,
			"frameLighting": true,
			"frameLightDir": "tr",
			"frameLightInt": 0.75,
			"frameShadow":   0.4,
			"frameFillet":   true,
		},
		"controls": map[string]any{
			// Legacy / stale control values that MUST NOT overwrite structured configs
			"cameraMotionSelect":  "static",
			"startZoomSlider":     "1.0",
			"endZoomSlider":       "1.0",
			"effectSelect":        "none",
			"exportDurationInput": "99",
			"chkModuleFrame":      false,
		},
		"nodes": []scene.Node{
			{ID: "1", Shape: "rounded", Text: "Rotated Node", X: 40, Y: 50, Width: 180, Height: 90, Rotation: -35.5, PinToViewport: true},
		},
		"nodesCounter": 1,
		"images": []scene.Image{
			{ID: "image-1", Name: "Card", X: 60, Y: 50, Width: 240, Height: 160, Rotation: 145.0, Opacity: 0.9},
		},
		"imagesCounter":      1,
		"liteEffectsCounter": 7,
		"composites": []scene.CompositeDef{
			{ID: "comp-1", Name: "StatusCard"},
		},
		"compositesCounter": 3,
	}

	rawJSON, err := json.Marshal(studioPayload)
	if err != nil {
		t.Fatalf("marshal studio payload: %v", err)
	}

	proj, err := BuildProjectFromStudioState("Stage19 RoundTrip", "Verify M1-1", rawJSON)
	if err != nil {
		t.Fatalf("BuildProjectFromStudioState: %v", err)
	}

	svaBytes, err := Encode(proj)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	decoded, err := Decode(svaBytes)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}

	// Verify structured Camera survived intact (not overwritten by legacy controls)
	if decoded.Scene.Camera.Motion != "multi-stop" {
		t.Fatalf("expected camera.motion=multi-stop, got %q", decoded.Scene.Camera.Motion)
	}
	if len(decoded.Scene.Camera.Stops) != 2 {
		t.Fatalf("expected 2 camera stops, got %d", len(decoded.Scene.Camera.Stops))
	}
	if decoded.Scene.Camera.StartRoll != -12.5 || decoded.Scene.Camera.EndRoll != 18.0 {
		t.Fatalf("camera roll mismatch: start=%v end=%v", decoded.Scene.Camera.StartRoll, decoded.Scene.Camera.EndRoll)
	}
	if decoded.Scene.Camera.ShakeIntensity != 0.45 {
		t.Fatalf("camera shakeIntensity mismatch: %v", decoded.Scene.Camera.ShakeIntensity)
	}

	// Verify structured Optical survived intact
	if decoded.Scene.Optical.Type != "focus-pull" {
		t.Fatalf("expected optical.type=focus-pull, got %q", decoded.Scene.Optical.Type)
	}
	if decoded.Scene.Optical.Coord == nil || decoded.Scene.Optical.Coord.FocalSpace != "camera-target" || decoded.Scene.Optical.StartBlur != 14.0 || decoded.Scene.Optical.FocusPosX != 64.0 {
		t.Fatalf("optical fields mismatch: %+v", decoded.Scene.Optical)
	}

	// Verify Frame & Canvas survived intact
	if !decoded.Scene.Frame.Enabled || decoded.Scene.Frame.Style != "mahogany" {
		t.Fatalf("frame mismatch: %+v", decoded.Scene.Frame)
	}
	if decoded.Scene.Canvas.Duration != 14.5 || decoded.Scene.Canvas.Width != 1920 {
		t.Fatalf("canvas mismatch: %+v", decoded.Scene.Canvas)
	}

	// Verify Composites, Counters, and Node/Image Rotation
	if len(decoded.Scene.Composites) != 1 || decoded.Scene.Composites[0].ID != "comp-1" || decoded.Scene.CompositesCounter != 3 {
		t.Fatalf("composites mismatch: %+v counter=%d", decoded.Scene.Composites, decoded.Scene.CompositesCounter)
	}
	if decoded.Scene.LiteEffectsCounter != 7 {
		t.Fatalf("expected liteEffectsCounter=7, got %d", decoded.Scene.LiteEffectsCounter)
	}
	if len(decoded.Scene.Nodes) != 1 || decoded.Scene.Nodes[0].Rotation != -35.5 || !decoded.Scene.Nodes[0].PinToViewport {
		t.Fatalf("node rotation/pin mismatch: %+v", decoded.Scene.Nodes)
	}
	if len(decoded.Scene.Images) != 1 || decoded.Scene.Images[0].Rotation != 145.0 {
		t.Fatalf("image rotation mismatch: %+v", decoded.Scene.Images)
	}
}
