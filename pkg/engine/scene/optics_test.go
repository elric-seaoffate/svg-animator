package scene

import (
	"math"
	"strings"
	"testing"
)

func TestStage18M1_OpticalValidationAndModes(t *testing.T) {
	validTypes := []string{"none", "focus-pull", "tilt-shift", "motion-blur", "vignette", "color-grade", "chromatic-aberration", "bloom"}
	for _, tp := range validTypes {
		cfg := OpticalConfig{Type: tp}
		if err := ValidateOptical(&cfg); err != nil {
			t.Fatalf("expected type %q to be valid, got err: %v", tp, err)
		}
	}
	bad := OpticalConfig{Type: "lens-distortion"}
	if err := ValidateOptical(&bad); err == nil {
		t.Fatalf("expected unsupported type lens-distortion to fail validation")
	}

	// Default mode rules: focus-pull defaults to animated; others default to static
	if EffectiveOpticalMode(OpticalConfig{Type: "focus-pull"}) != "animated" {
		t.Fatalf("focus-pull should default to animated mode")
	}
	if EffectiveOpticalMode(OpticalConfig{Type: "tilt-shift"}) != "static" {
		t.Fatalf("tilt-shift should default to static mode when Mode is empty")
	}
	if EffectiveOpticalMode(OpticalConfig{Type: "tilt-shift", Mode: "animated"}) != "animated" {
		t.Fatalf("explicit animated mode should be respected")
	}
}

func TestStage18M1_SharedTimingDelayHoldsAndPlaybackModes(t *testing.T) {
	cfg := OpticalConfig{
		Type:       "focus-pull",
		Mode:       "animated",
		StartDelay: 1.0,
		HoldStart:  0.5,
		FocusDur:   2.0,
		HoldEnd:    0.5,
		OptLoop:    "once",
		Easing:     "linear",
		StartBlur:  20.0,
		EndBlur:    0.0,
	}

	// Pre-start delay (t = 0.4s < 1.0s): held at startBlur=20
	stPre := EvaluateOpticalStateAtTime(cfg, 0.4, 7.0, "once", 1280, 720, nil)
	if stPre.Blur != 20.0 || stPre.Progress != 0.0 || stPre.FilterBypass {
		t.Fatalf("pre-delay state mismatch: %+v", stPre)
	}

	// Inside HoldStart (t = 1.3s -> elapsed 0.3s <= 0.5s): held at startBlur=20
	stHold0 := EvaluateOpticalStateAtTime(cfg, 1.3, 7.0, "once", 1280, 720, nil)
	if stHold0.Blur != 20.0 || stHold0.Progress != 0.0 {
		t.Fatalf("holdStart state mismatch: %+v", stHold0)
	}

	// Midpoint of active transition (t = 2.5s -> elapsed 1.5s, 1.0s into 2.0s transition -> u=0.5): blur=10
	stMid := EvaluateOpticalStateAtTime(cfg, 2.5, 7.0, "once", 1280, 720, nil)
	if math.Abs(stMid.Blur-10.0) > 0.05 || math.Abs(stMid.Progress-0.5) > 0.01 {
		t.Fatalf("midpoint state mismatch: %+v", stMid)
	}

	// Completed once (t = 4.5s -> blur=0 -> FilterBypass must be true!)
	stEnd := EvaluateOpticalStateAtTime(cfg, 4.5, 7.0, "once", 1280, 720, nil)
	if stEnd.Blur != 0.0 || !stEnd.FilterBypass || stEnd.FilterAttr != "" {
		t.Fatalf("expected zero-blur filter bypass at end of focus pull, got: %+v", stEnd)
	}

	// Ping-Pong mode symmetry with holds:
	// passSpan = 0.5(h0) + 2.0(dur) + 0.5(h1) = 3.0s; reverse travel = 2.0s -> full pingpong cycle = 5.0s
	cfg.OptLoop = "pingpong"
	// At elapsed = 3.0s (t = 4.0s), end of peak hold -> u = 1.0 (blur = 0)
	stPeak := EvaluateOpticalStateAtTime(cfg, 4.0, 7.0, "once", 1280, 720, nil)
	if stPeak.Blur != 0.0 {
		t.Fatalf("pingpong peak hold mismatch: %+v", stPeak)
	}
	// At elapsed = 4.0s (t = 5.0s), halfway back on reverse leg -> u = 0.5 (blur = 10)
	stRevMid := EvaluateOpticalStateAtTime(cfg, 5.0, 7.0, "once", 1280, 720, nil)
	if math.Abs(stRevMid.Blur-10.0) > 0.05 {
		t.Fatalf("pingpong reverse midpoint mismatch: got blur=%.2f, want 10.0", stRevMid.Blur)
	}
}

func TestStage18M1_AllSevenEffectsAndReverseScrubbing(t *testing.T) {
	configs := []OpticalConfig{
		{
			Type: "tilt-shift", Mode: "animated", FocusDur: 4.0, Easing: "ease-in-out",
			TSShape: "linear", TSPosX: 25, TSPos: 30, TSWidth: 18, TSFeather: 12, TSAngle: -30, TSBlur: 16,
			TSEndPosX: 75, TSEndPos: 70, TSEndWidth: 32, TSEndFeather: 22, TSEndAngle: 30, TSEndBlur: 8,
		},
		{
			Type: "motion-blur", Mode: "animated", FocusDur: 4.0, Easing: "cinematic",
			MBInt: 24, MBAng: 350, MBEndInt: 24, MBEndAng: 10, MBEnvelope: "ramp-peak-ramp", MBRampRatio: 0.35,
		},
		{
			Type: "focus-pull", Mode: "animated", FocusDur: 4.0, Easing: "ease-out",
			FocusRegionMode: "radial-spot", StartBlur: 18, EndBlur: 4,
			FocusPosX: 20, FocusPosY: 30, FocusRadius: 25, FocusFeather: 15,
			FocusEndPosX: 80, FocusEndPosY: 70, FocusEndRadius: 60, FocusEndFeather: 25,
		},
		{
			Type: "vignette", Mode: "animated", FocusDur: 4.0,
			VigIntensity: 0.25, VigEndIntensity: 0.80, VigRadius: 75, VigEndRadius: 45,
			VigSoftness: 30, VigEndSoftness: 40, VigRoundness: 1.0, VigEndRoundness: 1.8,
			VigX: 50, VigY: 50, VigEndX: 65, VigEndY: 40, VigColor: "#000000", VigEndColor: "#1e1b4b",
		},
		{
			Type: "color-grade", Mode: "animated", FocusDur: 4.0,
			CGBrightness: 1.0, CGEndBrightness: 1.25, CGContrast: 1.0, CGEndContrast: 1.3,
			CGSaturation: 1.0, CGEndSaturation: 0.3, CGTintTemp: -40, CGEndTintTemp: 55,
		},
		{
			Type: "chromatic-aberration", Mode: "animated", FocusDur: 4.0,
			CAOffset: 0, CAEndOffset: 12, CAAngle: -45, CAEndAngle: 45, CAEnvelope: "start-to-end",
		},
		{
			Type: "bloom", Mode: "animated", FocusDur: 4.0,
			BloomThreshold: 0.75, BloomEndThreshold: 0.50, BloomIntensity: 0.3, BloomEndIntensity: 1.4,
			BloomRadius: 6, BloomEndRadius: 18,
		},
	}

	timestamps := []float64{0.0, 0.4, 1.0, 1.75, 2.0, 2.6, 3.3, 4.0}
	for _, cfg := range configs {
		forward := make([]OpticalFrameState, len(timestamps))
		for i, ts := range timestamps {
			forward[i] = EvaluateOpticalStateAtTime(cfg, ts, 4.0, "once", 1280, 1280, nil)
		}
		// Scrub backwards and verify bit-identical evaluation at every timestamp
		for i := len(timestamps) - 1; i >= 0; i-- {
			rev := EvaluateOpticalStateAtTime(cfg, timestamps[i], 4.0, "once", 1280, 1280, nil)
			if rev != forward[i] {
				t.Fatalf("backward scrubbing mismatch for %s at t=%.2f:\nforward=%+v\nreverse=%+v", cfg.Type, timestamps[i], forward[i], rev)
			}
		}
	}

	// Verify Motion Blur shortest-arc angle (350 -> 10 deg at u=0.5 crosses 0/360 deg, not 180 deg!)
	mbCfg := configs[1]
	mbCfg.Easing = "linear"
	mbMid := EvaluateOpticalStateAtTime(mbCfg, 2.0, 4.0, "once", 1280, 1280, nil)
	normAng := math.Mod(mbMid.MBAngle+360.0, 360.0)
	if normAng > 0.1 && normAng < 359.9 {
		t.Fatalf("expected shortest-arc midpoint of 350->10 deg to be 0/360 deg, got %.2f", mbMid.MBAngle)
	}
	if mbMid.Blur < 23.9 || mbMid.BlurY != 0 {
		t.Fatalf("expected ramp-peak-ramp motion blur peak=24 with BlurY=0 at midpoint, got Blur=%.2f BlurY=%.2f", mbMid.Blur, mbMid.BlurY)
	}
	mbStart := EvaluateOpticalStateAtTime(mbCfg, 0.0, 4.0, "once", 1280, 1280, nil)
	mbEnd := EvaluateOpticalStateAtTime(mbCfg, 4.0, 4.0, "once", 1280, 1280, nil)
	if !mbStart.FilterBypass || !mbEnd.FilterBypass {
		t.Fatalf("expected ramp-peak-ramp motion blur to bypass filter at t=0 (blur=%.2f) and t=end (blur=%.2f)", mbStart.Blur, mbEnd.Blur)
	}

	// Verify neutral Colour Grading triggers FilterBypass
	cgNeutral := OpticalConfig{
		Type: "color-grade", Mode: "static",
		CGBrightness: 1.0, CGContrast: 1.0, CGSaturation: 1.0, CGTintTemp: 0.0,
	}
	stCG := EvaluateOpticalStateAtTime(cgNeutral, 1.0, 4.0, "once", 1280, 720, nil)
	if !stCG.FilterBypass || stCG.FilterAttr != "" {
		t.Fatalf("expected neutral colour grade to set FilterBypass=true, got %+v", stCG)
	}

	// Verify Multi-Stop Rack Focus sequence with holds
	rackCfg := OpticalConfig{
		Type: "focus-pull", Mode: "animated", StartDelay: 0.5, OptLoop: "once", Easing: "linear",
		FocusRegionMode: "radial-spot",
		Stops: []OpticalStop{
			{Blur: 16, PosX: 20, PosY: 20, Width: 25, Feather: 15, HoldDuration: 0.5},
			{Blur: 0, PosX: 50, PosY: 50, Width: 40, Feather: 20, TravelDuration: 1.0, HoldDuration: 1.0},
			{Blur: 10, PosX: 80, PosY: 80, Width: 30, Feather: 15, TravelDuration: 1.0, HoldDuration: 0.5},
		},
	}
	// At t = 1.5s (0.5s delay + 0.5s stop0 hold + 0.5s halfway to stop1): blur=8, posX=35
	stRackMid1 := EvaluateOpticalStateAtTime(rackCfg, 1.5, 7.0, "once", 1280, 720, nil)
	if math.Abs(stRackMid1.Blur-8.0) > 0.05 || math.Abs(stRackMid1.PosX-35.0) > 0.05 {
		t.Fatalf("multi-stop rack mid1 mismatch: %+v", stRackMid1)
	}
	// At t = 2.5s (inside stop1 hold: blur=0 -> FilterBypass=true, posX=50)
	stRackHold1 := EvaluateOpticalStateAtTime(rackCfg, 2.5, 7.0, "once", 1280, 720, nil)
	if stRackHold1.Blur != 0 || !stRackHold1.FilterBypass || stRackHold1.PosX != 50 {
		t.Fatalf("multi-stop rack hold1 mismatch: %+v", stRackHold1)
	}
	// Verify MaskDataURI is generated for regional focus pull
	if !strings.HasPrefix(stRackMid1.MaskDataURI, "data:image/svg+xml;base64,") {
		t.Fatalf("expected base64 SVG mask data URI for regional focus pull")
	}

	// Verify Chromatic Aberration up to 40px, ramp-peak-ramp with CARampRatio, and luminance-assisted dispersion defs
	caRamp := OpticalConfig{
		Type: "chromatic-aberration", Mode: "animated", FocusDur: 4.0, Easing: "linear",
		CAOffset: 36.0, CAEndOffset: 10.0, CAAngle: 0, CAEndAngle: 180,
		CAEnvelope: "ramp-peak-ramp", CARampRatio: 0.25,
	}
	ca0 := EvaluateOpticalStateAtTime(caRamp, 0.0, 4.0, "once", 1280, 1280, nil)
	caMid := EvaluateOpticalStateAtTime(caRamp, 2.0, 4.0, "once", 1280, 1280, nil)
	caEnd := EvaluateOpticalStateAtTime(caRamp, 4.0, 4.0, "once", 1280, 1280, nil)
	if !ca0.FilterBypass || !caEnd.FilterBypass {
		t.Fatalf("expected CA ramp-peak-ramp to bypass at t=0 (off=%.2f) and t=end (off=%.2f)", ca0.CAOffset, caEnd.CAOffset)
	}
	if math.Abs(caMid.CAOffset-36.0) > 0.05 || math.Abs(caMid.CAAngle-90.0) > 0.05 || math.Abs(caMid.CADY-36.0) > 0.05 {
		t.Fatalf("expected CA ramp-peak-ramp midpoint offset=36, angle=90, dy=36, got %+v", caMid)
	}
	if !strings.Contains(caMid.Defs, "0.80 0.25 0.15") {
		t.Fatalf("expected luminance-assisted prism dispersion matrix in CA defs: %s", caMid.Defs)
	}
}
