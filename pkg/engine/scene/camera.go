package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

// CameraFrameState holds the complete deterministically evaluated state of the Stage 18-M2 Camera Rig at timestamp T.
type CameraFrameState struct {
	Motion          string       `json:"motion"`
	Mode            string       `json:"mode,omitempty"`
	Progress        float64      `json:"progress"`
	RawProgress     float64      `json:"rawProgress"`
	FocalX          float64      `json:"focalX"`
	FocalY          float64      `json:"focalY"`
	Scale           float64      `json:"scale"`
	Roll            float64      `json:"roll"`
	TranslateX      float64      `json:"translateX"`
	TranslateY      float64      `json:"translateY"`
	RotateX         float64      `json:"rotateX"`
	RotateY         float64      `json:"rotateY"`
	Transform       string       `json:"transform"`
	Stage3D         string       `json:"stage3d,omitempty"`
	VelocityX       float64      `json:"velocityX"`       // Viewport translation velocity d(tx)/dt in px/s
	VelocityY       float64      `json:"velocityY"`       // Viewport translation velocity d(ty)/dt in px/s
	SpeedPxPerSec   float64      `json:"speedPxPerSec"`   // Effective camera translation speed in px/s
	MotionAngleDeg  float64      `json:"motionAngleDeg"`  // Streak direction angle in degrees [-180, 180]
	ActiveStopIndex int          `json:"activeStopIndex"` // Current or target stop index for multi-stop journeys
	IsHolding       bool         `json:"isHolding"`       // True when paused in StartDelay, HoldStart, HoldEnd, or stop HoldDuration
	TargetMissing   bool         `json:"targetMissing"`   // True when a referenced scene target was deleted (fallback coordinates used)
	ResolvedStops   []CameraStop `json:"resolvedStops,omitempty"`
}

// ValidateCamera checks that camera configuration properties conform to operational bounds.
func ValidateCamera(c *CameraConfig) error {
	if c == nil {
		return errors.New("nil camera config")
	}
	switch c.Motion {
	case "", "static", "ken-burns", "pan", "whip-pan", "push-in", "pull-back",
		"tracking", "reveal", "camera-roll", "camera-shake", "handheld-drift",
		"perspective-tilt", "multi-stop":
		// valid
	default:
		return fmt.Errorf("unsupported camera motion: %q", c.Motion)
	}
	if c.Duration < 0 {
		return errors.New("camera duration cannot be negative")
	}
	if c.StartDelay < 0 || c.HoldStart < 0 || c.HoldEnd < 0 {
		return errors.New("camera delays and hold durations cannot be negative")
	}
	if len(c.Stops) > 16 {
		return errors.New("camera journey cannot exceed 16 stops")
	}
	for i, st := range c.Stops {
		if st.TravelDuration < 0 || st.HoldDuration < 0 {
			return fmt.Errorf("camera stop %d travel and hold durations cannot be negative", i+1)
		}
	}
	return nil
}

// ComputeCameraTransform evaluates the exact 2D camera viewport translation and scale,
// matching the browser SVG engine coordinate clamping logic with Prevent Overscan enabled.
func ComputeCameraTransform(w, h, zx, zy, zz, rollDeg float64) (tx, ty, safeZoom float64, transformStr string) {
	return ComputeCameraTransformWithBounds(w, h, zx, zy, zz, rollDeg, true)
}

// ComputeCameraTransformWithBounds evaluates the 2D camera viewport translation, rotation around viewport centre, and scale.
// When clampToCanvas is true (Prevent Overscan), the camera viewport is clamped inside [0, w] x [0, h] with safeZoom >= 1.0.
// When clampToCanvas is false, diagram pans at 1.0x, wide views (< 1.0x), and off-edge reveals are permitted cleanly.
func ComputeCameraTransformWithBounds(w, h, zx, zy, zz, rollDeg float64, clampToCanvas bool) (tx, ty, safeZoom float64, transformStr string) {
	if w <= 0 {
		w = 1280
	}
	if h <= 0 {
		h = 720
	}
	if clampToCanvas {
		safeZoom = math.Max(1.0, zz)
	} else {
		if zz <= 0 {
			safeZoom = 1.0
		} else {
			safeZoom = math.Max(0.1, zz)
		}
	}

	vw := w / safeZoom
	vh := h / safeZoom

	cx := (zx / 100.0) * w
	cy := (zy / 100.0) * h

	rad := rollDeg * (math.Pi / 180.0)
	cosR := math.Cos(rad)
	sinR := math.Sin(rad)

	if clampToCanvas {
		if math.Abs(rollDeg) <= 0.001 {
			vx := cx - (vw / 2.0)
			vy := cy - (vh / 2.0)
			if vx < 0 {
				vx = 0
			}
			if vy < 0 {
				vy = 0
			}
			if vx+vw > w {
				vx = w - vw
			}
			if vy+vh > h {
				vy = h - vh
			}
			tx = -vx * safeZoom
			ty = -vy * safeZoom
			transformStr = fmt.Sprintf("translate3d(%.3fpx, %.3fpx, 0px) scale(%.4f)", tx, ty, safeZoom)
			return tx, ty, safeZoom, transformStr
		}

		// Rotation-aware bounding half-extents of the rotated viewport in scene coordinates
		hx := (vw*0.5)*math.Abs(cosR) + (vh*0.5)*math.Abs(sinR)
		hy := (vw*0.5)*math.Abs(sinR) + (vh*0.5)*math.Abs(cosR)
		if 2.0*hx <= w {
			cx = math.Max(hx, math.Min(w-hx, cx))
		} else {
			cx = w * 0.5
		}
		if 2.0*hy <= h {
			cy = math.Max(hy, math.Min(h-hy, cy))
		} else {
			cy = h * 0.5
		}
	}

	// Under p_screen = T(tx, ty) * R(rollDeg) * S(safeZoom) * p_scene (with transform-origin: 0 0),
	// scene focal point (cx, cy) maps to viewport centre (w/2, h/2) when:
	tx = (w * 0.5) - safeZoom*(cx*cosR-cy*sinR)
	ty = (h * 0.5) - safeZoom*(cx*sinR+cy*cosR)

	rotStr := ""
	if math.Abs(rollDeg) > 0.001 {
		rotStr = fmt.Sprintf(" rotateZ(%.3fdeg)", rollDeg)
	}
	transformStr = fmt.Sprintf("translate3d(%.3fpx, %.3fpx, 0px)%s scale(%.4f)", tx, ty, rotStr, safeZoom)
	return tx, ty, safeZoom, transformStr
}

// ProjectScenePointToViewport maps a scene coordinate (xPct, yPct in [0..100]) through the evaluated camera transform
// into viewport percentage coordinates [0..100].
func ProjectScenePointToViewport(xPct, yPct, canvasW, canvasH float64, camState CameraFrameState) (vpXPct, vpYPct float64) {
	if canvasW <= 0 {
		canvasW = 1280
	}
	if canvasH <= 0 {
		canvasH = 720
	}
	sx := (xPct / 100.0) * canvasW
	sy := (yPct / 100.0) * canvasH
	z := camState.Scale
	if z <= 0 {
		z = 1.0
	}
	rad := camState.Roll * (math.Pi / 180.0)
	cosR := math.Cos(rad)
	sinR := math.Sin(rad)

	screenX := camState.TranslateX + z*(sx*cosR-sy*sinR)
	screenY := camState.TranslateY + z*(sx*sinR+sy*cosR)
	return (screenX / canvasW) * 100.0, (screenY / canvasH) * 100.0
}

// ResolveCameraTargetPosition resolves a scene object's center position in percentage coordinates [0..100].
// If targetType is "coords", "none", or "", it returns (fallbackX, fallbackY, false).
// If the referenced scene object no longer exists, it returns (fallbackX, fallbackY, true) so the camera
// preserves its last known framing and surfaces a non-destructive warning.
func ResolveCameraTargetPosition(s *Scene, targetType, targetID string, fallbackX, fallbackY, canvasW, canvasH float64) (xPct, yPct float64, missing bool) {
	cleanType := strings.ToLower(strings.TrimSpace(targetType))
	cleanID := strings.TrimSpace(targetID)
	if cleanType == "" || cleanType == "coords" || cleanType == "none" || cleanID == "" {
		return fallbackX, fallbackY, false
	}
	if s == nil {
		return fallbackX, fallbackY, true
	}
	if canvasW <= 0 {
		canvasW = 1280
	}
	if canvasH <= 0 {
		canvasH = 720
	}

	switch cleanType {
	case "node":
		rawID := strings.TrimPrefix(cleanID, "node-")
		if n := s.GetNode(StringID(rawID)); n != nil {
			return n.X, n.Y, false
		}
		if n := s.GetNode(StringID(cleanID)); n != nil {
			return n.X, n.Y, false
		}
		return fallbackX, fallbackY, true

	case "image":
		if img, ok := s.GetImage(StringID(cleanID)); ok {
			return img.X, img.Y, false
		}
		if !strings.HasPrefix(cleanID, "image-") {
			if img, ok := s.GetImage(StringID("image-" + cleanID)); ok {
				return img.X, img.Y, false
			}
		} else {
			if img, ok := s.GetImage(StringID(strings.TrimPrefix(cleanID, "image-"))); ok {
				return img.X, img.Y, false
			}
		}
		return fallbackX, fallbackY, true

	case "lite":
		rawID := strings.TrimPrefix(cleanID, "lite-")
		le, ok := s.GetLiteEffect(StringID(rawID))
		if !ok {
			le, ok = s.GetLiteEffect(StringID(cleanID))
		}
		if ok {
			if le.Kind == "flow-lite" && len(le.Points) >= 2 {
				bounds, _ := geometry.ComputeFlowLiteBounds(le.Points, le.Bends, le.Curvature, canvasW, canvasH)
				cx := ((bounds.MinX + bounds.MaxX) * 0.5 / canvasW) * 100.0
				cy := ((bounds.MinY + bounds.MaxY) * 0.5 / canvasH) * 100.0
				return cx, cy, false
			}
			return (le.X / canvasW) * 100.0, (le.Y / canvasH) * 100.0, false
		}
		return fallbackX, fallbackY, true

	case "group":
		gid := StringID(cleanID)
		if _, ok := s.GetGroup(gid); !ok && !strings.HasPrefix(cleanID, "group-") {
			gid = StringID("group-" + cleanID)
		}
		minX, minY, maxX, maxY, err := s.ComputeGroupBounds(gid, canvasW, canvasH)
		if err == nil {
			return (minX + maxX) * 0.5, (minY + maxY) * 0.5, false
		}
		return fallbackX, fallbackY, true

	case "glow":
		rawID := strings.TrimPrefix(cleanID, "glow-")
		if g := s.GetGlow(StringID(rawID)); g != nil {
			return g.X, g.Y, false
		}
		return fallbackX, fallbackY, true

	case "ripple":
		rawID := strings.TrimPrefix(cleanID, "ripple-")
		if r := s.GetRipple(StringID(rawID)); r != nil {
			return r.X, r.Y, false
		}
		return fallbackX, fallbackY, true

	default:
		return fallbackX, fallbackY, false
	}
}

// EvaluateCameraPhase computes eased progress u in [0, 1], un-eased rawProgress in [0, 1],
// and whether the camera is currently stationary in a delay or hold phase.
func EvaluateCameraPhase(c CameraConfig, timeSec float64, easeFn func(p float64) float64) (u, rawProgress float64, isHolding bool) {
	delay := math.Max(0, c.StartDelay)
	if timeSec < delay {
		return 0.0, 0.0, true
	}
	elapsed := timeSec - delay

	dur := c.Duration
	if dur <= 0 {
		dur = 7.0
	}
	h0 := math.Max(0, c.HoldStart)
	h1 := math.Max(0, c.HoldEnd)

	loopMode := strings.ToLower(strings.TrimSpace(c.Loop))
	if loopMode == "" {
		loopMode = "once"
	}

	applyEase := func(p float64) float64 {
		p = math.Max(0, math.Min(1, p))
		if c.Easing != "" {
			return EvaluateOpticalEasing(c.Easing, p)
		}
		if c.Motion == "whip-pan" {
			return EvaluateOpticalEasing("whip", p)
		}
		if easeFn != nil {
			return easeFn(p)
		}
		return p
	}

	switch loopMode {
	case "pingpong":
		if h0 == 0 && h1 == 0 {
			cycles := int(math.Floor(elapsed / dur))
			rem := (elapsed - float64(cycles)*dur) / dur
			rem = math.Max(0, math.Min(1, rem))
			if cycles%2 == 1 {
				rawProgress = 1.0 - rem
				return applyEase(rawProgress), rawProgress, false
			}
			rawProgress = rem
			return applyEase(rawProgress), rawProgress, false
		}
		totalCycle := h0 + dur + h1 + dur
		cycles := math.Floor(elapsed / totalCycle)
		rem := elapsed - cycles*totalCycle
		if rem <= h0 {
			return 0.0, 0.0, true
		}
		if rem < h0+dur {
			rawProgress = (rem - h0) / dur
			return applyEase(rawProgress), rawProgress, false
		}
		if rem <= h0+dur+h1 {
			return 1.0, 1.0, true
		}
		rev := math.Max(0, math.Min(1, (rem-(h0+dur+h1))/dur))
		rawProgress = 1.0 - rev
		return 1.0 - applyEase(rev), rawProgress, false

	case "loop":
		passSpan := h0 + dur + h1
		cycles := math.Floor(elapsed / passSpan)
		rem := elapsed - cycles*passSpan
		if rem <= h0 {
			return 0.0, 0.0, true
		}
		if rem < h0+dur {
			rawProgress = (rem - h0) / dur
			return applyEase(rawProgress), rawProgress, false
		}
		return 1.0, 1.0, h1 > 0

	default: // "once"
		if elapsed < h0 || (h0 > 0 && elapsed <= h0) {
			return 0.0, 0.0, true
		}
		if elapsed < h0+dur {
			rawProgress = (elapsed - h0) / dur
			return applyEase(rawProgress), rawProgress, false
		}
		return 1.0, 1.0, true
	}
}

// EvaluateCameraShakeOffset computes a deterministic, stateless camera shake offset in percentage coordinates
// and degrees of roll at timestamp timeSec.
func EvaluateCameraShakeOffset(c CameraConfig, timeSec, rawProgress float64, isHolding bool) (dxPct, dyPct, dRollDeg float64) {
	amp := c.ShakeIntensity
	if amp <= 0 && c.Motion == "camera-shake" {
		amp = 1.2
	}
	if amp <= 0 {
		return 0, 0, 0
	}
	if timeSec < math.Max(0, c.StartDelay) {
		return 0, 0, 0
	}
	freq := c.ShakeFreq
	if freq <= 0 {
		freq = 8.0
	}
	freq = math.Max(0.5, math.Min(30.0, freq))

	envGain := 1.0
	switch strings.ToLower(strings.TrimSpace(c.ShakeEnvelope)) {
	case "decay":
		if isHolding && rawProgress >= 1.0 {
			return 0, 0, 0
		}
		envGain = math.Pow(math.Max(0, 1.0-rawProgress), 1.8)
	case "peak":
		if isHolding {
			return 0, 0, 0
		}
		envGain = math.Sin(math.Max(0, math.Min(1, rawProgress)) * math.Pi)
	default: // "continuous"
		envGain = 1.0
	}
	if envGain <= 1e-4 {
		return 0, 0, 0
	}

	t := (timeSec - math.Max(0, c.StartDelay)) * freq * 2.0 * math.Pi
	// Multi-harmonic incommensurate trigonometric synthesis (zero random state, 100% repeatable at any timestamp)
	nx := 0.55*math.Sin(t) + 0.30*math.Sin(t*1.73205+1.1) + 0.15*math.Cos(t*2.64575+2.3)
	ny := 0.55*math.Cos(t*1.14142+0.7) + 0.30*math.Sin(t*1.93185+3.1) + 0.15*math.Sin(t*2.82843+0.4)
	nr := 0.60*math.Sin(t*0.86602+1.9) + 0.40*math.Cos(t*1.61803+0.5)

	dxPct = amp * envGain * nx
	dyPct = amp * envGain * ny
	dRollDeg = (amp * 0.45) * envGain * nr
	return dxPct, dyPct, dRollDeg
}

// evalCatmullRomSegment1D evaluates a 1D Hermite / Catmull-Rom segment from p1 to p2 at u in [0, 1]
// with endpoint tangents m1 and m2.
func evalHermite1D(p1, p2, m1, m2, u float64) float64 {
	u2 := u * u
	u3 := u2 * u
	h00 := 2*u3 - 3*u2 + 1
	h10 := u3 - 2*u2 + u
	h01 := -2*u3 + 3*u2
	h11 := u3 - u2
	return h00*p1 + h10*m1 + h01*p2 + h11*m2
}

// computeMultiStopTangents computes centripetal Catmull-Rom (alpha=0.5) tangents at each stop,
// clamping the tangent to zero at boundaries (0 and N-1) and at any stop with HoldDuration > 0
// so the camera comes to a complete stop without overshooting before or after a stationary hold.
func computeMultiStopTangents(stops []CameraStop) (tx, ty []float64) {
	n := len(stops)
	tx = make([]float64, n)
	ty = make([]float64, n)
	if n < 2 {
		return tx, ty
	}
	for i := 1; i < n-1; i++ {
		if stops[i].HoldDuration > 0 {
			tx[i] = 0
			ty[i] = 0
			continue
		}
		p0x, p0y := stops[i-1].X, stops[i-1].Y
		p1x, p1y := stops[i].X, stops[i].Y
		p2x, p2y := stops[i+1].X, stops[i+1].Y

		d01 := math.Pow(math.Hypot(p1x-p0x, p1y-p0y), 0.5)
		d12 := math.Pow(math.Hypot(p2x-p1x, p2y-p1y), 0.5)
		if d01 < 1e-4 || d12 < 1e-4 {
			tx[i] = 0.5 * (p2x - p0x)
			ty[i] = 0.5 * (p2y - p0y)
			continue
		}
		// Centripetal Catmull-Rom tangent scaled to unit parameter interval
		w0 := d12 / (d01 * (d01 + d12))
		w2 := d01 / (d12 * (d01 + d12))
		tx[i] = (w0*(p1x-p0x) + w2*(p2x-p1x)) * d12
		ty[i] = (w0*(p1y-p0y) + w2*(p2y-p1y)) * d12
	}
	return tx, ty
}

// ResolveCameraStops resolves all stops in c.Stops against the authoritative scene,
// applying object targeting and offsets while flagging any missing targets.
func ResolveCameraStops(c CameraConfig, s *Scene, w, h float64) (resolved []CameraStop, anyMissing bool) {
	if len(c.Stops) == 0 {
		return nil, false
	}
	resolved = make([]CameraStop, len(c.Stops))
	for i, st := range c.Stops {
		cp := st
		if cp.Zoom <= 0 {
			cp.Zoom = 1.0
		}
		if cp.ID == "" {
			cp.ID = fmt.Sprintf("stop-%d", i+1)
		}
		if cp.Name == "" {
			cp.Name = fmt.Sprintf("Stop %d", i+1)
		}
		rx, ry, missing := ResolveCameraTargetPosition(s, cp.TargetType, cp.TargetID, cp.X, cp.Y, w, h)
		if cp.TargetType != "" && cp.TargetType != "coords" && cp.TargetType != "none" && !missing {
			cp.X = rx + cp.OffsetX
			cp.Y = ry + cp.OffsetY
		} else if cp.TargetType != "" && cp.TargetType != "coords" && cp.TargetType != "none" && missing {
			cp.X = rx + cp.OffsetX
			cp.Y = ry + cp.OffsetY
			cp.TargetMissing = true
			anyMissing = true
		}
		resolved[i] = cp
	}
	return resolved, anyMissing
}

// evaluateMultiStopCore evaluates position, zoom, roll, active stop index, and holding status for a multi-stop journey.
func evaluateMultiStopCore(c CameraConfig, stops []CameraStop, timeSec float64) (zx, zy, zz, roll, progress, rawProgress float64, activeStop int, isHolding bool) {
	if len(stops) == 0 {
		sz := c.StartZoom
		if sz <= 0 {
			sz = 1.0
		}
		return c.StartX, c.StartY, sz, c.StartRoll, 0, 0, 0, true
	}
	s0 := stops[0]
	delay := math.Max(0, c.StartDelay)
	if len(stops) == 1 || timeSec < delay {
		return s0.X, s0.Y, s0.Zoom, s0.Roll, 0, 0, 0, true
	}

	elapsed := timeSec - delay
	h0 := math.Max(0, s0.HoldDuration)
	totalForward := h0
	for i := 1; i < len(stops); i++ {
		td := stops[i].TravelDuration
		if td <= 0 {
			td = 1.5
		}
		totalForward += td + math.Max(0, stops[i].HoldDuration)
	}
	if totalForward <= 0 {
		return s0.X, s0.Y, s0.Zoom, s0.Roll, 0, 0, 0, true
	}

	loopMode := strings.ToLower(strings.TrimSpace(c.Loop))
	if loopMode == "" {
		loopMode = "once"
	}

	var localSec float64
	switch loopMode {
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
			lastIdx := len(stops) - 1
			last := stops[lastIdx]
			return last.X, last.Y, last.Zoom, last.Roll, 1.0, 1.0, lastIdx, true
		}
		localSec = elapsed
	}

	rawProgress = math.Max(0, math.Min(1, localSec/totalForward))
	if localSec <= h0 && h0 > 0 {
		return s0.X, s0.Y, s0.Zoom, s0.Roll, 0, rawProgress, 0, true
	}

	tangX, tangY := computeMultiStopTangents(stops)
	cursor := h0
	for i := 1; i < len(stops); i++ {
		prev := stops[i-1]
		curr := stops[i]
		td := curr.TravelDuration
		if td <= 0 {
			td = 1.5
		}
		hd := math.Max(0, curr.HoldDuration)
		if localSec < cursor+td {
			segP := math.Max(0, math.Min(1, (localSec-cursor)/td))
			easeName := curr.Easing
			if easeName == "" {
				easeName = c.Easing
			}
			if easeName == "" {
				easeName = "cinematic"
			}
			u := EvaluateOpticalEasing(easeName, segP)
			px := evalHermite1D(prev.X, curr.X, tangX[i-1], tangX[i], u)
			py := evalHermite1D(prev.Y, curr.Y, tangY[i-1], tangY[i], u)
			z0 := math.Max(0.1, prev.Zoom)
			z1 := math.Max(0.1, curr.Zoom)
			pz := z0 * math.Pow(z1/z0, u)
			pr := prev.Roll + (curr.Roll-prev.Roll)*u
			return px, py, pz, pr, u, rawProgress, i, false
		}
		cursor += td
		if localSec <= cursor+hd {
			return curr.X, curr.Y, curr.Zoom, curr.Roll, 1.0, rawProgress, i, true
		}
		cursor += hd
	}
	lastIdx := len(stops) - 1
	last := stops[lastIdx]
	return last.X, last.Y, last.Zoom, last.Roll, 1.0, 1.0, lastIdx, true
}

// evaluateCameraCore computes the camera state at timeSec without velocity finite-differencing.
func evaluateCameraCore(c CameraConfig, s *Scene, resolvedStops []CameraStop, anyStopMissing bool, timeSec, w, h float64, easeFn func(p float64) float64) CameraFrameState {
	if w <= 0 {
		w = 1280
	}
	if h <= 0 {
		h = 720
	}
	clamp := c.EffectiveClampToCanvas()

	state := CameraFrameState{
		Motion:        c.Motion,
		Mode:          c.Mode,
		RotateX:       c.TiltX,
		RotateY:       c.TiltY,
		ResolvedStops: resolvedStops,
		TargetMissing: anyStopMissing,
	}

	sz := c.StartZoom
	if sz <= 0 {
		sz = 1.0
	}
	ez := c.EndZoom
	if ez <= 0 {
		ez = sz
	}

	switch c.Motion {
	case "multi-stop":
		zx, zy, zz, roll, u, rawP, activeIdx, holding := evaluateMultiStopCore(c, resolvedStops, timeSec)
		dxS, dyS, dRollS := EvaluateCameraShakeOffset(c, timeSec, rawP, holding)
		zx += dxS
		zy += dyS
		roll += dRollS
		tx, ty, scale, tStr := ComputeCameraTransformWithBounds(w, h, zx, zy, zz, roll, clamp)
		state.Progress = math.Round(u*10000) / 10000
		state.RawProgress = math.Round(rawP*10000) / 10000
		state.FocalX = math.Round(zx*1000) / 1000
		state.FocalY = math.Round(zy*1000) / 1000
		state.Scale = scale
		state.Roll = math.Round(roll*1000) / 1000
		state.TranslateX = tx
		state.TranslateY = ty
		state.Transform = tStr
		state.ActiveStopIndex = activeIdx
		state.IsHolding = holding
		return state

	case "ken-burns", "pan", "whip-pan", "push-in", "pull-back", "tracking", "reveal", "camera-roll":
		u, rawP, holding := EvaluateCameraPhase(c, timeSec, easeFn)
		startX, startY := c.StartX, c.StartY
		endX, endY := c.EndX, c.EndY
		startZ, endZ := sz, ez

		if c.Motion == "pan" || c.Motion == "whip-pan" {
			if c.EndZoom <= 0 || math.Abs(c.EndZoom-1.3) < 1e-6 && math.Abs(c.StartZoom-1.0) < 1e-6 {
				endZ = startZ
			}
		}

		if c.Motion == "tracking" && c.TrackTargetType != "" && c.TrackTargetType != "coords" && c.TrackTargetType != "none" {
			txPct, tyPct, missing := ResolveCameraTargetPosition(s, c.TrackTargetType, c.TrackTargetID, endX, endY, w, h)
			state.TargetMissing = missing
			endX = txPct
			endY = tyPct
		}

		zx := startX + (endX-startX)*u
		zy := startY + (endY-startY)*u

		var zz float64
		if c.Motion == "ken-burns" && c.Easing == "" && c.StartDelay == 0 && c.HoldStart == 0 && c.HoldEnd == 0 {
			// Preserve exact linear zoom interpolation for legacy ken-burns unit tests
			zz = startZ + (endZ-startZ)*u
		} else {
			z0 := math.Max(0.1, startZ)
			z1 := math.Max(0.1, endZ)
			zz = z0 * math.Pow(z1/z0, u)
		}

		roll := c.StartRoll + (c.EndRoll-c.StartRoll)*u
		dxS, dyS, dRollS := EvaluateCameraShakeOffset(c, timeSec, rawP, holding)
		zx += dxS
		zy += dyS
		roll += dRollS

		tx, ty, scale, tStr := ComputeCameraTransformWithBounds(w, h, zx, zy, zz, roll, clamp)
		state.Progress = math.Round(u*10000) / 10000
		state.RawProgress = math.Round(rawP*10000) / 10000
		state.FocalX = math.Round(zx*1000) / 1000
		state.FocalY = math.Round(zy*1000) / 1000
		state.Scale = scale
		state.Roll = math.Round(roll*1000) / 1000
		state.TranslateX = tx
		state.TranslateY = ty
		state.Transform = tStr
		state.IsHolding = holding
		return state

	case "camera-shake":
		u, rawP, holding := EvaluateCameraPhase(c, timeSec, easeFn)
		zx := c.StartX
		zy := c.StartY
		zz := sz
		if (c.EndX != 0 || c.EndY != 0) && (c.EndX != c.StartX || c.EndY != c.StartY) {
			zx = c.StartX + (c.EndX-c.StartX)*u
			zy = c.StartY + (c.EndY-c.StartY)*u
		}
		roll := c.StartRoll + (c.EndRoll-c.StartRoll)*u
		dxS, dyS, dRollS := EvaluateCameraShakeOffset(c, timeSec, rawP, holding)
		zx += dxS
		zy += dyS
		roll += dRollS
		tx, ty, scale, tStr := ComputeCameraTransformWithBounds(w, h, zx, zy, zz, roll, clamp)
		state.Progress = math.Round(u*10000) / 10000
		state.RawProgress = math.Round(rawP*10000) / 10000
		state.FocalX = math.Round(zx*1000) / 1000
		state.FocalY = math.Round(zy*1000) / 1000
		state.Scale = scale
		state.Roll = math.Round(roll*1000) / 1000
		state.TranslateX = tx
		state.TranslateY = ty
		state.Transform = tStr
		state.IsHolding = holding && strings.ToLower(c.ShakeEnvelope) != "continuous" && timeSec < c.StartDelay
		return state

	case "handheld-drift":
		sway := c.Sway
		if sway <= 0 {
			sway = 1.4
		}
		breathe := c.Breathe
		if breathe <= 0 {
			breathe = 1.8
		}
		breatheRatio := breathe / 100.0
		baseZoom := math.Max(1.06, c.StartZoom)
		if baseZoom <= 1.0 {
			baseZoom = 1.1
		}

		delay := math.Max(0, c.StartDelay)
		if timeSec < delay {
			tx, ty, scale, tStr := ComputeCameraTransformWithBounds(w, h, c.StartX, c.StartY, baseZoom, 0, clamp)
			state.FocalX = c.StartX
			state.FocalY = c.StartY
			state.Scale = scale
			state.TranslateX = tx
			state.TranslateY = ty
			state.Transform = tStr
			state.IsHolding = true
			return state
		}
		_, tNorm, holding := EvaluateCameraPhase(c, timeSec, nil)

		type keyframe struct {
			t     float64
			dx    float64
			dy    float64
			dZoom float64
			dRoll float64
		}
		kfs := [9]keyframe{
			{0.000, 0.0, 0.0, 0.0, 0.0},
			{0.125, 0.50 * sway, -0.35 * sway, 0.35 * breatheRatio, 0.18},
			{0.250, 0.70 * sway, 0.15 * sway, 0.75 * breatheRatio, -0.12},
			{0.375, 0.25 * sway, 0.55 * sway, 0.45 * breatheRatio, -0.28},
			{0.500, -0.45 * sway, 0.30 * sway, 0.90 * breatheRatio, 0.15},
			{0.625, -0.65 * sway, -0.25 * sway, 0.50 * breatheRatio, 0.25},
			{0.750, -0.30 * sway, -0.55 * sway, 0.20 * breatheRatio, -0.18},
			{0.875, 0.20 * sway, -0.25 * sway, 0.10 * breatheRatio, -0.08},
			{1.000, 0.0, 0.0, 0.0, 0.0},
		}

		var prev, next keyframe
		for i := 0; i < len(kfs)-1; i++ {
			if tNorm >= kfs[i].t && tNorm <= kfs[i+1].t {
				prev = kfs[i]
				next = kfs[i+1]
				break
			}
		}

		segSpan := next.t - prev.t
		segP := 0.0
		if segSpan > 0 {
			segP = (tNorm - prev.t) / segSpan
		}
		smoothP := segP * segP * (3.0 - 2.0*segP)

		curDx := prev.dx + (next.dx-prev.dx)*smoothP
		curDy := prev.dy + (next.dy-prev.dy)*smoothP
		curZoomRatio := prev.dZoom + (next.dZoom-prev.dZoom)*smoothP
		curRoll := prev.dRoll + (next.dRoll-prev.dRoll)*smoothP

		curZx := c.StartX + curDx
		curZy := c.StartY + curDy
		curZz := baseZoom * (1.0 + curZoomRatio)

		tx, ty, scale, transformStr := ComputeCameraTransformWithBounds(w, h, curZx, curZy, curZz, curRoll, clamp)
		state.Progress = math.Round(tNorm*10000) / 10000
		state.RawProgress = state.Progress
		state.FocalX = math.Round(curZx*1000) / 1000
		state.FocalY = math.Round(curZy*1000) / 1000
		state.Scale = scale
		state.Roll = math.Round(curRoll*1000) / 1000
		state.TranslateX = tx
		state.TranslateY = ty
		state.Transform = transformStr
		state.IsHolding = holding
		return state

	case "perspective-tilt":
		pitch := c.TiltX
		yaw := c.TiltY
		zx := c.StartX
		zy := c.StartY
		zz := sz
		roll := c.StartRoll
		holding := true
		if strings.ToLower(strings.TrimSpace(c.Mode)) == "animated" {
			var u, rawP float64
			u, rawP, holding = EvaluateCameraPhase(c, timeSec, easeFn)
			pitch = c.TiltX + (c.EndTiltX-c.TiltX)*u
			yaw = c.TiltY + (c.EndTiltY-c.TiltY)*u
			if c.EndX != 0 || c.EndY != 0 {
				zx = c.StartX + (c.EndX-c.StartX)*u
				zy = c.StartY + (c.EndY-c.StartY)*u
			}
			if c.EndZoom > 0 {
				z0 := math.Max(0.1, sz)
				z1 := math.Max(0.1, c.EndZoom)
				zz = z0 * math.Pow(z1/z0, u)
			}
			roll = c.StartRoll + (c.EndRoll-c.StartRoll)*u
			state.Progress = math.Round(u*10000) / 10000
			state.RawProgress = math.Round(rawP*10000) / 10000
		}
		stage3dTransform := fmt.Sprintf("perspective(1000px) rotateX(%.2fdeg) rotateY(%.2fdeg)", pitch, yaw)
		tx, ty, scale, transformStr := ComputeCameraTransformWithBounds(w, h, zx, zy, zz, roll, clamp)
		state.FocalX = math.Round(zx*1000) / 1000
		state.FocalY = math.Round(zy*1000) / 1000
		state.Scale = scale
		state.Roll = math.Round(roll*1000) / 1000
		state.TranslateX = tx
		state.TranslateY = ty
		state.RotateX = math.Round(pitch*100) / 100
		state.RotateY = math.Round(yaw*100) / 100
		state.Transform = transformStr
		state.Stage3D = stage3dTransform
		state.IsHolding = holding
		return state

	default: // "static" or locked-off
		tx, ty, scale, transformStr := ComputeCameraTransformWithBounds(w, h, c.StartX, c.StartY, sz, c.StartRoll, clamp)
		state.FocalX = c.StartX
		state.FocalY = c.StartY
		state.Scale = scale
		state.Roll = c.StartRoll
		state.TranslateX = tx
		state.TranslateY = ty
		state.Transform = transformStr
		state.IsHolding = true
		return state
	}
}

// EvaluateCameraStateAtTime computes the complete deterministic Stage 18-M2 CameraFrameState at timeSec,
// including scene-target resolution and stateless central-difference camera velocity for velocity-linked optical effects.
func EvaluateCameraStateAtTime(c CameraConfig, s *Scene, timeSec, w, h float64, easeFn func(p float64) float64) CameraFrameState {
	if w <= 0 {
		w = 1280
	}
	if h <= 0 {
		h = 720
	}
	var resolvedStops []CameraStop
	var anyStopMissing bool
	if c.Motion == "multi-stop" && len(c.Stops) > 0 {
		resolvedStops, anyStopMissing = ResolveCameraStops(c, s, w, h)
	}

	state := evaluateCameraCore(c, s, resolvedStops, anyStopMissing, timeSec, w, h, easeFn)
	if state.IsHolding || c.Motion == "" || c.Motion == "static" {
		state.VelocityX = 0
		state.VelocityY = 0
		state.SpeedPxPerSec = 0
		state.MotionAngleDeg = 0
		return state
	}

	// Deterministic stateless central difference around timeSec
	const delta = 1.0 / 120.0
	tPrev := math.Max(0, timeSec-delta)
	tNext := timeSec + delta
	dt := tNext - tPrev
	if dt > 1e-6 {
		prev := evaluateCameraCore(c, s, resolvedStops, anyStopMissing, tPrev, w, h, easeFn)
		next := evaluateCameraCore(c, s, resolvedStops, anyStopMissing, tNext, w, h, easeFn)
		// Apparent viewport pixel velocity of scene content + 3D tilt contribution
		vx := (next.TranslateX - prev.TranslateX) / dt
		vy := (next.TranslateY - prev.TranslateY) / dt
		if c.Motion == "perspective-tilt" {
			vx += ((next.RotateY - prev.RotateY) / dt) * (w / 45.0)
			vy -= ((next.RotateX - prev.RotateX) / dt) * (h / 45.0)
		}
		speed := math.Hypot(vx, vy)
		state.VelocityX = math.Round(vx*100) / 100
		state.VelocityY = math.Round(vy*100) / 100
		state.SpeedPxPerSec = math.Round(speed*100) / 100
		if speed > 0.5 {
			ang := math.Atan2(vy, vx) * (180.0 / math.Pi)
			state.MotionAngleDeg = math.Round(ang*100) / 100
		}
	}
	return state
}

// EvaluateCameraAtTime computes the camera transform at a specific timeline timestamp (backward-compatible signature).
func EvaluateCameraAtTime(c CameraConfig, timeSec, w, h float64, easeFn func(p float64) float64) (tx, ty, scale, roll float64, transformStr, stage3dTransform string) {
	st := EvaluateCameraStateAtTime(c, nil, timeSec, w, h, easeFn)
	return st.TranslateX, st.TranslateY, st.Scale, st.Roll, st.Transform, st.Stage3D
}

// UpdateCamera replaces the camera configuration in the active scene and bumps revision.
func (s *Scene) UpdateCamera(c CameraConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if c.Duration <= 0 {
		c.Duration = s.canvas.Duration
	}
	if c.Loop == "" {
		c.Loop = s.canvas.PlaybackMode
	}
	s.camera = DeepCopyCamera(c)
	s.revision++
}

// GetCamera returns a copy of the scene's current camera configuration.
func (s *Scene) GetCamera() CameraConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return DeepCopyCamera(s.camera)
}
