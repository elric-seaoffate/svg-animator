// Package ai defines the Go-authoritative, versioned AI authoring command schema,
// strict validation rules, resource limits, and scene-diff preview builder for Stage 21.
//
// This package is pure Go with no OS or network dependencies so it compiles cleanly
// for both native Go servers and the browser WebAssembly engine.
package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
)

var (
	appletParamValidatorMu sync.RWMutex
	appletParamValidatorFn func(appletID string, params map[string]any) error
)

// RegisterAppletParamValidator registers an optional compiled applet validator hook
// so AI proposals validate appletId existence and typed applet parameters before execution.
func RegisterAppletParamValidator(fn func(appletID string, params map[string]any) error) {
	appletParamValidatorMu.Lock()
	defer appletParamValidatorMu.Unlock()
	appletParamValidatorFn = fn
}

const (
	// SchemaVersion is the current supported AI authoring plan contract version.
	SchemaVersion = "1.0.0"

	// Resource and safety limits protecting Studio against malformed or abusive AI output.
	MaxPlanBytes        = 256 * 1024 // 256 KiB raw JSON ceiling
	MaxActionsPerPlan   = 50
	MaxSlidesPerPlan    = 20
	MaxSummaryLength    = 1000
	MaxGuidanceLength   = 16000
	MaxStringParamLen   = 2000
	MaxTargetIDLen      = 128
	MaxParamKeys        = 40
	MaxParamNesting     = 6
	MinCanvasDimension  = 20.0
	MaxCanvasDimension  = 4096.0
)

// PlanMode distinguishes read-only Studio guidance from structured scene proposals.
type PlanMode string

const (
	ModeGuidance PlanMode = "guidance"
	ModeProposal PlanMode = "proposal"
)

// ActionType enumerates the strictly allowlisted Studio scene operations.
// Arbitrary OS commands, filesystem operations, and raw script execution are never permitted.
type ActionType string

const (
	ActionNodeCreate              ActionType = "node.create"
	ActionNodeUpdate              ActionType = "node.update"
	ActionNodeDelete              ActionType = "node.delete"
	ActionFlowCreate              ActionType = "flow.create"
	ActionFlowUpdate              ActionType = "flow.update"
	ActionFlowDelete              ActionType = "flow.delete"
	ActionGlowCreate              ActionType = "glow.create"
	ActionGlowUpdate              ActionType = "glow.update"
	ActionGlowDelete              ActionType = "glow.delete"
	ActionRippleCreate            ActionType = "ripple.create"
	ActionRippleUpdate            ActionType = "ripple.update"
	ActionRippleDelete            ActionType = "ripple.delete"
	ActionLiteCreate              ActionType = "lite.create"
	ActionLiteUpdate              ActionType = "lite.update"
	ActionLiteDelete              ActionType = "lite.delete"
	ActionGroupCreate             ActionType = "group.create"
	ActionGroupUpdate             ActionType = "group.update"
	ActionGroupDelete             ActionType = "group.delete"
	ActionCameraUpdate            ActionType = "camera.update"
	ActionOpticsUpdate            ActionType = "optics.update"
	ActionCanvasUpdate            ActionType = "canvas.update"
	ActionPresentationConfigure   ActionType = "presentation.configure"
	ActionPresentationSlideAdd    ActionType = "presentation.slide.add"
	ActionPresentationSlideUpdate ActionType = "presentation.slide.update"
	ActionPresentationSlideDelete ActionType = "presentation.slide.delete"
	ActionAppletInvoke            ActionType = "applet.invoke"
)

var allowedActions = map[ActionType]bool{
	ActionNodeCreate:              true,
	ActionNodeUpdate:              true,
	ActionNodeDelete:              true,
	ActionFlowCreate:              true,
	ActionFlowUpdate:              true,
	ActionFlowDelete:              true,
	ActionGlowCreate:              true,
	ActionGlowUpdate:              true,
	ActionGlowDelete:              true,
	ActionRippleCreate:            true,
	ActionRippleUpdate:            true,
	ActionRippleDelete:            true,
	ActionLiteCreate:              true,
	ActionLiteUpdate:              true,
	ActionLiteDelete:              true,
	ActionGroupCreate:             true,
	ActionGroupUpdate:             true,
	ActionGroupDelete:             true,
	ActionCameraUpdate:            true,
	ActionOpticsUpdate:            true,
	ActionCanvasUpdate:            true,
	ActionPresentationConfigure:   true,
	ActionPresentationSlideAdd:    true,
	ActionPresentationSlideUpdate: true,
	ActionPresentationSlideDelete: true,
	ActionAppletInvoke:            true,
}

var allowedTransitions = map[string]bool{
	"":           true,
	"camera-fly": true,
	"crossfade":  true,
	"slide-left": true,
	"slide-up":   true,
	"zoom-fade":  true,
	"cut":        true,
}

var allowedOpticalPresets = map[string]bool{
	"":                 true,
	"none":             true,
	"spotlight-target": true,
	"tilt-shift":       true,
	"vignette":         true,
	"bloom":            true,
}

var allowedLiteKinds = map[string]bool{
	"perimeter-tracer":  true,
	"pulse":             true,
	"flash":             true,
	"flow-lite":         true,
	"radar-lite":        true,
	"gauge-lite":        true,
	"oscilloscope-lite": true,
	"text-lite":         true,
}

// Plan represents a structured, versioned AI authoring response.
type Plan struct {
	SchemaVersion string   `json:"schemaVersion"`
	Mode          PlanMode `json:"mode"`
	Summary       string   `json:"summary"`
	Guidance      string   `json:"guidance,omitempty"`
	Actions       []Action `json:"actions,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

// Action represents a single allowlisted Studio scene command within a Plan.
type Action struct {
	Type        ActionType     `json:"type"`
	Target      string         `json:"target,omitempty"`
	Description string         `json:"description,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
}

// DiffPreviewItem summarizes a validated action for explicit human review before approval.
type DiffPreviewItem struct {
	Index       int        `json:"index"`
	Type        ActionType `json:"type"`
	Category    string     `json:"category"` // "create", "modify", "delete", "animation"
	Target      string     `json:"target,omitempty"`
	Summary     string     `json:"summary"`
	Destructive bool       `json:"destructive"`
}

// ValidationError describes a single schema or safety violation.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// SlidePreviewItem summarizes a proposed presentation slide for human review before approval.
type SlidePreviewItem struct {
	Index          int     `json:"index"`
	Title          string  `json:"title"`
	Notes          string  `json:"notes,omitempty"`
	TransitionType string  `json:"transitionType"`
	TransitionDur  float64 `json:"transitionDur"`
	HoldDuration   float64 `json:"holdDur"`
	OpticalPreset  string  `json:"opticalPreset,omitempty"`
	CameraSummary  string  `json:"cameraSummary,omitempty"`
}

// PresentationPreview summarizes slide deck metadata extracted from a validated Plan.
type PresentationPreview struct {
	Title                string             `json:"title,omitempty"`
	SlideCount           int                `json:"slideCount"`
	EstimatedDurationSec float64            `json:"estimatedDurationSec"`
	Slides               []SlidePreviewItem `json:"slides,omitempty"`
}

// ValidationResult reports full validation outcomes and the deterministic diff preview.
type ValidationResult struct {
	Valid               bool                 `json:"valid"`
	Errors              []ValidationError    `json:"errors,omitempty"`
	DiffPreview         []DiffPreviewItem    `json:"diffPreview,omitempty"`
	PresentationPreview *PresentationPreview `json:"presentationPreview,omitempty"`
}

// forbiddenSubstrings blocks SVG/HTML/JS injection and unsafe URI schemes in AI strings.
var forbiddenSubstrings = []string{
	"<script",
	"</script",
	"javascript:",
	"vbscript:",
	"data:text/html",
	"<foreignobject",
	"<iframe",
	"<object",
	"<embed",
	"onerror=",
	"onload=",
	"onclick=",
	"onmouseover=",
	"onfocus=",
}

// ParseAndValidatePlan strictly decodes raw JSON (rejecting unknown fields and oversized inputs)
// and validates the resulting Plan against all Stage 21 safety and schema rules.
func ParseAndValidatePlan(raw []byte) (*Plan, ValidationResult, error) {
	if len(raw) == 0 {
		return nil, ValidationResult{
			Valid:  false,
			Errors: []ValidationError{{Field: "plan", Message: "empty plan payload"}},
		}, fmt.Errorf("empty plan payload")
	}
	if len(raw) > MaxPlanBytes {
		msg := fmt.Sprintf("plan payload exceeds maximum size of %d bytes", MaxPlanBytes)
		return nil, ValidationResult{
			Valid:  false,
			Errors: []ValidationError{{Field: "plan", Message: msg}},
		}, fmt.Errorf("%s", msg)
	}

	var plan Plan
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		msg := fmt.Sprintf("malformed or unknown field in plan JSON: %v", err)
		return nil, ValidationResult{
			Valid:  false,
			Errors: []ValidationError{{Field: "plan", Message: msg}},
		}, fmt.Errorf("%s", msg)
	}

	res := ValidatePlan(&plan)
	if !res.Valid {
		return &plan, res, fmt.Errorf("plan validation failed with %d error(s)", len(res.Errors))
	}
	return &plan, res, nil
}

// ValidatePlan enforces schema version, allowlisted action types, resource limits,
// coordinate bounds, and injection protection, and constructs a human-readable DiffPreview.
func ValidatePlan(plan *Plan) ValidationResult {
	var res ValidationResult
	addErr := func(field, msg string) {
		res.Errors = append(res.Errors, ValidationError{Field: field, Message: msg})
	}

	if plan == nil {
		addErr("plan", "plan is nil")
		return res
	}

	if strings.TrimSpace(plan.SchemaVersion) != SchemaVersion {
		addErr("schemaVersion", fmt.Sprintf("unsupported schemaVersion %q (expected %q)", plan.SchemaVersion, SchemaVersion))
	}

	if plan.Mode != ModeGuidance && plan.Mode != ModeProposal {
		addErr("mode", fmt.Sprintf("invalid mode %q (expected %q or %q)", plan.Mode, ModeGuidance, ModeProposal))
	}

	if strings.TrimSpace(plan.Summary) == "" {
		addErr("summary", "summary is required")
	} else if len(plan.Summary) > MaxSummaryLength {
		addErr("summary", fmt.Sprintf("summary exceeds maximum length of %d characters", MaxSummaryLength))
	} else if bad := findForbiddenContent(plan.Summary); bad != "" {
		addErr("summary", fmt.Sprintf("summary contains prohibited content (%s)", bad))
	}

	if len(plan.Guidance) > MaxGuidanceLength {
		addErr("guidance", fmt.Sprintf("guidance exceeds maximum length of %d characters", MaxGuidanceLength))
	} else if bad := findForbiddenContent(plan.Guidance); bad != "" {
		addErr("guidance", fmt.Sprintf("guidance contains prohibited content (%s)", bad))
	}

	if plan.Mode == ModeGuidance && len(plan.Actions) > 0 {
		addErr("actions", "read-only guidance mode must not contain scene mutation actions")
	}

	if len(plan.Actions) > MaxActionsPerPlan {
		addErr("actions", fmt.Sprintf("action count %d exceeds maximum of %d", len(plan.Actions), MaxActionsPerPlan))
	}

	slideCount := 0
	var presPreview *PresentationPreview

	for i, act := range plan.Actions {
		prefix := fmt.Sprintf("actions[%d]", i)
		if !allowedActions[act.Type] {
			addErr(prefix+".type", fmt.Sprintf("action type %q is not in the Studio allowlist", act.Type))
			continue
		}
		if len(act.Target) > MaxTargetIDLen {
			addErr(prefix+".target", fmt.Sprintf("target exceeds maximum length of %d", MaxTargetIDLen))
		}
		if strings.Contains(act.Target, "..") || strings.ContainsAny(act.Target, `/\`) {
			addErr(prefix+".target", "target must be a Studio object identifier, not a filesystem path")
		}
		if requiresTarget(act.Type) && strings.TrimSpace(act.Target) == "" {
			addErr(prefix+".target", fmt.Sprintf("action %q requires a non-empty target identifier", act.Type))
		}
		if len(act.Description) > MaxSummaryLength {
			addErr(prefix+".description", fmt.Sprintf("description exceeds maximum length of %d", MaxSummaryLength))
		} else if bad := findForbiddenContent(act.Description); bad != "" {
			addErr(prefix+".description", fmt.Sprintf("description contains prohibited content (%s)", bad))
		}

		validateParams(prefix+".params", act.Params, 0, addErr)

		if act.Type == ActionCanvasUpdate {
			validateCanvasBounds(prefix+".params", act.Params, addErr)
		}
		if act.Type == ActionLiteCreate && act.Params != nil {
			if rawKind, hasKind := act.Params["kind"]; hasKind {
				kindStr, ok := rawKind.(string)
				trimmed := strings.TrimSpace(kindStr)
				if !ok || trimmed == "" || !allowedLiteKinds[trimmed] {
					addErr(prefix+".params.kind", fmt.Sprintf("unsupported lite effect kind %q", kindStr))
				}
			}
		}
		if act.Type == ActionAppletInvoke {
			validateAppletInvokeParams(prefix+".params", act.Params, addErr)
		}
		if act.Type == ActionPresentationConfigure {
			if presPreview == nil {
				presPreview = &PresentationPreview{}
			}
			if title, ok := act.Params["title"].(string); ok {
				presPreview.Title = title
			}
		}
		if act.Type == ActionPresentationSlideAdd || act.Type == ActionPresentationSlideUpdate {
			if act.Type == ActionPresentationSlideAdd {
				slideCount++
				if slideCount > MaxSlidesPerPlan {
					addErr(prefix, fmt.Sprintf("slide count %d exceeds maximum of %d per plan", slideCount, MaxSlidesPerPlan))
				}
			}
			validateSlideParams(prefix+".params", act.Params, addErr)
			if presPreview == nil {
				presPreview = &PresentationPreview{}
			}
			if act.Type == ActionPresentationSlideAdd {
				item := buildSlidePreviewItem(slideCount, act.Params)
				presPreview.Slides = append(presPreview.Slides, item)
				presPreview.SlideCount = len(presPreview.Slides)
				presPreview.EstimatedDurationSec += item.HoldDuration + item.TransitionDur
			}
		}

		summary := strings.TrimSpace(act.Description)
		if summary == "" {
			if act.Target != "" {
				summary = fmt.Sprintf("%s on %s", act.Type, act.Target)
			} else {
				summary = string(act.Type)
			}
		}
		res.DiffPreview = append(res.DiffPreview, DiffPreviewItem{
			Index:       i,
			Type:        act.Type,
			Category:    categorizeAction(act.Type),
			Target:      act.Target,
			Summary:     summary,
			Destructive: strings.HasSuffix(string(act.Type), ".delete"),
		})
	}

	if presPreview != nil && presPreview.SlideCount > 0 {
		res.PresentationPreview = presPreview
	}

	res.Valid = len(res.Errors) == 0
	return res
}

func validateSlideParams(path string, params map[string]any, addErr func(string, string)) {
	if params == nil {
		return
	}
	if tr, ok := params["transitionType"].(string); ok {
		if !allowedTransitions[strings.ToLower(strings.TrimSpace(tr))] {
			addErr(path+".transitionType", fmt.Sprintf("unsupported transitionType %q", tr))
		}
	}
	if td, ok := params["transitionDur"].(float64); ok {
		if td < 0.1 || td > 10.0 {
			addErr(path+".transitionDur", fmt.Sprintf("transitionDur %.2f out of allowed range [0.1..10.0]", td))
		}
	}
	if hd, ok := params["holdDur"].(float64); ok {
		if hd < 0 || hd > 120.0 {
			addErr(path+".holdDur", fmt.Sprintf("holdDur %.2f out of allowed range [0..120.0]", hd))
		}
	}
	if op, ok := params["opticalPreset"].(string); ok {
		if !allowedOpticalPresets[strings.ToLower(strings.TrimSpace(op))] {
			addErr(path+".opticalPreset", fmt.Sprintf("unsupported opticalPreset %q", op))
		}
	}
	if cam, ok := params["camera"].(map[string]any); ok {
		if z, ok := cam["zoom"].(float64); ok && (z < 0.2 || z > 5.0) {
			addErr(path+".camera.zoom", fmt.Sprintf("camera zoom %.2f out of allowed range [0.2..5.0]", z))
		}
	}
}

func buildSlidePreviewItem(idx int, params map[string]any) SlidePreviewItem {
	item := SlidePreviewItem{
		Index:          idx,
		Title:          fmt.Sprintf("Slide %d", idx),
		TransitionType: "camera-fly",
		TransitionDur:  1.0,
		HoldDuration:   3.5,
	}
	if params == nil {
		return item
	}
	if v, ok := params["title"].(string); ok && strings.TrimSpace(v) != "" {
		item.Title = v
	}
	if v, ok := params["notes"].(string); ok {
		item.Notes = v
	}
	if v, ok := params["transitionType"].(string); ok && strings.TrimSpace(v) != "" {
		item.TransitionType = v
	}
	if v, ok := params["transitionDur"].(float64); ok && v > 0 {
		item.TransitionDur = v
	}
	if v, ok := params["holdDur"].(float64); ok && v > 0 {
		item.HoldDuration = v
	}
	if v, ok := params["opticalPreset"].(string); ok {
		item.OpticalPreset = v
	}
	if cam, ok := params["camera"].(map[string]any); ok {
		mode, _ := cam["mode"].(string)
		zoom, _ := cam["zoom"].(float64)
		tgt, _ := cam["targetId"].(string)
		if tgt != "" {
			item.CameraSummary = fmt.Sprintf("%s -> %s (%.2fx)", mode, tgt, zoom)
		} else if mode != "" {
			item.CameraSummary = fmt.Sprintf("%s (%.2fx)", mode, zoom)
		}
	}
	return item
}

func categorizeAction(t ActionType) string {
	s := string(t)
	if strings.HasSuffix(s, ".delete") {
		return "delete"
	}
	if strings.HasSuffix(s, ".create") || strings.HasSuffix(s, ".add") || t == ActionAppletInvoke {
		return "create"
	}
	if t == ActionCameraUpdate || t == ActionOpticsUpdate || strings.HasPrefix(s, "lite.") || strings.HasPrefix(s, "glow.") || strings.HasPrefix(s, "ripple.") {
		return "animation"
	}
	return "modify"
}

func validateAppletInvokeParams(path string, params map[string]any, addErr func(string, string)) {
	if params == nil {
		addErr(path, "applet.invoke requires params with appletId")
		return
	}
	aid, _ := params["appletId"].(string)
	aid = strings.TrimSpace(aid)
	if aid == "" {
		if alt, ok := params["applet"].(string); ok {
			aid = strings.TrimSpace(alt)
		}
	}
	validSlug := false
	if aid == "" {
		addErr(path+".appletId", "applet.invoke requires non-empty string appletId")
	} else {
		validSlug = true
		for _, r := range aid {
			isAlphaNum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-'
			if !isAlphaNum {
				addErr(path+".appletId", fmt.Sprintf("invalid appletId %q (expected lowercase slug)", aid))
				validSlug = false
				break
			}
		}
	}
	var modeStr string
	if modeRaw, hasMode := params["mode"]; hasMode {
		m, ok := modeRaw.(string)
		m = strings.ToLower(strings.TrimSpace(m))
		if !ok || (m != "" && m != "upsert" && m != "create" && m != "update") {
			addErr(path+".mode", fmt.Sprintf("invalid applet.invoke mode %v (expected upsert, create, or update)", modeRaw))
		} else {
			modeStr = m
		}
	}
	if instRaw, hasInst := params["instanceName"]; hasInst {
		inst, ok := instRaw.(string)
		if !ok || strings.Contains(inst, "..") || strings.ContainsAny(inst, `/\`) || len(strings.TrimSpace(inst)) > 64 {
			addErr(path+".instanceName", "instanceName must be a safe identifier up to 64 characters")
		}
	}
	var nestedParams map[string]any
	hasNested := false
	if apRaw, hasAP := params["params"]; hasAP && apRaw != nil {
		if mp, ok := apRaw.(map[string]any); !ok {
			addErr(path+".params", "nested applet params must be a JSON object")
		} else {
			nestedParams = mp
			hasNested = true
		}
	}
	if validSlug {
		appletParamValidatorMu.RLock()
		vfn := appletParamValidatorFn
		appletParamValidatorMu.RUnlock()
		if vfn != nil {
			// In update mode, partial params are allowed (merged against existing scene group at execution time);
			// validate applet existence always, and validate concrete nested params when mode != "update".
			var checkMap map[string]any
			if modeStr != "update" && hasNested {
				checkMap = nestedParams
			}
			if err := vfn(aid, checkMap); err != nil {
				addErr(path+".params", err.Error())
			}
		}
	}
}

func requiresTarget(t ActionType) bool {
	s := string(t)
	if t == ActionCameraUpdate || t == ActionOpticsUpdate || t == ActionCanvasUpdate {
		return false
	}
	return strings.HasSuffix(s, ".update") || strings.HasSuffix(s, ".delete")
}

func validateParams(path string, params map[string]any, depth int, addErr func(string, string)) {
	if params == nil {
		return
	}
	if depth > MaxParamNesting {
		addErr(path, fmt.Sprintf("parameter nesting exceeds maximum depth of %d", MaxParamNesting))
		return
	}
	if len(params) > MaxParamKeys {
		addErr(path, fmt.Sprintf("parameter key count %d exceeds maximum of %d", len(params), MaxParamKeys))
		return
	}
	for k, v := range params {
		lk := strings.ToLower(strings.TrimSpace(k))
		if strings.HasPrefix(lk, "on") && len(lk) > 2 && isEventHandlerKey(lk) {
			addErr(path+"."+k, fmt.Sprintf("inline event handler key %q is prohibited", k))
			continue
		}
		if lk == "exec" || lk == "command" || lk == "shell" || lk == "filepath" {
			addErr(path+"."+k, fmt.Sprintf("unsafe parameter key %q is prohibited", k))
			continue
		}
		validateValue(path+"."+k, v, depth+1, addErr)
	}
}

func validateValue(path string, v any, depth int, addErr func(string, string)) {
	if depth > MaxParamNesting {
		addErr(path, fmt.Sprintf("value nesting exceeds maximum depth of %d", MaxParamNesting))
		return
	}
	switch val := v.(type) {
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			addErr(path, "numeric parameter must be a finite number")
		}
	case float32:
		f := float64(val)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			addErr(path, "numeric parameter must be a finite number")
		}
	case string:
		if len(val) > MaxStringParamLen {
			addErr(path, fmt.Sprintf("string parameter exceeds maximum length of %d", MaxStringParamLen))
			return
		}
		if bad := findForbiddenContent(val); bad != "" {
			addErr(path, fmt.Sprintf("string parameter contains prohibited content (%s)", bad))
		}
	case map[string]any:
		validateParams(path, val, depth, addErr)
	case []any:
		if len(val) > MaxActionsPerPlan {
			addErr(path, fmt.Sprintf("array parameter length %d exceeds maximum of %d", len(val), MaxActionsPerPlan))
			return
		}
		for idx, elem := range val {
			validateValue(fmt.Sprintf("%s[%d]", path, idx), elem, depth+1, addErr)
		}
	}
}

func validateCanvasBounds(path string, params map[string]any, addErr func(string, string)) {
	for _, dim := range []string{"width", "height"} {
		if raw, ok := params[dim]; ok {
			if num, ok := raw.(float64); ok {
				if math.IsNaN(num) || math.IsInf(num, 0) || num < MinCanvasDimension || num > MaxCanvasDimension {
					addErr(path+"."+dim, fmt.Sprintf("canvas %s %.0f out of allowed range [%.0f..%.0f]", dim, num, MinCanvasDimension, MaxCanvasDimension))
				}
			}
		}
	}
}

func isEventHandlerKey(lowerKey string) bool {
	switch lowerKey {
	case "onclick", "onload", "onerror", "onmouseover", "onmouseout", "onfocus", "onblur", "onchange", "onsubmit", "onkeydown", "onkeyup":
		return true
	}
	return false
}

func findForbiddenContent(s string) string {
	lower := strings.ToLower(s)
	for _, pat := range forbiddenSubstrings {
		if strings.Contains(lower, pat) {
			return pat
		}
	}
	return ""
}
