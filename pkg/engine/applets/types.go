package applets

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

const (
	// SchemaVersion identifies the compiled Go applet contract version.
	SchemaVersion = "1.0.0"

	// CompatibleEngineVersions advertises the supported SVG Animator Studio engine range.
	CompatibleEngineVersions = ">=1.4.0 <2.0.0"

	// MaxParamsCount bounds per-invocation parameter map size.
	MaxParamsCount = 64

	// MaxStringParamLen bounds any single string parameter value.
	MaxStringParamLen = 2048
)

// Structured error codes emitted by compiled Go applets.
const (
	ErrCodeNotFound        = "APPLET_NOT_FOUND"
	ErrCodeInvalidParam    = "INVALID_PARAM"
	ErrCodeOutOfRange      = "OUT_OF_RANGE"
	ErrCodeConstraint      = "CONSTRAINT_VIOLATION"
	ErrCodeTargetNotFound  = "TARGET_NOT_FOUND"
	ErrCodeConflict        = "INSTANCE_CONFLICT"
	ErrCodeExecutionFailed = "APPLET_EXECUTION_FAILED"
)

// ParamType identifies the authoritative parameter value type for an applet input.
type ParamType string

const (
	ParamString  ParamType = "string"
	ParamNumber  ParamType = "number"
	ParamInteger ParamType = "integer"
	ParamBoolean ParamType = "boolean"
	ParamColor   ParamType = "color"
	ParamEnum    ParamType = "enum"
)

// InvokeMode controls create/update lifecycle behaviour against a Scene.
type InvokeMode string

const (
	ModeUpsert InvokeMode = "upsert"
	ModeCreate InvokeMode = "create"
	ModeUpdate InvokeMode = "update"
)

// ParameterSpec describes a typed, bounded applet input parameter.
type ParameterSpec struct {
	Name        string    `json:"name"`
	Label       string    `json:"label"`
	Type        ParamType `json:"type"`
	Required    bool      `json:"required"`
	Default     any       `json:"default,omitempty"`
	Min         *float64  `json:"min,omitempty"`
	Max         *float64  `json:"max,omitempty"`
	Step        *float64  `json:"step,omitempty"`
	Unit        string    `json:"unit,omitempty"`
	Enum        []string  `json:"enum,omitempty"`
	Description string    `json:"description"`
}

// OutputSpec describes one typed output produced by an applet invocation.
type OutputSpec struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

// MetricBindingSpec declares how a future Digital Twin or telemetry feed can bind to an applet parameter.
type MetricBindingSpec struct {
	MetricKey             string `json:"metricKey"`
	Parameter             string `json:"parameter"`
	ValueType             string `json:"valueType"`
	Unit                  string `json:"unit,omitempty"`
	SuggestedTopicPattern string `json:"suggestedTopicPattern"`
	SourceKind            string `json:"sourceKind"`
	Description           string `json:"description"`
}

// RuntimeMetricBinding captures optional telemetry binding metadata stored on created/updated scene objects.
type RuntimeMetricBinding struct {
	MetricKey string `json:"metricKey,omitempty"`
	Parameter string `json:"parameter,omitempty"`
	Topic     string `json:"topic,omitempty"`
	Source    string `json:"source,omitempty"`
	Unit      string `json:"unit,omitempty"`
	Mode      string `json:"mode,omitempty"`
}

// LifecycleCapabilities advertises what a compiled Go applet supports.
type LifecycleCapabilities struct {
	SupportsCreate       bool `json:"supportsCreate"`
	SupportsUpdate       bool `json:"supportsUpdate"`
	SupportsAnimation    bool `json:"supportsAnimation"`
	SupportsDTSafe       bool `json:"supportsDtSafe"`
	SupportsWidgetExport bool `json:"supportsWidgetExport"`
	SupportsWorkflow     bool `json:"supportsWorkflow"`
}

// AppletManifest is the self-describing metadata schema published for Studio, AI agents, REST, MCP, and workflows.
type AppletManifest struct {
	ID                       string                `json:"id"`
	Name                     string                `json:"name"`
	Version                  string                `json:"version"`
	SchemaVersion            string                `json:"schemaVersion"`
	Category                 string                `json:"category"`
	Description              string                `json:"description"`
	CompatibleEngineVersions string                `json:"compatibleEngineVersions"`
	Author                   string                `json:"author,omitempty"`
	Capabilities             LifecycleCapabilities `json:"capabilities"`
	Parameters               []ParameterSpec       `json:"parameters"`
	Outputs                  []OutputSpec          `json:"outputs"`
	MetricBindings           []MetricBindingSpec   `json:"metricBindings,omitempty"`
	ExecutionBoundaries      []string              `json:"executionBoundaries"`
}

// AppletError represents a structured, deterministic validation or lifecycle error.
type AppletError struct {
	Code    string `json:"code"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

func (e *AppletError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s (%s): %s", e.Code, e.Field, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// InvokeRequest specifies a compiled Go applet invocation against a Go Scene.
type InvokeRequest struct {
	AppletID      string                `json:"appletId"`
	Mode          InvokeMode            `json:"mode,omitempty"` // "upsert" (default), "create", "update"
	InstanceName  string                `json:"instanceName,omitempty"`
	Params        map[string]any        `json:"params,omitempty"`
	ResizeCanvas  bool                  `json:"resizeCanvas,omitempty"`
	DTSafe        bool                  `json:"dtSafe,omitempty"`
	CompileSVG    bool                  `json:"compileSvg,omitempty"`
	MetricBinding *RuntimeMetricBinding `json:"metricBinding,omitempty"`
}

// InvokeResult reports typed outputs, scene object references, and optional compiled SVG from an applet run.
type InvokeResult struct {
	AppletID          string            `json:"appletId"`
	AppletVersion     string            `json:"appletVersion"`
	SchemaVersion     string            `json:"schemaVersion"`
	Mode              InvokeMode        `json:"mode"`
	Operation         string            `json:"operation"` // "created" | "updated"
	InstanceName      string            `json:"instanceName"`
	GroupID           scene.StringID    `json:"groupId"`
	ObjectIDs         map[string]string `json:"objectIds"`
	ExposedParameters []string          `json:"exposedParameters,omitempty"`
	Outputs           map[string]any    `json:"outputs"`
	Revision          int64             `json:"revision"`
	SVG               string            `json:"svg,omitempty"`
	SVGSHA256         string            `json:"svgSha256,omitempty"`
	Warnings          []string          `json:"warnings,omitempty"`
}

// PreviewResult contains a non-mutating Go-generated SVG preview of an applet configuration
// compiled inside an isolated temporary Scene without modifying the caller's active Scene.
type PreviewResult struct {
	Result           *InvokeResult  `json:"result"`
	SVG              string         `json:"svg"`
	SVGSHA256        string         `json:"svgSha256"`
	NormalizedParams map[string]any `json:"normalizedParams"`
	CanvasWidth      float64        `json:"canvasWidth"`
	CanvasHeight     float64        `json:"canvasHeight"`
	OffCanvas        bool           `json:"offCanvas"`
	Warnings         []string       `json:"warnings,omitempty"`
}

// Applet defines the core interface implemented by every registered compiled Go applet.
type Applet interface {
	Manifest() AppletManifest
	ValidateParams(raw map[string]any) (map[string]any, error)
	Apply(sc *scene.Scene, req InvokeRequest) (*InvokeResult, error)
}

// SceneParamPreparer is an optional Applet capability used on ModeUpdate/ModeUpsert
// to preserve omitted instance parameters from the existing Scene before validation.
type SceneParamPreparer interface {
	PrepareParamsForScene(sc *scene.Scene, req InvokeRequest) map[string]any
}

var (
	reAppletID   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	reSafeColor  = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	reSafeInst   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	reStripInst  = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

func f64Ptr(v float64) *float64 { return &v }

// NormalizeParams validates raw input parameters against specs, rejects unknown keys, enforces
// bounds and safe colour formats, and returns a clean typed parameter map populated with defaults.
func NormalizeParams(specs []ParameterSpec, raw map[string]any) (map[string]any, error) {
	if len(raw) > MaxParamsCount {
		return nil, &AppletError{
			Code:    ErrCodeInvalidParam,
			Field:   "params",
			Message: fmt.Sprintf("parameter count %d exceeds maximum %d", len(raw), MaxParamsCount),
		}
	}

	known := make(map[string]ParameterSpec, len(specs))
	for _, ps := range specs {
		known[ps.Name] = ps
	}
	for k := range raw {
		if _, ok := known[k]; !ok {
			return nil, &AppletError{
				Code:    ErrCodeInvalidParam,
				Field:   k,
				Message: fmt.Sprintf("unknown parameter %q", k),
			}
		}
	}

	out := make(map[string]any, len(specs))
	for _, ps := range specs {
		val, present := raw[ps.Name]
		if !present || val == nil {
			if ps.Required && ps.Default == nil {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("required parameter %q is missing", ps.Name),
				}
			}
			if ps.Default != nil {
				out[ps.Name] = ps.Default
			}
			continue
		}

		switch ps.Type {
		case ParamString:
			str, ok := val.(string)
			if !ok {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q must be a string", ps.Name),
				}
			}
			if len(str) > MaxStringParamLen {
				return nil, &AppletError{
					Code:    ErrCodeOutOfRange,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q length %d exceeds limit %d", ps.Name, len(str), MaxStringParamLen),
				}
			}
			if strings.ContainsRune(str, '\x00') {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q contains null bytes", ps.Name),
				}
			}
			trimmed := strings.TrimSpace(str)
			if ps.Required && trimmed == "" {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("required string parameter %q cannot be empty", ps.Name),
				}
			}
			out[ps.Name] = trimmed

		case ParamEnum:
			str, ok := val.(string)
			if !ok {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("enum parameter %q must be a string", ps.Name),
				}
			}
			trimmed := strings.TrimSpace(str)
			if trimmed == "" && ps.Default != nil && !ps.Required {
				out[ps.Name] = ps.Default
				continue
			}
			matched := false
			for _, opt := range ps.Enum {
				if trimmed == opt {
					matched = true
					break
				}
			}
			if !matched {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("value %q for %q must be one of [%s]", str, ps.Name, strings.Join(ps.Enum, ", ")),
				}
			}
			out[ps.Name] = trimmed

		case ParamColor:
			str, ok := val.(string)
			if !ok {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("color parameter %q must be a string", ps.Name),
				}
			}
			trimmed := strings.TrimSpace(str)
			if trimmed == "" {
				if ps.Required && (ps.Default == nil || ps.Default == "") {
					return nil, &AppletError{
						Code:    ErrCodeInvalidParam,
						Field:   ps.Name,
						Message: fmt.Sprintf("color parameter %q cannot be empty", ps.Name),
					}
				}
				if ps.Default != nil {
					out[ps.Name] = ps.Default
				} else {
					out[ps.Name] = ""
				}
				continue
			}
			if !reSafeColor.MatchString(trimmed) {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("invalid hex color %q for %q (expected #RGB, #RRGGBB, or #RRGGBBAA)", str, ps.Name),
				}
			}
			out[ps.Name] = strings.ToLower(trimmed)

		case ParamNumber, ParamInteger:
			num, ok := toFiniteFloat(val)
			if !ok {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q must be a finite %s", ps.Name, ps.Type),
				}
			}
			if ps.Type == ParamInteger && math.Trunc(num) != num {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q must be an integer, got %v", ps.Name, num),
				}
			}
			if ps.Min != nil && num < *ps.Min {
				return nil, &AppletError{
					Code:    ErrCodeOutOfRange,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q value %v is below minimum %v", ps.Name, num, *ps.Min),
				}
			}
			if ps.Max != nil && num > *ps.Max {
				return nil, &AppletError{
					Code:    ErrCodeOutOfRange,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q value %v exceeds maximum %v", ps.Name, num, *ps.Max),
				}
			}
			if ps.Type == ParamInteger {
				out[ps.Name] = int(math.Round(num))
			} else {
				out[ps.Name] = num
			}

		case ParamBoolean:
			b, ok := val.(bool)
			if !ok {
				return nil, &AppletError{
					Code:    ErrCodeInvalidParam,
					Field:   ps.Name,
					Message: fmt.Sprintf("parameter %q must be a boolean", ps.Name),
				}
			}
			out[ps.Name] = b

		default:
			return nil, &AppletError{
				Code:    ErrCodeInvalidParam,
				Field:   ps.Name,
				Message: fmt.Sprintf("unsupported parameter schema type %q", ps.Type),
			}
		}
	}
	return out, nil
}

func toFiniteFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case float32:
		f := float64(n)
		return f, !math.IsNaN(f) && !math.IsInf(f, 0)
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint64:
		return float64(n), true
	default:
		return 0, false
	}
}
