package applets

import (
	"fmt"
	"math"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

const serverRackStatusAppletID = "server-rack-status"

type rackStatusPalette struct {
	Bg      string
	Border  string
	Accent  string
	OK      string
	Warn    string
	Crit    string
	Offline string
	Text    string
}

var rackStatusThemes = map[string]rackStatusPalette{
	"dark-blue-gold": {
		Bg:      "#0d1b2a",
		Border:  "#d4af37",
		Accent:  "#f5c542",
		OK:      "#22c55e",
		Warn:    "#f59e0b",
		Crit:    "#ef4444",
		Offline: "#64748b",
		Text:    "#f8fafc",
	},
	"slate-cyan": {
		Bg:      "#0f172a",
		Border:  "#38bdf8",
		Accent:  "#38bdf8",
		OK:      "#22c55e",
		Warn:    "#f59e0b",
		Crit:    "#ef4444",
		Offline: "#64748b",
		Text:    "#f8fafc",
	},
	"emerald-ops": {
		Bg:      "#052e16",
		Border:  "#10b981",
		Accent:  "#34d399",
		OK:      "#34d399",
		Warn:    "#fbbf24",
		Crit:    "#f87171",
		Offline: "#6b7280",
		Text:    "#ecfdf5",
	},
	"crimson-alert": {
		Bg:      "#1f0910",
		Border:  "#f43f5e",
		Accent:  "#fb7185",
		OK:      "#2dd4bf",
		Warn:    "#fbbf24",
		Crit:    "#ef4444",
		Offline: "#71717a",
		Text:    "#fff1f2",
	},
	"custom": {
		Bg:      "#0d1b2a",
		Border:  "#d4af37",
		Accent:  "#f5c542",
		OK:      "#22c55e",
		Warn:    "#f59e0b",
		Crit:    "#ef4444",
		Offline: "#64748b",
		Text:    "#f8fafc",
	},
}

// ServerRackStatusApplet constructs and updates an editable multi-slot server rack overview card
// with configurable slot count (2..8), per-slot ok/warn/crit/offline blade state indicators,
// animated rack health tracer, DT-safe SVG support, and future DT metric bindings.
type ServerRackStatusApplet struct{}

// NewServerRackStatusApplet returns the built-in Server Rack Status compiled Go applet.
func NewServerRackStatusApplet() *ServerRackStatusApplet {
	return &ServerRackStatusApplet{}
}

func (a *ServerRackStatusApplet) Manifest() AppletManifest {
	return AppletManifest{
		ID:                       serverRackStatusAppletID,
		Name:                     "Server Rack Status Applet",
		Version:                  "1.0.0",
		SchemaVersion:            SchemaVersion,
		Category:                 "infrastructure",
		Description:              "Generates or updates a compact server rack elevation widget with configurable blade slots (2..8), per-slot ok/warn/crit/offline status colours, summary alert badge, animated chassis perimeter tracer, and Digital Twin metric binding metadata.",
		CompatibleEngineVersions: CompatibleEngineVersions,
		Author:                   "SVG Animator Studio",
		Capabilities: LifecycleCapabilities{
			SupportsCreate:       true,
			SupportsUpdate:       true,
			SupportsAnimation:    true,
			SupportsDTSafe:       true,
			SupportsWidgetExport: true,
			SupportsWorkflow:     true,
		},
		Parameters: []ParameterSpec{
			{
				Name: "rackId", Label: "Rack Identifier", Type: ParamString,
				Required: false, Default: "RACK-A01",
				Description: "Rack name or bay identifier displayed in the rack header (1..64 chars).",
			},
			{
				Name: "slotCount", Label: "Blade Slots", Type: ParamInteger,
				Required: false, Default: 4, Min: f64Ptr(2), Max: f64Ptr(8), Step: f64Ptr(1), Unit: "slots",
				Description: "Number of device slots displayed inside the rack chassis (2..8).",
			},
			{
				Name: "slotStates", Label: "Slot States", Type: ParamString,
				Required: false, Default: "ok,ok,warn,ok",
				Description: "Comma-separated slot states using ok, warn, crit, or offline (e.g. ok,warn,crit,ok). Missing trailing slots default to ok.",
			},
			{
				Name: "overallLoadPercent", Label: "Rack Power / Thermal Load (%)", Type: ParamNumber,
				Required: false, Default: 54.0, Min: f64Ptr(0), Max: f64Ptr(100), Step: f64Ptr(1), Unit: "%",
				Description: "Aggregate rack load percentage exposed for telemetry summaries (0..100).",
			},
			{
				Name: "width", Label: "Rack Width (px)", Type: ParamNumber,
				Required: false, Default: 260.0, Min: f64Ptr(160), Max: f64Ptr(1200), Step: f64Ptr(10), Unit: "px",
				Description: "Component width in pixels (160..1200).",
			},
			{
				Name: "height", Label: "Rack Height (px)", Type: ParamNumber,
				Required: false, Default: 340.0, Min: f64Ptr(180), Max: f64Ptr(1200), Step: f64Ptr(10), Unit: "px",
				Description: "Component height in pixels (180..1200).",
			},
			{
				Name: "x", Label: "Center X (%)", Type: ParamNumber,
				Required: false, Default: 50.0, Min: f64Ptr(0), Max: f64Ptr(100), Step: f64Ptr(1), Unit: "%",
				Description: "Horizontal centre on canvas in percentage (0..100).",
			},
			{
				Name: "y", Label: "Center Y (%)", Type: ParamNumber,
				Required: false, Default: 50.0, Min: f64Ptr(0), Max: f64Ptr(100), Step: f64Ptr(1), Unit: "%",
				Description: "Vertical centre on canvas in percentage (0..100).",
			},
			{
				Name: "theme", Label: "Theme Preset", Type: ParamEnum,
				Required: false, Default: "dark-blue-gold",
				Enum:        []string{"dark-blue-gold", "slate-cyan", "emerald-ops", "crimson-alert", "custom"},
				Description: "Built-in colour palette preset.",
			},
			{
				Name: "bgColor", Label: "Chassis Background", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for rack chassis fill.",
			},
			{
				Name: "borderColor", Label: "Chassis Border", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for rack chassis border.",
			},
			{
				Name: "accentColor", Label: "Accent Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for header accent styling.",
			},
			{
				Name: "okColor", Label: "Healthy Slot Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for ok slots.",
			},
			{
				Name: "warnColor", Label: "Warning Slot Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for warn slots.",
			},
			{
				Name: "critColor", Label: "Critical Slot Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for crit slots.",
			},
			{
				Name: "offlineColor", Label: "Offline Slot Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for offline slots.",
			},
			{
				Name: "textColor", Label: "Text Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for rack label text colour.",
			},
			{
				Name: "animated", Label: "Animate Health Tracer", Type: ParamBoolean,
				Required: false, Default: true,
				Description: "Enable or pause the animated status perimeter tracer around the rack.",
			},
			{
				Name: "metricTopic", Label: "Future DT Metric Topic", Type: ParamString,
				Required: false, Default: "",
				Description: "Optional telemetry topic descriptor for future Digital Twin binding.",
			},
			{
				Name: "metricSource", Label: "Future Metric Source", Type: ParamString,
				Required: false, Default: "digital-twin-metric",
				Description: "Optional telemetry provider identifier for binding metadata.",
			},
		},
		Outputs: []OutputSpec{
			{Name: "statusLevel", Type: "string", Description: "Worst-severity rack health: normal, warning, critical, or offline."},
			{Name: "statusLabel", Type: "string", Description: "Upper-case rack badge label: NOMINAL, WARNING, CRITICAL, or OFFLINE."},
			{Name: "activeColor", Type: "color", Description: "Hex colour resolved for the overall rack health state."},
			{Name: "rackId", Type: "string", Description: "Normalized rack identifier."},
			{Name: "slotCount", Type: "integer", Description: "Active rack blade slot count (2..8)."},
			{Name: "slotStates", Type: "string", Description: "Normalized comma-separated slot states."},
			{Name: "okSlots", Type: "integer", Description: "Number of ok slots."},
			{Name: "warnSlots", Type: "integer", Description: "Number of warning slots."},
			{Name: "critSlots", Type: "integer", Description: "Number of critical slots."},
			{Name: "offlineSlots", Type: "integer", Description: "Number of offline slots."},
			{Name: "dtSafeCompatible", Type: "boolean", Description: "Indicates compatibility with Digital Twin Safe-SVG output."},
			{Name: "metricBinding", Type: "object", Description: "Resolved future DT telemetry binding metadata for overallLoadPercent."},
		},
		MetricBindings: []MetricBindingSpec{
			{
				MetricKey:             "rack.health.load.percent",
				Parameter:             "overallLoadPercent",
				ValueType:             "number",
				Unit:                  "%",
				SuggestedTopicPattern: "dt/{rackId}/rack/load",
				SourceKind:            "optional-telemetry",
				Description:           "Optional Digital Twin telemetry channel feeding aggregate rack load percentage.",
			},
		},
		ExecutionBoundaries: []string{
			"compiled-in-process-go-only",
			"no-filesystem-access",
			"no-network-access",
			"no-subprocess-execution",
			"mutates-scene-via-validated-go-api-only",
		},
	}
}

func parseSlotStatesList(raw string, count int) ([]string, error) {
	tokens := strings.Split(strings.TrimSpace(raw), ",")
	parsed := make([]string, 0, count)
	for _, tok := range tokens {
		clean := strings.ToLower(strings.TrimSpace(tok))
		if clean == "" {
			continue
		}
		switch clean {
		case "ok", "nominal":
			parsed = append(parsed, "ok")
		case "warn", "warning", "degraded":
			parsed = append(parsed, "warn")
		case "crit", "critical", "error":
			parsed = append(parsed, "crit")
		case "offline", "down":
			parsed = append(parsed, "offline")
		default:
			return nil, &AppletError{
				Code:    ErrCodeInvalidParam,
				Field:   "slotStates",
				Message: fmt.Sprintf("invalid slot state %q (expected ok, warn, crit, or offline)", clean),
			}
		}
	}
	if len(parsed) == 0 {
		for i := 0; i < count; i++ {
			parsed = append(parsed, "ok")
		}
	}
	for len(parsed) < count {
		parsed = append(parsed, "ok")
	}
	return parsed[:count], nil
}

func toIntParam(v any, def int) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(math.Round(n))
	default:
		return def
	}
}

func (a *ServerRackStatusApplet) ValidateParams(raw map[string]any) (map[string]any, error) {
	norm, err := NormalizeParams(a.Manifest().Parameters, raw)
	if err != nil {
		return nil, err
	}

	rackID, _ := norm["rackId"].(string)
	rackID = strings.TrimSpace(rackID)
	if rackID == "" {
		return nil, &AppletError{Code: ErrCodeInvalidParam, Field: "rackId", Message: "rackId cannot be empty"}
	}
	if len(rackID) > 64 {
		return nil, &AppletError{Code: ErrCodeOutOfRange, Field: "rackId", Message: "rackId exceeds 64 character limit"}
	}
	norm["rackId"] = rackID

	slotCount := toIntParam(norm["slotCount"], 4)
	slotRaw, _ := norm["slotStates"].(string)
	slots, err := parseSlotStatesList(slotRaw, slotCount)
	if err != nil {
		return nil, err
	}
	norm["slotStates"] = strings.Join(slots, ",")

	for _, f := range []string{"metricTopic", "metricSource"} {
		if s, _ := norm[f].(string); s != "" {
			if strings.ContainsAny(s, "<>\"'`\r\n") {
				return nil, &AppletError{Code: ErrCodeInvalidParam, Field: f, Message: fmt.Sprintf("%s contains disallowed characters", f)}
			}
			if len(s) > 160 {
				return nil, &AppletError{Code: ErrCodeOutOfRange, Field: f, Message: fmt.Sprintf("%s exceeds 160 character limit", f)}
			}
		}
	}
	return norm, nil
}

func resolveRackPalette(p map[string]any) rackStatusPalette {
	themeName, _ := p["theme"].(string)
	pal, ok := rackStatusThemes[themeName]
	if !ok {
		pal = rackStatusThemes["dark-blue-gold"]
	}
	if v, _ := p["bgColor"].(string); v != "" {
		pal.Bg = v
	}
	if v, _ := p["borderColor"].(string); v != "" {
		pal.Border = v
	}
	if v, _ := p["accentColor"].(string); v != "" {
		pal.Accent = v
	}
	if v, _ := p["okColor"].(string); v != "" {
		pal.OK = v
	}
	if v, _ := p["warnColor"].(string); v != "" {
		pal.Warn = v
	}
	if v, _ := p["critColor"].(string); v != "" {
		pal.Crit = v
	}
	if v, _ := p["offlineColor"].(string); v != "" {
		pal.Offline = v
	}
	if v, _ := p["textColor"].(string); v != "" {
		pal.Text = v
	}
	return pal
}

func slotColor(st string, pal rackStatusPalette) string {
	switch st {
	case "crit":
		return pal.Crit
	case "warn":
		return pal.Warn
	case "offline":
		return pal.Offline
	default:
		return pal.OK
	}
}

func evaluateRackStatus(slots []string, pal rackStatusPalette) (level, label, color string, tracerSpeed float64, okC, warnC, critC, offC int) {
	for _, st := range slots {
		switch st {
		case "crit":
			critC++
		case "warn":
			warnC++
		case "offline":
			offC++
		default:
			okC++
		}
	}
	switch {
	case critC > 0:
		return "critical", "CRITICAL", pal.Crit, 1.1, okC, warnC, critC, offC
	case warnC > 0:
		return "warning", "WARNING", pal.Warn, 2.0, okC, warnC, critC, offC
	case offC == len(slots) && len(slots) > 0:
		return "offline", "OFFLINE", pal.Offline, 3.6, okC, warnC, critC, offC
	default:
		return "normal", "NOMINAL", pal.OK, 3.2, okC, warnC, critC, offC
	}
}

func resolveRackInstanceName(req InvokeRequest) string {
	instanceName := strings.TrimSpace(req.InstanceName)
	if instanceName != "" {
		return instanceName
	}
	rid, _ := req.Params["rackId"].(string)
	if strings.TrimSpace(rid) == "" {
		rid = "rack-a01"
	}
	return "rack-" + slugifyInstance(rid)
}

// PrepareParamsForScene preserves omitted parameters when updating an existing server-rack-status group.
func (a *ServerRackStatusApplet) PrepareParamsForScene(sc *scene.Scene, req InvokeRequest) map[string]any {
	mode := InvokeMode(strings.ToLower(strings.TrimSpace(string(req.Mode))))
	if sc == nil || (mode != ModeUpdate && mode != ModeUpsert && mode != "") {
		return req.Params
	}
	instanceName := resolveRackInstanceName(req)
	existingGrp, found := findAppletGroup(sc, serverRackStatusAppletID, instanceName)
	if !found || existingGrp.Metadata == nil {
		return req.Params
	}
	storedRaw, ok := existingGrp.Metadata["appletParams"].(map[string]any)
	if !ok {
		return req.Params
	}
	merged := make(map[string]any, len(storedRaw)+len(req.Params))
	for k, v := range storedRaw {
		merged[k] = v
	}
	for k, v := range req.Params {
		merged[k] = v
	}
	syncLiveAppletPosition(sc, existingGrp, "chassis", req.Params, merged)
	return merged
}

func (a *ServerRackStatusApplet) Apply(sc *scene.Scene, req InvokeRequest) (*InvokeResult, error) {
	p := req.Params
	rackID := p["rackId"].(string)
	slotCount := toIntParam(p["slotCount"], 4)
	slotStatesStr, _ := p["slotStates"].(string)
	slotsList, err := parseSlotStatesList(slotStatesStr, slotCount)
	if err != nil {
		return nil, err
	}
	loadPct := p["overallLoadPercent"].(float64)
	w := p["width"].(float64)
	h := p["height"].(float64)
	xPct := p["x"].(float64)
	yPct := p["y"].(float64)
	themeName := p["theme"].(string)
	animated := p["animated"].(bool)
	pal := resolveRackPalette(p)

	statusLevel, statusLabel, activeColor, tracerSpeed, okC, warnC, critC, offC := evaluateRackStatus(slotsList, pal)

	instanceName := strings.TrimSpace(req.InstanceName)
	if instanceName == "" {
		instanceName = "rack-" + slugifyInstance(rackID)
	}

	existingGrp, found := findAppletGroup(sc, serverRackStatusAppletID, instanceName)
	if req.Mode == ModeCreate && found {
		return nil, &AppletError{
			Code:    ErrCodeConflict,
			Field:   "instanceName",
			Message: fmt.Sprintf("applet instance %q already exists (group %s)", instanceName, existingGrp.ID),
		}
	}
	if req.Mode == ModeUpdate && !found {
		return nil, &AppletError{
			Code:    ErrCodeTargetNotFound,
			Field:   "instanceName",
			Message: fmt.Sprintf("applet instance %q not found for update", instanceName),
		}
	}

	if req.ResizeCanvas {
		cv := sc.Canvas()
		cv.Width = math.Max(scene.MinCanvasDimension, w)
		cv.Height = math.Max(scene.MinCanvasDimension, h)
		if strings.TrimSpace(cv.BgColor) == "" {
			cv.BgColor = pal.Bg
		}
		if cv.Duration <= 0 {
			cv.Duration = 6.0
		}
		if strings.TrimSpace(cv.PlaybackMode) == "" {
			cv.PlaybackMode = "loop"
		}
		sc.SetCanvas(cv)
	}

	cv := sc.Canvas()
	cw, ch := cv.Width, cv.Height
	if cw <= 0 {
		cw = 1280
	}
	if ch <= 0 {
		ch = 720
	}
	cx := (xPct / 100.0) * cw
	cy := (yPct / 100.0) * ch

	titleFontSize := clampF(math.Round(h*0.062), 11, 20)
	badgeFontSize := clampF(math.Round(h*0.042), 9, 14)
	headerY := cy - h*0.40
	badgeY := cy + h*0.41
	badgeW := math.Round(clampF(w*0.58, 90, 160))
	badgeH := math.Round(clampF(h*0.095, 22, 32))

	bodyTop := cy - h*0.29
	bodyBottom := cy + h*0.30
	bodySpan := bodyBottom - bodyTop
	slotStepPx := bodySpan / float64(slotCount)
	slotH := clampF(math.Round(slotStepPx*0.76), 16, 48)
	slotW := math.Round(w * 0.80)

	metricTopic, _ := p["metricTopic"].(string)
	metricSource, _ := p["metricSource"].(string)
	if metricTopic == "" {
		metricTopic = fmt.Sprintf("dt/%s/rack/load", slugifyInstance(rackID))
	}
	rtBinding := RuntimeMetricBinding{
		MetricKey: "rack.health.load.percent",
		Parameter: "overallLoadPercent",
		Topic:     metricTopic,
		Source:    metricSource,
		Unit:      "%",
		Mode:      "optional-telemetry-binding",
	}
	if req.MetricBinding != nil {
		if t := strings.TrimSpace(req.MetricBinding.Topic); t != "" {
			if strings.ContainsAny(t, "<>\"'`\r\n\x00") || len(t) > 160 {
				return nil, &AppletError{Code: ErrCodeInvalidParam, Field: "metricBinding.topic", Message: "metricBinding.topic exceeds 160 chars or contains disallowed characters"}
			}
			rtBinding.Topic = t
		}
		if s := strings.TrimSpace(req.MetricBinding.Source); s != "" {
			if strings.ContainsAny(s, "<>\"'`\r\n\x00") || len(s) > 160 {
				return nil, &AppletError{Code: ErrCodeInvalidParam, Field: "metricBinding.source", Message: "metricBinding.source exceeds 160 chars or contains disallowed characters"}
			}
			rtBinding.Source = s
		}
	}

	chassisStroke := pal.Border
	if statusLevel != "normal" {
		chassisStroke = activeColor
	}

	var (
		chassisID, titleID, badgeID, tracerID scene.StringID
		grpID                                 scene.StringID
		slotIDs                               = make([]scene.StringID, slotCount)
		opName                                = "created"
		warnings                              []string
	)

	makeSlotLabel := func(idx int, st string) string {
		tag := strings.ToUpper(st)
		return fmt.Sprintf("U%d · %s", idx+1, tag)
	}

	if found {
		opName = "updated"
		grpID = existingGrp.ID
		chassisID = existingGrp.Slots["chassis"].ID
		titleID = existingGrp.Slots["title"].ID
		badgeID = existingGrp.Slots["statusBadge"].ID
		tracerID = existingGrp.Slots["tracer"].ID

		if lockErr := checkAppletGroupUnlocked(sc, existingGrp); lockErr != nil {
			return nil, lockErr
		}

		var newlyAdded []scene.GroupMember
		if n := sc.GetNode(chassisID); n != nil {
			u := *n
			u.Shape = "rounded"
			u.X = xPct
			u.Y = yPct
			u.Width = w
			u.Height = h
			u.Fill = pal.Bg
			u.FillColor = pal.Bg
			u.Stroke = chassisStroke
			u.StrokeColor = chassisStroke
			u.StrokeWidth = 2
			u.Opacity = 1.0
			sc.UpdateNode(u)
		} else {
			chassis := sc.CreateNode(scene.Node{
				Name:        instanceName + "-chassis",
				Shape:       "rounded",
				Label:       " ",
				Text:        " ",
				X:           xPct,
				Y:           yPct,
				Width:       w,
				Height:      h,
				Fill:        pal.Bg,
				FillColor:   pal.Bg,
				Stroke:      chassisStroke,
				StrokeColor: chassisStroke,
				StrokeWidth: 2,
				Opacity:     1.0,
			}, nil, false)
			chassisID = chassis.ID
			newlyAdded = append(newlyAdded, scene.GroupMember{Type: scene.SelectionNode, ID: chassisID})
			warnings = append(warnings, fmt.Sprintf("recreated missing chassis node as %q", chassisID))
		}

		if _, ok := sc.GetLiteEffect(titleID); ok {
			if _, err := sc.UpdateLiteEffect(titleID, map[string]any{
				"x":         cx,
				"y":         headerY,
				"width":     math.Round(w * 0.86),
				"height":    math.Round(titleFontSize * 1.55),
				"color":     pal.Text,
				"fontSize":  titleFontSize,
				"labelText": fmt.Sprintf("%s (%.0f%%)", rackID, loadPct),
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating rack title %s: %v", titleID, err)}
			}
		} else {
			zeroOp := 0.0
			title := sc.CreateLiteEffect(scene.LiteEffect{
				Name:       instanceName + "-title",
				Kind:       "text-lite",
				Variant:    "none",
				X:          cx,
				Y:          headerY,
				Width:      math.Round(w * 0.86),
				Height:     math.Round(titleFontSize * 1.55),
				Color:      pal.Text,
				BgOpacity:  &zeroOp,
				Opacity:    1.0,
				FontSize:   titleFontSize,
				FontWeight: "700",
				LabelText:  fmt.Sprintf("%s (%.0f%%)", rackID, loadPct),
			})
			titleID = title.ID
			newlyAdded = append(newlyAdded, scene.GroupMember{Type: scene.SelectionLite, ID: titleID})
			warnings = append(warnings, fmt.Sprintf("recreated missing rack title slot as %q", titleID))
		}

		// Update or create blades 1..slotCount, and remove obsolete blades > slotCount cleanly.
		for i := 0; i < slotCount; i++ {
			key := fmt.Sprintf("slot-%d", i+1)
			syPx := bodyTop + (float64(i)+0.5)*slotStepPx
			syPct := (syPx / ch) * 100.0
			scol := slotColor(slotsList[i], pal)
			lbl := makeSlotLabel(i, slotsList[i])

			if existingSlot, ok := existingGrp.Slots[key]; ok && existingSlot.ID != "" {
				if n := sc.GetNode(existingSlot.ID); n != nil {
					u := *n
					u.Shape = "rounded"
					u.X = xPct
					u.Y = syPct
					u.Width = slotW
					u.Height = slotH
					u.Label = lbl
					u.Text = lbl
					u.Fill = pal.Bg
					u.FillColor = pal.Bg
					u.Stroke = scol
					u.StrokeColor = scol
					u.TextColor = pal.Text
					u.StrokeWidth = 2
					sc.UpdateNode(u)
					slotIDs[i] = u.ID
					continue
				}
			}
			sn := sc.CreateNode(scene.Node{
				Name:        fmt.Sprintf("%s-%s", instanceName, key),
				Shape:       "rounded",
				Label:       lbl,
				Text:        lbl,
				X:           xPct,
				Y:           syPct,
				Width:       slotW,
				Height:      slotH,
				Fill:        pal.Bg,
				FillColor:   pal.Bg,
				Stroke:      scol,
				StrokeColor: scol,
				TextColor:   pal.Text,
				StrokeWidth: 2,
				Opacity:     1.0,
			}, nil, false)
			slotIDs[i] = sn.ID
			newlyAdded = append(newlyAdded, scene.GroupMember{Type: scene.SelectionNode, ID: sn.ID})
		}
		if len(newlyAdded) > 0 {
			if _, err := sc.AddGroupMembers(grpID, newlyAdded); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("adding rack slot members: %v", err)}
			}
		}
		for slotKey, slotMember := range existingGrp.Slots {
			if !strings.HasPrefix(slotKey, "slot-") {
				continue
			}
			var idx int
			if _, scanErr := fmt.Sscanf(slotKey, "slot-%d", &idx); scanErr == nil && idx > slotCount {
				sc.RemoveNode(slotMember.ID)
			}
		}

		if _, ok := sc.GetLiteEffect(badgeID); ok {
			if _, err := sc.UpdateLiteEffect(badgeID, map[string]any{
				"x":           cx,
				"y":           badgeY,
				"width":       badgeW,
				"height":      badgeH,
				"color":       activeColor,
				"bgColor":     activeColor,
				"bgOpacity":   0.20,
				"borderColor": activeColor,
				"strokeWidth": 1.5,
				"fontSize":    badgeFontSize,
				"labelText":   statusLabel,
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating status badge %s: %v", badgeID, err)}
			}
		} else {
			badgeBgOp := 0.20
			badge := sc.CreateLiteEffect(scene.LiteEffect{
				Name:        instanceName + "-badge",
				Kind:        "text-lite",
				Variant:     "pill",
				X:           cx,
				Y:           badgeY,
				Width:       badgeW,
				Height:      badgeH,
				Color:       activeColor,
				BgColor:     activeColor,
				BgOpacity:   &badgeBgOp,
				BorderColor: activeColor,
				StrokeWidth: 1.5,
				Opacity:     1.0,
				FontSize:    badgeFontSize,
				FontWeight:  "700",
				LabelText:   statusLabel,
			})
			badgeID = badge.ID
			if _, err := sc.AddGroupMembers(grpID, []scene.GroupMember{{Type: scene.SelectionLite, ID: badgeID}}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("reattaching recreated rack badge: %v", err)}
			}
			warnings = append(warnings, fmt.Sprintf("recreated missing rack statusBadge slot as %q", badgeID))
		}

		tracerOp := 0.90
		if !animated {
			tracerOp = 0.35
		}
		if _, ok := sc.GetLiteEffect(tracerID); ok {
			if _, err := sc.UpdateLiteEffect(tracerID, map[string]any{
				"x":       cx,
				"y":       cy,
				"width":   math.Max(20, w-6),
				"height":  math.Max(20, h-6),
				"color":   activeColor,
				"opacity": tracerOp,
				"speed":   tracerSpeed,
				"play":    animated,
				"visible": true,
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating tracer %s: %v", tracerID, err)}
			}
		} else {
			showGuide, animPlay, animVis := false, animated, true
			tracer := sc.CreateLiteEffect(scene.LiteEffect{
				Name:         instanceName + "-tracer",
				Kind:         "perimeter-tracer",
				Variant:      "rounded",
				X:            cx,
				Y:            cy,
				Width:        math.Max(20, w-6),
				Height:       math.Max(20, h-6),
				CornerRadius: 12,
				Color:        activeColor,
				StrokeWidth:  2.2,
				Opacity:      tracerOp,
				Speed:        tracerSpeed,
				ShowGuide:    &showGuide,
				Play:         &animPlay,
				Visible:      &animVis,
			})
			tracerID = tracer.ID
			if _, err := sc.AddGroupMembers(grpID, []scene.GroupMember{{Type: scene.SelectionLite, ID: tracerID}}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("reattaching recreated rack tracer: %v", err)}
			}
			warnings = append(warnings, fmt.Sprintf("recreated missing rack tracer slot as %q", tracerID))
		}
	} else {
		chassis := sc.CreateNode(scene.Node{
			Name:        instanceName + "-chassis",
			Shape:       "rounded",
			Label:       " ",
			Text:        " ",
			X:           xPct,
			Y:           yPct,
			Width:       w,
			Height:      h,
			Fill:        pal.Bg,
			FillColor:   pal.Bg,
			Stroke:      chassisStroke,
			StrokeColor: chassisStroke,
			StrokeWidth: 2,
			Opacity:     1.0,
		}, nil, false)
		chassisID = chassis.ID

		zeroOp := 0.0
		title := sc.CreateLiteEffect(scene.LiteEffect{
			Name:       instanceName + "-title",
			Kind:       "text-lite",
			Variant:    "none",
			X:          cx,
			Y:          headerY,
			Width:      math.Round(w * 0.86),
			Height:     math.Round(titleFontSize * 1.55),
			Color:      pal.Text,
			BgOpacity:  &zeroOp,
			Opacity:    1.0,
			FontSize:   titleFontSize,
			FontWeight: "700",
			LabelText:  fmt.Sprintf("%s (%.0f%%)", rackID, loadPct),
		})
		titleID = title.ID

		members := []scene.GroupMember{
			{Type: scene.SelectionNode, ID: chassisID},
			{Type: scene.SelectionLite, ID: titleID},
		}

		for i := 0; i < slotCount; i++ {
			key := fmt.Sprintf("slot-%d", i+1)
			syPx := bodyTop + (float64(i)+0.5)*slotStepPx
			syPct := (syPx / ch) * 100.0
			scol := slotColor(slotsList[i], pal)
			lbl := makeSlotLabel(i, slotsList[i])
			sn := sc.CreateNode(scene.Node{
				Name:        fmt.Sprintf("%s-%s", instanceName, key),
				Shape:       "rounded",
				Label:       lbl,
				Text:        lbl,
				X:           xPct,
				Y:           syPct,
				Width:       slotW,
				Height:      slotH,
				Fill:        pal.Bg,
				FillColor:   pal.Bg,
				Stroke:      scol,
				StrokeColor: scol,
				TextColor:   pal.Text,
				StrokeWidth: 2,
				Opacity:     1.0,
			}, nil, false)
			slotIDs[i] = sn.ID
			members = append(members, scene.GroupMember{Type: scene.SelectionNode, ID: sn.ID})
		}

		badgeBgOp := 0.20
		badge := sc.CreateLiteEffect(scene.LiteEffect{
			Name:        instanceName + "-status",
			Kind:        "text-lite",
			Variant:     "pill",
			X:           cx,
			Y:           badgeY,
			Width:       badgeW,
			Height:      badgeH,
			Color:       activeColor,
			BgColor:     activeColor,
			BgOpacity:   &badgeBgOp,
			BorderColor: activeColor,
			StrokeWidth: 1.5,
			Opacity:     1.0,
			FontSize:    badgeFontSize,
			FontWeight:  "700",
			LabelText:   statusLabel,
		})
		badgeID = badge.ID

		showGuide := false
		animPlay := animated
		animVis := true
		tracerOp := 0.90
		if !animated {
			tracerOp = 0.35
		}
		tracer := sc.CreateLiteEffect(scene.LiteEffect{
			Name:         instanceName + "-tracer",
			Kind:         "perimeter-tracer",
			Variant:      "rounded",
			X:            cx,
			Y:            cy,
			Width:        math.Max(20, w-6),
			Height:       math.Max(20, h-6),
			CornerRadius: 12,
			Color:        activeColor,
			StrokeWidth:  2.2,
			Opacity:      tracerOp,
			Speed:        tracerSpeed,
			ShowGuide:    &showGuide,
			Play:         &animPlay,
			Visible:      &animVis,
		})
		tracerID = tracer.ID

		members = append(members,
			scene.GroupMember{Type: scene.SelectionLite, ID: badgeID},
			scene.GroupMember{Type: scene.SelectionLite, ID: tracerID},
		)

		grp, err := sc.CreateGroup(instanceName, members)
		if err != nil {
			return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("creating applet group: %v", err)}
		}
		grpID = grp.ID
	}

	slots := map[string]scene.GroupMember{
		"chassis":     {Type: scene.SelectionNode, ID: chassisID},
		"title":       {Type: scene.SelectionLite, ID: titleID},
		"statusBadge": {Type: scene.SelectionLite, ID: badgeID},
		"tracer":      {Type: scene.SelectionLite, ID: tracerID},
	}
	objIDs := map[string]string{
		"group":       string(grpID),
		"chassis":     string(chassisID),
		"title":       string(titleID),
		"statusBadge": string(badgeID),
		"tracer":      string(tracerID),
	}
	for i, sid := range slotIDs {
		key := fmt.Sprintf("slot-%d", i+1)
		slots[key] = scene.GroupMember{Type: scene.SelectionNode, ID: sid}
		objIDs[key] = string(sid)
	}

	storedParams := make(map[string]any, len(p))
	for k, v := range p {
		storedParams[k] = v
	}
	normSlotsStr := strings.Join(slotsList, ",")
	meta := map[string]any{
		"appletId":           serverRackStatusAppletID,
		"appletVersion":      "1.0.0",
		"appletInstance":     instanceName,
		"appletParams":       storedParams,
		"statusLevel":        statusLevel,
		"statusLabel":        statusLabel,
		"rackId":             rackID,
		"slotCount":          slotCount,
		"slotStates":         normSlotsStr,
		"overallLoadPercent": loadPct,
		"theme":              themeName,
		"animated":           animated,
		"dtMetricBinding":    rtBinding,
	}
	updatedGrp, err := sc.SetGroupExtensionMetadata(grpID, slots, meta, &statusLevel)
	if err != nil {
		return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating group metadata: %v", err)}
	}
	grpDisplayName := strings.TrimSpace(updatedGrp.Name)
	if grpDisplayName == "" {
		grpDisplayName = instanceName
	}

	mappings := []scene.GroupPropertyMapping{
		{
			Alias:       "rackId",
			Label:       "Rack Title",
			Type:        "text",
			Default:     fmt.Sprintf("%s (%.0f%%)", rackID, loadPct),
			Description: "Rack header label",
			Targets:     []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: titleID, Property: "text"}},
		},
		{
			Alias:       "status",
			Label:       "Status Badge",
			Type:        "text",
			Default:     statusLabel,
			Description: "Evaluated overall rack status badge label",
			Targets:     []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: badgeID, Property: "text"}},
		},
		{
			Alias:       "animated",
			Label:       "Animate Health Tracer",
			Type:        "boolean",
			Default:     animated,
			Description: "Starts or pauses the rack perimeter health animation",
			Targets:     []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: tracerID, Property: "play"}},
		},
	}
	exposed := make([]string, 0, len(mappings))
	for _, mp := range mappings {
		if _, err := sc.SetGroupPropertyMapping(grpID, mp); err != nil {
			return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("setting group mapping %q: %v", mp.Alias, err)}
		}
		exposed = append(exposed, scene.GenerateParameterName(grpDisplayName, mp.Alias, "group"))
	}

	return &InvokeResult{
		AppletID:          serverRackStatusAppletID,
		AppletVersion:     "1.0.0",
		SchemaVersion:     SchemaVersion,
		Mode:              req.Mode,
		Operation:         opName,
		InstanceName:      instanceName,
		GroupID:           grpID,
		ExposedParameters: exposed,
		ObjectIDs:         objIDs,
		Outputs: map[string]any{
			"statusLevel":        statusLevel,
			"statusLabel":        statusLabel,
			"activeColor":        activeColor,
			"rackId":             rackID,
			"slotCount":          slotCount,
			"slotStates":         normSlotsStr,
			"overallLoadPercent": loadPct,
			"okSlots":            okC,
			"warnSlots":          warnC,
			"critSlots":          critC,
			"offlineSlots":       offC,
			"width":              w,
			"height":             h,
			"theme":              themeName,
			"animated":           animated,
			"dtSafeCompatible":   true,
			"metricBinding":      rtBinding,
		},
		Revision: sc.Revision(),
		Warnings: warnings,
	}, nil
}
