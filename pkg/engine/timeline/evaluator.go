package timeline

import (
	"math"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

// FlowFrameUpdate holds the animated state of a flow's payload and line track at time T.
type FlowFrameUpdate struct {
	ID         string  `json:"id"`
	Visible    bool    `json:"visible"`
	Progress   float64 `json:"progress"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Rotation   float64 `json:"rotation"`
	Opacity    float64 `json:"opacity"`
	DashOffset float64 `json:"dashOffset"`
}

// RadarRingUpdate holds the animated radius and opacity of a single radar ring.
type RadarRingUpdate struct {
	Radius  float64 `json:"radius"`
	Opacity float64 `json:"opacity"`
}

// GlowFrameUpdate holds the animated state of a hotspot or radar ping at time T.
type GlowFrameUpdate struct {
	ID          string            `json:"id"`
	Visible     bool              `json:"visible"`
	CoreOpacity float64           `json:"coreOpacity"`
	RadarRings  []RadarRingUpdate `json:"radarRings,omitempty"`
}

// RippleWaveUpdate holds the animated radius and opacity of a single ripple ring.
type RippleWaveUpdate struct {
	Radius  float64 `json:"radius"`
	Opacity float64 `json:"opacity"`
}

// RippleFrameUpdate holds the animated state of a ripple wave at time T.
type RippleFrameUpdate struct {
	ID      string             `json:"id"`
	Visible bool               `json:"visible"`
	Radius  float64            `json:"radius"`
	Opacity float64            `json:"opacity"`
	Waves   []RippleWaveUpdate `json:"waves,omitempty"`
}

// CameraFrameUpdate holds the animated viewport transform and evaluated Stage 18-M2 camera rig state at time T.
type CameraFrameUpdate struct {
	Motion          string             `json:"motion"`
	Mode            string             `json:"mode,omitempty"`
	Progress        float64            `json:"progress"`
	RawProgress     float64            `json:"rawProgress"`
	FocalX          float64            `json:"focalX"`
	FocalY          float64            `json:"focalY"`
	Scale           float64            `json:"scale"`
	Roll            float64            `json:"roll"`
	TranslateX      float64            `json:"translateX"`
	TranslateY      float64            `json:"translateY"`
	RotateX         float64            `json:"rotateX"`
	RotateY         float64            `json:"rotateY"`
	Transform       string             `json:"transform"`
	Stage3D         string             `json:"stage3d,omitempty"`
	VelocityX       float64            `json:"velocityX"`
	VelocityY       float64            `json:"velocityY"`
	SpeedPxPerSec   float64            `json:"speedPxPerSec"`
	MotionAngleDeg  float64            `json:"motionAngleDeg"`
	ActiveStopIndex int                `json:"activeStopIndex"`
	IsHolding       bool               `json:"isHolding"`
	TargetMissing   bool               `json:"targetMissing"`
	ResolvedStops   []scene.CameraStop `json:"resolvedStops,omitempty"`
}

// OpticalFrameUpdate holds the animated optical state across all 7 Stage 18-M1 optical shaders at time T.
type OpticalFrameUpdate = scene.OpticalFrameState

// FrameFrameUpdate holds the frame configuration and markup at time T.
type FrameFrameUpdate struct {
	Enabled bool    `json:"enabled"`
	Style   string  `json:"style"`
	Depth   float64 `json:"depth"`
	Defs    string  `json:"defs,omitempty"`
	Overlay string  `json:"overlay,omitempty"`
}

// NodeFrameUpdate holds animated transform/opacity for diagram nodes.
type NodeFrameUpdate struct {
	ID         string  `json:"id"`
	Opacity    float64 `json:"opacity"`
	TranslateY float64 `json:"translateY"`
}

// FrameResult is the batched presentation update returned to JavaScript for time T.
type FrameResult struct {
	Time           float64             `json:"time"`
	NormalizedTime float64             `json:"normalizedTime"`
	Revision       int64               `json:"revision"`
	Flows          []FlowFrameUpdate   `json:"flows"`
	Glows          []GlowFrameUpdate   `json:"glows"`
	Ripples        []RippleFrameUpdate `json:"ripples"`
	Camera         CameraFrameUpdate   `json:"camera"`
	Optical        OpticalFrameUpdate  `json:"optical"`
	Frame          FrameFrameUpdate    `json:"frame"`
	Nodes          []NodeFrameUpdate   `json:"nodes"`
}

// EvaluateSceneAtTime calculates deterministic visual state for all animated scene objects at timeSec.
func EvaluateSceneAtTime(s *scene.Scene, timeSec float64) FrameResult {
	if s == nil {
		return FrameResult{Time: timeSec}
	}

	snap := s.GetSnapshot()
	width := snap.Canvas.Width
	if width <= 0 {
		width = 1280
	}
	height := snap.Canvas.Height
	if height <= 0 {
		height = 720
	}

	dur := snap.Canvas.Duration
	if dur <= 0 {
		dur = 7.0
	}
	normTime, _, _ := EvaluateTimelineProgress(timeSec, dur, snap.Canvas.PlaybackMode)

	res := FrameResult{
		Time:           timeSec,
		NormalizedTime: normTime,
		Revision:       snap.Revision,
		Flows:          make([]FlowFrameUpdate, 0, len(snap.Flows)),
		Glows:          make([]GlowFrameUpdate, 0, len(snap.Glows)),
		Ripples:        make([]RippleFrameUpdate, 0, len(snap.Ripples)),
		Nodes:          make([]NodeFrameUpdate, 0, len(snap.Nodes)),
	}

	// 1. Evaluate Flow Connectors & Payloads
	for _, f := range snap.Flows {
		speed := f.Speed
		if speed <= 0 {
			speed = 2.0
		}

		flowMode := "loop"
		if strings.EqualFold(f.PlaybackMode, "once") {
			flowMode = "once"
		} else if strings.EqualFold(f.PlaybackMode, "pingpong") {
			flowMode = "pingpong"
		}
		evalTime := timeSec
		if !f.IsPlaying() {
			evalTime = 0
		}
		prog, active := EvaluateCycle(evalTime, f.Delay, speed, f.EndDelay, flowMode)
		visible := (evalTime >= f.Delay) || !f.IsPlaying()

		baseOp := f.Opacity
		if baseOp <= 0 {
			baseOp = 0.85
		}

		var op float64
		if !s.GetEffectiveVisibility(scene.SelectionFlow, f.ID) {
			visible = false
			op = 0
		} else if !f.IsPlaying() {
			op = baseOp
			prog = 0
		} else if !visible || (!active && f.HideOnDelay) {
			op = 0
		} else if !active {
			op = baseOp
		} else {
			// Fade in during first 8%, fade out during last 8%
			if prog < 0.08 {
				op = baseOp * (prog / 0.08)
			} else if prog > 0.92 {
				op = baseOp * ((1.0 - prog) / 0.08)
			} else {
				op = baseOp
			}
		}

		// Calculate exact point and tangent rotation
		pt, angle := geometry.SampleFlowPathAtProgress(f.Nodes, f.Curvature, width, height, f.RouteMode, prog)

		// Marching dashoffset: moving forward along line (stationary at 32.0 when play=false)
		dashOffset := 32.0
		if f.IsPlaying() {
			dashOffset = 32.0 - math.Mod(timeSec*32.0, 32.0)
		}

		res.Flows = append(res.Flows, FlowFrameUpdate{
			ID:         string(f.ID),
			Visible:    visible,
			Progress:   math.Round(prog*10000) / 10000,
			X:          pt.X,
			Y:          pt.Y,
			Rotation:   angle,
			Opacity:    math.Round(op*1000) / 1000,
			DashOffset: math.Round(dashOffset*100) / 100,
		})
	}

	// 2. Evaluate Pulsating Glows & Radar Pings
	for _, g := range snap.Glows {
		gDur := g.Duration
		if gDur <= 0 {
			gDur = 1.5
		}
		gProg, active := EvaluateCycle(timeSec, g.Delay, gDur, g.EndDelay, g.Playback)
		baseOp := g.Opacity
		if baseOp <= 0 {
			baseOp = 0.8
		}

		var coreOp float64
		if !s.GetEffectiveVisibility(scene.SelectionGlow, g.ID) {
			coreOp = 0
		} else if !g.IsPlaying() || g.Playback == "static" {
			coreOp = baseOp
		} else if timeSec < g.Delay {
			coreOp = 0
		} else if g.Playback == "pingpong" {
			if active {
				coreOp = baseOp * math.Sin(gProg*math.Pi)
			} else {
				coreOp = 0
			}
		} else if g.Playback == "once" {
			if active {
				coreOp = baseOp * gProg
			} else {
				coreOp = baseOp
			}
		} else { // "linear" or default loop
			if active {
				coreOp = baseOp * gProg
			} else if g.HideOnDelay {
				coreOp = 0
			} else {
				coreOp = baseOp
			}
		}

		var rings []RadarRingUpdate
		if g.IsRadar {
			numRings := g.RadarRings
			if numRings <= 0 {
				numRings = 3
			}
			stagger := g.RadarStagger
			if stagger <= 0 {
				stagger = 0.25
			}
			rings = make([]RadarRingUpdate, 0, numRings)
			for k := 0; k < numRings; k++ {
				if !g.IsPlaying() {
					rings = append(rings, RadarRingUpdate{Radius: 4.0, Opacity: 0.0})
					continue
				}
				rProg, rActive := EvaluateCycle(timeSec, g.Delay+float64(k)*stagger, gDur, g.EndDelay, "loop")
				if rActive {
					r := 4.0 + (g.Size-4.0)*rProg
					rOp := baseOp * (1.0 - rProg)
					rings = append(rings, RadarRingUpdate{
						Radius:  math.Round(r*100) / 100,
						Opacity: math.Round(rOp*1000) / 1000,
					})
				} else {
					rings = append(rings, RadarRingUpdate{
						Radius:  4.0,
						Opacity: 0.0,
					})
				}
			}
		}

		glowVis := (!g.IsPlaying() || active || timeSec >= g.Delay) && s.GetEffectiveVisibility(scene.SelectionGlow, g.ID)
		res.Glows = append(res.Glows, GlowFrameUpdate{
			ID:          string(g.ID),
			Visible:     glowVis,
			CoreOpacity: math.Round(coreOp*1000) / 1000,
			RadarRings:  rings,
		})
	}

	// 3. Evaluate Ripples
	for _, r := range snap.Ripples {
		rDur := r.Duration
		if rDur <= 0 {
			rDur = 2.0
		}
		numRings := r.WaveCount
		if numRings <= 0 {
			numRings = r.Rings
		}
		if numRings <= 0 {
			numRings = 1
		}
		baseOp := r.Opacity
		if baseOp <= 0 {
			baseOp = 0.85
		}

		waves := make([]RippleWaveUpdate, 0, numRings)
		var firstRadius, firstOpacity float64
		anyVisible := false

		for k := 0; k < numRings; k++ {
			if !r.IsPlaying() {
				wu := RippleWaveUpdate{Radius: r.InnerR, Opacity: baseOp}
				if k > 0 {
					wu.Opacity = 0.0
				} else {
					anyVisible = true
					firstRadius = r.InnerR
					firstOpacity = baseOp
				}
				waves = append(waves, wu)
				continue
			}
			stagger := (rDur / float64(numRings)) * float64(k)
			rProg, active := EvaluateCycle(timeSec, r.Delay+stagger, rDur, r.EndDelay, "loop")
			if active {
				anyVisible = true
				eased := SolveCubicBezier(0.1, 0.8, 0.3, 1.0, rProg)
				waveR := r.InnerR + (r.OuterR-r.InnerR)*eased
				waveOp := baseOp * (1.0 - eased)
				wu := RippleWaveUpdate{
					Radius:  math.Round(waveR*100) / 100,
					Opacity: math.Round(waveOp*1000) / 1000,
				}
				waves = append(waves, wu)
				if k == 0 {
					firstRadius = wu.Radius
					firstOpacity = wu.Opacity
				}
			} else {
				wu := RippleWaveUpdate{
					Radius:  r.InnerR,
					Opacity: 0.0,
				}
				waves = append(waves, wu)
				if k == 0 {
					firstRadius = r.InnerR
					firstOpacity = 0.0
				}
			}
		}

		rippleVis := anyVisible && s.GetEffectiveVisibility(scene.SelectionRipple, r.ID)
		if !s.GetEffectiveVisibility(scene.SelectionRipple, r.ID) {
			firstOpacity = 0
		}
		res.Ripples = append(res.Ripples, RippleFrameUpdate{
			ID:      string(r.ID),
			Visible: rippleVis,
			Radius:  firstRadius,
			Opacity: firstOpacity,
			Waves:   waves,
		})
	}

	// 4. Evaluate Camera Rig
	cam := snap.Camera
	if cam.Duration <= 0 {
		cam.Duration = dur
	}
	if cam.Loop == "" {
		cam.Loop = "once"
	}
	cLoop := cam.Loop
	easeCam := func(p float64) float64 {
		if cLoop == "pingpong" {
			return SolveCubicBezier(0.42, 0, 0.58, 1, p)
		}
		return SolveCubicBezier(0.37, 0, 0.63, 1, p)
	}
	camState := scene.EvaluateCameraStateAtTime(cam, s, timeSec, width, height, easeCam)
	res.Camera = CameraFrameUpdate{
		Motion:          camState.Motion,
		Mode:            camState.Mode,
		Progress:        camState.Progress,
		RawProgress:     camState.RawProgress,
		FocalX:          camState.FocalX,
		FocalY:          camState.FocalY,
		Scale:           math.Round(camState.Scale*1000) / 1000,
		Roll:            camState.Roll,
		TranslateX:      math.Round(camState.TranslateX*100) / 100,
		TranslateY:      math.Round(camState.TranslateY*100) / 100,
		RotateX:         camState.RotateX,
		RotateY:         camState.RotateY,
		Transform:       camState.Transform,
		Stage3D:         camState.Stage3D,
		VelocityX:       camState.VelocityX,
		VelocityY:       camState.VelocityY,
		SpeedPxPerSec:   camState.SpeedPxPerSec,
		MotionAngleDeg:  camState.MotionAngleDeg,
		ActiveStopIndex: camState.ActiveStopIndex,
		IsHolding:       camState.IsHolding,
		TargetMissing:   camState.TargetMissing,
		ResolvedStops:   camState.ResolvedStops,
	}

	// 5. Evaluate Optics (with Stage 18-M2 Camera Rig coordination when enabled)
	opt := snap.Optical
	easeOpt := func(p float64) float64 {
		return SolveCubicBezier(0.42, 0, 0.58, 1, p)
	}
	res.Optical = scene.EvaluateCoordinatedOpticalStateAtTime(opt, cam, camState, s, timeSec, width, height, easeOpt)

	// 6. Evaluate Frame
	frm := snap.Frame
	if !frm.Enabled && snap.Overlays.Enabled {
		frm = snap.Overlays
	}
	fDefs, fOverlay := scene.BuildFrameMarkup(frm, width, height)
	res.Frame = FrameFrameUpdate{
		Enabled: frm.Enabled,
		Style:   frm.Style,
		Depth:   frm.Depth,
		Defs:    fDefs,
		Overlay: fOverlay,
	}

	// 7. Evaluate Nodes
	for _, n := range snap.Nodes {
		baseOp := n.Opacity
		if baseOp <= 0 {
			baseOp = 1.0
		}
		op := baseOp
		var dy float64
		anim := n.Animation
		if anim == "" {
			anim = n.Anim
		}
		if !s.GetEffectiveVisibility(scene.SelectionNode, n.ID) {
			op = 0
		} else if n.IsPlaying() && anim != "" && anim != "none" {
			localT := timeSec - n.AnimDelay
			switch anim {
			case "pulse", "pulse-border":
				period := n.AnimDur
				if period <= 0 {
					period = 2.6
				}
				if localT >= 0 {
					op = baseOp * (0.65 + 0.35*(math.Sin(localT*2.0*math.Pi/period)+1.0)/2.0)
				}
			case "float":
				period := n.AnimDur
				if period <= 0 {
					period = 3.2
				}
				if localT >= 0 {
					dy = -6.0 * (math.Sin(localT*2.0*math.Pi/period) + 1.0) / 2.0
				}
			case "fade":
				period := n.AnimDur
				if period <= 0 {
					period = 3.0
				}
				if localT >= 0 {
					op = baseOp * (0.3 + 0.7*(math.Sin(localT*2.0*math.Pi/period)+1.0)/2.0)
				}
			case "fade-in":
				if n.AnimDur > 0 {
					if localT < 0 {
						op = 0
					} else if localT < n.AnimDur {
						op = baseOp * (localT / n.AnimDur)
					}
				} else {
					op = baseOp * (0.3 + 0.7*(math.Sin(timeSec*2.0*math.Pi/3.0)+1.0)/2.0)
				}
			case "slide-up":
				durN := n.AnimDur
				if durN <= 0 {
					durN = 0.8
				}
				if localT < 0 {
					op = 0
					dy = 16.0
				} else if localT < durN {
					p := localT / durN
					op = baseOp * p
					dy = 16.0 * (1.0 - p)
				}
			case "scale-in":
				durN := n.AnimDur
				if durN <= 0 {
					durN = 0.8
				}
				if localT < 0 {
					op = 0
				} else if localT < durN {
					op = baseOp * (localT / durN)
				}
			}
		}
		res.Nodes = append(res.Nodes, NodeFrameUpdate{
			ID:         string(n.ID),
			Opacity:    math.Round(op*1000) / 1000,
			TranslateY: math.Round(dy*100) / 100,
		})
	}

	return res
}
