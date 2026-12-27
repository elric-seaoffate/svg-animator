package applets

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

const cpuServerStatusAppletID = "cpu-server-status"

type cpuStatusPalette struct {
	Bg     string
	Border string
	Accent string
	OK     string
	Warn   string
	Crit   string
	Text   string
}

var cpuStatusThemes = map[string]cpuStatusPalette{
	"dark-blue-gold": {
		Bg:     "#0d1b2a",
		Border: "#d4af37",
		Accent: "#f5c542",
		OK:     "#22c55e",
		Warn:   "#f59e0b",
		Crit:   "#ef4444",
		Text:   "#f8fafc",
	},
	"slate-cyan": {
		Bg:     "#0f172a",
		Border: "#38bdf8",
		Accent: "#38bdf8",
		OK:     "#22c55e",
		Warn:   "#f59e0b",
		Crit:   "#ef4444",
		Text:   "#f8fafc",
	},
	"emerald-ops": {
		Bg:     "#052e16",
		Border: "#10b981",
		Accent: "#34d399",
		OK:     "#34d399",
		Warn:   "#fbbf24",
		Crit:   "#f87171",
		Text:   "#ecfdf5",
	},
	"crimson-alert": {
		Bg:     "#1f0910",
		Border: "#f43f5e",
		Accent: "#fb7185",
		OK:     "#2dd4bf",
		Warn:   "#fbbf24",
		Crit:   "#ef4444",
		Text:   "#fff1f2",
	},
	"custom": {
		Bg:     "#0f172a",
		Border: "#38bdf8",
		Accent: "#38bdf8",
		OK:     "#22c55e",
		Warn:   "#f59e0b",
		Crit:   "#ef4444",
		Text:   "#f8fafc",
	},
}

// CPUServerStatusApplet implements the Stage 33 reference compiled Go applet.
// It constructs and updates an editable, threshold-aware CPU/Server status component
// inside the authoritative Go Scene with semantic group mappings, animation state,
// DT-safe SVG support, and future telemetry binding metadata.
type CPUServerStatusApplet struct{}

// NewCPUServerStatusApplet returns the built-in CPU/Server Status compiled Go applet.
func NewCPUServerStatusApplet() *CPUServerStatusApplet {
	return &CPUServerStatusApplet{}
}

func (a *CPUServerStatusApplet) Manifest() AppletManifest {
	return AppletManifest{
		ID:                       cpuServerStatusAppletID,
		Name:                     "CPU / Server Status Applet",
		Version:                  "1.0.0",
		SchemaVersion:            SchemaVersion,
		Category:                 "telemetry",
		Description:              "Generates or updates an editable multi-part server CPU utilisation status card with threshold-aware ring/bar gauge, server heading, status badge, animated status perimeter tracer, and Digital Twin metric binding metadata.",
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
				Name: "cpuPercent", Label: "CPU Utilisation (%)", Type: ParamNumber,
				Required: false, Default: 42.0, Min: f64Ptr(0), Max: f64Ptr(100), Step: f64Ptr(0.5), Unit: "%",
				Description: "Current CPU utilisation percentage (0..100).",
			},
			{
				Name: "serverName", Label: "Server Name", Type: ParamString,
				Required: false, Default: "SRV-01",
				Description: "Server hostname or label displayed at the top of the status card (1..64 chars).",
			},
			{
				Name: "warnThreshold", Label: "Warning Threshold (%)", Type: ParamNumber,
				Required: false, Default: 70.0, Min: f64Ptr(1), Max: f64Ptr(99), Step: f64Ptr(1), Unit: "%",
				Description: "CPU percentage at or above which status transitions to warning.",
			},
			{
				Name: "critThreshold", Label: "Critical Threshold (%)", Type: ParamNumber,
				Required: false, Default: 90.0, Min: f64Ptr(2), Max: f64Ptr(100), Step: f64Ptr(1), Unit: "%",
				Description: "CPU percentage at or above which status transitions to critical (must exceed warnThreshold).",
			},
			{
				Name: "width", Label: "Card Width (px)", Type: ParamNumber,
				Required: false, Default: 280.0, Min: f64Ptr(120), Max: f64Ptr(1200), Step: f64Ptr(10), Unit: "px",
				Description: "Component width in pixels (120..1200).",
			},
			{
				Name: "height", Label: "Card Height (px)", Type: ParamNumber,
				Required: false, Default: 280.0, Min: f64Ptr(120), Max: f64Ptr(1200), Step: f64Ptr(10), Unit: "px",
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
				Required: false, Default: "dark-blue-gold",
				Enum:        []string{"dark-blue-gold", "slate-cyan", "emerald-ops", "crimson-alert", "custom"},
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
				Name: "accentColor", Label: "Title & Accent Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for title/accent colour.",
			},
			{
				Name: "okColor", Label: "Normal State Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override when CPU is below warnThreshold.",
			},
			{
				Name: "warnColor", Label: "Warning State Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override when CPU >= warnThreshold.",
			},
			{
				Name: "critColor", Label: "Critical State Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override when CPU >= critThreshold.",
			},
			{
				Name: "textColor", Label: "Text Colour", Type: ParamColor,
				Required: false, Default: "",
				Description: "Optional hex override for primary label text colour.",
			},
			{
				Name: "gaugeStyle", Label: "Gauge Style", Type: ParamEnum,
				Required: false, Default: "ring", Enum: []string{"ring", "hbar"},
				Description: "Visual gauge presentation: ring or horizontal bar.",
			},
			{
				Name: "animated", Label: "Animate Status Perimeter", Type: ParamBoolean,
				Required: false, Default: true,
				Description: "Enable or pause the animated status perimeter tracer around the card.",
			},
			{
				Name: "metricTopic", Label: "Future DT Metric Topic", Type: ParamString,
				Required: false, Default: "",
				Description: "Optional telemetry topic descriptor (for future Digital Twin metric binding without live DT runtime coupling).",
			},
			{
				Name: "metricSource", Label: "Future Metric Source", Type: ParamString,
				Required: false, Default: "digital-twin-metric",
				Description: "Optional telemetry provider identifier for binding metadata.",
			},
		},
		Outputs: []OutputSpec{
			{Name: "statusLevel", Type: "string", Description: "Evaluated health state: normal, warning, or critical."},
			{Name: "statusLabel", Type: "string", Description: "Upper-case human badge label: NOMINAL, WARNING, or CRITICAL."},
			{Name: "activeColor", Type: "color", Description: "Hex colour resolved for the active threshold band."},
			{Name: "cpuPercent", Type: "number", Description: "Normalized CPU utilisation value applied to the gauge."},
			{Name: "serverName", Type: "string", Description: "Normalized server display name."},
			{Name: "warnThreshold", Type: "number", Description: "Effective warning threshold percentage."},
			{Name: "critThreshold", Type: "number", Description: "Effective critical threshold percentage."},
			{Name: "dtSafeCompatible", Type: "boolean", Description: "Indicates compatibility with Digital Twin 0.5.0-rc1 Safe-SVG output."},
			{Name: "metricBinding", Type: "object", Description: "Resolved future DT telemetry binding metadata for cpuPercent."},
		},
		MetricBindings: []MetricBindingSpec{
			{
				MetricKey:             "cpu.utilization.percent",
				Parameter:             "cpuPercent",
				ValueType:             "number",
				Unit:                  "%",
				SuggestedTopicPattern: "dt/{serverName}/cpu/utilization",
				SourceKind:            "optional-telemetry",
				Description:           "Optional Digital Twin telemetry channel that can feed cpuPercent without live DT coupling inside the applet.",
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

func (a *CPUServerStatusApplet) ValidateParams(raw map[string]any) (map[string]any, error) {
	norm, err := NormalizeParams(a.Manifest().Parameters, raw)
	if err != nil {
		return nil, err
	}

	serverName, _ := norm["serverName"].(string)
	serverName = strings.TrimSpace(serverName)
	if serverName == "" {
		return nil, &AppletError{
			Code:    ErrCodeInvalidParam,
			Field:   "serverName",
			Message: "serverName cannot be empty",
		}
	}
	if len(serverName) > 64 {
		return nil, &AppletError{
			Code:    ErrCodeOutOfRange,
			Field:   "serverName",
			Message: "serverName exceeds 64 character limit",
		}
	}
	norm["serverName"] = serverName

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
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   f,
					Message: fmt.Sprintf("%s contains disallowed characters", f),
				}
			}
			if len(s) > 160 {
				return nil, &AppletError{
					Code:    ErrCodeOutOfRange,
					Field:   f,
					Message: fmt.Sprintf("%s exceeds 160 character limit", f),
				}
			}
		}
	}
	return norm, nil
}

var reSlug = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func slugifyInstance(s string) string {
	clean := reSlug.ReplaceAllString(strings.TrimSpace(strings.ToLower(s)), "-")
	clean = strings.Trim(clean, "-.")
	if clean == "" {
		clean = "srv-01"
	}
	if len(clean) > 40 {
		clean = strings.Trim(clean[:40], "-.")
	}
	return clean
}

func resolveCPUPalette(p map[string]any) cpuStatusPalette {
	themeName, _ := p["theme"].(string)
	pal, ok := cpuStatusThemes[themeName]
	if !ok {
		pal = cpuStatusThemes["dark-blue-gold"]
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
	if v, _ := p["textColor"].(string); v != "" {
		pal.Text = v
	}
	return pal
}

func evaluateCPUStatus(cpu, warn, crit float64, pal cpuStatusPalette) (level, label, color string, tracerSpeed float64) {
	switch {
	case cpu >= crit:
		return "critical", "CRITICAL", pal.Crit, 1.1
	case cpu >= warn:
		return "warning", "WARNING", pal.Warn, 2.0
	default:
		return "normal", "NOMINAL", pal.OK, 3.2
	}
}

func findAppletGroup(sc *scene.Scene, appletID, instanceName string) (scene.Group, bool) {
	for _, g := range sc.GetAllGroups() {
		if g.Metadata == nil {
			continue
		}
		aid, _ := g.Metadata["appletId"].(string)
		inst, _ := g.Metadata["appletInstance"].(string)
		if aid == appletID && inst == instanceName {
			return g, true
		}
	}
	return scene.Group{}, false
}

func resolveCPUInstanceName(req InvokeRequest) string {
	instanceName := strings.TrimSpace(req.InstanceName)
	if instanceName != "" {
		return instanceName
	}
	srv, _ := req.Params["serverName"].(string)
	if strings.TrimSpace(srv) == "" {
		srv = "SRV-01"
	}
	return "cpu-" + slugifyInstance(srv)
}

// PrepareParamsForScene preserves omitted instance parameters from the existing Scene group
// during ModeUpdate or ModeUpsert so updating e.g. only cpuPercent retains prior serverName,
// dimensions, position, theme, colours, thresholds, and animation settings.
func (a *CPUServerStatusApplet) PrepareParamsForScene(sc *scene.Scene, req InvokeRequest) map[string]any {
	mode := InvokeMode(strings.ToLower(strings.TrimSpace(string(req.Mode))))
	if sc == nil || (mode != ModeUpdate && mode != ModeUpsert && mode != "") {
		return req.Params
	}
	instanceName := resolveCPUInstanceName(req)
	existingGrp, found := findAppletGroup(sc, cpuServerStatusAppletID, instanceName)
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

func clampF(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func (a *CPUServerStatusApplet) Apply(sc *scene.Scene, req InvokeRequest) (*InvokeResult, error) {
	p := req.Params
	cpu := p["cpuPercent"].(float64)
	serverName := p["serverName"].(string)
	warn := p["warnThreshold"].(float64)
	crit := p["critThreshold"].(float64)
	w := p["width"].(float64)
	h := p["height"].(float64)
	xPct := p["x"].(float64)
	yPct := p["y"].(float64)
	themeName := p["theme"].(string)
	gaugeStyle := p["gaugeStyle"].(string)
	animated := p["animated"].(bool)
	pal := resolveCPUPalette(p)

	statusLevel, statusLabel, activeColor, tracerSpeed := evaluateCPUStatus(cpu, warn, crit, pal)

	instanceName := strings.TrimSpace(req.InstanceName)
	if instanceName == "" {
		instanceName = "cpu-" + slugifyInstance(serverName)
	}

	existingGrp, found := findAppletGroup(sc, cpuServerStatusAppletID, instanceName)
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

	titleFontSize := clampF(math.Round(h*0.075), 11, 24)
	badgeFontSize := clampF(math.Round(h*0.048), 10, 15)
	headerY := cy - h*0.34
	gaugeY := cy + h*0.01
	badgeY := cy + h*0.37

	gaugeW := math.Round(w * 0.56)
	gaugeH := math.Round(h * 0.48)
	if gaugeStyle == "hbar" {
		gaugeW = math.Round(w * 0.78)
		gaugeH = math.Round(clampF(h*0.24, 32, 96))
	}
	badgeW := math.Round(clampF(w*0.52, 84, 156))
	badgeH := math.Round(clampF(h*0.11, 22, 34))

	thresholds := []scene.GaugeThresholdBand{
		{Enabled: false, Value: 0, Color: pal.OK},
		{Enabled: false, Value: 0, Color: pal.OK},
		{Enabled: true, Value: warn, Color: pal.Warn},
		{Enabled: true, Value: crit, Color: pal.Crit},
	}

	metricTopic, _ := p["metricTopic"].(string)
	metricSource, _ := p["metricSource"].(string)
	if metricTopic == "" {
		metricTopic = fmt.Sprintf("dt/%s/cpu/utilization", slugifyInstance(serverName))
	}
	rtBinding := RuntimeMetricBinding{
		MetricKey: "cpu.utilization.percent",
		Parameter: "cpuPercent",
		Topic:     metricTopic,
		Source:    metricSource,
		Unit:      "%",
		Mode:      "optional-telemetry-binding",
	}
	if req.MetricBinding != nil {
		if t := strings.TrimSpace(req.MetricBinding.Topic); t != "" {
			if strings.ContainsAny(t, "<>\"'`\r\n\x00") || len(t) > 160 {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   "metricBinding.topic",
					Message: "metricBinding.topic exceeds 160 chars or contains disallowed characters",
				}
			}
			rtBinding.Topic = t
		}
		if s := strings.TrimSpace(req.MetricBinding.Source); s != "" {
			if strings.ContainsAny(s, "<>\"'`\r\n\x00") || len(s) > 160 {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   "metricBinding.source",
					Message: "metricBinding.source exceeds 160 chars or contains disallowed characters",
				}
			}
			rtBinding.Source = s
		}
	}

	cardStroke := pal.Border
	if statusLevel != "normal" {
		cardStroke = activeColor
	}

	var (
		cardID, gaugeID, titleID, badgeID, tracerID scene.StringID
		grpID                                        scene.StringID
		opName                                       = "created"
		warnings                                     []string
	)

	if found {
		opName = "updated"
		grpID = existingGrp.ID
		cardID = existingGrp.Slots["card"].ID
		gaugeID = existingGrp.Slots["gauge"].ID
		titleID = existingGrp.Slots["title"].ID
		badgeID = existingGrp.Slots["statusBadge"].ID
		tracerID = existingGrp.Slots["tracer"].ID

		if lockErr := checkAppletGroupUnlocked(sc, existingGrp); lockErr != nil {
			return nil, lockErr
		}

		var recreated []scene.GroupMember
		// Update card node if present, otherwise recreate slot cleanly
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

		if _, ok := sc.GetLiteEffect(gaugeID); ok {
			if _, err := sc.UpdateLiteEffect(gaugeID, map[string]any{
				"variant":       gaugeStyle,
				"x":             cx,
				"y":             gaugeY,
				"width":         gaugeW,
				"height":        gaugeH,
				"value":         cpu,
				"minValue":      0.0,
				"maxValue":      100.0,
				"color":         pal.OK,
				"bgColor":       pal.Bg,
				"useThresholds": true,
				"warnThreshold": warn,
				"warnColor":     pal.Warn,
				"critThreshold": crit,
				"critColor":     pal.Crit,
				"thresholds":    thresholds,
				"unit":          "%",
				"labelText":     "CPU",
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating gauge %s: %v", gaugeID, err)}
			}
		} else {
			cpuCopy, minV, maxV, warnCopy, critCopy := cpu, 0.0, 100.0, warn, crit
			gauge := sc.CreateLiteEffect(scene.LiteEffect{
				Name:          instanceName + "-gauge",
				Kind:          "gauge-lite",
				Variant:       gaugeStyle,
				X:             cx,
				Y:             gaugeY,
				Width:         gaugeW,
				Height:        gaugeH,
				Color:         pal.OK,
				BgColor:       pal.Bg,
				Opacity:       1.0,
				Value:         &cpuCopy,
				MinValue:      &minV,
				MaxValue:      &maxV,
				UseThresholds: true,
				WarnThreshold: &warnCopy,
				WarnColor:     pal.Warn,
				CritThreshold: &critCopy,
				CritColor:     pal.Crit,
				Thresholds:    thresholds,
				Unit:          "%",
				LabelText:     "CPU",
			})
			gaugeID = gauge.ID
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: gaugeID})
			warnings = append(warnings, fmt.Sprintf("recreated missing gauge slot as %q", gaugeID))
		}

		if _, ok := sc.GetLiteEffect(titleID); ok {
			if _, err := sc.UpdateLiteEffect(titleID, map[string]any{
				"x":         cx,
				"y":         headerY,
				"width":     math.Round(w * 0.86),
				"height":    math.Round(titleFontSize * 1.6),
				"color":     pal.Text,
				"fontSize":  titleFontSize,
				"labelText": serverName,
			}); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating title %s: %v", titleID, err)}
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
				Height:     math.Round(titleFontSize * 1.6),
				Color:      pal.Text,
				BgOpacity:  &zeroOp,
				Opacity:    1.0,
				FontSize:   titleFontSize,
				FontWeight: "700",
				LabelText:  serverName,
			})
			titleID = title.ID
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: titleID})
			warnings = append(warnings, fmt.Sprintf("recreated missing title slot as %q", titleID))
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
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: badgeID})
			warnings = append(warnings, fmt.Sprintf("recreated missing statusBadge slot as %q", badgeID))
		}

		tracerOp := 0.92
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
			recreated = append(recreated, scene.GroupMember{Type: scene.SelectionLite, ID: tracerID})
			warnings = append(warnings, fmt.Sprintf("recreated missing tracer slot as %q", tracerID))
		}
		if len(recreated) > 0 {
			if _, err := sc.AddGroupMembers(grpID, recreated); err != nil {
				return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("reattaching recreated cpu applet slots: %v", err)}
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

		cpuCopy := cpu
		minV := 0.0
		maxV := 100.0
		warnCopy := warn
		critCopy := crit
		gauge := sc.CreateLiteEffect(scene.LiteEffect{
			Name:          instanceName + "-gauge",
			Kind:          "gauge-lite",
			Variant:       gaugeStyle,
			X:             cx,
			Y:             gaugeY,
			Width:         gaugeW,
			Height:        gaugeH,
			Color:         pal.OK,
			BgColor:       pal.Bg,
			Opacity:       1.0,
			Value:         &cpuCopy,
			MinValue:      &minV,
			MaxValue:      &maxV,
			UseThresholds: true,
			WarnThreshold: &warnCopy,
			WarnColor:     pal.Warn,
			CritThreshold: &critCopy,
			CritColor:     pal.Crit,
			Thresholds:    thresholds,
			Unit:          "%",
			LabelText:     "CPU",
		})
		gaugeID = gauge.ID

		zeroOp := 0.0
		title := sc.CreateLiteEffect(scene.LiteEffect{
			Name:       instanceName + "-title",
			Kind:       "text-lite",
			Variant:    "none",
			X:          cx,
			Y:          headerY,
			Width:      math.Round(w * 0.86),
			Height:     math.Round(titleFontSize * 1.6),
			Color:      pal.Text,
			BgOpacity:  &zeroOp,
			Opacity:    1.0,
			FontSize:   titleFontSize,
			FontWeight: "700",
			LabelText:  serverName,
		})
		titleID = title.ID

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
		tracerOp := 0.92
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

		members := []scene.GroupMember{
			{Type: scene.SelectionNode, ID: cardID},
			{Type: scene.SelectionLite, ID: gaugeID},
			{Type: scene.SelectionLite, ID: titleID},
			{Type: scene.SelectionLite, ID: badgeID},
			{Type: scene.SelectionLite, ID: tracerID},
		}
		grp, err := sc.CreateGroup(instanceName, members)
		if err != nil {
			return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("creating applet group: %v", err)}
		}
		grpID = grp.ID
	}

	slots := map[string]scene.GroupMember{
		"card":        {Type: scene.SelectionNode, ID: cardID},
		"gauge":       {Type: scene.SelectionLite, ID: gaugeID},
		"title":       {Type: scene.SelectionLite, ID: titleID},
		"statusBadge": {Type: scene.SelectionLite, ID: badgeID},
		"tracer":      {Type: scene.SelectionLite, ID: tracerID},
	}
	storedParams := make(map[string]any, len(p))
	for k, v := range p {
		storedParams[k] = v
	}
	meta := map[string]any{
		"appletId":        cpuServerStatusAppletID,
		"appletVersion":   "1.0.0",
		"appletInstance":  instanceName,
		"appletParams":    storedParams,
		"statusLevel":     statusLevel,
		"statusLabel":     statusLabel,
		"cpuPercent":      cpu,
		"serverName":      serverName,
		"warnThreshold":   warn,
		"critThreshold":   crit,
		"theme":           themeName,
		"gaugeStyle":      gaugeStyle,
		"animated":        animated,
		"dtMetricBinding": rtBinding,
	}
	updatedGrp, err := sc.SetGroupExtensionMetadata(grpID, slots, meta, &statusLevel)
	if err != nil {
		return nil, &AppletError{Code: ErrCodeExecutionFailed, Message: fmt.Sprintf("updating group metadata: %v", err)}
	}
	grpDisplayName := strings.TrimSpace(updatedGrp.Name)
	if grpDisplayName == "" {
		grpDisplayName = instanceName
	}

	// Synchronize semantic group property mappings so widget packages & DT manifests expose applet controls
	mappings := []scene.GroupPropertyMapping{
		{
			Alias:       "cpu",
			Label:       "CPU Utilisation",
			Type:        "number",
			Default:     cpu,
			Min:         f64Ptr(0),
			Max:         f64Ptr(100),
			Step:        f64Ptr(1),
			Unit:        "%",
			Description: "Bound CPU utilisation percentage",
			Targets: []scene.GroupTargetBinding{
				{MemberType: scene.SelectionLite, MemberID: gaugeID, Property: "value"},
			},
		},
		{
			Alias:       "server",
			Label:       "Server Name",
			Type:        "text",
			Default:     serverName,
			Description: "Server display heading",
			Targets: []scene.GroupTargetBinding{
				{MemberType: scene.SelectionLite, MemberID: titleID, Property: "text"},
			},
		},
		{
			Alias:       "status",
			Label:       "Status Badge",
			Type:        "text",
			Default:     statusLabel,
			Description: "Evaluated status badge label",
			Targets: []scene.GroupTargetBinding{
				{MemberType: scene.SelectionLite, MemberID: badgeID, Property: "text"},
			},
		},
		{
			Alias:       "animated",
			Label:       "Animate Status Tracer",
			Type:        "boolean",
			Default:     animated,
			Description: "Starts or pauses the status perimeter animation",
			Targets: []scene.GroupTargetBinding{
				{MemberType: scene.SelectionLite, MemberID: tracerID, Property: "play"},
			},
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
		AppletID:          cpuServerStatusAppletID,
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
			"gauge":       string(gaugeID),
			"title":       string(titleID),
			"statusBadge": string(badgeID),
			"tracer":      string(tracerID),
		},
		Outputs: map[string]any{
			"statusLevel":      statusLevel,
			"statusLabel":      statusLabel,
			"activeColor":      activeColor,
			"cpuPercent":       cpu,
			"serverName":       serverName,
			"warnThreshold":    warn,
			"critThreshold":    crit,
			"width":            w,
			"height":           h,
			"theme":            themeName,
			"animated":         animated,
			"dtSafeCompatible": true,
			"metricBinding":    rtBinding,
		},
		Revision: sc.Revision(),
		Warnings: warnings,
	}, nil
}
