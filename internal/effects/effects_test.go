package effects

import (
	"strings"
	"testing"
)

func TestBuildMasterMarkup_CorePipelines(t *testing.T) {
	cases := []struct {
		name   string
		params Params
		expect string
	}{
		{
			name:   "ken_burns_default",
			params: Params{Width: 1280, Height: 720, Duration: "6.0s", CameraMotion: "ken-burns", StartX: 50, StartY: 50, StartScale: 1.0, EndX: 55, EndY: 45, EndScale: 1.15},
			expect: "@keyframes animEffect",
		},
		{
			name:   "handheld_drift",
			params: Params{Width: 640, Height: 360, Duration: "5.0s", CameraMotion: "handheld-drift", DriftSway: 12, DriftBreathe: 1.04},
			expect: "@keyframes animEffect",
		},
		{
			name:   "focus_and_exposure_and_grain",
			params: Params{Width: 800, Height: 600, Duration: "4.0s", StartBlur: 4, EndBlur: 0, StartExposure: 0.7, EndExposure: 1.1, GrainIntensity: 0.2, GrainSize: 0.8},
			expect: "masterFilter",
		},
		{
			name:   "tilt_shift_and_chromatic",
			params: Params{Width: 800, Height: 600, Duration: "4.0s", TiltBlur: 6, TiltPosition: 50, TiltBandWidth: 30, ChromaOffset: 2.5, ChromaAngle: 15},
			expect: "feGaussianBlur",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := BuildMasterMarkup(tc.params)
			combined := m.Defs + "\n" + m.Keyframes + "\n" + m.Overlays + "\n" + m.FilterAttr
			if !strings.Contains(combined, tc.expect) {
				t.Fatalf("expected %q in master markup, got:\n%s", tc.expect, combined)
			}
			if strings.Contains(strings.ToLower(combined), "<script") {
				t.Fatalf("unexpected <script> in effect markup")
			}
		})
	}
}

func TestBuildFrameMarkup_AllStyles(t *testing.T) {
	styles := []string{"none", "walnut", "gold", "obsidian", "matte"}
	for _, st := range styles {
		fm := BuildFrameMarkup(Params{Width: 640, Height: 360, FrameStyle: st, FrameDepth: 28, FrameShadow: 0.55})
		if st == "none" {
			if fm.Overlays != "" {
				t.Fatalf("expected empty overlays for frame style none")
			}
			continue
		}
		if fm.Overlays == "" {
			t.Fatalf("expected non-empty frame overlay markup for style %q", st)
		}
	}
}
