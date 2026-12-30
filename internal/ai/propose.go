package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
)

// SelectedObjectRef describes a currently selected Studio object for selection-aware editing.
type SelectedObjectRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Text string `json:"text,omitempty"`
}

// ProposalRequest asks the AI layer to produce a validated Stage 21 v1.0.0 Plan
// without mutating the scene.
type ProposalRequest struct {
	Prompt                string              `json:"prompt"`
	IncludeSceneContext   bool                `json:"includeSceneContext"`
	SceneContextSummary   string              `json:"sceneContextSummary,omitempty"`
	SelectedObjects       []SelectedObjectRef `json:"selectedObjects,omitempty"`
	BaseRevision          int64               `json:"baseRevision"`
	ExplicitRemoteConsent bool                `json:"explicitRemoteConsent"`
}

// ProposalResponse returns a Go-validated Plan and categorized DiffPreview for explicit human approval.
type ProposalResponse struct {
	Plan         *engineai.Plan             `json:"plan"`
	Validation   engineai.ValidationResult  `json:"validation"`
	Source       string                     `json:"source"` // "offline_deterministic", "local_provider", "remote_provider"
	Model        string                     `json:"model,omitempty"`
	BaseRevision int64                      `json:"baseRevision"`
	ContextSent  bool                       `json:"contextSent"`
	Applied      bool                       `json:"applied"` // Always false on proposal generation
}

const proposalSystemPrompt = `You are the Stage 21-M2 Scene Authoring Planner for SVG Animator Studio.
Return ONLY a single valid JSON object conforming strictly to schemaVersion "1.0.0" and mode "proposal".
Do NOT include markdown fences, commentary, or extra JSON fields.
Allowed action types:
- node.create, node.update, node.delete
- flow.create, flow.update, flow.delete
- glow.create, glow.update, glow.delete
- ripple.create, ripple.update, ripple.delete
- lite.create, lite.update, lite.delete
- group.create, group.update, group.delete
- applet.invoke
- camera.update, optics.update, canvas.update
- presentation.configure, presentation.slide.add
Schema:
{
  "schemaVersion": "1.0.0",
  "mode": "proposal",
  "summary": "Short human-readable summary",
  "actions": [
    {"type": "node.create", "description": "Add Gateway", "params": {"shape": "rounded", "text": "Gateway", "x": 50, "y": 50, "width": 160, "height": 72, "fill": "#1e293b", "stroke": "#38bdf8", "textColor": "#f8fafc"}},
    {"type": "flow.create", "description": "Connect nodes", "params": {"from": "$ref:0", "to": "$ref:1", "color": "#38bdf8", "speed": 2.0}}
  ]
}
Parameter conventions:
- canvas.update: emit this FIRST whenever the user mentions specific widget or canvas dimensions (e.g. "240 × 240 gauge", "240 × 64 button", "240 × 80 widget") so width and height match those exact pixel dimensions (minimum 20x20); optional bgColor hex string (e.g. "#0b1222").
- node.create / node.update: x and y are canvas percentages 0..100 (50, 50 is exact center); width and height are pixels; shape is rounded|pill|rect|circle|diamond|hex; colours MUST match user styling (e.g. dark-blue fill "#0f172a"/"#1e293b", gold stroke/text "#f5c542"); animation MUST be a plain string (none|pulse-border|breathe|float|glow — NEVER an object).
- lite.create: kind is gauge-lite|perimeter-tracer|pulse|flash|radar-lite|text-lite|oscilloscope-lite|flow-lite. x and y are center PIXELS inside the canvas (e.g. canvasWidth/2, canvasHeight/2 for exact center); width and height are pixels (fit comfortably inside the canvas, e.g. 200x200 inside a 240x240 canvas).
  - For gauge-lite: variant is ring|hbar|vbar|segmented|level ("ring" for circular); value (number), minValue (0), maxValue (100), unit ("%" etc.), labelText (short label e.g. "CORE CPU"), color (active arc/bar hex e.g. gold "#f5c542"), bgColor (track hex e.g. dark-blue "#1e293b"), strokeWidth (10..14), showGuide (true).
  - For text-lite: text, variant (none|rect|rounded|pill|curved), color (text hex), bgColor, borderColor, fontSize, textAnim (none|fade|flash|typewriter|ticker-h|ticker-v|slide|scramble).
  - For radar-lite: variant (single|multi|fading-ping), rings (1..6), color, speed (seconds).
  - For oscilloscope-lite: variant (ecg|sine|square|triangle|sawtooth|polyline|bezier), playbackMode (static|animated|sampled), color, speed.
  - For perimeter-tracer / pulse / flash: color, speed (seconds), play (true).
- applet.invoke: invoke a compiled Go engineering applet (cpu-server-status|network-link-status|server-rack-status) with params: {"appletId": "...", "mode": "upsert|create|update", "instanceName": "optional-id", "resizeCanvas": false, "params": {...}}.
  - For cpu-server-status inner params: cpuPercent (0..100), serverName (string), warnThreshold, critThreshold, gaugeStyle ("ring"|"hbar"), x (0..100), y (0..100), width, height, theme ("dark-blue-gold"|"slate-cyan"|"emerald-ops"|"crimson-alert"|"custom"), animated (bool).
  - For network-link-status inner params: linkName (string), linkState ("online"|"degraded"|"offline"), utilizationPercent (0..100), bandwidthLabel (string), warnThreshold, critThreshold, x (0..100), y (0..100), width, height, theme ("slate-cyan"|"dark-blue-gold"|"emerald-ops"|"crimson-alert"|"custom"), animated (bool).
  - For server-rack-status inner params: rackId (string), slotCount (2..8), slotStates (comma-separated "ok,warn,crit,offline"), overallLoadPercent (0..100), x (0..100), y (0..100), width, height, theme ("dark-blue-gold"|"slate-cyan"|"emerald-ops"|"crimson-alert"|"custom"), animated (bool).
Use $ref:<actionIndex> to reference an object created by an earlier action in the same plan. Never include scripts, HTML, event handlers, or shell commands.`

// ProposePlan queries the configured OpenAI-compatible provider, extracts JSON,
// and validates it strictly through pkg/engine/ai.ParseAndValidatePlan.
func (p *OpenAICompatibleProvider) ProposePlan(ctx context.Context, req ProposalRequest) (ProposalResponse, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return ProposalResponse{}, fmt.Errorf("prompt is required")
	}
	if len(prompt) > MaxQuestionLength {
		return ProposalResponse{}, fmt.Errorf("prompt exceeds maximum length of %d characters", MaxQuestionLength)
	}
	if err := ValidateEndpointURL(p.Config.EndpointURL); err != nil {
		return ProposalResponse{}, err
	}

	isRemote := IsRemoteEndpoint(p.Config.EndpointURL)
	hasSceneSummary := req.IncludeSceneContext && strings.TrimSpace(req.SceneContextSummary) != ""
	hasSelection := len(req.SelectedObjects) > 0
	hasContext := hasSceneSummary || hasSelection
	contextSent := false

	var userParts []string
	if hasContext {
		if isRemote && (!p.Config.RemoteConsentGranted || !req.ExplicitRemoteConsent) {
			return ProposalResponse{}, ErrRemoteConsentRequired
		}
		// C-SEC-02: Enforce AllowContextSharing server-side and cap marshaled SelectedObjects
		// to MaxContextSummaryLen so scene/selection metadata is never leaked or unbounded.
		if p.Config.AllowContextSharing {
			if hasSceneSummary {
				ctxStr := strings.TrimSpace(req.SceneContextSummary)
				if len(ctxStr) > MaxContextSummaryLen {
					ctxStr = ctxStr[:MaxContextSummaryLen]
				}
				userParts = append(userParts, "Current scene summary:\n"+ctxStr)
				contextSent = true
			}
			if hasSelection {
				selBytes, _ := json.Marshal(req.SelectedObjects)
				selStr := string(selBytes)
				if len(selStr) > MaxContextSummaryLen {
					selStr = selStr[:MaxContextSummaryLen]
				}
				userParts = append(userParts, "Currently selected objects:\n"+selStr)
				contextSent = true
			}
		}
	}
	userParts = append(userParts, "User request:\n"+prompt)

	modelName := strings.TrimSpace(p.Config.Model)
	if modelName == "" {
		modelName = "llama3.2"
	}

	payload := map[string]any{
		"model": modelName,
		"messages": []map[string]string{
			{"role": "system", "content": proposalSystemPrompt},
			{"role": "user", "content": strings.Join(userParts, "\n\n")},
		},
		"response_format": map[string]string{"type": "json_object"},
		"temperature":     0.1,
		"max_tokens":      1500,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return ProposalResponse{}, err
	}

	endpoint := strings.TrimRight(p.Config.EndpointURL, "/") + "/chat/completions"
	timeout := time.Duration(p.Config.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = DefaultTimeoutSec * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return ProposalResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(p.APIKey) != "" {
		httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(p.APIKey))
	}

	client := p.Client
	if client == nil {
		client = NewSafeHTTPClient(timeout)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return ProposalResponse{}, fmt.Errorf("AI proposal request failed: %w", err)
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, MaxProviderRespBytes+1)
	rawResp, err := io.ReadAll(limited)
	if err != nil {
		return ProposalResponse{}, fmt.Errorf("reading AI proposal response: %w", err)
	}
	if len(rawResp) > MaxProviderRespBytes {
		return ProposalResponse{}, fmt.Errorf("AI provider response exceeded %d bytes safety limit", MaxProviderRespBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ProposalResponse{}, fmt.Errorf("AI provider returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rawResp, &parsed); err != nil {
		return ProposalResponse{}, fmt.Errorf("malformed JSON from AI provider: %w", err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return ProposalResponse{}, fmt.Errorf("AI provider returned an empty proposal")
	}

	jsonCandidate := extractJSONPayload(parsed.Choices[0].Message.Content)
	plan, valRes, valErr := engineai.ParseAndValidatePlan([]byte(jsonCandidate))
	if valErr != nil || !valRes.Valid {
		return ProposalResponse{
			Plan:         plan,
			Validation:   valRes,
			BaseRevision: req.BaseRevision,
			ContextSent:  contextSent,
			Applied:      false,
		}, fmt.Errorf("AI provider returned an invalid or unsafe plan: %v", valErr)
	}

	src := "local_provider"
	if isRemote {
		src = "remote_provider"
	}
	usedModel := parsed.Model
	if usedModel == "" {
		usedModel = modelName
	}
	return ProposalResponse{
		Plan:         plan,
		Validation:   valRes,
		Source:       src,
		Model:        usedModel,
		BaseRevision: req.BaseRevision,
		ContextSent:  contextSent,
		Applied:      false,
	}, nil
}

// OfflineProposePlan builds a deterministic, Go-validated Stage 21 v1.0.0 proposal
// completely offline when AI is disabled/unconfigured, supporting both new diagram
// creation and selection-aware editing of existing nodes and groups.
func OfflineProposePlan(req ProposalRequest) ProposalResponse {
	q := strings.ToLower(strings.TrimSpace(req.Prompt))
	var actions []engineai.Action
	summary := "Offline deterministic scene proposal"

	// 1. Selection-aware editing if user selected objects
	if len(req.SelectedObjects) > 0 && (strings.Contains(q, "select") || strings.Contains(q, "highlight") || strings.Contains(q, "pulse") || strings.Contains(q, "rename") || strings.Contains(q, "color") || strings.Contains(q, "colour") || strings.Contains(q, "delete") || strings.Contains(q, "remove") || strings.Contains(q, "move")) {
		summary = fmt.Sprintf("Edit %d selected object(s) based on request", len(req.SelectedObjects))
		for _, sel := range req.SelectedObjects {
			switch strings.ToLower(sel.Type) {
			case "group":
				if strings.Contains(q, "delete") || strings.Contains(q, "remove") {
					actions = append(actions, engineai.Action{
						Type:        engineai.ActionGroupDelete,
						Target:      sel.ID,
						Description: fmt.Sprintf("Delete selected group %s", sel.ID),
						Params:      map[string]any{"deleteMembers": false},
					})
				} else {
					params := map[string]any{}
					if strings.Contains(q, "move") {
						params["deltaX"] = float64(5)
						params["deltaY"] = float64(0)
					} else {
						params["name"] = "Highlighted Group"
					}
					actions = append(actions, engineai.Action{
						Type:        engineai.ActionGroupUpdate,
						Target:      sel.ID,
						Description: fmt.Sprintf("Update selected group %s", sel.ID),
						Params:      params,
					})
				}
			default: // node
				if strings.Contains(q, "delete") || strings.Contains(q, "remove") {
					actions = append(actions, engineai.Action{
						Type:        engineai.ActionNodeDelete,
						Target:      sel.ID,
						Description: fmt.Sprintf("Delete selected node %s", sel.ID),
					})
				} else {
					params := map[string]any{"stroke": "#22c55e"}
					if strings.Contains(q, "pulse") || strings.Contains(q, "animate") || strings.Contains(q, "highlight") {
						params["animation"] = "pulse-border"
						params["animDur"] = float64(2.0)
					}
					if strings.Contains(q, "red") || strings.Contains(q, "alert") {
						params["stroke"] = "#f85149"
						params["fill"] = "#3b1219"
					} else if strings.Contains(q, "blue") {
						params["stroke"] = "#38bdf8"
						params["fill"] = "#0f172a"
					}
					actions = append(actions, engineai.Action{
						Type:        engineai.ActionNodeUpdate,
						Target:      sel.ID,
						Description: fmt.Sprintf("Update selected node %s styling & animation", sel.ID),
						Params:      params,
					})
				}
			}
		}
	}

	// 2. Standalone Gauge / Meter widget creation (deterministic offline support)
	isDiagramPrompt := strings.Contains(q, "network") || strings.Contains(q, "flow") || strings.Contains(q, "diagram") || strings.Contains(q, "server") || strings.Contains(q, "architecture")
	if len(actions) == 0 && (strings.Contains(q, "gauge") || strings.Contains(q, "meter") || (strings.Contains(q, "cpu") && !isDiagramPrompt)) {
		cw, ch := parseRequestedCanvasSize(req.Prompt)
		hasCanvasResize := cw > 0 && ch > 0
		if !hasCanvasResize {
			cw, ch = 240, 240
		}
		variant := "ring"
		if strings.Contains(q, "horizontal") || strings.Contains(q, "hbar") {
			variant = "hbar"
		} else if strings.Contains(q, "vertical") || strings.Contains(q, "vbar") {
			variant = "vbar"
		} else if strings.Contains(q, "segment") {
			variant = "segmented"
		} else if strings.Contains(q, "level") {
			variant = "level"
		}
		val, unit := parseGaugeValueAndUnit(req.Prompt)
		labelText := parseRequestedLabel(req.Prompt)
		if labelText == "" && strings.Contains(q, "cpu") {
			labelText = "CPU"
		}
		accentCol := "#38bdf8"
		trackCol := "#1e293b"
		canvasBg := "#0b1222"
		if strings.Contains(q, "gold") || strings.Contains(q, "amber") {
			accentCol = "#f5c542"
		} else if strings.Contains(q, "green") {
			accentCol = "#22c55e"
		} else if strings.Contains(q, "red") {
			accentCol = "#ef4444"
		}
		if strings.Contains(q, "dark-blue") || strings.Contains(q, "dark blue") || strings.Contains(q, "navy") {
			trackCol = "#1e293b"
			canvasBg = "#0b1222"
		}
		gaugeW := cw * 0.84
		gaugeH := ch * 0.84
		if variant == "ring" {
			side := gaugeW
			if gaugeH < side {
				side = gaugeH
			}
			gaugeW, gaugeH = side, side
		}
		summary = fmt.Sprintf("Create %g × %g %s gauge (%g%s%s)", cw, ch, variant, val, unit, func() string {
			if labelText != "" {
				return ", " + labelText
			}
			return ""
		}())
		liteParams := map[string]any{
			"kind":        "gauge-lite",
			"variant":     variant,
			"name":        "gauge-1",
			"value":       val,
			"minValue":    float64(0),
			"maxValue":    float64(100),
			"unit":        unit,
			"labelText":   labelText,
			"color":       accentCol,
			"bgColor":     trackCol,
			"strokeWidth": float64(12),
			"showGuide":   true,
			"width":       gaugeW,
			"height":      gaugeH,
		}
		if hasCanvasResize {
			actions = append(actions, engineai.Action{
				Type:        engineai.ActionCanvasUpdate,
				Description: fmt.Sprintf("Set canvas size to %gx%g px", cw, ch),
				Params:      map[string]any{"width": cw, "height": ch, "bgColor": canvasBg},
			})
			liteParams["x"] = cw / 2.0
			liteParams["y"] = ch / 2.0
		} else {
			summary = fmt.Sprintf("Create %s gauge (%g%s%s)", variant, val, unit, func() string {
				if labelText != "" {
					return ", " + labelText
				}
				return ""
			}())
		}
		actions = append(actions, engineai.Action{
			Type:        engineai.ActionLiteCreate,
			Description: "Create gauge widget",
			Params:      liteParams,
		})
	}

	// 3. Network / Architecture / Flow creation
	if len(actions) == 0 && (strings.Contains(q, "network") || strings.Contains(q, "flow") || strings.Contains(q, "diagram") || strings.Contains(q, "server") || strings.Contains(q, "architecture")) {
		summary = "Create 3-node animated network diagram with data flows and pulse indicator"
		actions = []engineai.Action{
			{Type: engineai.ActionNodeCreate, Description: "Create Client node", Params: map[string]any{"shape": "rounded", "text": "Client", "x": float64(20), "y": float64(50), "width": float64(150), "height": float64(68), "fill": "#0f172a", "stroke": "#38bdf8"}},
			{Type: engineai.ActionNodeCreate, Description: "Create API Gateway node", Params: map[string]any{"shape": "rounded", "text": "API Gateway", "x": float64(50), "y": float64(50), "width": float64(170), "height": float64(68), "fill": "#1e293b", "stroke": "#a855f7", "animation": "pulse-border"}},
			{Type: engineai.ActionNodeCreate, Description: "Create Database node", Params: map[string]any{"shape": "cylinder", "text": "Database", "x": float64(80), "y": float64(50), "width": float64(150), "height": float64(72), "fill": "#0f172a", "stroke": "#22c55e"}},
			{Type: engineai.ActionFlowCreate, Description: "Add animated flow Client -> API Gateway", Params: map[string]any{"from": "$ref:0", "to": "$ref:1", "color": "#38bdf8", "speed": float64(2.0)}},
			{Type: engineai.ActionFlowCreate, Description: "Add animated flow API Gateway -> Database", Params: map[string]any{"from": "$ref:1", "to": "$ref:2", "color": "#22c55e", "speed": float64(2.2)}},
		}
	}

	// 4. Camera / Zoom / Animation enhancement
	if strings.Contains(q, "zoom") || strings.Contains(q, "camera") || strings.Contains(q, "ken burns") {
		if len(actions) == 0 {
			summary = "Add smooth Ken Burns camera zoom animation"
		}
		actions = append(actions, engineai.Action{
			Type:        engineai.ActionCameraUpdate,
			Description: "Enable smooth Ken Burns zoom (1.0x -> 1.2x over 6s)",
			Params:      map[string]any{"motion": "ken-burns", "startZoom": float64(1.0), "endZoom": float64(1.2), "camDuration": float64(6.0), "camLoop": "once"},
		})
	}

	// 5. Default fallback: create an animated callout node + pulse
	if len(actions) == 0 {
		summary = "Create an editable animated callout node with low-load pulse effect"
		actions = []engineai.Action{
			{Type: engineai.ActionNodeCreate, Description: "Create editable Callout node", Params: map[string]any{"shape": "rounded", "text": "Key Highlight", "x": float64(50), "y": float64(50), "width": float64(180), "height": float64(72), "fill": "#1e293b", "stroke": "#38bdf8", "animation": "pulse-border"}},
			{Type: engineai.ActionLiteCreate, Description: "Add low-load pulse accent", Params: map[string]any{"kind": "pulse", "color": "#38bdf8", "speed": float64(2.0)}},
		}
	}

	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       summary,
		Actions:       actions,
	}
	valRes := engineai.ValidatePlan(plan)
	return ProposalResponse{
		Plan:         plan,
		Validation:   valRes,
		Source:       "offline_deterministic",
		BaseRevision: req.BaseRevision,
		ContextSent:  false,
		Applied:      false,
	}
}

var (
	reCanvasDims  = regexp.MustCompile(`(?i)\b(\d{2,4})\s*(?:x|×|\*)\s*(\d{2,4})\b`)
	rePercentVal  = regexp.MustCompile(`(-?\d+(?:\.\d+)?)\s*%`)
	reLabelClause = regexp.MustCompile(`(?i)\blabell?ed\s+(?:"([^"]+)"|'([^']+)'|([^,"'.;\n]+))`)
)

func parseRequestedCanvasSize(prompt string) (float64, float64) {
	m := reCanvasDims.FindStringSubmatch(prompt)
	if len(m) != 3 {
		return 0, 0
	}
	w, err1 := strconv.ParseFloat(m[1], 64)
	h, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil || w < 20 || w > 3840 || h < 20 || h > 3840 {
		return 0, 0
	}
	return w, h
}

func parseGaugeValueAndUnit(prompt string) (float64, string) {
	if m := rePercentVal.FindStringSubmatch(prompt); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			return v, "%"
		}
	}
	return 65, "%"
}

func parseRequestedLabel(prompt string) string {
	if m := reLabelClause.FindStringSubmatch(prompt); len(m) == 4 {
		for _, grp := range m[1:] {
			if strings.TrimSpace(grp) != "" {
				return strings.TrimSpace(grp)
			}
		}
	}
	return ""
}

func extractJSONPayload(content string) string {
	s := strings.TrimSpace(content)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
	}
	s = strings.TrimSpace(s)
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		s = s[start : end+1]
	}
	return stripJSONCommentsAndTrailingCommas(s)
}

// stripJSONCommentsAndTrailingCommas removes JS-style // and /* */ comments
// and stray trailing commas outside JSON string literals, which local LLMs
// occasionally emit even when instructed to output strict JSON.
func stripJSONCommentsAndTrailingCommas(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	inStr := false
	escaped := false
	n := len(s)
	for i := 0; i < n; i++ {
		c := s[i]
		if inStr {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out.WriteByte(c)
			continue
		}
		// Line comment: // ... \n
		if c == '/' && i+1 < n && s[i+1] == '/' {
			i += 2
			for i < n && s[i] != '\n' {
				i++
			}
			if i < n && s[i] == '\n' {
				out.WriteByte('\n')
			}
			continue
		}
		// Block comment: /* ... */
		if c == '/' && i+1 < n && s[i+1] == '*' {
			i += 2
			for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			i++ // skip closing '/'
			continue
		}
		out.WriteByte(c)
	}

	// Second pass: drop trailing commas immediately before '}' or ']' outside strings
	clean := out.String()
	var final strings.Builder
	final.Grow(len(clean))
	inStr = false
	escaped = false
	m := len(clean)
	for i := 0; i < m; i++ {
		c := clean[i]
		if inStr {
			final.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			final.WriteByte(c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < m && (clean[j] == ' ' || clean[j] == '\t' || clean[j] == '\r' || clean[j] == '\n') {
				j++
			}
			if j < m && (clean[j] == '}' || clean[j] == ']') {
				continue
			}
		}
		final.WriteByte(c)
	}
	return final.String()
}
