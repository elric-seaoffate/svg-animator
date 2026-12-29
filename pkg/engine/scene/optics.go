package scene

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// OpticalFrameState holds the complete deterministically evaluated state of any Stage 18-M1 optical effect at timestamp T.
type OpticalFrameState struct {
	Type           string  `json:"type"`
	Mode           string  `json:"mode"`         // "static" | "animated"
	IsActive       bool    `json:"isActive"`     // true when Type != "none"
	Active         bool    `json:"active"`       // alias for JS compatibility
	FilterBypass   bool    `json:"filterBypass"` // true when effect evaluates to visual identity (zero blur/offset or neutral grade)
	FilterAttr     string  `json:"filterAttr"`   // e.g. filter="url(#opt-focus)" or "" when FilterBypass
	Defs           string  `json:"defs,omitempty"`
	Progress       float64 `json:"progress"`     // eased interpolation factor u in [0, 1]
	RawProgress    float64 `json:"rawProgress"`  // un-eased normalized cycle progress in [0, 1]
	Blur           float64 `json:"blur"`         // primary evaluated blur radius
	BlurX          float64 `json:"blurX"`        // 1D horizontal blur in rotated motion-blur space
	BlurY          float64 `json:"blurY"`        // 0 for rotated 1D directional motion-blur
	RegionMode     string  `json:"regionMode,omitempty"`
	PosX           float64 `json:"posX"`
	PosY           float64 `json:"posY"`
	Width          float64 `json:"width"`
	Feather        float64 `json:"feather"`
	Angle          float64 `json:"angle"`
	MaskDataURI    string  `json:"maskDataUri,omitempty"`
	MBAngle        float64 `json:"mbAngle"`
	MBOuterRotate  string  `json:"mbOuterRotate,omitempty"`
	MBInnerRotate  string  `json:"mbInnerRotate,omitempty"`
	VigIntensity   float64 `json:"vigIntensity"`
	VigRadius      float64 `json:"vigRadius"`
	VigSoftness    float64 `json:"vigSoftness"`
	VigRoundness   float64 `json:"vigRoundness"`
	VigX           float64 `json:"vigX"`
	VigY           float64 `json:"vigY"`
	VigColor       string  `json:"vigColor,omitempty"`
	VigInnerOffset float64 `json:"vigInnerOffset"`
	VigOuterOffset float64 `json:"vigOuterOffset"`
	VigGradXform   string  `json:"vigGradTransform,omitempty"`
	CGBrightness   float64 `json:"cgBrightness"`
	CGContrast     float64 `json:"cgContrast"`
	CGSaturation   float64 `json:"cgSaturation"`
	CGTintTemp     float64 `json:"cgTintTemp"`
	CGSlopeR       float64 `json:"cgSlopeR"`
	CGSlopeG       float64 `json:"cgSlopeG"`
	CGSlopeB       float64 `json:"cgSlopeB"`
	CGIntercept    float64 `json:"cgIntercept"`
	CAOffset       float64 `json:"caOffset"`
	CAAngle        float64 `json:"caAngle"`
	CADX           float64 `json:"caDx"`
	CADY           float64 `json:"caDy"`
	BloomThreshold float64 `json:"bloomThreshold"`
	BloomIntensity float64 `json:"bloomIntensity"`
	BloomRadius    float64 `json:"bloomRadius"`
	BloomMatrix    string  `json:"bloomMatrix,omitempty"`
}

// ValidateOptical checks that optical effect parameters conform to operational bounds.
func ValidateOptical(opt *OpticalConfig) error {
	if opt == nil {
		return errors.New("nil optical config")
	}
	switch opt.Type {
	case "", "none", "focus-pull", "tilt-shift", "motion-blur", "vignette", "color-grade", "chromatic-aberration", "bloom":
		// valid
	default:
		return fmt.Errorf("unsupported optical effect type: %q", opt.Type)
	}
	if opt.StartBlur < 0 || opt.EndBlur < 0 || opt.TSBlur < 0 || opt.TSEndBlur < 0 ||
		opt.MBInt < 0 || opt.MBEndInt < 0 || opt.CAOffset < 0 || opt.CAEndOffset < 0 ||
		opt.BloomRadius < 0 || opt.BloomEndRadius < 0 {
		return errors.New("optical blur or offset radius cannot be negative")
	}
	if opt.StartDelay < 0 || opt.HoldStart < 0 || opt.HoldEnd < 0 {
		return errors.New("optical timing delays and holds cannot be negative")
	}
	return nil
}

// EffectiveOpticalMode returns "animated" or "static" for the given config.
// Focus Pull defaults to "animated" when Mode is unset; other effects default to "static" until switched to "animated".
func EffectiveOpticalMode(opt OpticalConfig) string {
	m := strings.ToLower(strings.TrimSpace(opt.Mode))
	if m == "animated" || m == "static" {
		return m
	}
	if opt.Type == "focus-pull" {
		return "animated"
	}
	return "static"
}

func solveOpticalBezier(x1, y1, x2, y2, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	if x1 == y1 && x2 == y2 {
		return x
	}
	t := x
	for i := 0; i < 8; i++ {
		cx := 3.0 * x1
		bx := 3.0*(x2-x1) - cx
		ax := 1.0 - cx - bx
		currX := ((ax*t+bx)*t+cx)*t - x
		if math.Abs(currX) < 1e-6 {
			break
		}
		dx := (3.0*ax*t+2.0*bx)*t + cx
		if math.Abs(dx) < 1e-6 {
			break
		}
		t -= currX / dx
	}
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	cy := 3.0 * y1
	by := 3.0*(y2-y1) - cy
	ay := 1.0 - cy - by
	return ((ay*t+by)*t + cy) * t
}

// EvaluateOpticalEasing evaluates the named optical easing function at normalized progress p in [0, 1].
func EvaluateOpticalEasing(easing string, p float64) float64 {
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	switch strings.ToLower(strings.TrimSpace(easing)) {
	case "linear":
		return p
	case "cinematic", "cinematic-smooth":
		return solveOpticalBezier(0.22, 1.0, 0.36, 1.0, p)
	case "ease-out":
		return solveOpticalBezier(0.25, 1.0, 0.5, 1.0, p)
	case "ease-in":
		return solveOpticalBezier(0.42, 0.0, 1.0, 1.0, p)
	case "whip":
		return solveOpticalBezier(0.75, 0.0, 0.25, 1.0, p)
	default: // "ease-in-out"
		return solveOpticalBezier(0.42, 0.0, 0.58, 1.0, p)
	}
}

// LerpAngleShortest interpolates from degA to degB along the shortest circular arc in degrees.
func LerpAngleShortest(degA, degB, u float64) float64 {
	rad := (degB - degA) * (math.Pi / 180.0)
	delta := math.Atan2(math.Sin(rad), math.Cos(rad)) * (180.0 / math.Pi)
	return degA + delta*u
}

func parseHexRGB(hexStr string) (float64, float64, float64) {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 0, 0, 0
	}
	rv, err1 := strconv.ParseInt(s[0:2], 16, 64)
	gv, err2 := strconv.ParseInt(s[2:4], 16, 64)
	bv, err3 := strconv.ParseInt(s[4:6], 16, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0
	}
	return float64(rv) / 255.0, float64(gv) / 255.0, float64(bv) / 255.0
}

// LerpColorLinearSRGB interpolates two hex colours in linear-light sRGB space (gamma 2.2).
func LerpColorLinearSRGB(hexA, hexB string, u float64) string {
	if hexA == "" {
		hexA = "#000000"
	}
	if hexB == "" {
		hexB = hexA
	}
	if u <= 0 {
		return hexA
	}
	if u >= 1 {
		return hexB
	}
	r1, g1, b1 := parseHexRGB(hexA)
	r2, g2, b2 := parseHexRGB(hexB)
	lr := math.Pow(r1, 2.2)*(1.0-u) + math.Pow(r2, 2.2)*u
	lg := math.Pow(g1, 2.2)*(1.0-u) + math.Pow(g2, 2.2)*u
	lb := math.Pow(b1, 2.2)*(1.0-u) + math.Pow(b2, 2.2)*u
	or := int(math.Round(math.Pow(math.Max(0, math.Min(1, lr)), 1.0/2.2) * 255.0))
	og := int(math.Round(math.Pow(math.Max(0, math.Min(1, lg)), 1.0/2.2) * 255.0))
	ob := int(math.Round(math.Pow(math.Max(0, math.Min(1, lb)), 1.0/2.2) * 255.0))
	return fmt.Sprintf("#%02x%02x%02x", or, og, ob)
}

// EvaluateOpticalPhase computes the eased progress u in [0, 1] and un-eased rawProgress in [0, 1] at timeSec.
func EvaluateOpticalPhase(opt OpticalConfig, timeSec, camDur float64, camLoop string, easeFn func(float64) float64) (u float64, rawProgress float64) {
	if EffectiveOpticalMode(opt) == "static" {
		return 0.0, 0.0
	}
	delay := math.Max(0, opt.StartDelay)
	if timeSec < delay {
		return 0.0, 0.0
	}
	elapsed := timeSec - delay

	dur := opt.FocusDur
	if dur <= 0 {
		dur = camDur
	}
	if dur <= 0 {
		dur = 4.0
	}
	h0 := math.Max(0, opt.HoldStart)
	h1 := math.Max(0, opt.HoldEnd)

	loopMode := strings.ToLower(strings.TrimSpace(opt.OptLoop))
	if loopMode == "" || loopMode == "inherit-camera" {
		loopMode = strings.ToLower(strings.TrimSpace(camLoop))
	}
	if loopMode == "" {
		loopMode = "once"
	}

	applyEase := func(p float64) float64 {
		p = math.Max(0, math.Min(1, p))
		if opt.Easing != "" {
			return EvaluateOpticalEasing(opt.Easing, p)
		}
		if easeFn != nil {
			return easeFn(p)
		}
		return EvaluateOpticalEasing("ease-in-out", p)
	}

	switch loopMode {
	case "pingpong":
		if h0 == 0 && h1 == 0 {
			totalCycle := dur * 2.0
			cycles := math.Floor(elapsed / totalCycle)
			rem := (elapsed - cycles*totalCycle) / dur
			if rem <= 1.0 {
				rawProgress = math.Max(0, math.Min(1, rem))
				return applyEase(rawProgress), rawProgress
			}
			rev := math.Max(0, math.Min(1, rem-1.0))
			rawProgress = 1.0 - rev
			return 1.0 - applyEase(rev), rawProgress
		}
		totalCycle := h0 + dur + h1 + dur
		cycles := math.Floor(elapsed / totalCycle)
		rem := elapsed - cycles*totalCycle
		if rem <= h0 {
			return 0.0, 0.0
		}
		if rem < h0+dur {
			rawProgress = (rem - h0) / dur
			return applyEase(rawProgress), rawProgress
		}
		if rem <= h0+dur+h1 {
			return 1.0, 1.0
		}
		rev := (rem - (h0 + dur + h1)) / dur
		rawProgress = math.Max(0, math.Min(1, 1.0-rev))
		return 1.0 - applyEase(rev), rawProgress

	case "loop":
		passSpan := h0 + dur + h1
		cycles := math.Floor(elapsed / passSpan)
		rem := elapsed - cycles*passSpan
		if rem <= h0 {
			return 0.0, 0.0
		}
		if rem < h0+dur {
			rawProgress = (rem - h0) / dur
			return applyEase(rawProgress), rawProgress
		}
		return 1.0, 1.0

	default: // "once"
		if elapsed <= h0 {
			return 0.0, 0.0
		}
		if elapsed < h0+dur {
			rawProgress = (elapsed - h0) / dur
			return applyEase(rawProgress), rawProgress
		}
		return 1.0, 1.0
	}
}

// EvaluateEnvelopeGain evaluates a ramp-peak-ramp bell envelope in [0, 1] at rawProgress in [0, 1].
func EvaluateEnvelopeGain(rawProgress, rampRatio float64, easing string) float64 {
	if rawProgress <= 0 || rawProgress >= 1 {
		return 0.0
	}
	r := rampRatio
	if r <= 0 {
		r = 0.35
	}
	if r < 0.05 {
		r = 0.05
	} else if r > 0.49 {
		r = 0.49
	}
	if rawProgress < r {
		return EvaluateOpticalEasing(easing, rawProgress/r)
	}
	if rawProgress <= 1.0-r {
		return 1.0
	}
	return 1.0 - EvaluateOpticalEasing(easing, (rawProgress-(1.0-r))/r)
}

// EvaluateOpticalStops evaluates an ordered 2..6 multi-stop sequence for Focus Pull or Tilt-Shift.
func EvaluateOpticalStops(stops []OpticalStop, timeSec, startDelay float64, loopMode, defaultEasing string) (blur, posX, posY, width, feather, angle, progress float64) {
	if len(stops) == 0 {
		return 0, 50, 50, 20, 15, 0, 0
	}
	s0 := stops[0]
	if len(stops) == 1 || timeSec < math.Max(0, startDelay) {
		return s0.Blur, s0.PosX, s0.PosY, s0.Width, s0.Feather, s0.Angle, 0
	}

	elapsed := timeSec - math.Max(0, startDelay)
	h0 := math.Max(0, s0.HoldDuration)
	totalForward := h0
	for i := 1; i < len(stops); i++ {
		td := stops[i].TravelDuration
		if td <= 0 {
			td = 1.0
		}
		totalForward += td + math.Max(0, stops[i].HoldDuration)
	}
	if totalForward <= 0 {
		return s0.Blur, s0.PosX, s0.PosY, s0.Width, s0.Feather, s0.Angle, 0
	}

	var localSec float64
	switch strings.ToLower(strings.TrimSpace(loopMode)) {
	case "pingpong":
		cycle := totalForward * 2.0
		rem := math.Mod(elapsed, cycle)
		if rem <= totalForward {
			localSec = rem
		} else {
			localSec = cycle - rem
		}
	case "loop":
		localSec = math.Mod(elapsed, totalForward)
	default: // "once"
		if elapsed >= totalForward {
			last := stops[len(stops)-1]
			return last.Blur, last.PosX, last.PosY, last.Width, last.Feather, last.Angle, 1.0
		}
		localSec = elapsed
	}

	if localSec <= h0 {
		return s0.Blur, s0.PosX, s0.PosY, s0.Width, s0.Feather, s0.Angle, 0
	}
	cursor := h0
	for i := 1; i < len(stops); i++ {
		prev := stops[i-1]
		curr := stops[i]
		td := curr.TravelDuration
		if td <= 0 {
			td = 1.0
		}
		hd := math.Max(0, curr.HoldDuration)
		if localSec < cursor+td {
			segP := (localSec - cursor) / td
			easeName := curr.Easing
			if easeName == "" {
				easeName = defaultEasing
			}
			u := EvaluateOpticalEasing(easeName, segP)
			return prev.Blur + (curr.Blur-prev.Blur)*u,
				prev.PosX + (curr.PosX-prev.PosX)*u,
				prev.PosY + (curr.PosY-prev.PosY)*u,
				prev.Width + (curr.Width-prev.Width)*u,
				prev.Feather + (curr.Feather-prev.Feather)*u,
				LerpAngleShortest(prev.Angle, curr.Angle, u),
				localSec / totalForward
		}
		cursor += td
		if localSec <= cursor+hd {
			return curr.Blur, curr.PosX, curr.PosY, curr.Width, curr.Feather, curr.Angle, localSec / totalForward
		}
		cursor += hd
	}
	last := stops[len(stops)-1]
	return last.Blur, last.PosX, last.PosY, last.Width, last.Feather, last.Angle, 1.0
}

// BuildRegionalMaskDataURI generates an aspect-ratio-safe userSpaceOnUse SVG mask data URI for Tilt-Shift and regional Focus Pull.
// In the returned mask, alpha=0 represents the sharp focal zone and alpha=1 represents the blurred peripheral zone.
func BuildRegionalMaskDataURI(w, h float64, shape string, posX, posY, widthPct, featherPct, angleDeg float64) string {
	if w <= 0 {
		w = 1280
	}
	if h <= 0 {
		h = 720
	}
	if widthPct <= 0 {
		widthPct = 20
	}
	if featherPct <= 0 {
		featherPct = 15
	}
	cx := (posX / 100.0) * w
	cy := (posY / 100.0) * h
	halfW := widthPct / 2.0

	var svg string
	cleanShape := strings.ToLower(strings.TrimSpace(shape))
	if cleanShape == "radial" || cleanShape == "radial-spot" {
		maxDim := math.Max(w, h)
		r := maxDim * 0.75
		if r < 10 {
			r = 10
		}
		s1 := math.Max(0, math.Min(98, halfW))
		s2 := math.Max(s1+1.0, math.Min(100, halfW+featherPct))
		svg = fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f"><defs><radialGradient id="g" gradientUnits="userSpaceOnUse" cx="%.2f" cy="%.2f" r="%.2f"><stop offset="0%%" stop-color="white" stop-opacity="0"/><stop offset="%.2f%%" stop-color="white" stop-opacity="0"/><stop offset="%.2f%%" stop-color="white" stop-opacity="1"/><stop offset="100%%" stop-color="white" stop-opacity="1"/></radialGradient></defs><rect width="%.0f" height="%.0f" fill="url(#g)"/></svg>`,
			w, h, w, h, cx, cy, r, s1, s2, w, h)
	} else {
		effAngle := angleDeg
		if cleanShape == "vertical" && math.Abs(effAngle) < 1e-4 {
			effAngle = 90.0
		}
		span := math.Hypot(w, h) * 1.15
		if span < 100 {
			span = 100
		}
		s1 := math.Max(0, math.Min(100, 50.0-halfW-featherPct))
		s2 := math.Max(s1, math.Min(100, 50.0-halfW))
		s3 := math.Max(s2, math.Min(100, 50.0+halfW))
		s4 := math.Max(s3, math.Min(100, 50.0+halfW+featherPct))
		svg = fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f"><defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" gradientTransform="rotate(%.2f, %.2f, %.2f)"><stop offset="0%%" stop-color="white" stop-opacity="1"/><stop offset="%.2f%%" stop-color="white" stop-opacity="1"/><stop offset="%.2f%%" stop-color="white" stop-opacity="0"/><stop offset="%.2f%%" stop-color="white" stop-opacity="0"/><stop offset="%.2f%%" stop-color="white" stop-opacity="1"/><stop offset="100%%" stop-color="white" stop-opacity="1"/></linearGradient></defs><rect width="%.0f" height="%.0f" fill="url(#g)"/></svg>`,
			w, h, w, h, cx, cy-span*0.5, cx, cy+span*0.5, effAngle, cx, cy, s1, s2, s3, s4, w, h)
	}
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

// ComputeColorGradeTransfer computes the per-channel linear slope and contrast intercept for Colour Grading.
func ComputeColorGradeTransfer(brightness, contrast, saturation, tintTemp float64) (slopeR, slopeG, slopeB, intercept float64, isNeutral bool) {
	if brightness <= 0 {
		brightness = 1.0
	}
	if contrast <= 0 {
		contrast = 1.0
	}
	if saturation < 0 {
		saturation = 0
	}
	t := math.Max(-1.0, math.Min(1.0, tintTemp/100.0))
	kr := 1.0 + 0.35*t
	kg := 1.0 + 0.05*t
	kb := 1.0 - 0.35*t

	slopeR = math.Max(0, brightness*contrast*kr)
	slopeG = math.Max(0, brightness*contrast*kg)
	slopeB = math.Max(0, brightness*contrast*kb)
	intercept = 0.5 * (1.0 - contrast)

	isNeutral = math.Abs(brightness-1.0) < 0.005 &&
		math.Abs(contrast-1.0) < 0.005 &&
		math.Abs(saturation-1.0) < 0.005 &&
		math.Abs(tintTemp) < 0.2
	return slopeR, slopeG, slopeB, intercept, isNeutral
}

// ComputeBloomMatrix computes the 20-element SVG feColorMatrix string for bounded luminance highlight extraction.
func ComputeBloomMatrix(threshold, intensity float64) string {
	thr := math.Max(0.1, math.Min(0.98, threshold))
	gain := intensity / math.Max(0.08, 1.05-thr)
	off := -thr * gain
	// Alpha row also thresholds on luminance so dark objects on transparent canvases never cast dark shadows.
	ar := 0.299 * gain
	ag := 0.587 * gain
	ab := 0.114 * gain
	return fmt.Sprintf("%.3f 0 0 0 %.3f  0 %.3f 0 0 %.3f  0 0 %.3f 0 %.3f  %.3f %.3f %.3f 0 %.3f",
		gain, off, gain, off, gain, off, ar, ag, ab, off)
}

// EvaluateOpticalStateAtTime computes the complete Stage 18-M1 OpticalFrameState at timeSec for canvasW x canvasH.
func EvaluateOpticalStateAtTime(opt OpticalConfig, timeSec, camDur float64, camLoop string, canvasW, canvasH float64, easeFn func(p float64) float64) OpticalFrameState {
	if canvasW <= 0 {
		canvasW = 1280
	}
	if canvasH <= 0 {
		canvasH = 720
	}
	mode := EffectiveOpticalMode(opt)
	u, rawP := EvaluateOpticalPhase(opt, timeSec, camDur, camLoop, easeFn)

	state := OpticalFrameState{
		Type:        opt.Type,
		Mode:        mode,
		Progress:    math.Round(u*10000) / 10000,
		RawProgress: math.Round(rawP*10000) / 10000,
	}

	loopMode := opt.OptLoop
	if loopMode == "" || loopMode == "inherit-camera" {
		loopMode = camLoop
	}
	if loopMode == "" {
		loopMode = "once"
	}

	switch opt.Type {
	case "focus-pull":
		state.IsActive = true
		state.Active = true
		regMode := strings.ToLower(strings.TrimSpace(opt.FocusRegionMode))
		if regMode == "" {
			regMode = "full-scene"
		}
		state.RegionMode = regMode

		var curBlur, posX, posY, rad, feather, ang float64
		if mode == "animated" && len(opt.Stops) >= 2 {
			curBlur, posX, posY, rad, feather, ang, state.Progress = EvaluateOpticalStops(opt.Stops, timeSec, opt.StartDelay, loopMode, opt.Easing)
		} else {
			curBlur = opt.StartBlur + (opt.EndBlur-opt.StartBlur)*u
			sx := opt.FocusPosX
			if sx == 0 && opt.FocusEndPosX == 0 {
				sx = 50
			}
			sy := opt.FocusPosY
			if sy == 0 && opt.FocusEndPosY == 0 {
				sy = 50
			}
			sr := opt.FocusRadius
			if sr <= 0 {
				sr = 30
			}
			sf := opt.FocusFeather
			if sf <= 0 {
				sf = 18
			}
			ex := opt.FocusEndPosX
			if ex == 0 && opt.FocusPosX == 50 {
				ex = 50
			}
			ey := opt.FocusEndPosY
			if ey == 0 && opt.FocusPosY == 50 {
				ey = 50
			}
			er := opt.FocusEndRadius
			if er <= 0 {
				er = sr
			}
			ef := opt.FocusEndFeather
			if ef <= 0 {
				ef = sf
			}
			posX = sx + (ex-sx)*u
			posY = sy + (ey-sy)*u
			rad = sr + (er-sr)*u
			feather = sf + (ef-sf)*u
			ang = LerpAngleShortest(opt.FocusAngle, opt.FocusEndAngle, u)
		}
		if curBlur < 0 {
			curBlur = 0
		}
		state.Blur = math.Round(curBlur*100) / 100
		state.BlurX = state.Blur
		state.BlurY = state.Blur
		state.PosX = math.Round(posX*100) / 100
		state.PosY = math.Round(posY*100) / 100
		state.Width = math.Round(rad*100) / 100
		state.Feather = math.Round(feather*100) / 100
		state.Angle = math.Round(ang*100) / 100

		if state.Blur < 0.05 {
			state.FilterBypass = true
			state.FilterAttr = ""
		} else {
			state.FilterAttr = `filter="url(#opt-focus)"`
		}
		if regMode == "radial-spot" || regMode == "linear-band" {
			shape := "radial"
			if regMode == "linear-band" {
				shape = "linear"
			}
			state.MaskDataURI = BuildRegionalMaskDataURI(canvasW, canvasH, shape, state.PosX, state.PosY, state.Width, state.Feather, state.Angle)
			state.Defs = fmt.Sprintf(`<filter id="opt-focus" filterUnits="userSpaceOnUse" x="0" y="0" width="%.0f" height="%.0f" color-interpolation-filters="sRGB"><feGaussianBlur id="opt-focus-fe-blur" in="SourceGraphic" stdDeviation="%.2f" result="blurred"/><feImage id="opt-focus-fe-mask" href="%s" x="0" y="0" width="%.0f" height="%.0f" preserveAspectRatio="none" result="blurMask"/><feComposite in="blurred" in2="blurMask" operator="in" result="blurPart"/><feComposite in="SourceGraphic" in2="blurMask" operator="out" result="sharpPart"/><feComposite in="sharpPart" in2="blurPart" operator="arithmetic" k1="0" k2="1" k3="1" k4="0"/></filter>`,
				canvasW, canvasH, state.Blur, state.MaskDataURI, canvasW, canvasH)
		} else {
			state.Defs = fmt.Sprintf(`<filter id="opt-focus" x="-8%%" y="-8%%" width="116%%" height="116%%"><feGaussianBlur id="opt-focus-fe-blur" stdDeviation="%.2f" /></filter>`, state.Blur)
		}
		return state

	case "tilt-shift":
		state.IsActive = true
		state.Active = true
		shape := opt.TSShape
		if shape == "" {
			shape = "horizontal"
		}
		state.RegionMode = shape

		var curBlur, posX, posY, widthPct, featherPct, ang float64
		if mode == "animated" && len(opt.Stops) >= 2 {
			curBlur, posX, posY, widthPct, featherPct, ang, state.Progress = EvaluateOpticalStops(opt.Stops, timeSec, opt.StartDelay, loopMode, opt.Easing)
		} else {
			sb := opt.TSBlur
			if sb <= 0 && mode == "static" {
				sb = 12.0
			}
			eb := opt.TSEndBlur
			if mode == "static" {
				eb = sb
			}
			sx := opt.TSPosX
			if sx == 0 && opt.TSEndPosX == 0 {
				sx = 50
			}
			sy := opt.TSPos
			if sy == 0 && opt.TSEndPos == 0 {
				sy = 50
			}
			sw := opt.TSWidth
			if sw <= 0 {
				sw = 20
			}
			sf := opt.TSFeather
			if sf <= 0 {
				sf = 15
			}
			sa := opt.TSAngle
			if shape == "vertical" && math.Abs(sa) < 1e-4 {
				sa = 90.0
			}

			ex := opt.TSEndPosX
			if ex == 0 && opt.TSPosX == 0 {
				ex = sx
			}
			ey := opt.TSEndPos
			if ey == 0 && opt.TSPos == 0 {
				ey = sy
			}
			ew := opt.TSEndWidth
			if ew <= 0 {
				ew = sw
			}
			ef := opt.TSEndFeather
			if ef <= 0 {
				ef = sf
			}
			ea := opt.TSEndAngle
			if shape == "vertical" && math.Abs(ea) < 1e-4 && math.Abs(opt.TSAngle) < 1e-4 {
				ea = 90.0
			}

			curBlur = sb + (eb-sb)*u
			posX = sx + (ex-sx)*u
			posY = sy + (ey-sy)*u
			widthPct = sw + (ew-sw)*u
			featherPct = sf + (ef-sf)*u
			ang = LerpAngleShortest(sa, ea, u)
		}
		if curBlur < 0 {
			curBlur = 0
		}
		state.Blur = math.Round(curBlur*100) / 100
		state.BlurX = state.Blur
		state.BlurY = state.Blur
		state.PosX = math.Round(posX*100) / 100
		state.PosY = math.Round(posY*100) / 100
		state.Width = math.Round(widthPct*100) / 100
		state.Feather = math.Round(featherPct*100) / 100
		state.Angle = math.Round(ang*100) / 100
		state.MaskDataURI = BuildRegionalMaskDataURI(canvasW, canvasH, shape, state.PosX, state.PosY, state.Width, state.Feather, state.Angle)

		if state.Blur < 0.05 {
			state.FilterBypass = true
			state.FilterAttr = ""
		} else {
			state.FilterAttr = `filter="url(#opt-ts-blur)"`
		}
		state.Defs = fmt.Sprintf(`<filter id="opt-ts-blur" filterUnits="userSpaceOnUse" x="0" y="0" width="%.0f" height="%.0f" color-interpolation-filters="sRGB"><feGaussianBlur id="opt-ts-fe-blur" in="SourceGraphic" stdDeviation="%.2f" result="blurred"/><feImage id="opt-ts-fe-mask" href="%s" x="0" y="0" width="%.0f" height="%.0f" preserveAspectRatio="none" result="blurMask"/><feComposite in="blurred" in2="blurMask" operator="in" result="blurPart"/><feComposite in="SourceGraphic" in2="blurMask" operator="out" result="sharpPart"/><feComposite in="sharpPart" in2="blurPart" operator="arithmetic" k1="0" k2="1" k3="1" k4="0"/></filter>`,
			canvasW, canvasH, state.Blur, state.MaskDataURI, canvasW, canvasH)
		return state

	case "motion-blur":
		state.IsActive = true
		state.Active = true
		var curInt float64
		var curAng float64
		if mode == "animated" {
			curAng = LerpAngleShortest(opt.MBAng, opt.MBEndAng, u)
			switch strings.ToLower(strings.TrimSpace(opt.MBEnvelope)) {
			case "ramp-peak-ramp":
				peak := math.Max(opt.MBInt, opt.MBEndInt)
				curInt = peak * EvaluateEnvelopeGain(rawP, opt.MBRampRatio, opt.Easing)
			case "ramp-in":
				peak := math.Max(opt.MBInt, opt.MBEndInt)
				curInt = peak * u
			case "ramp-out":
				peak := math.Max(opt.MBInt, opt.MBEndInt)
				curInt = peak * (1.0 - u)
			default:
				curInt = opt.MBInt + (opt.MBEndInt-opt.MBInt)*u
			}
		} else {
			curInt = opt.MBInt
			curAng = opt.MBAng
		}
		if curInt < 0 {
			curInt = 0
		}
		cx := canvasW * 0.5
		cy := canvasH * 0.5
		state.Blur = math.Round(curInt*100) / 100
		state.BlurX = state.Blur
		state.BlurY = 0
		state.MBAngle = math.Round(curAng*100) / 100
		state.Angle = state.MBAngle
		state.MBOuterRotate = fmt.Sprintf("rotate(%.2f, %.2f, %.2f)", state.MBAngle, cx, cy)
		state.MBInnerRotate = fmt.Sprintf("rotate(%.2f, %.2f, %.2f)", -state.MBAngle, cx, cy)

		if state.Blur < 0.05 {
			state.FilterBypass = true
			state.FilterAttr = ""
		} else {
			state.FilterAttr = `filter="url(#opt-mb-blur)"`
		}
		pad := math.Max(120, math.Max(opt.MBInt, opt.MBEndInt)*3.5)
		state.Defs = fmt.Sprintf(`<filter id="opt-mb-blur" filterUnits="userSpaceOnUse" x="%.0f" y="%.0f" width="%.0f" height="%.0f"><feGaussianBlur id="opt-mb-fe-blur" stdDeviation="%.2f 0" /></filter>`,
			-pad, -pad, canvasW+pad*2, canvasH+pad*2, state.Blur)
		return state

	case "vignette":
		state.IsActive = true
		state.Active = true
		sInt := opt.VigIntensity
		if sInt == 0 && opt.VigEndIntensity == 0 && opt.VigRadius == 0 {
			sInt = 0.65
		}
		sRad := opt.VigRadius
		if sRad <= 0 {
			sRad = 65.0
		}
		sSoft := opt.VigSoftness
		if sSoft <= 0 {
			sSoft = 35.0
		}
		sRnd := opt.VigRoundness
		if sRnd <= 0 {
			sRnd = 1.0
		}
		sx := opt.VigX
		if sx == 0 && opt.VigEndX == 0 {
			sx = 50.0
		}
		sy := opt.VigY
		if sy == 0 && opt.VigEndY == 0 {
			sy = 50.0
		}
		sCol := opt.VigColor
		if sCol == "" {
			sCol = "#000000"
		}

		eInt := opt.VigEndIntensity
		eRad := opt.VigEndRadius
		if eRad <= 0 {
			eRad = sRad
		}
		eSoft := opt.VigEndSoftness
		if eSoft <= 0 {
			eSoft = sSoft
		}
		eRnd := opt.VigEndRoundness
		if eRnd <= 0 {
			eRnd = sRnd
		}
		ex := opt.VigEndX
		if ex == 0 && opt.VigX == 0 {
			ex = sx
		}
		ey := opt.VigEndY
		if ey == 0 && opt.VigY == 0 {
			ey = sy
		}
		eCol := opt.VigEndColor
		if eCol == "" {
			eCol = sCol
		}
		if mode == "static" {
			eInt, eRad, eSoft, eRnd, ex, ey, eCol = sInt, sRad, sSoft, sRnd, sx, sy, sCol
		}

		state.VigIntensity = math.Round(math.Max(0, math.Min(1, sInt+(eInt-sInt)*u))*1000) / 1000
		state.VigRadius = math.Round((sRad+(eRad-sRad)*u)*100) / 100
		state.VigSoftness = math.Round((sSoft+(eSoft-sSoft)*u)*100) / 100
		state.VigRoundness = math.Round((sRnd+(eRnd-sRnd)*u)*100) / 100
		state.VigX = math.Round((sx+(ex-sx)*u)*100) / 100
		state.VigY = math.Round((sy+(ey-sy)*u)*100) / 100
		state.VigColor = LerpColorLinearSRGB(sCol, eCol, u)

		inner := math.Max(0, math.Min(88, state.VigRadius-state.VigSoftness*0.85))
		outer := math.Max(inner+10.0, math.Min(100, state.VigRadius+state.VigSoftness*0.65))
		state.VigInnerOffset = math.Round(inner*100) / 100
		state.VigOuterOffset = math.Round(outer*100) / 100

		// Aspect-ratio aware radial gradient transform around focal center (cx, cy)
		cx := (state.VigX / 100.0) * canvasW
		cy := (state.VigY / 100.0) * canvasH
		baseR := math.Hypot(canvasW, canvasH) * 0.5
		if baseR < 10 {
			baseR = 10
		}
		natSX := (canvasW / math.Sqrt2) / baseR
		natSY := (canvasH / math.Sqrt2) / baseR
		// Roundness=1 -> natural canvas aspect; Roundness=2 -> circular 1:1; Roundness=0.5 -> accentuated oval
		var sxScale, syScale float64
		if state.VigRoundness >= 1.0 {
			blend := math.Min(1.0, state.VigRoundness-1.0)
			sxScale = natSX + (1.0-natSX)*blend
			syScale = natSY + (1.0-natSY)*blend
		} else {
			factor := math.Max(0.35, state.VigRoundness)
			if natSX < natSY {
				sxScale = natSX * factor
				syScale = natSY
			} else {
				sxScale = natSX
				syScale = natSY * factor
			}
		}
		state.VigGradXform = fmt.Sprintf("translate(%.2f, %.2f) scale(%.4f, %.4f) translate(%.2f, %.2f)", cx, cy, sxScale, syScale, -cx, -cy)
		state.FilterBypass = state.VigIntensity < 0.005
		state.FilterAttr = ""
		return state

	case "color-grade":
		state.IsActive = true
		state.Active = true
		sb, sc, ss, st := opt.CGBrightness, opt.CGContrast, opt.CGSaturation, opt.CGTintTemp
		if sb == 0 && sc == 0 && ss == 0 && st == 0 {
			sb, sc, ss, st = 1.0, 1.0, 1.0, 0.0
		} else {
			if sb <= 0 {
				sb = 1.0
			}
			if sc <= 0 {
				sc = 1.0
			}
			if ss < 0 {
				ss = 0.0
			}
		}
		eb, ec, es, et := opt.CGEndBrightness, opt.CGEndContrast, opt.CGEndSaturation, opt.CGEndTintTemp
		if eb <= 0 {
			eb = sb
		}
		if ec <= 0 {
			ec = sc
		}
		if es < 0 {
			es = 0
		}
		if mode == "static" {
			eb, ec, es, et = sb, sc, ss, st
		}

		state.CGBrightness = math.Round((sb+(eb-sb)*u)*1000) / 1000
		state.CGContrast = math.Round((sc+(ec-sc)*u)*1000) / 1000
		state.CGSaturation = math.Round(math.Max(0, ss+(es-ss)*u)*1000) / 1000
		state.CGTintTemp = math.Round((st+(et-st)*u)*100) / 100

		sr, sg, sblue, icpt, neutral := ComputeColorGradeTransfer(state.CGBrightness, state.CGContrast, state.CGSaturation, state.CGTintTemp)
		state.CGSlopeR = math.Round(sr*1000) / 1000
		state.CGSlopeG = math.Round(sg*1000) / 1000
		state.CGSlopeB = math.Round(sblue*1000) / 1000
		state.CGIntercept = math.Round(icpt*1000) / 1000
		state.FilterBypass = neutral
		if neutral {
			state.FilterAttr = ""
		} else {
			state.FilterAttr = `filter="url(#opt-grade)"`
		}
		state.Defs = fmt.Sprintf(`<filter id="opt-grade" x="0%%" y="0%%" width="100%%" height="100%%" color-interpolation-filters="sRGB"><feColorMatrix id="opt-cg-sat" in="SourceGraphic" type="saturate" values="%.3f" result="sat"/><feComponentTransfer id="opt-cg-transfer" in="sat"><feFuncR id="opt-cg-r" type="linear" slope="%.3f" intercept="%.3f"/><feFuncG id="opt-cg-g" type="linear" slope="%.3f" intercept="%.3f"/><feFuncB id="opt-cg-b" type="linear" slope="%.3f" intercept="%.3f"/></feComponentTransfer></filter>`,
			state.CGSaturation, state.CGSlopeR, state.CGIntercept, state.CGSlopeG, state.CGIntercept, state.CGSlopeB, state.CGIntercept)
		return state

	case "chromatic-aberration":
		state.IsActive = true
		state.Active = true
		var curOff, curAng float64
		if mode == "animated" {
			curAng = LerpAngleShortest(opt.CAAngle, opt.CAEndAngle, u)
			caRatio := opt.CARampRatio
			if caRatio <= 0 {
				caRatio = opt.MBRampRatio
			}
			switch strings.ToLower(strings.TrimSpace(opt.CAEnvelope)) {
			case "ramp-peak-ramp":
				peak := math.Max(opt.CAOffset, opt.CAEndOffset)
				curOff = peak * EvaluateEnvelopeGain(rawP, caRatio, opt.Easing)
			case "ramp-in":
				peak := math.Max(opt.CAOffset, opt.CAEndOffset)
				curOff = peak * u
			case "ramp-out":
				peak := math.Max(opt.CAOffset, opt.CAEndOffset)
				curOff = peak * (1.0 - u)
			default:
				curOff = opt.CAOffset + (opt.CAEndOffset-opt.CAOffset)*u
			}
		} else {
			curOff = opt.CAOffset
			curAng = opt.CAAngle
		}
		curOff = math.Max(0, math.Min(40.0, curOff))
		rad := curAng * (math.Pi / 180.0)
		dx := curOff * math.Cos(rad)
		dy := curOff * math.Sin(rad)

		state.CAOffset = math.Round(curOff*100) / 100
		state.CAAngle = math.Round(curAng*100) / 100
		state.Angle = state.CAAngle
		state.CADX = math.Round(dx*100) / 100
		state.CADY = math.Round(dy*100) / 100
		state.FilterBypass = state.CAOffset < 0.05
		if state.FilterBypass {
			state.FilterAttr = ""
		} else {
			state.FilterAttr = `filter="url(#opt-chroma)"`
		}
		state.Defs = fmt.Sprintf(`<filter id="opt-chroma" filterUnits="userSpaceOnUse" x="-64" y="-64" width="%.0f" height="%.0f" color-interpolation-filters="sRGB"><feColorMatrix in="SourceGraphic" type="matrix" values="0.80 0.25 0.15 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 1 0" result="r"/><feOffset id="opt-ca-r-off" in="r" dx="%.2f" dy="%.2f" result="ro"/><feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0  0.12 0.82 0.12 0 0  0 0 0 0 0  0 0 0 1 0" result="g"/><feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0  0 0 0 0 0  0.15 0.25 0.80 0 0  0 0 0 1 0" result="b"/><feOffset id="opt-ca-b-off" in="b" dx="%.2f" dy="%.2f" result="bo"/><feBlend mode="screen" in="ro" in2="g" result="rg"/><feBlend mode="screen" in="rg" in2="bo"/></filter>`,
			canvasW+128, canvasH+128, state.CADX, state.CADY, -state.CADX, -state.CADY)
		return state

	case "bloom":
		state.IsActive = true
		state.Active = true
		sThr := opt.BloomThreshold
		if sThr <= 0 {
			sThr = 0.65
		}
		sInt := opt.BloomIntensity
		if sInt == 0 && opt.BloomEndIntensity == 0 && opt.BloomRadius == 0 {
			sInt = 0.85
		}
		sRad := opt.BloomRadius
		if sRad == 0 && opt.BloomEndRadius == 0 && opt.BloomIntensity == 0 {
			sRad = 10.0
		}

		eThr := opt.BloomEndThreshold
		if eThr <= 0 {
			eThr = sThr
		}
		eInt := opt.BloomEndIntensity
		eRad := opt.BloomEndRadius
		if mode == "static" {
			eThr, eInt, eRad = sThr, sInt, sRad
		}

		curThr := math.Max(0.30, math.Min(0.95, sThr+(eThr-sThr)*u))
		curInt := math.Max(0, math.Min(2.0, sInt+(eInt-sInt)*u))
		curRad := math.Max(0, math.Min(24.0, sRad+(eRad-sRad)*u))

		state.BloomThreshold = math.Round(curThr*1000) / 1000
		state.BloomIntensity = math.Round(curInt*1000) / 1000
		state.BloomRadius = math.Round(curRad*100) / 100
		state.Blur = state.BloomRadius
		state.BloomMatrix = ComputeBloomMatrix(state.BloomThreshold, state.BloomIntensity)
		state.FilterBypass = state.BloomIntensity < 0.01 || state.BloomRadius < 0.05
		if state.FilterBypass {
			state.FilterAttr = ""
		} else {
			state.FilterAttr = `filter="url(#opt-bloom)"`
		}
		state.Defs = fmt.Sprintf(`<filter id="opt-bloom" x="-5%%" y="-5%%" width="110%%" height="110%%" color-interpolation-filters="sRGB"><feColorMatrix id="opt-bloom-thresh" in="SourceGraphic" type="matrix" values="%s" result="hi"/><feGaussianBlur id="opt-bloom-blur" in="hi" stdDeviation="%.2f" result="glow"/><feBlend mode="screen" in="SourceGraphic" in2="glow"/></filter>`,
			state.BloomMatrix, state.BloomRadius)
		return state

	default:
		return state
	}
}

// EvaluateCoordinatedOpticalStateAtTime evaluates the Stage 18-M1/M2 optical state at timeSec,
// applying any explicitly enabled Stage 18-M2 Camera Rig coordination (Timing Sync, Focal Space projection,
// Object Target tracking, and deterministic Velocity-Linked Directional Motion Blur / Chromatic Aberration).
func EvaluateCoordinatedOpticalStateAtTime(opt OpticalConfig, cam CameraConfig, camState CameraFrameState, s *Scene, timeSec, canvasW, canvasH float64, easeFn func(p float64) float64) OpticalFrameState {
	if canvasW <= 0 {
		canvasW = 1280
	}
	if canvasH <= 0 {
		canvasH = 720
	}

	effOpt := DeepCopyOptical(opt)
	camDur := cam.Duration
	if camDur <= 0 {
		camDur = 7.0
	}
	camLoop := cam.Loop
	if camLoop == "" {
		camLoop = "once"
	}

	var coord OpticalCoordinationConfig
	if effOpt.Coord != nil {
		coord = *effOpt.Coord
	}

	// 1. Timing Coordination
	syncTiming := strings.ToLower(strings.TrimSpace(coord.SyncTiming))
	customEase := easeFn
	switch syncTiming {
	case "camera-move":
		effOpt.Mode = "animated"
		effOpt.StartDelay = cam.StartDelay
		effOpt.FocusDur = camDur
		effOpt.HoldStart = cam.HoldStart
		effOpt.HoldEnd = cam.HoldEnd
		if cam.Loop != "" {
			effOpt.OptLoop = cam.Loop
		}
		if cam.Easing != "" {
			effOpt.Easing = cam.Easing
		} else if cam.Motion == "whip-pan" {
			effOpt.Easing = "whip"
		}
	case "camera-stops":
		effOpt.Mode = "animated"
		effOpt.StartDelay = cam.StartDelay
		// Drive optical transition u directly from the multi-stop camera progress
		customEase = func(_ float64) float64 {
			if cam.Motion == "multi-stop" {
				return camState.RawProgress
			}
			return camState.Progress
		}
		effOpt.Easing = ""
		if cam.Motion == "multi-stop" && len(cam.Stops) >= 2 {
			totalFwd := math.Max(0, cam.Stops[0].HoldDuration)
			for i := 1; i < len(cam.Stops); i++ {
				td := cam.Stops[i].TravelDuration
				if td <= 0 {
					td = 1.5
				}
				totalFwd += td + math.Max(0, cam.Stops[i].HoldDuration)
			}
			if totalFwd > 0 {
				effOpt.FocusDur = totalFwd
			}
		}
	}

	// 2. Focal Positioning & Object Target Tracking (applied before evaluating regional masks / vignette)
	focalSpace := strings.ToLower(strings.TrimSpace(coord.FocalSpace))
	if focalSpace == "scene" {
		switch effOpt.Type {
		case "focus-pull":
			sx, sy := effOpt.FocusPosX, effOpt.FocusPosY
			if sx == 0 && effOpt.FocusEndPosX == 0 {
				sx = 50
			}
			if sy == 0 && effOpt.FocusEndPosY == 0 {
				sy = 50
			}
			ex, ey := effOpt.FocusEndPosX, effOpt.FocusEndPosY
			if ex == 0 && effOpt.FocusPosX == 50 {
				ex = 50
			}
			if ey == 0 && effOpt.FocusPosY == 50 {
				ey = 50
			}
			effOpt.FocusPosX, effOpt.FocusPosY = ProjectScenePointToViewport(sx, sy, canvasW, canvasH, camState)
			effOpt.FocusEndPosX, effOpt.FocusEndPosY = ProjectScenePointToViewport(ex, ey, canvasW, canvasH, camState)
			for i := range effOpt.Stops {
				effOpt.Stops[i].PosX, effOpt.Stops[i].PosY = ProjectScenePointToViewport(effOpt.Stops[i].PosX, effOpt.Stops[i].PosY, canvasW, canvasH, camState)
			}
		case "tilt-shift":
			sx, sy := effOpt.TSPosX, effOpt.TSPos
			if sx == 0 && effOpt.TSEndPosX == 0 {
				sx = 50
			}
			if sy == 0 && effOpt.TSEndPos == 0 {
				sy = 50
			}
			ex, ey := effOpt.TSEndPosX, effOpt.TSEndPos
			if ex == 0 && effOpt.TSPosX == 0 {
				ex = sx
			}
			if ey == 0 && effOpt.TSPos == 0 {
				ey = sy
			}
			effOpt.TSPosX, effOpt.TSPos = ProjectScenePointToViewport(sx, sy, canvasW, canvasH, camState)
			effOpt.TSEndPosX, effOpt.TSEndPos = ProjectScenePointToViewport(ex, ey, canvasW, canvasH, camState)
			for i := range effOpt.Stops {
				effOpt.Stops[i].PosX, effOpt.Stops[i].PosY = ProjectScenePointToViewport(effOpt.Stops[i].PosX, effOpt.Stops[i].PosY, canvasW, canvasH, camState)
			}
		case "vignette":
			sx, sy := effOpt.VigX, effOpt.VigY
			if sx == 0 && effOpt.VigEndX == 0 {
				sx = 50
			}
			if sy == 0 && effOpt.VigEndY == 0 {
				sy = 50
			}
			ex, ey := effOpt.VigEndX, effOpt.VigEndY
			if ex == 0 && effOpt.VigX == 0 {
				ex = sx
			}
			if ey == 0 && effOpt.VigY == 0 {
				ey = sy
			}
			effOpt.VigX, effOpt.VigY = ProjectScenePointToViewport(sx, sy, canvasW, canvasH, camState)
			effOpt.VigEndX, effOpt.VigEndY = ProjectScenePointToViewport(ex, ey, canvasW, canvasH, camState)
		}
	} else if focalSpace == "camera-target" {
		targetSceneX := camState.FocalX
		targetSceneY := camState.FocalY
		tType := strings.ToLower(strings.TrimSpace(coord.TrackTargetType))
		tID := strings.TrimSpace(coord.TrackTargetID)
		if tType != "" && tType != "none" && tType != "active-camera-stop" && tID != "" {
			rx, ry, missing := ResolveCameraTargetPosition(s, tType, tID, targetSceneX, targetSceneY, canvasW, canvasH)
			if !missing {
				targetSceneX = rx
				targetSceneY = ry
			}
		} else if cam.Motion == "tracking" && cam.TrackTargetType != "" && cam.TrackTargetType != "coords" {
			rx, ry, missing := ResolveCameraTargetPosition(s, cam.TrackTargetType, cam.TrackTargetID, targetSceneX, targetSceneY, canvasW, canvasH)
			if !missing {
				targetSceneX = rx
				targetSceneY = ry
			}
		}
		vpX, vpY := ProjectScenePointToViewport(targetSceneX, targetSceneY, canvasW, canvasH, camState)
		switch effOpt.Type {
		case "focus-pull":
			effOpt.FocusPosX, effOpt.FocusPosY = vpX, vpY
			effOpt.FocusEndPosX, effOpt.FocusEndPosY = vpX, vpY
			for i := range effOpt.Stops {
				effOpt.Stops[i].PosX, effOpt.Stops[i].PosY = vpX, vpY
			}
		case "tilt-shift":
			effOpt.TSPosX, effOpt.TSPos = vpX, vpY
			effOpt.TSEndPosX, effOpt.TSEndPos = vpX, vpY
			for i := range effOpt.Stops {
				effOpt.Stops[i].PosX, effOpt.Stops[i].PosY = vpX, vpY
			}
		case "vignette":
			effOpt.VigX, effOpt.VigY = vpX, vpY
			effOpt.VigEndX, effOpt.VigEndY = vpX, vpY
		}
	}

	state := EvaluateOpticalStateAtTime(effOpt, timeSec, camDur, camLoop, canvasW, canvasH, customEase)

	// 3. Velocity-Linked Optical Effects (Directional Motion Blur & Chromatic Aberration)
	if coord.VelocityLink {
		gain := coord.VelocityGain
		if gain <= 0 {
			gain = 1.0
		}
		refDim := math.Max(320.0, math.Hypot(canvasW, canvasH))
		normSpeed := camState.SpeedPxPerSec / refDim // canvas diagonals per second

		switch effOpt.Type {
		case "motion-blur":
			var velBlur float64
			if !camState.IsHolding && camState.SpeedPxPerSec >= 1.0 {
				peakBlur := math.Max(effOpt.MBInt, effOpt.MBEndInt)
				if peakBlur <= 0 {
					peakBlur = 18.0
				}
				velBlur = math.Min(50.0, normSpeed*peakBlur*gain*1.35)
			}
			ang := state.MBAngle
			if coord.AutoDirection && camState.SpeedPxPerSec >= 1.0 {
				ang = camState.MotionAngleDeg
			}
			cx := canvasW * 0.5
			cy := canvasH * 0.5
			state.Blur = math.Round(velBlur*100) / 100
			state.BlurX = state.Blur
			state.BlurY = 0
			state.MBAngle = math.Round(ang*100) / 100
			state.Angle = state.MBAngle
			state.MBOuterRotate = fmt.Sprintf("rotate(%.2f, %.2f, %.2f)", state.MBAngle, cx, cy)
			state.MBInnerRotate = fmt.Sprintf("rotate(%.2f, %.2f, %.2f)", -state.MBAngle, cx, cy)
			if state.Blur < 0.05 {
				state.FilterBypass = true
				state.FilterAttr = ""
			} else {
				state.FilterBypass = false
				state.FilterAttr = `filter="url(#opt-mb-blur)"`
			}
			pad := math.Max(120, math.Max(state.Blur, math.Max(effOpt.MBInt, effOpt.MBEndInt))*3.5)
			state.Defs = fmt.Sprintf(`<filter id="opt-mb-blur" filterUnits="userSpaceOnUse" x="%.0f" y="%.0f" width="%.0f" height="%.0f"><feGaussianBlur id="opt-mb-fe-blur" stdDeviation="%.2f 0" /></filter>`,
				-pad, -pad, canvasW+pad*2, canvasH+pad*2, state.Blur)

		case "chromatic-aberration":
			var velOff float64
			if !camState.IsHolding && camState.SpeedPxPerSec >= 1.0 {
				peakOff := math.Max(effOpt.CAOffset, effOpt.CAEndOffset)
				if peakOff <= 0 {
					peakOff = 10.0
				}
				velOff = math.Min(40.0, normSpeed*peakOff*gain*1.35)
			}
			ang := state.CAAngle
			if coord.AutoDirection && camState.SpeedPxPerSec >= 1.0 {
				ang = camState.MotionAngleDeg
			}
			rad := ang * (math.Pi / 180.0)
			dx := velOff * math.Cos(rad)
			dy := velOff * math.Sin(rad)
			state.CAOffset = math.Round(velOff*100) / 100
			state.CAAngle = math.Round(ang*100) / 100
			state.Angle = state.CAAngle
			state.CADX = math.Round(dx*100) / 100
			state.CADY = math.Round(dy*100) / 100
			state.FilterBypass = state.CAOffset < 0.05
			if state.FilterBypass {
				state.FilterAttr = ""
			} else {
				state.FilterAttr = `filter="url(#opt-chroma)"`
			}
			state.Defs = fmt.Sprintf(`<filter id="opt-chroma" filterUnits="userSpaceOnUse" x="-64" y="-64" width="%.0f" height="%.0f" color-interpolation-filters="sRGB"><feColorMatrix in="SourceGraphic" type="matrix" values="0.80 0.25 0.15 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 1 0" result="r"/><feOffset id="opt-ca-r-off" in="r" dx="%.2f" dy="%.2f" result="ro"/><feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0  0.12 0.82 0.12 0 0  0 0 0 0 0  0 0 0 1 0" result="g"/><feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0  0 0 0 0 0  0.15 0.25 0.80 0 0  0 0 0 1 0" result="b"/><feOffset id="opt-ca-b-off" in="b" dx="%.2f" dy="%.2f" result="bo"/><feBlend mode="screen" in="ro" in2="g" result="rg"/><feBlend mode="screen" in="rg" in2="bo"/></filter>`,
				canvasW+128, canvasH+128, state.CADX, state.CADY, -state.CADX, -state.CADY)
		}
	}

	return state
}

// EvaluateOpticalAtTime preserves backward compatibility with 4-return callers while delegating to EvaluateOpticalStateAtTime.
func EvaluateOpticalAtTime(opt OpticalConfig, timeSec, camDur float64, camLoop string, easeFn func(p float64) float64) (blur float64, filterAttr, defs string, isActive bool) {
	st := EvaluateOpticalStateAtTime(opt, timeSec, camDur, camLoop, 1280, 720, easeFn)
	return st.Blur, st.FilterAttr, st.Defs, st.IsActive
}

// UpdateOptical replaces the optical configuration in the active scene and bumps revision.
func (s *Scene) UpdateOptical(opt OpticalConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.optical = DeepCopyOptical(opt)
	s.revision++
}

// GetOptical returns a copy of the scene's current optical configuration.
func (s *Scene) GetOptical() OpticalConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return DeepCopyOptical(s.optical)
}
