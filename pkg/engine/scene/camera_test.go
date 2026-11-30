package scene

import (
	"math"
	"testing"
)

func TestValidateCamera(t *testing.T) {
	valid := CameraConfig{
		Motion:   "ken-burns",
		Duration: 5.0,
	}
	if err := ValidateCamera(&valid); err != nil {
		t.Fatalf("expected valid camera, got error: %v", err)
	}

	invalidMotion := CameraConfig{
		Motion: "non-existent-motion",
	}
	if err := ValidateCamera(&invalidMotion); err == nil {
		t.Errorf("expected error for invalid motion")
	}

	negativeDuration := CameraConfig{
		Duration: -5.0,
	}
	if err := ValidateCamera(&negativeDuration); err == nil {
		t.Errorf("expected error for negative duration")
	}
}

func TestComputeCameraTransform(t *testing.T) {
	w, h := 1920.0, 1080.0

	// Zoom centered (zx=50, zy=50, zz=1.5, roll=0)
	tx, ty, safeZoom, transformStr := ComputeCameraTransform(w, h, 50, 50, 1.5, 0)

	if math.Abs(safeZoom-1.5) > 0.001 {
		t.Errorf("expected safeZoom ~1.5, got %v", safeZoom)
	}

	// Verify clamping matches JS formula:
	// safeZoom = 1.5
	// vw = 1920 / 1.5 = 1280, vh = 1080 / 1.5 = 720
	// vx = 0.5 * 1920 - 640 = 320, vy = 0.5 * 1080 - 360 = 180
	// tx = -320 * 1.5 = -480, ty = -180 * 1.5 = -270
	expectedTX := -480.0
	expectedTY := -270.0
	if math.Abs(tx-expectedTX) > 0.1 || math.Abs(ty-expectedTY) > 0.1 {
		t.Errorf("expected tx=%v ty=%v, got tx=%v ty=%v", expectedTX, expectedTY, tx, ty)
	}
	if transformStr == "" {
		t.Errorf("expected non-empty transform string")
	}

	// Clamping at boundary
	txClamp, tyClamp, _, _ := ComputeCameraTransform(w, h, 0, 0, 2.0, 0)
	if txClamp != 0 || tyClamp != 0 {
		t.Errorf("expected clamped tx=0 ty=0 for origin, got tx=%v ty=%v", txClamp, tyClamp)
	}
}

func TestEvaluateCameraAtTime(t *testing.T) {
	cfg := CameraConfig{
		Motion:    "ken-burns",
		Duration:  10.0,
		Loop:      "once",
		StartX:    50,
		StartY:    50,
		StartZoom: 1.0,
		EndX:      50,
		EndY:      50,
		EndZoom:   3.0,
	}

	_, _, scale0, _, _, _ := EvaluateCameraAtTime(cfg, 0.0, 1000, 1000, nil)
	if math.Abs(scale0-1.0) > 0.001 {
		t.Errorf("expected scale 1.0 at t=0, got %v", scale0)
	}

	_, _, scale5, _, _, _ := EvaluateCameraAtTime(cfg, 5.0, 1000, 1000, nil)
	if math.Abs(scale5-2.0) > 0.001 {
		t.Errorf("expected scale 2.0 at t=5s (50%% of 10s), got %v", scale5)
	}

	_, _, scale10, _, _, _ := EvaluateCameraAtTime(cfg, 10.0, 1000, 1000, nil)
	if math.Abs(scale10-3.0) > 0.001 {
		t.Errorf("expected scale 3.0 at t=10s, got %v", scale10)
	}
}

func TestSceneCameraCRUD(t *testing.T) {
	sc := NewScene()
	initialRev := sc.Revision()

	cam := sc.GetCamera()
	if cam.Motion != "static" && cam.Motion != "" {
		t.Errorf("expected default camera motion empty or static, got %s", cam.Motion)
	}

	updated := CameraConfig{
		Motion:    "ken-burns",
		Duration:  8.0,
		StartZoom: 1.5,
	}
	sc.UpdateCamera(updated)

	if sc.Revision() <= initialRev {
		t.Errorf("expected revision increment after UpdateCamera")
	}

	retrieved := sc.GetCamera()
	if retrieved.Motion != "ken-burns" || retrieved.Duration != 8.0 || retrieved.StartZoom != 1.5 {
		t.Errorf("camera properties mismatch: %+v", retrieved)
	}
}

func TestStage18M2ExtendedCameraMovements(t *testing.T) {
	allModes := []string{
		"static", "ken-burns", "pan", "push-in", "pull-back",
		"whip-pan", "tracking", "reveal", "camera-roll",
		"camera-shake", "multi-stop", "perspective-tilt", "handheld-drift",
	}
	for _, m := range allModes {
		cfg := CameraConfig{
			Motion:   m,
			Duration: 4.0,
		}
		if m == "multi-stop" {
			cfg.Stops = []CameraStop{
				{ID: "s1", X: 25, Y: 30, Zoom: 1.0, HoldDuration: 0.5},
				{ID: "s2", X: 75, Y: 70, Zoom: 1.6, TravelDuration: 2.0, HoldDuration: 0.5},
			}
		}
		if err := ValidateCamera(&cfg); err != nil {
			t.Fatalf("expected motion %q to validate, got error: %v", m, err)
		}
	}

	// Test geometric push-in zoom at midpoint u=0.5 with linear easing: sqrt(1.0 * 4.0) = 2.0
	pushCfg := CameraConfig{
		Motion:    "push-in",
		Duration:  4.0,
		Easing:    "linear",
		Loop:      "once",
		StartX:    50,
		StartY:    50,
		StartZoom: 1.0,
		EndX:      50,
		EndY:      50,
		EndZoom:   4.0,
	}
	stMid := EvaluateCameraStateAtTime(pushCfg, nil, 2.0, 1280, 720, nil)
	if math.Abs(stMid.Scale-2.0) > 0.02 {
		t.Errorf("expected geometric push-in midpoint zoom ~2.0, got %.4f", stMid.Scale)
	}

	// Test Prevent Overscan (ClampToCanvas = false) allowing 1.0x diagram pan and <1.0x wide view
	unclamped := false
	panCfg := CameraConfig{
		Motion:        "pan",
		Duration:      4.0,
		Easing:        "linear",
		Loop:          "once",
		StartX:        20,
		StartY:        50,
		StartZoom:     0.85,
		EndX:          80,
		EndY:          50,
		EndZoom:       0.85,
		ClampToCanvas: &unclamped,
	}
	st0 := EvaluateCameraStateAtTime(panCfg, nil, 0.0, 1000, 1000, nil)
	st4 := EvaluateCameraStateAtTime(panCfg, nil, 4.0, 1000, 1000, nil)
	if math.Abs(st0.Scale-0.85) > 0.001 {
		t.Errorf("expected unclamped zoom 0.85, got %.4f", st0.Scale)
	}
	if math.Abs(st0.TranslateX-st4.TranslateX) < 100 {
		t.Errorf("expected unclamped pan to translate across canvas, got tx0=%.2f tx4=%.2f", st0.TranslateX, st4.TranslateX)
	}

	// Test 2D Camera Roll around viewport centre
	rollCfg := CameraConfig{
		Motion:    "camera-roll",
		Duration:  2.0,
		Easing:    "linear",
		StartX:    50,
		StartY:    50,
		StartZoom: 1.2,
		EndX:      50,
		EndY:      50,
		EndZoom:   1.2,
		StartRoll: -10,
		EndRoll:   10,
	}
	stRoll0 := EvaluateCameraStateAtTime(rollCfg, nil, 0.0, 1280, 720, nil)
	stRoll2 := EvaluateCameraStateAtTime(rollCfg, nil, 2.0, 1280, 720, nil)
	if math.Abs(stRoll0.Roll+10) > 0.01 || math.Abs(stRoll2.Roll-10) > 0.01 {
		t.Errorf("expected roll -10 -> +10, got %.2f -> %.2f", stRoll0.Roll, stRoll2.Roll)
	}

	// Test deterministic stateless Camera Shake (identical evaluation forward & backward)
	shakeCfg := CameraConfig{
		Motion:         "camera-shake",
		Duration:       3.0,
		StartX:         50,
		StartY:         50,
		StartZoom:      1.2,
		EndX:           50,
		EndY:           50,
		EndZoom:        1.2,
		ShakeIntensity: 2.0,
		ShakeFreq:      10.0,
		ShakeEnvelope:  "peak",
	}
	shkA := EvaluateCameraStateAtTime(shakeCfg, nil, 1.35, 1280, 720, nil)
	shkB := EvaluateCameraStateAtTime(shakeCfg, nil, 1.35, 1280, 720, nil)
	if shkA.TranslateX != shkB.TranslateX || shkA.TranslateY != shkB.TranslateY {
		t.Errorf("expected deterministic stateless camera shake at t=1.35s")
	}

	// Test Animated 2.5D Perspective Tilt
	perspCfg := CameraConfig{
		Motion:    "perspective-tilt",
		Mode:      "animated",
		Duration:  4.0,
		Easing:    "linear",
		StartX:    50,
		StartY:    50,
		StartZoom: 1.0,
		TiltX:     20,
		TiltY:     -10,
		EndTiltX:  -20,
		EndTiltY:  10,
	}
	p0 := EvaluateCameraStateAtTime(perspCfg, nil, 0.0, 1280, 720, nil)
	p2 := EvaluateCameraStateAtTime(perspCfg, nil, 2.0, 1280, 720, nil)
	p4 := EvaluateCameraStateAtTime(perspCfg, nil, 4.0, 1280, 720, nil)
	if math.Abs(p0.RotateX-20) > 0.01 || math.Abs(p2.RotateX) > 0.01 || math.Abs(p4.RotateX+20) > 0.01 {
		t.Errorf("expected animated RotateX 20 -> 0 -> -20, got %.2f -> %.2f -> %.2f", p0.RotateX, p2.RotateX, p4.RotateX)
	}
}

func TestStage18M2MultiStopJourneyAndDeletedTargetFallback(t *testing.T) {
	sc := NewScene()
	n1 := sc.CreateNode(Node{ID: "node-1", Name: "Ingress", X: 25, Y: 35, Width: 160, Height: 80}, nil, false)
	n2 := sc.CreateNode(Node{ID: "node-2", Name: "Core", X: 75, Y: 65, Width: 160, Height: 80}, nil, false)

	unclamped := false
	camCfg := CameraConfig{
		Motion:        "multi-stop",
		Loop:          "once",
		ClampToCanvas: &unclamped,
		Stops: []CameraStop{
			{ID: "stop-1", Name: "Overview", TargetType: "coords", X: 50, Y: 50, Zoom: 1.0, HoldDuration: 1.0},
			{ID: "stop-2", Name: "Ingress", TargetType: "node", TargetID: string(n1.ID), X: 25, Y: 35, Zoom: 1.5, TravelDuration: 2.0, HoldDuration: 1.0, Easing: "linear"},
			{ID: "stop-3", Name: "Core", TargetType: "node", TargetID: string(n2.ID), X: 75, Y: 65, Zoom: 1.8, TravelDuration: 2.0, HoldDuration: 1.0, Easing: "linear"},
		},
	}

	// Verify zero-overshoot stationary hold on Stop 2 (t in [3.0, 4.0])
	stHoldStart := EvaluateCameraStateAtTime(camCfg, sc, 3.05, 1280, 720, nil)
	stHoldMid := EvaluateCameraStateAtTime(camCfg, sc, 3.50, 1280, 720, nil)
	stHoldEnd := EvaluateCameraStateAtTime(camCfg, sc, 3.95, 1280, 720, nil)
	if math.Abs(stHoldStart.FocalX-25.0) > 0.01 || math.Abs(stHoldMid.FocalX-25.0) > 0.01 || math.Abs(stHoldEnd.FocalX-25.0) > 0.01 {
		t.Errorf("expected stationary hold at Stop 2 (X=25), got %.3f, %.3f, %.3f", stHoldStart.FocalX, stHoldMid.FocalX, stHoldEnd.FocalX)
	}
	if stHoldMid.SpeedPxPerSec > 0.5 {
		t.Errorf("expected ~0 velocity during stationary hold at Stop 2, got %.2f px/s", stHoldMid.SpeedPxPerSec)
	}

	// Move node-1 and verify dynamic target resolution
	sc.UpdateNode(Node{ID: n1.ID, Name: "Ingress", X: 32, Y: 40, Width: 160, Height: 80})
	stMoved := EvaluateCameraStateAtTime(camCfg, sc, 3.50, 1280, 720, nil)
	if math.Abs(stMoved.FocalX-32.0) > 0.01 || math.Abs(stMoved.FocalY-40.0) > 0.01 {
		t.Errorf("expected Stop 2 to dynamically track moved node-1 to (32, 40), got (%.2f, %.2f)", stMoved.FocalX, stMoved.FocalY)
	}

	// Delete node-1 and verify graceful fallback to saved coordinates + TargetMissing flag
	sc.RemoveNode(n1.ID)
	resolved, anyMissing := ResolveCameraStops(camCfg, sc, 1280, 720)
	if !anyMissing || !resolved[1].TargetMissing {
		t.Errorf("expected Stop 2 TargetMissing=true after deleting node-1")
	}
	stAfterDelete := EvaluateCameraStateAtTime(camCfg, sc, 3.50, 1280, 720, nil)
	if math.Abs(stAfterDelete.FocalX-25.0) > 0.01 || math.Abs(stAfterDelete.FocalY-35.0) > 0.01 {
		t.Errorf("expected Stop 2 to fall back to saved coordinates (25, 35) after target deletion, got (%.2f, %.2f)", stAfterDelete.FocalX, stAfterDelete.FocalY)
	}
}

func TestStage18M2CoordinatedCameraAndOptics(t *testing.T) {
	unclamped := false
	camCfg := CameraConfig{
		Motion:        "whip-pan",
		Duration:      2.0,
		HoldStart:     1.0,
		HoldEnd:       1.0,
		Easing:        "whip",
		Loop:          "once",
		StartX:        20,
		StartY:        50,
		StartZoom:     1.2,
		EndX:          80,
		EndY:          50,
		EndZoom:       1.2,
		ClampToCanvas: &unclamped,
	}
	optCfg := OpticalConfig{
		Type:  "motion-blur",
		Mode:  "animated",
		MBInt: 24.0,
		Coord: &OpticalCoordinationConfig{
			SyncTiming:    "camera-move",
			VelocityLink:  true,
			VelocityGain:  1.2,
			AutoDirection: true,
		},
	}

	// During initial hold (t=0.4s): camera velocity is 0 -> motion blur must bypass (0px)
	camHold := EvaluateCameraStateAtTime(camCfg, nil, 0.4, 1280, 720, nil)
	optHold := EvaluateCoordinatedOpticalStateAtTime(optCfg, camCfg, camHold, nil, 0.4, 1280, 720, nil)
	if optHold.Blur > 0.05 || !optHold.FilterBypass {
		t.Errorf("expected velocity-linked motion blur to be 0px (bypassed) during camera hold, got blur=%.2f bypass=%v", optHold.Blur, optHold.FilterBypass)
	}

	// At mid-whip-pan (t=2.0s): camera velocity peaks -> motion blur must be active and aligned
	camMove := EvaluateCameraStateAtTime(camCfg, nil, 2.0, 1280, 720, nil)
	optMove := EvaluateCoordinatedOpticalStateAtTime(optCfg, camCfg, camMove, nil, 2.0, 1280, 720, nil)
	if optMove.Blur < 5.0 || optMove.FilterBypass {
		t.Errorf("expected velocity-linked motion blur > 5px during whip-pan peak, got blur=%.2f bypass=%v (speed=%.1f px/s)", optMove.Blur, optMove.FilterBypass, camMove.SpeedPxPerSec)
	}

	// Test Scene-space focal projection (FocalSpace: "scene")
	focusOpt := OpticalConfig{
		Type:            "focus-pull",
		Mode:            "static",
		FocusRegionMode: "radial-spot",
		StartBlur:       12,
		FocusPosX:       80,
		FocusPosY:       50,
		FocusRadius:     25,
		FocusFeather:    15,
		Coord: &OpticalCoordinationConfig{
			FocalSpace: "scene",
		},
	}
	// When camera is centered on (80, 50) at t=3.5s, scene point (80, 50) projects to viewport center (50%, 50%)
	camEnd := EvaluateCameraStateAtTime(camCfg, nil, 3.5, 1280, 720, nil)
	optEnd := EvaluateCoordinatedOpticalStateAtTime(focusOpt, camCfg, camEnd, nil, 3.5, 1280, 720, nil)
	if math.Abs(optEnd.PosX-50.0) > 0.5 || math.Abs(optEnd.PosY-50.0) > 0.5 {
		t.Errorf("expected scene focal point (80,50) to project to viewport (50,50) when camera centers on (80,50), got (%.2f, %.2f)", optEnd.PosX, optEnd.PosY)
	}
}

func TestStage18M2PinToViewportOnObjectsAndGroups(t *testing.T) {
	sc := NewScene()
	n1 := sc.CreateNode(Node{ID: "node-1", Name: "Badge", X: 10, Y: 10, PinToViewport: true}, nil, false)
	if !n1.PinToViewport {
		t.Errorf("expected node-1 PinToViewport=true")
	}
	le1 := sc.CreateLiteEffect(LiteEffect{ID: "lite-1", Kind: "pulse", PinToViewport: false})
	im1, _ := sc.CreateImage(Image{ID: "image-1", Name: "Logo", Width: 100, Height: 40, PinToViewport: false})

	grp, err := sc.CreateGroup("HUD Group", []GroupMember{
		{Type: SelectionLite, ID: le1.ID},
		{Type: SelectionImage, ID: im1.ID},
	})
	if err != nil {
		t.Fatalf("CreateGroup failed: %v", err)
	}
	updatedGrp, err := sc.SetGroupPinToViewport(grp.ID, true)
	if err != nil {
		t.Fatalf("SetGroupPinToViewport failed: %v", err)
	}
	if !updatedGrp.PinToViewport {
		t.Errorf("expected group PinToViewport=true")
	}
	gotLite, ok := sc.GetLiteEffect(le1.ID)
	if !ok || !gotLite.PinToViewport {
		t.Errorf("expected member lite-1 PinToViewport=true after group pin")
	}
	gotImg, ok := sc.GetImage(im1.ID)
	if !ok || !gotImg.PinToViewport {
		t.Errorf("expected member image-1 PinToViewport=true after group pin")
	}
}

