package applets

import (
	"fmt"
	"math"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

const networkLinkStatusAppletID = "network-link-status"

type networkLinkPalette struct {
	Bg      string
	Border  string
	Accent  string
	OK      string
	Warn    string
	Crit    string
	Offline string
	Text    string
}

var networkLinkThemes = map[string]networkLinkPalette{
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
		Bg:      "#0f172a",
		Border:  "#38bdf8",
		Accent:  "#38bdf8",
		OK:      "#22c55e",
		Warn:    "#f59e0b",
		Crit:    "#ef4444",
		Offline: "#64748b",
		Text:    "#f8fafc",
	},
}

// NetworkLinkStatusApplet constructs and updates an editable network uplink/circuit status card
// with online/degraded/offline operational states, utilisation gauge, animated traffic indicator,
// semantic group property mappings, DT-safe SVG support, and optional DT metric bindings.
type NetworkLinkStatusApplet struct{}

// NewNetworkLinkStatusApplet returns the built-in Network Link Status compiled Go applet.
func NewNetworkLinkStatusApplet() *NetworkLinkStatusApplet {
	return &NetworkLinkStatusApplet{}
}

func (a *NetworkLinkStatusApplet) Manifest() AppletManifest {
	return AppletManifest{
		ID:                       networkLinkStatusAppletID,
		Name:                     "Network Link Status Applet",
		Version:                  "1.0.0",
		SchemaVersion:            SchemaVersion,
		Category:                 "network",
		Description:              "Generates or updates an editable network link/uplink status widget with online/degraded/offline state, traffic utilisation bar, animated flow indicator, configurable thresholds, and Digital Twin metric binding metadata.",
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
				Name: "linkName", Label: "Link Name", Type: ParamString,
				Required: false, Default: "UPLINK-01",
				Description: "Network interface or circuit identifier displayed on the card (1..64 chars).",
			},
			{
				Name: "linkState", Label: "Operational State", Type: ParamEnum,
				Required: false, Default: "online", Enum: []string{"online", "degraded", "offline"},
				Description: "Current operational link state (online, degraded, or offline).",
			},
			{
				Name: "utilizationPercent", Label: "Traffic Utilisation (%)", Type: ParamNumber,
				Required: false, Default: 38.0, Min: f64Ptr(0), Max: f64Ptr(100), Step: f64Ptr(0.5), Unit: "%",
				Description: "Current bandwidth utilisation percentage (0..100).",
			},
			{
				Name: "bandwidthLabel", Label: "Bandwidth Label", Type: ParamString,
				Required: false, Default: "10 Gbps",
				Description: "Optional capacity/rate descriptor shown beneath the link name (up to 32 chars).",
			},
			{
				Name: "warnThreshold", Label: "Warning Threshold (%)", Type: ParamNumber,
				Required: false, Default: 70.0, Min: f64Ptr(1), Max: f64Ptr(99), Step: f64Ptr(1), Unit: "%",
				Description: "Utilisation percentage at or above which online traffic enters warning state.",
			},
			{
				Name: "critThreshold", Label: "Critical Threshold (%)", Type: ParamNumber,
				Required: false, Default: 90.0, Min: f64Ptr(2), Max: f64Ptr(100), Step: f64Ptr(1), Unit: "%",
				Description: "Utilisation percentage at or above which online traffic enters critical state (must exceed warnThreshold).",
			},
			{
				Name: "width", Label: "Card Width (px)", Type: ParamNumber,
				Required: false, Default: 320.0, Min: f64Ptr(160), Max: f64Ptr(1200), Step: f64Ptr(10), Unit: "px",
				Description: "Component width in pixels (160..1200).",
			},
			{
				Name: "height", Label: "Card Height (px)", Type: ParamNumber,
				Required: false, Default: 180.0, Min: f64Ptr(120), Max: f64Ptr(1200), Step: f64Ptr(10), Unit: "px",
				Description: "Component height in pixels (120..1200).",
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
				Required: false, Default: "slate-cyan",
				Enum:        []string{"slate-cyan", "dark-blue-gold", "emerald-ops", "crimson-alert", "custom"},
				Description: "Built-in colour palette preset.",
			},
			{
				Name: "bgColor", Label: "Card Background", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for card background fill.",
			},
			{
				Name: "borderColor", Label: "Card Border", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for card border colour.",
			},
			{
				Name: "accentColor", Label: "Accent Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for subtitle and accent details.",
			},
			{
				Name: "okColor", Label: "Online State Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for healthy online traffic.",
			},
			{
				Name: "warnColor", Label: "Degraded / Warning Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for degraded/warning state.",
			},
			{
				Name: "critColor", Label: "Critical State Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for critical saturation.",
			},
			{
				Name: "offlineColor", Label: "Offline State Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override when linkState is offline.",
			},
			{
				Name: "textColor", Label: "Text Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for primary label text colour.",
			},
			{
				Name: "animated", Label: "Animate Traffic Flow", Type: ParamBoolean,
				Required: false, Default: true,
				Description: "Enable or pause the animated packet flow indicator (automatically paused when offline).",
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
			{Name: "statusLevel", Type: "string", Description: "Evaluated link status: normal, warning, critical, or offline."},
			{Name: "statusLabel", Type: "string", Description: "Upper-case human badge label: ONLINE, DEGRADED, WARNING, CRITICAL, or OFFLINE."},
			{Name: "activeColor", Type: "color", Description: "Hex colour resolved for the active link state."},
			{Name: "utilizationPercent", Type: "number", Description: "Normalized traffic utilisation percentage."},
			{Name: "linkName", Type: "string", Description: "Normalized link identifier."},
			{Name: "linkState", Type: "string", Description: "Normalized operational linkState enum."},
			{Name: "dtSafeCompatible", Type: "boolean", Description: "Indicates compatibility with Digital Twin Safe-SVG output."},
			{Name: "metricBinding", Type: "object", Description: "Resolved future DT telemetry binding metadata for utilizationPercent."},
		},
		MetricBindings: []MetricBindingSpec{
			{
				MetricKey:             "network.link.utilization.percent",
				Parameter:             "utilizationPercent",
				ValueType:             "number",
				Unit:                  "%",
				SuggestedTopicPattern: "dt/{linkName}/link/utilization",
				SourceKind:            "optional-telemetry",
				Description:           "Optional Digital Twin telemetry channel feeding network link utilisation percentage.",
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

func (a *NetworkLinkStatusApplet) ValidateParams(raw map[string]any) (map[string]any, error) {
	norm, err := NormalizeParams(a.Manifest().Parameters, raw)
	if err != nil {
		return nil, err
	}

	linkName, _ := norm["linkName"].(string)
	linkName = strings.TrimSpace(linkName)
	if linkName == "" {
		return nil, &AppletError{Code: ErrCodeInvalidParam, Field: "linkName", Message: "linkName cannot be empty"}
	}
	if len(linkName) > 64 {
		return nil, &AppletError{Code: ErrCodeOutOfRange, Field: "linkName", Message: "linkName exceeds 64 character limit"}
	}
	norm["linkName"] = linkName

	bwLabel, _ := norm["bandwidthLabel"].(string)
	if len(bwLabel) > 32 {
		return nil, &AppletError{Code: ErrCodeOutOfRange, Field: "bandwidthLabel", Message: "bandwidthLabel exceeds 32 character limit"}
	}

	warn, _ := norm["warnThreshold"].(float64)
	crit, _ := norm["critThreshold"].(float64)
	if crit <= warn {
		return nil, &AppletError{
			Code:    ErrCodeConstraint,
			Field:   "critThreshold",
			Message: fmt.Sprintf("critThreshold (%.1f) must be greater than warnThreshold (%.1f)", crit, warn),
		}
	}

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

func resolveNetworkLinkPalette(p map[string]any) networkLinkPalette {
	themeName, _ := p["theme"].(string)
	pal, ok := networkLinkThemes[themeName]
	if !ok {
		pal = networkLinkThemes["slate-cyan"]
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

func evaluateNetworkLinkStatus(linkState string, util, warn, crit float64, pal networkLinkPalette) (level, label, color string, flowSpeed float64, activeAnim bool) {
	switch linkState {
	case "offline":
		return "offline", "OFFLINE", pal.Offline, 4.0, false
	case "degraded":
		if util >= crit {
			return "critical", "CRITICAL", pal.Crit, 0.9, true
		}
		return "warning", "DEGRADED", pal.Warn, 2.2, true
	default:
		switch {
		case util >= crit:
			return "critical", "CRITICAL", pal.Crit, 0.9, true
		case util >= warn:
			return "warning", "WARNING", pal.Warn, 1.5, true
		default:
			return "normal", "ONLINE", pal.OK, 2.0, true
		}
	}
}

func resolveNetworkInstanceName(req InvokeRequest) string {
	instanceName := strings.TrimSpace(req.InstanceName)
	if instanceName != "" {
		return instanceName
	}
	ln, _ := req.Params["linkName"].(string)
	if strings.TrimSpace(ln) == "" {
		ln = "uplink-01"
	}
	return "link-" + slugifyInstance(ln)
}

// PrepareParamsForScene preserves omitted parameters when updating an existing network-link-status group.
func (a *NetworkLinkStatusApplet) PrepareParamsForScene(sc *scene.Scene, req InvokeRequest) map[string]any {
	mode := InvokeMode(strings.ToLower(strings.TrimSpace(string(req.Mode))))
	if sc == nil || (mode != ModeUpdate && mode != ModeUpsert && mode != "") {
		return req.Params
	}
	instanceName := resolveNetworkInstanceName(req)
	existingGrp, found := findAppletGroup(sc, networkLinkStatusAppletID, instanceName)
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
	syncLiveAppletPosition(sc, existingGrp, "card", req.Params, merged)
	return merged
}

func (a *NetworkLinkStatusApplet) Apply(sc *scene.Scene, req InvokeRequest) (*InvokeResult, error) {
	p := req.Params
	linkName := p["linkName"].(string)
	linkState := p["linkState"].(string)
	util := p["utilizationPercent"].(float64)
	bwLabel, _ := p["bandwidthLabel"].(string)
	warn := p["warnThreshold"].(float64)
	crit := p["critThreshold"].(float64)
	w := p["width"].(float64)
	h := p["height"].(float64)
	xPct := p["x"].(float64)
	yPct := p["y"].(float64)
	themeName := p["theme"].(string)
	animated := p["animated"].(bool)
	pal := resolveNetworkLinkPalette(p)

	if linkState == "offline" {
		util = 0
	}

	statusLevel, statusLabel, activeColor, flowSpeed, linkActive := evaluateNetworkLinkStatus(linkState, util, warn, crit, pal)
	flowPlaying := animated && linkActive

	instanceName := strings.TrimSpace(req.InstanceName)
	if instanceName == "" {
		instanceName = "link-" + slugifyInstance(linkName)
	}

	existingGrp, found := findAppletGroup(sc, networkLinkStatusAppletID, instanceName)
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

	titleFontSize := clampF(math.Round(h*0.115), 11, 22)
	subFontSize := clampF(math.Round(h*0.075), 9, 15)
	badgeFontSize := clampF(math.Round(h*0.072), 9, 14)

	headerY := cy - h*0.30
	titleX := cx - w*0.16
	badgeX := cx + w*0.26
	badgeW := math.Round(clampF(w*0.34, 82, 136))
	badgeH := math.Round(clampF(h*0.18, 22, 34))

	gaugeY := cy + h*0.01
	gaugeW := math.Round(w * 0.84)
	gaugeH := math.Round(clampF(h*0.26, 30, 56))

	flowY := cy + h*0.31
	flowStartX := ((cx - w*0.38) / cw) * 100.0
	flowEndX := ((cx + w*0.38) / cw) * 100.0
	flowYPct := (flowY / ch) * 100.0
	flowPts := []geometry.Point{
		{X: flowStartX, Y: flowYPct},
		{X: flowEndX, Y: flowYPct},
	}

	subtitleText := strings.TrimSpace(bwLabel)
	if subtitleText == "" {
		subtitleText = "NETWORK LINK"
	}

	thresholds := []scene.GaugeThresholdBand{
		{Enabled: false, Value: 0, Color: pal.OK},
		{Enabled: false, Value: 0, Color: pal.OK},
		{Enabled: true, Value: warn, Color: pal.Warn},
		{Enabled: true, Value: crit, Color: pal.Crit},
	}

	metricTopic, _ := p["metricTopic"].(string)
	metricSource, _ := p["metricSource"].(string)
	if metricTopic == "" {
		metricTopic = fmt.Sprintf("dt/%s/link/utilization", slugifyInstance(linkName))
	}
	rtBinding := RuntimeMetricBinding{
		MetricKey: "network.link.utilization.percent",
		Parameter: "utilizationPercent",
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

	cardStroke := pal.Border
	if statusLevel != "normal" {
		cardStroke = activeColor
	}
	gaugeColor := pal.OK
	if statusLevel == "warning" {
		gaugeColor = pal.Warn
	} else if statusLevel == "critical" {
		gaugeColor = pal.Crit
	} else if statusLevel == "offline" {
		gaugeColor = pal.Offline
	}

	var (
		cardID, titleID, subID, badgeID, gaugeID, flowID scene.StringID
		grpID                                            scene.StringID
		opName                                           = "created"
		warnings                                         []string
	)

	if found {
		opName = "updated"
		grpID = existingGrp.ID
		cardID = existingGrp.Slots["card"].ID
		titleID = existingGrp.Slots["title"].ID
		subID = existingGrp.Slots["subtitle"].ID
		badgeID = existingGrp.Slots["statusBadge"].ID
		gaugeID = existingGrp.Slots["gauge"].ID
		flowID = existingGrp.Slots["activity"].ID

		if lockErr := checkAppletGroupUnlocked(sc, existingGrp); lockErr != nil {
			return nil, lockErr
		}

		var recreated []scene.GroupMember
		if n := sc.GetNode(cardID); n != nil {
			u := *n
			u.Shape = "rounded"
			u.X = xPct
			u.Y = yPct
			u.Width = w
			u.Height = h
			u.Fill = pal.Bg
			u.FillColor = pal.Bg
			u.Stroke = cardStroke
			u.StrokeColor = cardStroke
			u.StrokeWidth = 2
			u.Opacity = 1.0
			sc.UpdateNode(u)
		} else {
			card := sc.CreateNode(scene.Node{
				Name:        instanceName + "-card",
				Shape:       "rounded",
				Label:       " ",
				Text:        " ",
				X:           xPct,
				Y:           yPct,
				Width:       w,
				Height:      h,
				Fill:        pal.Bg,
				FillColor:   pal.Bg,
				Stroke:      cardStroke,
				StrokeColor: cardStroke,
				StrokeWidth: 2,
				Opacity:     1.0,
			}, nil, false)
			cardID = card.ID
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionNode, ID: cardID})
			warnings = append(warnings, fmt.Sprintf("recreated missing card node as %q", cardID))
		}

		if _, ok := sc.GetLiteEffect(titleID); ok {
			if _, err := sc.UpdateLiteEffect(titleID, map[string]any{
				"x":         titleX,
				"y":         headerY - h*0.04,
				"width":     math.Round(w * 0.56),
				"height":    math.Round(titleFontSize * 1.45),
				"color":     pal.Text,
				"fontSize":  titleFontSize,
				"labelText": linkName,
				"textAlign": "left",
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating link title %s: %v", titleID, err)}
			}
		} else {
			zeroOp := 0.0
			title := sc.CreateLiteEffect(scene.LiteEffect{
				Name:       instanceName + "-title",
				Kind:       "text-lite",
				Variant:    "none",
				X:          titleX,
				Y:          headerY - h*0.04,
				Width:      math.Round(w * 0.56),
				Height:     math.Round(titleFontSize * 1.45),
				Color:      pal.Text,
				BgOpacity:  &zeroOp,
				Opacity:    1.0,
				FontSize:   titleFontSize,
				FontWeight: "700",
				TextAlign:  "left",
				LabelText:  linkName,
			})
			titleID = title.ID
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: titleID})
			warnings = append(warnings, fmt.Sprintf("recreated missing title slot as %q", titleID))
		}

		if _, ok := sc.GetLiteEffect(subID); ok {
			if _, err := sc.UpdateLiteEffect(subID, map[string]any{
				"x":         titleX,
				"y":         headerY + h*0.10,
				"width":     math.Round(w * 0.56),
				"height":    math.Round(subFontSize * 1.45),
				"color":     pal.Accent,
				"fontSize":  subFontSize,
				"labelText": subtitleText,
				"textAlign": "left",
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating link subtitle %s: %v", subID, err)}
			}
		} else {
			zeroOp := 0.0
			sub := sc.CreateLiteEffect(scene.LiteEffect{
				Name:       instanceName + "-subtitle",
				Kind:       "text-lite",
				Variant:    "none",
				X:          titleX,
				Y:          headerY + h*0.10,
				Width:      math.Round(w * 0.56),
				Height:     math.Round(subFontSize * 1.45),
				Color:      pal.Accent,
				BgOpacity:  &zeroOp,
				Opacity:    1.0,
				FontSize:   subFontSize,
				FontWeight: "600",
				TextAlign:  "left",
				LabelText:  subtitleText,
			})
			subID = sub.ID
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: subID})
			warnings = append(warnings, fmt.Sprintf("recreated missing subtitle slot as %q", subID))
		}

		if _, ok := sc.GetLiteEffect(badgeID); ok {
			if _, err := sc.UpdateLiteEffect(badgeID, map[string]any{
				"x":           badgeX,
				"y":           headerY,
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
				X:           badgeX,
				Y:           headerY,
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
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: badgeID})
			warnings = append(warnings, fmt.Sprintf("recreated missing statusBadge slot as %q", badgeID))
		}

		if _, ok := sc.GetLiteEffect(gaugeID); ok {
			if _, err := sc.UpdateLiteEffect(gaugeID, map[string]any{
				"variant":       "hbar",
				"x":             cx,
				"y":             gaugeY,
				"width":         gaugeW,
				"height":        gaugeH,
				"value":         util,
				"minValue":      0.0,
				"maxValue":      100.0,
				"color":         gaugeColor,
				"bgColor":       pal.Bg,
				"useThresholds": true,
				"warnThreshold": warn,
				"warnColor":     pal.Warn,
				"critThreshold": crit,
				"critColor":     pal.Crit,
				"thresholds":    thresholds,
				"unit":          "%",
				"labelText":     "TRAFFIC",
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating gauge %s: %v", gaugeID, err)}
			}
		} else {
			utilCopy, minV, maxV, warnCopy, critCopy := util, 0.0, 100.0, warn, crit
			gauge := sc.CreateLiteEffect(scene.LiteEffect{
				Name:          instanceName + "-gauge",
				Kind:          "gauge-lite",
				Variant:       "hbar",
				X:             cx,
				Y:             gaugeY,
				Width:         gaugeW,
				Height:        gaugeH,
				Color:         gaugeColor,
				BgColor:       pal.Bg,
				Opacity:       1.0,
				Value:         &utilCopy,
				MinValue:      &minV,
				MaxValue:      &maxV,
				UseThresholds: true,
				WarnThreshold: &warnCopy,
				WarnColor:     pal.Warn,
				CritThreshold: &critCopy,
				CritColor:     pal.Crit,
				Thresholds:    thresholds,
				Unit:          "%",
				LabelText:     "TRAFFIC",
			})
			gaugeID = gauge.ID
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: gaugeID})
			warnings = append(warnings, fmt.Sprintf("recreated missing gauge slot as %q", gaugeID))
		}

		flowOp := 0.92
		if !flowPlaying {
			flowOp = 0.35
		}
		if _, ok := sc.GetLiteEffect(flowID); ok {
			if _, err := sc.UpdateLiteEffect(flowID, map[string]any{
				"points":      flowPts,
				"color":       activeColor,
				"opacity":     flowOp,
				"speed":       flowSpeed,
				"play":        flowPlaying,
				"visible":     true,
				"strokeWidth": 3.0,
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating activity flow %s: %v", flowID, err)}
			}
		} else {
			showGuide, animPlay, animVis := true, flowPlaying, true
			flow := sc.CreateLiteEffect(scene.LiteEffect{
				Name:        instanceName + "-activity",
				Kind:        "flow-lite",
				Variant:     "dashed",
				Points:      flowPts,
				Color:       activeColor,
				StrokeWidth: 3.0,
				DashLength:  14,
				GapLength:   10,
				Opacity:     flowOp,
				Speed:       flowSpeed,
				ShowGuide:   &showGuide,
				Play:        &animPlay,
				Visible:     &animVis,
			})
			flowID = flow.ID
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: flowID})
			warnings = append(warnings, fmt.Sprintf("recreated missing activity slot as %q", flowID))
		}
		if len(recreated) > 0 {
			if _, err := sc.AddGroupMembers(grpID, recreated); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("reattaching recreated network applet slots: %v", err)}
			}
		}
	} else {
		card := sc.CreateNode(scene.Node{
			Name:        instanceName + "-card",
			Shape:       "rounded",
			Label:       " ",
			Text:        " ",
			X:           xPct,
			Y:           yPct,
			Width:       w,
			Height:      h,
			Fill:        pal.Bg,
			FillColor:   pal.Bg,
			Stroke:      cardStroke,
			StrokeColor: cardStroke,
			StrokeWidth: 2,
			Opacity:     1.0,
		}, nil, false)
		cardID = card.ID

		zeroOp := 0.0
		title := sc.CreateLiteEffect(scene.LiteEffect{
			Name:       instanceName + "-title",
			Kind:       "text-lite",
			Variant:    "none",
			X:          titleX,
			Y:          headerY - h*0.04,
			Width:      math.Round(w * 0.56),
			Height:     math.Round(titleFontSize * 1.45),
			Color:      pal.Text,
			BgOpacity:  &zeroOp,
			Opacity:    1.0,
			FontSize:   titleFontSize,
			FontWeight: "700",
			TextAlign:  "left",
			LabelText:  linkName,
		})
		titleID = title.ID

		sub := sc.CreateLiteEffect(scene.LiteEffect{
			Name:       instanceName + "-subtitle",
			Kind:       "text-lite",
			Variant:    "none",
			X:          titleX,
			Y:          headerY + h*0.10,
			Width:      math.Round(w * 0.56),
			Height:     math.Round(subFontSize * 1.45),
			Color:      pal.Accent,
			BgOpacity:  &zeroOp,
			Opacity:    0.9,
			FontSize:   subFontSize,
			FontWeight: "600",
			TextAlign:  "left",
			LabelText:  subtitleText,
		})
		subID = sub.ID

		badgeBgOp := 0.20
		badge := sc.CreateLiteEffect(scene.LiteEffect{
			Name:        instanceName + "-status",
			Kind:        "text-lite",
			Variant:     "pill",
			X:           badgeX,
			Y:           headerY,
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

		utilCopy := util
		minV := 0.0
		maxV := 100.0
		warnCopy := warn
		critCopy := crit
		gauge := sc.CreateLiteEffect(scene.LiteEffect{
			Name:          instanceName + "-gauge",
			Kind:          "gauge-lite",
			Variant:       "hbar",
			X:             cx,
			Y:             gaugeY,
			Width:         gaugeW,
			Height:        gaugeH,
			Color:         gaugeColor,
			BgColor:       pal.Bg,
			Opacity:       1.0,
			Value:         &utilCopy,
			MinValue:      &minV,
			MaxValue:      &maxV,
			UseThresholds: true,
			WarnThreshold: &warnCopy,
			WarnColor:     pal.Warn,
			CritThreshold: &critCopy,
			CritColor:     pal.Crit,
			Thresholds:    thresholds,
			Unit:          "%",
			LabelText:     "TRAFFIC",
		})
		gaugeID = gauge.ID

		showGuide := true
		animPlay := flowPlaying
		animVis := true
		flowOp := 0.92
		if !flowPlaying {
			flowOp = 0.35
		}
		flow := sc.CreateLiteEffect(scene.LiteEffect{
			Name:        instanceName + "-activity",
			Kind:        "flow-lite",
			Variant:     "dashed",
			Points:      flowPts,
			Color:       activeColor,
			StrokeWidth: 3.0,
			DashLength:  14,
			GapLength:   10,
			Opacity:     flowOp,
			Speed:       flowSpeed,
			ShowGuide:   &showGuide,
			Play:        &animPlay,
			Visible:     &animVis,
		})
		flowID = flow.ID

		members := []scene.GroupMember{
			{Type: scene.SelectionNode, ID: cardID},
			{Type: scene.SelectionLite, ID: titleID},
			{Type: scene.SelectionLite, ID: subID},
			{Type: scene.SelectionLite, ID: badgeID},
			{Type: scene.SelectionLite, ID: gaugeID},
			{Type: scene.SelectionLite, ID: flowID},
		}
		grp, err := sc.CreateGroup(instanceName, members)
		if err != nil {
			return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("creating applet group: %v", err)}
		}
		grpID = grp.ID
	}

	slots := map[string]scene.GroupMember{
		"card":        {Type: scene.SelectionNode, ID: cardID},
		"title":       {Type: scene.SelectionLite, ID: titleID},
		"subtitle":    {Type: scene.SelectionLite, ID: subID},
		"statusBadge": {Type: scene.SelectionLite, ID: badgeID},
		"gauge":       {Type: scene.SelectionLite, ID: gaugeID},
		"activity":    {Type: scene.SelectionLite, ID: flowID},
	}
	storedParams := make(map[string]any, len(p))
	for k, v := range p {
		storedParams[k] = v
	}
	meta := map[string]any{
		"appletId":           networkLinkStatusAppletID,
		"appletVersion":      "1.0.0",
		"appletInstance":     instanceName,
		"appletParams":       storedParams,
		"statusLevel":        statusLevel,
		"statusLabel":        statusLabel,
		"linkName":           linkName,
		"linkState":          linkState,
		"utilizationPercent": util,
		"warnThreshold":      warn,
		"critThreshold":      crit,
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
			Alias:       "utilization",
			Label:       "Traffic Utilisation",
			Type:        "number",
			Default:     util,
			Min:         f64Ptr(0),
			Max:         f64Ptr(100),
			Step:        f64Ptr(1),
			Unit:        "%",
			Description: "Bound network traffic utilisation percentage",
			Targets:     []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: gaugeID, Property: "value"}},
		},
		{
			Alias:       "linkName",
			Label:       "Link Name",
			Type:        "text",
			Default:     linkName,
			Description: "Link display identifier",
			Targets:     []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: titleID, Property: "text"}},
		},
		{
			Alias:       "status",
			Label:       "Status Badge",
			Type:        "text",
			Default:     statusLabel,
			Description: "Evaluated link status badge label",
			Targets:     []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: badgeID, Property: "text"}},
		},
		{
			Alias:       "animated",
			Label:       "Animate Traffic Flow",
			Type:        "boolean",
			Default:     flowPlaying,
			Description: "Starts or pauses the animated packet flow indicator",
			Targets:     []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: flowID, Property: "play"}},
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
		AppletID:          networkLinkStatusAppletID,
		AppletVersion:     "1.0.0",
		SchemaVersion:     SchemaVersion,
		Mode:              req.Mode,
		Operation:         opName,
		InstanceName:      instanceName,
		GroupID:           grpID,
		ExposedParameters: exposed,
		ObjectIDs: map[string]string{
			"group":       string(grpID),
			"card":        string(cardID),
			"title":       string(titleID),
			"subtitle":    string(subID),
			"statusBadge": string(badgeID),
			"gauge":       string(gaugeID),
			"activity":    string(flowID),
		},
		Outputs: map[string]any{
			"statusLevel":        statusLevel,
			"statusLabel":        statusLabel,
			"activeColor":        activeColor,
			"utilizationPercent": util,
			"linkName":           linkName,
			"linkState":          linkState,
			"width":              w,
			"height":             h,
			"theme":              themeName,
			"animated":           flowPlaying,
			"dtSafeCompatible":   true,
			"metricBinding":      rtBinding,
		},
		Revision: sc.Revision(),
		Warnings: warnings,
	}, nil
}
