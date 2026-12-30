package workflow

import (
	"fmt"
	"sort"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

// ParamType identifies the authoritative JSON/macro value type of a skill parameter.
type ParamType string

const (
	ParamString  ParamType = "string"
	ParamNumber  ParamType = "number"
	ParamInteger ParamType = "integer"
	ParamBoolean ParamType = "boolean"
	ParamColor   ParamType = "color"
	ParamObject  ParamType = "object"
	ParamArray   ParamType = "array"
)

// ParameterSchema defines a single skill parameter's contract, defaults, and valid range/enum.
type ParameterSchema struct {
	Name        string    `json:"name"`
	Type        ParamType `json:"type"`
	Required    bool      `json:"required"`
	Default     any       `json:"default,omitempty"`
	Min         *float64  `json:"min,omitempty"`
	Max         *float64  `json:"max,omitempty"`
	Enum        []string  `json:"enum,omitempty"`
	Description string    `json:"description"`
}

// SkillSpec is the single authoritative machine-readable definition of an executable Studio visual skill.
type SkillSpec struct {
	ID                   string            `json:"id"`
	Version              string            `json:"version"`
	Category             string            `json:"category"`
	Summary              string            `json:"summary"`
	Description          string            `json:"description"`
	Parameters           []ParameterSchema `json:"parameters"`
	Outputs              []string          `json:"outputs"`
	Errors               []string          `json:"errors"`
	RequiredCapabilities []string          `json:"requiredCapabilities,omitempty"`
	Permissions          []PermissionScope `json:"permissions"`
	SideEffects          string            `json:"sideEffects"`
	MinMacroVersion      string            `json:"minMacroVersion"`
	Examples             []TaskSpec        `json:"examples"`
}

func f64(v float64) *float64 { return &v }

// buildSkillCatalogue constructs the single authoritative Go skill registry.
// Both public discovery endpoints and script validation read directly from this map
// so the published catalogue and the validator/executor can never drift out of sync.
func buildSkillCatalogue() map[string]SkillSpec {
	skills := []SkillSpec{
		{
			ID:              "canvas.configure",
			Version:         "1.0.0",
			Category:        "canvas",
			Summary:         "Configure Studio canvas dimensions, background, and base duration",
			Description:     "Sets the SVG viewBox width/height (20..3840 px), background colour, transparency, and base timeline duration.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Mutates in-memory Studio scene canvas settings for the active task/stage.",
			Outputs:         []string{"scene.canvas"},
			Errors:          []string{"OUT_OF_RANGE", "INVALID_COLOR", "MISSING_REQUIRED_PARAM"},
			Parameters: []ParameterSchema{
				{Name: "width", Type: ParamNumber, Required: true, Default: 1280.0, Min: f64(20), Max: f64(3840), Description: "Canvas width in pixels (20..3840)."},
				{Name: "height", Type: ParamNumber, Required: true, Default: 720.0, Min: f64(20), Max: f64(3840), Description: "Canvas height in pixels (20..3840)."},
				{Name: "bgColor", Type: ParamColor, Required: false, Default: "#0f172a", Description: "Canvas background colour (CSS hex or theme token)."},
				{Name: "bgTransparent", Type: ParamBoolean, Required: false, Default: false, Description: "Render transparent canvas background."},
				{Name: "duration", Type: ParamNumber, Required: false, Default: 8.0, Min: f64(0.2), Max: f64(180), Description: "Base animation timeline duration in seconds."},
			},
			Examples: []TaskSpec{
				{ID: "setup-canvas", Name: "Configure Sci-Fi Canvas", Skill: "canvas.configure", Params: map[string]any{"width": 1280.0, "height": 720.0, "bgColor": "${theme.palette.bg}", "duration": 8.0}},
			},
		},
		{
			ID:              "node.create",
			Version:         "1.0.0",
			Category:        "nodes",
			Summary:         "Create an editable SVG shape node with label, styling, and optional animation",
			Description:     "Creates a shape node from the Studio Shape Registry at percentage coordinates (x, y) with pixel width/height.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a new Node object to the authoritative Go scene.",
			Outputs:         []string{"scene.node"},
			Errors:          []string{"INVALID_ENUM", "OUT_OF_RANGE", "INVALID_COLOR"},
			Parameters: []ParameterSchema{
				{Name: "name", Type: ParamString, Required: false, Description: "Semantic object name for widget bindings and references."},
				{Name: "shape", Type: ParamString, Required: false, Default: "rounded", Enum: []string{"rounded", "rect", "pill", "circle", "diamond", "hexagon", "cylinder", "cloud", "parallelogram", "octagon"}, Description: "Registered Studio node shape ID."},
				{Name: "text", Type: ParamString, Required: false, Default: "Node", Description: "Visible text label inside the node."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Horizontal centre position as canvas percentage (0..100)."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Vertical centre position as canvas percentage (0..100)."},
				{Name: "width", Type: ParamNumber, Required: false, Default: 170.0, Min: f64(16), Max: f64(2400), Description: "Node width in pixels."},
				{Name: "height", Type: ParamNumber, Required: false, Default: 76.0, Min: f64(16), Max: f64(2400), Description: "Node height in pixels."},
				{Name: "fill", Type: ParamColor, Required: false, Default: "#1e293b", Description: "Fill colour."},
				{Name: "stroke", Type: ParamColor, Required: false, Default: "#38bdf8", Description: "Border stroke colour."},
				{Name: "textColor", Type: ParamColor, Required: false, Default: "#f8fafc", Description: "Label text colour."},
				{Name: "animation", Type: ParamString, Required: false, Default: "none", Enum: []string{"none", "pulse-border", "float", "breathe", "glow", "spin"}, Description: "Built-in node animation preset."},
				{Name: "animDur", Type: ParamNumber, Required: false, Default: 2.4, Min: f64(0.2), Max: f64(60), Description: "Node animation cycle duration in seconds."},
				{Name: "opacity", Type: ParamNumber, Required: false, Default: 1.0, Min: f64(0), Max: f64(1), Description: "Node opacity (0..1)."},
				{Name: "rotation", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(-360), Max: f64(360), Description: "Rotation angle in degrees."},
			},
			Examples: []TaskSpec{
				{ID: "btn-dashboard", Name: "Dashboard Menu Button", Skill: "node.create", Params: map[string]any{"name": "btn-dashboard", "shape": "pill", "text": "DASHBOARD", "x": 50.0, "y": 50.0, "width": 220.0, "height": 54.0, "fill": "${theme.palette.panel}", "stroke": "${theme.palette.accent}", "animation": "pulse-border"}},
			},
		},
		{
			ID:              "node.update",
			Version:         "1.0.0",
			Category:        "nodes",
			Summary:         "Modify properties, styling, position, or animation of an existing node",
			Description:     "Updates an existing Studio node identified by target ID or semantic name.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeModify},
			SideEffects:     "Mutates an existing Node in the Go scene.",
			Outputs:         []string{"scene.node"},
			Errors:          []string{"TARGET_NOT_FOUND", "OUT_OF_RANGE", "INVALID_ENUM"},
			Parameters: []ParameterSchema{
				{Name: "target", Type: ParamString, Required: true, Description: "Existing node ID or semantic name."},
				{Name: "text", Type: ParamString, Required: false, Description: "Updated label text."},
				{Name: "x", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(100), Description: "Updated X percentage."},
				{Name: "y", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(100), Description: "Updated Y percentage."},
				{Name: "width", Type: ParamNumber, Required: false, Min: f64(16), Max: f64(2400), Description: "Updated width in pixels."},
				{Name: "height", Type: ParamNumber, Required: false, Min: f64(16), Max: f64(2400), Description: "Updated height in pixels."},
				{Name: "fill", Type: ParamColor, Required: false, Description: "Updated fill colour."},
				{Name: "stroke", Type: ParamColor, Required: false, Description: "Updated stroke colour."},
				{Name: "animation", Type: ParamString, Required: false, Enum: []string{"none", "pulse-border", "float", "breathe", "glow", "spin"}, Description: "Updated animation preset."},
			},
			Examples: []TaskSpec{
				{ID: "restyle-router", Name: "Highlight Router Node", Skill: "node.update", Params: map[string]any{"target": "router-core", "stroke": "#22c55e", "animation": "pulse-border"}},
			},
		},
		{
			ID:              "group.create",
			Version:         "1.0.0",
			Category:        "groups",
			Summary:         "Create a persistent named object group with built-in opacity, visibility, and speed properties",
			Description:     "Wraps existing scene objects into a Stage 13/16E persistent group.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a persistent Group wrapper in the Go scene.",
			Outputs:         []string{"scene.group"},
			Errors:          []string{"EMPTY_MEMBERS", "TARGET_NOT_FOUND"},
			Parameters: []ParameterSchema{
				{Name: "name", Type: ParamString, Required: true, Description: "Semantic group name."},
				{Name: "members", Type: ParamArray, Required: true, Description: "Array of member references (e.g. 'node:1', 'lite:2')."},
				{Name: "opacity", Type: ParamNumber, Required: false, Default: 1.0, Min: f64(0), Max: f64(1), Description: "Group opacity (0..1)."},
				{Name: "speed", Type: ParamNumber, Required: false, Default: 1.0, Min: f64(0.1), Max: f64(10), Description: "Group multiplicative animation speed (0.1..10)."},
			},
			Examples: []TaskSpec{
				{ID: "group-router-card", Name: "Group Router Widget Elements", Skill: "group.create", Params: map[string]any{"name": "router-widget", "members": []any{"node:1", "lite:1"}, "speed": 1.0}},
			},
		},
		{
			ID:              "asset.place_svg",
			Version:         "1.0.0",
			Category:        "assets",
			Summary:         "Import and place a declared workspace SVG icon or vector asset onto the canvas",
			Description:     "Places a validated SVG asset from the workspace assets/ directory as an independent Studio image/vector object while recording the exact asset version and SHA-256 hash.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds an ImageObject backed by the declared workspace SVG asset.",
			Outputs:         []string{"scene.image"},
			Errors:          []string{"UNKNOWN_ASSET", "MISSING_ASSET_FILE", "INVALID_SVG_ASSET"},
			Parameters: []ParameterSchema{
				{Name: "assetId", Type: ParamString, Required: true, Description: "Declared asset ID from master script assets list."},
				{Name: "name", Type: ParamString, Required: false, Description: "Semantic object name on canvas."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Horizontal centre percentage (0..100)."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Vertical centre percentage (0..100)."},
				{Name: "width", Type: ParamNumber, Required: false, Default: 64.0, Min: f64(8), Max: f64(2048), Description: "Placed width in pixels."},
				{Name: "height", Type: ParamNumber, Required: false, Default: 64.0, Min: f64(8), Max: f64(2048), Description: "Placed height in pixels."},
				{Name: "opacity", Type: ParamNumber, Required: false, Default: 1.0, Min: f64(0), Max: f64(1), Description: "Asset opacity (0..1)."},
			},
			Examples: []TaskSpec{
				{ID: "place-router-icon", Name: "Place Router Icon", Skill: "asset.place_svg", AssetRefs: []string{"router"}, Params: map[string]any{"assetId": "router", "name": "router-icon", "x": 22.0, "y": 50.0, "width": 56.0, "height": 56.0}},
			},
		},
		{
			ID:              "flow.create",
			Version:         "1.0.0",
			Category:        "animations",
			Summary:         "Create an animated data flow connector between nodes or coordinates",
			Description:     "Creates a Studio animated connector flow supporting node-to-node routing or explicit percentage waypoints.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a Flow object to the Go scene.",
			Outputs:         []string{"scene.flow"},
			Errors:          []string{"OUT_OF_RANGE", "TARGET_NOT_FOUND"},
			Parameters: []ParameterSchema{
				{Name: "name", Type: ParamString, Required: false, Description: "Semantic flow name."},
				{Name: "from", Type: ParamString, Required: false, Description: "Source node ID or name."},
				{Name: "to", Type: ParamString, Required: false, Description: "Destination node ID or name."},
				{Name: "startX", Type: ParamNumber, Required: false, Default: 20.0, Min: f64(0), Max: f64(100), Description: "Start X percentage if unconnected."},
				{Name: "startY", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Start Y percentage if unconnected."},
				{Name: "endX", Type: ParamNumber, Required: false, Default: 80.0, Min: f64(0), Max: f64(100), Description: "End X percentage if unconnected."},
				{Name: "endY", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "End Y percentage if unconnected."},
				{Name: "color", Type: ParamColor, Required: false, Default: "#38bdf8", Description: "Animated packet/line colour."},
				{Name: "speed", Type: ParamNumber, Required: false, Default: 2.0, Min: f64(0.2), Max: f64(30), Description: "Flow cycle speed/duration."},
				{Name: "lineWidth", Type: ParamNumber, Required: false, Default: 3.0, Min: f64(1), Max: f64(24), Description: "Stroke width in pixels."},
			},
			Examples: []TaskSpec{
				{ID: "conn-flow", Name: "Connection Flow Animation", Skill: "flow.create", Params: map[string]any{"name": "uplink-flow", "startX": 15.0, "startY": 50.0, "endX": 85.0, "endY": 50.0, "color": "${theme.palette.accent}", "speed": 1.8}},
			},
		},
		{
			ID:              "glow.create",
			Version:         "1.0.0",
			Category:        "effects",
			Summary:         "Create an animated hotspot glow or beacon pulse",
			Description:     "Adds a Studio Glow hotspot at percentage coordinates (x, y).",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a Glow object to the Go scene.",
			Outputs:         []string{"scene.glow"},
			Errors:          []string{"OUT_OF_RANGE", "INVALID_COLOR"},
			Parameters: []ParameterSchema{
				{Name: "name", Type: ParamString, Required: false, Description: "Semantic glow name."},
				{Name: "slot", Type: ParamString, Required: false, Description: "Optional stable assembly slot name."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "X percentage (0..100)."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Y percentage (0..100)."},
				{Name: "radius", Type: ParamNumber, Required: false, Default: 48.0, Min: f64(4), Max: f64(600), Description: "Glow radius in pixels."},
				{Name: "color", Type: ParamColor, Required: false, Default: "#38bdf8", Description: "Glow colour."},
				{Name: "intensity", Type: ParamNumber, Required: false, Default: 0.75, Min: f64(0.05), Max: f64(2.0), Description: "Glow intensity."},
				{Name: "speed", Type: ParamNumber, Required: false, Default: 2.2, Min: f64(0.2), Max: f64(30), Description: "Pulse cycle duration in seconds."},
			},
			Examples: []TaskSpec{
				{ID: "beacon-glow", Name: "Status Beacon Glow", Skill: "glow.create", Params: map[string]any{"name": "online-glow", "x": 50.0, "y": 50.0, "radius": 42.0, "color": "#22c55e"}},
			},
		},
		{
			ID:              "ripple.create",
			Version:         "1.0.0",
			Category:        "effects",
			Summary:         "Create an expanding liquid/shockwave ripple effect",
			Description:     "Adds a Studio Ripple wave source at percentage coordinates (x, y).",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a Ripple object to the Go scene.",
			Outputs:         []string{"scene.ripple"},
			Errors:          []string{"OUT_OF_RANGE"},
			Parameters: []ParameterSchema{
				{Name: "name", Type: ParamString, Required: false, Description: "Semantic ripple name."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "X percentage (0..100)."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Y percentage (0..100)."},
				{Name: "radius", Type: ParamNumber, Required: false, Default: 70.0, Min: f64(8), Max: f64(800), Description: "Maximum ripple radius in pixels."},
				{Name: "speed", Type: ParamNumber, Required: false, Default: 2.5, Min: f64(0.2), Max: f64(30), Description: "Ripple cycle duration in seconds."},
			},
			Examples: []TaskSpec{
				{ID: "alert-ripple", Name: "Alert Shockwave Ripple", Skill: "ripple.create", Params: map[string]any{"name": "warn-ripple", "x": 50.0, "y": 50.0, "radius": 80.0, "speed": 2.0}},
			},
		},
		{
			ID:              "lite.create",
			Version:         "1.0.0",
			Category:        "low_load_effects",
			Summary:         "Create a filter-free Stage 16D Low-Load animation, gauge, waveform, radar, or text indicator",
			Description:     "Creates any of the 8 verified Low-Load Effects: perimeter-tracer, pulse, flash, flow-lite, radar-lite, gauge-lite, oscilloscope-lite, or text-lite.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a LiteEffect object (and optional widget parameter bindings) to the Go scene.",
			Outputs:         []string{"scene.liteEffect"},
			Errors:          []string{"INVALID_ENUM", "OUT_OF_RANGE", "MISSING_REQUIRED_PARAM"},
			Parameters: []ParameterSchema{
				{Name: "kind", Type: ParamString, Required: true, Enum: []string{"perimeter-tracer", "pulse", "flash", "flow-lite", "radar-lite", "gauge-lite", "oscilloscope-lite", "text-lite"}, Description: "Low-Load Effect kind."},
				{Name: "name", Type: ParamString, Required: false, Description: "Semantic widget/effect name."},
				{Name: "slot", Type: ParamString, Required: false, Description: "Optional stable assembly slot name."},
				{Name: "variant", Type: ParamString, Required: false, Description: "Optional Low-Load variant (e.g. 'polygon', 'ring', 'hbar', 'pill')."},
				{Name: "sides", Type: ParamInteger, Required: false, Min: f64(3), Max: f64(64), Description: "Polygon sides for polygonal perimeter-tracer (3..64)."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Centre X percentage (0..100)."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Centre Y percentage (0..100)."},
				{Name: "width", Type: ParamNumber, Required: false, Default: 180.0, Min: f64(12), Max: f64(2400), Description: "Width in pixels."},
				{Name: "height", Type: ParamNumber, Required: false, Default: 120.0, Min: f64(12), Max: f64(2400), Description: "Height in pixels."},
				{Name: "radius", Type: ParamNumber, Required: false, Min: f64(2), Max: f64(600), Description: "Optional radius in pixels (for pulse/flash/radar-lite)."},
				{Name: "strokeWidth", Type: ParamNumber, Required: false, Default: 3.0, Min: f64(0.5), Max: f64(24), Description: "Stroke width in pixels."},
				{Name: "color", Type: ParamColor, Required: false, Default: "#38bdf8", Description: "Primary indicator/text colour."},
				{Name: "fontSize", Type: ParamNumber, Required: false, Default: 16.0, Min: f64(8), Max: f64(120), Description: "Font size in pixels (for text-lite)."},
				{Name: "speed", Type: ParamNumber, Required: false, Default: 2.0, Min: f64(0.1), Max: f64(30), Description: "Cycle duration in seconds."},
				{Name: "play", Type: ParamBoolean, Required: false, Default: true, Description: "Start/play animation flag."},
				{Name: "value", Type: ParamNumber, Required: false, Default: 65.0, Description: "Initial numeric value (for gauge-lite)."},
				{Name: "minValue", Type: ParamNumber, Required: false, Default: 0.0, Description: "Domain minimum (for gauge-lite)."},
				{Name: "maxValue", Type: ParamNumber, Required: false, Default: 100.0, Description: "Domain maximum (for gauge-lite)."},
				{Name: "gaugeStyle", Type: ParamString, Required: false, Enum: []string{"ring", "hbar", "vbar", "segmented", "level"}, Description: "Visual gauge variant (for gauge-lite)."},
				{Name: "waveform", Type: ParamString, Required: false, Enum: []string{"ecg", "sine", "square", "triangle", "sawtooth", "polyline", "bezier"}, Description: "Waveform preset (for oscilloscope-lite)."},
				{Name: "text", Type: ParamString, Required: false, Description: "Text content (for text-lite) or gauge label."},
				{Name: "unit", Type: ParamString, Required: false, Description: "Display unit suffix (e.g. '%', 'Mbps') for gauge-lite."},
			},
			Examples: []TaskSpec{
				{ID: "cpu-gauge", Name: "CPU Usage Gauge", Skill: "lite.create", Params: map[string]any{"kind": "gauge-lite", "name": "cpu-gauge", "gaugeStyle": "ring", "value": 72.0, "minValue": 0.0, "maxValue": 100.0, "unit": "%", "color": "${theme.palette.accent}", "width": 180.0, "height": 180.0}},
			},
		},
		{
			ID:              "camera.configure",
			Version:         "1.0.0",
			Category:        "camera_and_optics",
			Summary:         "Configure Stage 18 Camera Rig motion, zoom, pan, and multi-stop journey",
			Description:     "Sets Camera Rig motion preset and focal coordinates on the active scene.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Updates CameraConfig in the Go scene.",
			Outputs:         []string{"scene.camera"},
			Errors:          []string{"INVALID_ENUM", "OUT_OF_RANGE"},
			Parameters: []ParameterSchema{
				{Name: "motion", Type: ParamString, Required: false, Default: "static", Enum: []string{"static", "ken-burns", "perspective-tilt", "handheld-drift", "pan"}, Description: "Camera Rig motion mode."},
				{Name: "startX", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Start focal X percentage."},
				{Name: "startY", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Start focal Y percentage."},
				{Name: "endX", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "End focal X percentage."},
				{Name: "endY", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "End focal Y percentage."},
				{Name: "startZoom", Type: ParamNumber, Required: false, Default: 1.0, Min: f64(0.25), Max: f64(10), Description: "Start zoom factor."},
				{Name: "endZoom", Type: ParamNumber, Required: false, Default: 1.2, Min: f64(0.25), Max: f64(10), Description: "End zoom factor."},
			},
			Examples: []TaskSpec{
				{ID: "cam-pan", Name: "Subtle Tactical Camera Drift", Skill: "camera.configure", Params: map[string]any{"motion": "ken-burns", "startZoom": 1.0, "endZoom": 1.15}},
			},
		},
		{
			ID:              "optics.configure",
			Version:         "1.0.0",
			Category:        "camera_and_optics",
			Summary:         "Configure Stage 18 Optical Effects (vignette, tilt-shift, film grain, chromatic aberration)",
			Description:     "Configures declarative optical post-processing parameters in the Go scene.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Updates OpticalConfig in the Go scene.",
			Outputs:         []string{"scene.optics"},
			Errors:          []string{"OUT_OF_RANGE"},
			Parameters: []ParameterSchema{
				{Name: "type", Type: ParamString, Required: false, Default: "none", Enum: []string{"none", "focus-pull", "tilt-shift", "motion-blur", "vignette", "color-grade", "chromatic-aberration", "bloom"}, Description: "Active Stage 18 optical shader type."},
				{Name: "mode", Type: ParamString, Required: false, Default: "static", Enum: []string{"static", "animated"}, Description: "Static or animated optical evaluation mode."},
				{Name: "vignette", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(1), Description: "Vignette strength (0..1)."},
				{Name: "filmGrain", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(1), Description: "Deprecated legacy alias retained for backward compatibility."},
				{Name: "chromaticAberration", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(1), Description: "Chromatic aberration offset intensity (0..1)."},
				{Name: "bloom", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(1), Description: "Bounded bloom intensity (0..1)."},
				{Name: "startBlur", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(40), Description: "Focus-pull start blur radius in pixels."},
				{Name: "endBlur", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(40), Description: "Focus-pull end blur radius in pixels."},
				{Name: "focusDur", Type: ParamNumber, Required: false, Default: 2.0, Min: f64(0.1), Max: f64(300), Description: "Optical transition duration in seconds."},
			},
			Examples: []TaskSpec{
				{ID: "hud-optics", Name: "Sci-Fi HUD Vignette", Skill: "optics.configure", Params: map[string]any{"vignette": 0.35}},
			},
		},
		{
			ID:              "timeline.configure",
			Version:         "1.0.0",
			Category:        "timeline",
			Summary:         "Configure deterministic timeline duration, frame rate, and loop mode",
			Description:     "Sets scene duration, playbackMode (once/loop/pingpong), and default export FPS.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Updates timeline settings in the Go scene.",
			Outputs:         []string{"scene.timeline"},
			Errors:          []string{"INVALID_ENUM", "OUT_OF_RANGE"},
			Parameters: []ParameterSchema{
				{Name: "duration", Type: ParamNumber, Required: true, Default: 6.0, Min: f64(0.2), Max: f64(180), Description: "Total scene timeline duration in seconds."},
				{Name: "playbackMode", Type: ParamString, Required: false, Default: "loop", Enum: []string{"once", "loop", "pingpong"}, Description: "Playback loop behaviour."},
				{Name: "fps", Type: ParamInteger, Required: false, Default: 24, Min: f64(1), Max: f64(60), Description: "Target frame rate (1..60 FPS)."},
			},
			Examples: []TaskSpec{
				{ID: "set-loop", Name: "Configure 6s Seamless Loop", Skill: "timeline.configure", Params: map[string]any{"duration": 6.0, "playbackMode": "loop", "fps": 24}},
			},
		},
		{
			ID:              "presentation.configure",
			Version:         "1.0.0",
			Category:        "presentation",
			Summary:         "Enable and configure Stage 19 multi-slide animated presentation storyboard",
			Description:     "Configures deck-level title, autoplay, loop, captions, and default slide hold duration.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Updates PresentationConfig in the Go scene.",
			Outputs:         []string{"scene.presentation"},
			Errors:          []string{"OUT_OF_RANGE"},
			Parameters: []ParameterSchema{
				{Name: "enabled", Type: ParamBoolean, Required: true, Default: true, Description: "Enable presentation mode."},
				{Name: "title", Type: ParamString, Required: true, Description: "Presentation deck title."},
				{Name: "autoPlay", Type: ParamBoolean, Required: false, Default: true, Description: "Autoplay slides."},
				{Name: "loopDeck", Type: ParamBoolean, Required: false, Default: false, Description: "Loop back to slide 1 at deck end."},
				{Name: "showCaptions", Type: ParamBoolean, Required: false, Default: true, Description: "Display slide title/notes overlay."},
				{Name: "defaultHoldDur", Type: ParamNumber, Required: false, Default: 3.5, Min: f64(0.5), Max: f64(120), Description: "Default slide hold duration in seconds."},
			},
			Examples: []TaskSpec{
				{ID: "init-deck", Name: "Configure Network Monitor Deck", Skill: "presentation.configure", Params: map[string]any{"enabled": true, "title": "Network Monitor Overview", "showCaptions": true}},
			},
		},
		{
			ID:              "presentation.slide.add",
			Version:         "1.0.0",
			Category:        "presentation",
			Summary:         "Append an editable slide with transition, hold timing, Camera Rig focus, and optical preset",
			Description:     "Adds a PresentationSlide to the Stage 19 storyboard.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Appends a PresentationSlide to PresentationConfig.Slides.",
			Outputs:         []string{"scene.presentation.slide"},
			Errors:          []string{"INVALID_ENUM", "OUT_OF_RANGE", "LIMIT_EXCEEDED"},
			Parameters: []ParameterSchema{
				{Name: "title", Type: ParamString, Required: true, Description: "Slide title."},
				{Name: "notes", Type: ParamString, Required: false, Description: "Presenter notes / caption."},
				{Name: "transitionType", Type: ParamString, Required: false, Default: "camera-fly", Enum: []string{"cut", "crossfade", "camera-fly", "zoom-fade", "slide-left"}, Description: "Slide transition style."},
				{Name: "transitionDur", Type: ParamNumber, Required: false, Default: 1.0, Min: f64(0), Max: f64(15), Description: "Transition duration in seconds."},
				{Name: "holdDur", Type: ParamNumber, Required: false, Default: 3.5, Min: f64(0.5), Max: f64(120), Description: "Slide hold duration in seconds."},
				{Name: "camera", Type: ParamObject, Required: false, Description: "Camera target object ({mode, x, y, zoom, targetType, targetId})."},
			},
			Examples: []TaskSpec{
				{ID: "slide-overview", Name: "Add Overview Slide", Skill: "presentation.slide.add", Params: map[string]any{"title": "Global Topology", "transitionType": "crossfade", "holdDur": 3.5}},
			},
		},
		{
			ID:              "project.save_sva",
			Version:         "1.0.0",
			Category:        "persistence",
			Summary:         "Package and validate the active scene as a self-contained .sva Studio project archive",
			Description:     "Encodes and cryptographically validates a native .sva archive in the task's versioned output folder.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeArtifact},
			SideEffects:     "Writes a versioned .sva artifact under outputs/ and records its SHA-256 hash.",
			Outputs:         []string{"file/sva"},
			Errors:          []string{"SVA_ENCODE_FAILED", "SVA_VALIDATION_FAILED", "UNSAFE_PATH"},
			Parameters: []ParameterSchema{
				{Name: "projectName", Type: ParamString, Required: false, Description: "Display name stored inside .sva manifest."},
			},
			Examples: []TaskSpec{
				{ID: "save-router-sva", Name: "Save Router Widget Project", Skill: "project.save_sva", OutputPath: "router-widget.sva", Params: map[string]any{"projectName": "Router Status Widget"}},
			},
		},
		{
			ID:              "export.svg",
			Version:         "1.0.0",
			Category:        "exports",
			Summary:         "Export standalone declarative animated SVG or Stage 16C/16F isolated widget SVG",
			Description:     "Compiles the authoritative Go scene into a standalone SVG document (and optional widget manifest) with no external runtime or FFmpeg/browser requirement.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeArtifact},
			SideEffects:     "Writes a versioned .svg artifact (and optional widget-manifest.json) under outputs/.",
			Outputs:         []string{"image/svg+xml"},
			Errors:          []string{"SVG_GENERATION_FAILED", "VALIDATION_CHECK_FAILED"},
			Parameters: []ParameterSchema{
				{Name: "widgetIsolated", Type: ParamBoolean, Required: false, Default: true, Description: "Emit collision-free Stage 16C/16F widget IDs and semantic data-* attributes."},
				{Name: "instancePrefix", Type: ParamString, Required: false, Description: "Optional ID namespace prefix for multi-widget dashboards."},
			},
			Examples: []TaskSpec{
				{ID: "export-router-svg", Name: "Export Router Widget SVG", Skill: "export.svg", OutputPath: "router-widget.svg", Validations: []ValidationCheck{{Type: "valid_svg"}, {Type: "sha256_recorded"}}, Params: map[string]any{"widgetIsolated": true}},
			},
		},
		{
			ID:              "export.html",
			Version:         "1.0.0",
			Category:        "exports",
			Summary:         "Export standalone animated HTML or interactive Stage 19 presentation HTML",
			Description:     "Generates a self-contained HTML bundle embedding the animated SVG and optional interactive presentation/widget runtime.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeArtifact},
			SideEffects:     "Writes a versioned .html artifact under outputs/.",
			Outputs:         []string{"text/html"},
			Errors:          []string{"HTML_GENERATION_FAILED"},
			Parameters: []ParameterSchema{
				{Name: "interactive", Type: ParamBoolean, Required: false, Default: true, Description: "Include interactive widget/presentation controls."},
			},
			Examples: []TaskSpec{
				{ID: "export-preview-html", Name: "Export Interactive HTML Preview", Skill: "export.html", OutputPath: "preview.html", Params: map[string]any{"interactive": true}},
			},
		},
		{
			ID:                   "export.media",
			Version:              "1.0.0",
			Category:             "exports",
			Summary:              "Render MP4, Animated WebP, or APNG through the headless browser + FFmpeg pipeline",
			Description:          "Streams deterministic browser frames into FFmpeg. Respects Stage 20-M3 optional dependency gating: requires both a compatible headless Chrome/Edge browser and FFmpeg.",
			MinMacroVersion:      SchemaVersion,
			RequiredCapabilities: []string{"ffmpeg", "headless_browser"},
			Permissions:          []PermissionScope{ScopeExecute, ScopeArtifact},
			SideEffects:          "Invokes headless Chromium and FFmpeg to write a versioned .mp4, .webp, or .apng file under outputs/.",
			Outputs:              []string{"video/mp4", "image/webp", "image/apng"},
			Errors:               []string{"MISSING_CAPABILITY_FFMPEG", "MISSING_CAPABILITY_BROWSER", "MEDIA_ENCODE_FAILED"},
			Parameters: []ParameterSchema{
				{Name: "format", Type: ParamString, Required: true, Enum: []string{"mp4", "webp", "apng"}, Description: "Target animated media container format."},
				{Name: "width", Type: ParamInteger, Required: false, Default: 1280, Min: f64(20), Max: f64(3840), Description: "Output pixel width."},
				{Name: "height", Type: ParamInteger, Required: false, Default: 720, Min: f64(20), Max: f64(3840), Description: "Output pixel height."},
				{Name: "fps", Type: ParamInteger, Required: false, Default: 24, Min: f64(1), Max: f64(60), Description: "Frames per second."},
				{Name: "duration", Type: ParamNumber, Required: false, Default: 4.0, Min: f64(0.2), Max: f64(180), Description: "Render duration in seconds."},
				{Name: "draft", Type: ParamBoolean, Required: false, Default: false, Description: "Use fast Stage 18 Draft Preview encoding."},
			},
			Examples: []TaskSpec{
				{ID: "export-flow-mp4", Name: "Export Connection Flow MP4", Skill: "export.media", OutputPath: "connection-flow.mp4", Params: map[string]any{"format": "mp4", "width": 640, "height": 360, "fps": 24, "duration": 3.0}},
			},
		},
		{
			ID:              "primitive.create",
			Version:         "1.0.0",
			Category:        "primitives",
			Summary:         "Create a parametric 2D geometric primitive (polygon, star, ring, arc, chamfered/notched panel, Bézier, path, or 2D projected polyhedron)",
			Description:     "Constructs an authoritative Go parametric primitive Node supporting stable slot IDs, fills, strokes, transforms, bounds, grouping, and animation targeting.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a parametric primitive Node to the active Go scene.",
			Outputs:         []string{"scene.node"},
			Errors:          []string{"INVALID_ENUM", "OUT_OF_RANGE", "UNSAFE_PATH_D"},
			Parameters: []ParameterSchema{
				{Name: "kind", Type: ParamString, Required: true, Enum: []string{"rect", "rounded-rect", "circle", "ellipse", "line", "polyline", "regular-polygon", "irregular-polygon", "star", "arc", "sector", "ring", "annular-sector", "chamfered-panel", "notched-panel", "bezier", "path", "projected-polyhedron"}, Description: "Parametric primitive geometry kind."},
				{Name: "name", Type: ParamString, Required: false, Description: "Semantic object name."},
				{Name: "slot", Type: ParamString, Required: false, Description: "Optional stable assembly slot name (e.g. 'outer-body')."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Centre X percentage (0..100)."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Centre Y percentage (0..100)."},
				{Name: "width", Type: ParamNumber, Required: false, Default: 180.0, Min: f64(8), Max: f64(2400), Description: "Width in pixels."},
				{Name: "height", Type: ParamNumber, Required: false, Default: 120.0, Min: f64(8), Max: f64(2400), Description: "Height in pixels."},
				{Name: "sides", Type: ParamInteger, Required: false, Default: 6, Min: f64(3), Max: f64(64), Description: "Polygon sides or star points (3..64)."},
				{Name: "innerRatio", Type: ParamNumber, Required: false, Default: 0.5, Min: f64(0.05), Max: f64(0.95), Description: "Inner radius ratio for star, ring, or annular-sector."},
				{Name: "cornerRadius", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(200), Description: "Corner radius in pixels."},
				{Name: "chamferTL", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(200), Description: "Top-left chamfer length."},
				{Name: "chamferTR", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(200), Description: "Top-right chamfer length."},
				{Name: "chamferBR", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(200), Description: "Bottom-right chamfer length."},
				{Name: "chamferBL", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(200), Description: "Bottom-left chamfer length."},
				{Name: "notchDepth", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(120), Description: "Top notch depth for notched-panel."},
				{Name: "notchWidth", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(600), Description: "Top notch width for notched-panel."},
				{Name: "startAngleDeg", Type: ParamNumber, Required: false, Default: -90.0, Min: f64(-360), Max: f64(360), Description: "Start angle in degrees for arc/sector/annular-sector."},
				{Name: "endAngleDeg", Type: ParamNumber, Required: false, Default: 180.0, Min: f64(-360), Max: f64(360), Description: "End angle in degrees."},
				{Name: "rotation", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(-360), Max: f64(360), Description: "Rotation in degrees."},
				{Name: "pathD", Type: ParamString, Required: false, Description: "Validated SVG path commands (M L H V C S Q T A Z)."},
				{Name: "points", Type: ParamArray, Required: false, Description: "Array of {x, y} points for polyline or irregular-polygon."},
				{Name: "anchors", Type: ParamArray, Required: false, Description: "Array of editable cubic Bézier anchor objects {x, y, inX, inY, outX, outY, smooth}."},
				{Name: "closed", Type: ParamBoolean, Required: false, Default: false, Description: "Whether an editable Bézier or polyline path is closed."},
				{Name: "projectionKind", Type: ParamString, Required: false, Enum: []string{"dodecahedron-2d", "icosahedron-2d", "cube-isometric-2d", "octahedron-2d"}, Description: "2D orthographic projection kind (projected-polyhedron)."},
				{Name: "fill", Type: ParamColor, Required: false, Default: "#0f172a", Description: "Fill colour."},
				{Name: "fillOpacity", Type: ParamNumber, Required: false, Default: 0.95, Min: f64(0), Max: f64(1), Description: "Fill opacity (0..1)."},
				{Name: "stroke", Type: ParamColor, Required: false, Default: "#38bdf8", Description: "Stroke colour."},
				{Name: "strokeWidth", Type: ParamNumber, Required: false, Default: 2.0, Min: f64(0), Max: f64(32), Description: "Stroke width in pixels."},
				{Name: "text", Type: ParamString, Required: false, Description: "Optional label text."},
				{Name: "textColor", Type: ParamColor, Required: false, Default: "#f8fafc", Description: "Label text colour."},
				{Name: "opacity", Type: ParamNumber, Required: false, Default: 1.0, Min: f64(0), Max: f64(1), Description: "Opacity (0..1)."},
				{Name: "animation", Type: ParamString, Required: false, Default: "none", Enum: []string{"none", "pulse-border", "float", "breathe", "glow"}, Description: "Optional CSS animation."},
			},
			Examples: []TaskSpec{
				{ID: "scifi-hex-body", Name: "Create Hexagonal Body", Skill: "primitive.create", Params: map[string]any{"kind": "regular-polygon", "slot": "outer-body", "sides": 6, "width": 180.0, "height": 180.0, "fill": "${theme.palette.panel}", "stroke": "${theme.palette.accent}"}},
			},
		},
		{
			ID:              "primitive.boolean",
			Version:         "1.0.0",
			Category:        "primitives",
			Summary:         "Perform deterministic 2D Boolean geometry composition (union, difference, intersection, exclusion)",
			Description:     "Combines two existing scene nodes/slots into a compound SVG path Node using the Go 2D polygon Boolean engine.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds a compound path Node to the Go scene.",
			Outputs:         []string{"scene.node"},
			Errors:          []string{"TARGET_NOT_FOUND", "EMPTY_BOOLEAN_RESULT", "VERTEX_LIMIT_EXCEEDED"},
			Parameters: []ParameterSchema{
				{Name: "op", Type: ParamString, Required: true, Enum: []string{"union", "difference", "intersection", "exclusion"}, Description: "2D Boolean set operation."},
				{Name: "targetA", Type: ParamString, Required: true, Description: "Slot name or Node ID of operand A."},
				{Name: "targetB", Type: ParamString, Required: true, Description: "Slot name or Node ID of operand B."},
				{Name: "name", Type: ParamString, Required: false, Description: "Name of resulting compound Node."},
				{Name: "slot", Type: ParamString, Required: false, Description: "Optional assembly slot name for result."},
				{Name: "removeInputs", Type: ParamBoolean, Required: false, Default: false, Description: "Remove source operand nodes after composition."},
			},
			Examples: []TaskSpec{
				{ID: "cutout-panel", Name: "Boolean Cutout Panel", Skill: "primitive.boolean", Params: map[string]any{"op": "difference", "targetA": "base-plate", "targetB": "cutout-slot", "name": "notched-plate"}},
			},
		},
		{
			ID:              "assembly.create",
			Version:         "1.0.0",
			Category:        "components",
			Summary:         "Create a Level-2 named Assembly from constituent slots and relative layout anchors",
			Description:     "Groups named slots created in the current scene into a persistent Assembly Group ready for reuse or promotion to a Component Definition.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Creates a named Assembly Group with stable Slots in the Go scene.",
			Outputs:         []string{"scene.group"},
			Errors:          []string{"EMPTY_SLOTS", "TARGET_NOT_FOUND"},
			Parameters: []ParameterSchema{
				{Name: "name", Type: ParamString, Required: true, Description: "Assembly name."},
				{Name: "slots", Type: ParamArray, Required: true, Description: "List of slot names created in the current stage to include in the assembly."},
				{Name: "anchors", Type: ParamObject, Required: false, Description: "Optional map of slotName -> AssemblyAnchor layout constraints ({pinLeft,pinRight,pinTop,pinBottom,centerX,centerY,preserveSize,preserveAspect,marginLeft,marginRight,marginTop,marginBottom})."},
			},
			Examples: []TaskSpec{
				{ID: "build-hex-asm", Name: "Assemble Hex Status Gauge", Skill: "assembly.create", Params: map[string]any{"name": "hex-gauge-asm", "slots": []any{"outer-body", "inner-gauge", "label"}}},
			},
		},
		{
			ID:              "component.define",
			Version:         "1.0.0",
			Category:        "components",
			Summary:         "Register a Level-2 Assembly as a versioned, reusable Level-3 Component Definition and publish it to the project Skill Catalogue",
			Description:     "Promotes a named Assembly into a SemVer-versioned, SHA-256 hashed CompositeDef with typed exposed parameters and persists it to workspace components/.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeModify},
			SideEffects:     "Writes a versioned Component Definition to components/<qualifiedName>@<version>.json and registers component.use:<qualifiedName>.",
			Outputs:         []string{"component.definition"},
			Errors:          []string{"ASSEMBLY_NOT_FOUND", "INVALID_PARAM_DEF", "COMPONENT_CYCLE"},
			Parameters: []ParameterSchema{
				{Name: "assembly", Type: ParamString, Required: true, Description: "Name or Group ID of the Assembly to promote."},
				{Name: "namespace", Type: ParamString, Required: false, Default: "project", Description: "Component namespace (e.g. 'network', 'scifi')."},
				{Name: "name", Type: ParamString, Required: true, Description: "Component short name (e.g. 'hex-status-gauge')."},
				{Name: "qualifiedName", Type: ParamString, Required: false, Description: "Full qualified name (defaults to '<namespace>.<name>')."},
				{Name: "version", Type: ParamString, Required: false, Default: "1.0.0", Description: "Semantic version (MAJOR.MINOR.PATCH)."},
				{Name: "description", Type: ParamString, Required: false, Description: "Human-readable component description."},
				{Name: "category", Type: ParamString, Required: false, Default: "components", Description: "Catalogue category."},
				{Name: "baseWidthPx", Type: ParamNumber, Required: false, Default: 186.0, Min: f64(16), Max: f64(2400), Description: "Reference base width in pixels for proportional instance scaling."},
				{Name: "baseHeightPx", Type: ParamNumber, Required: false, Default: 186.0, Min: f64(16), Max: f64(2400), Description: "Reference base height in pixels."},
				{Name: "parameters", Type: ParamArray, Required: false, Description: "Array of typed ComponentParamDef objects: {name, type ('string'|'number'|'integer'|'boolean'|'color'|'enum'), default, min?, max?, options?: string[], description?, bindings: [{slot, property}]}. Supported binding properties: text, value, minValue, maxValue, unit, color, fill, stroke, bgColor, width, height, sides, speed, play, visible, opacity."},
			},
			Examples: []TaskSpec{
				{ID: "define-hex-gauge", Name: "Define network.hex-status-gauge", Skill: "component.define", Params: map[string]any{
					"assembly": "hex-gauge-asm", "namespace": "network", "name": "hex-status-gauge", "version": "1.0.0",
					"parameters": []any{
						map[string]any{"name": "label", "type": "string", "default": "NODE-01", "bindings": []any{map[string]any{"slot": "label", "property": "text"}}},
						map[string]any{"name": "statusState", "type": "enum", "default": "nominal", "options": []any{"nominal", "warning", "critical"}},
					},
				}},
			},
		},
		{
			ID:              "component.instantiate",
			Version:         "1.0.0",
			Category:        "components",
			Summary:         "Instantiate a saved Level-3 Component Definition with validated per-instance parameter overrides",
			Description:     "Loads a registered Component Definition (from scene or workspace components/), applies typed overrides without mutating the master definition, and optionally exports its standalone SVG.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Adds an independent Level-4 Component Instance Group to the scene and optionally writes a versioned SVG artifact.",
			Outputs:         []string{"scene.group", "image/svg+xml"},
			Errors:          []string{"COMPONENT_NOT_FOUND", "INVALID_OVERRIDE"},
			Parameters: []ParameterSchema{
				{Name: "component", Type: ParamString, Required: true, Description: "Qualified name or ComponentID (e.g. 'network.hex-status-gauge')."},
				{Name: "version", Type: ParamString, Required: false, Description: "Optional pinned SemVer; defaults to latest registered version."},
				{Name: "instanceName", Type: ParamString, Required: false, Description: "Unique display/DOM name for this placed instance."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Placement centre X percentage."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Placement centre Y percentage."},
				{Name: "width", Type: ParamNumber, Required: false, Min: f64(16), Max: f64(8192), Description: "Optional layout-constrained target width in px."},
				{Name: "height", Type: ParamNumber, Required: false, Min: f64(16), Max: f64(8192), Description: "Optional layout-constrained target height in px."},
				{Name: "animationState", Type: ParamString, Required: false, Description: "Optional component-local animation preset state to activate."},
				{Name: "overrides", Type: ParamObject, Required: false, Description: "Map of exposed component parameter overrides (supports 'childSlot.param' for nested children)."},
				{Name: "standalone", Type: ParamBoolean, Required: false, Default: false, Description: "Start from a clean single-component canvas sized to the instance before exporting."},
				{Name: "bgColor", Type: ParamColor, Required: false, Default: "#070b14", Description: "Background colour when standalone is true."},
				{Name: "dtSafe", Type: ParamBoolean, Required: false, Default: true, Description: "Enforce Digital Twin 0.5.0-rc1 safe-SVG output when writing outputPath."},
			},
			Examples: []TaskSpec{
				{ID: "place-hex-01", Name: "Instantiate Hex Gauge 01", Skill: "component.instantiate", OutputPath: "hex-gauge-01.svg", Params: map[string]any{"component": "network.hex-status-gauge", "instanceName": "hex-gauge-01", "standalone": true, "overrides": map[string]any{"labelText": "CORE-01", "gaugeValue": 74.0}}},
			},
		},
		{
			ID:              "export.widget_package",
			Version:         "1.0.0",
			Category:        "exports",
			Summary:         "Export Stage 16C/16F collision-free Widget Package ZIP (widget-manifest.json + isolated SVG + svg-widget.js)",
			Description:     "Compiles the scene and packages a validated Stage 16F widget ZIP passing ValidateWidgetPackageDTCompatibility.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeArtifact},
			SideEffects:     "Writes a versioned *-package.zip artifact under outputs/.",
			Outputs:         []string{"application/zip"},
			Errors:          []string{"WIDGET_BUILD_FAILED", "DT_COMPAT_FAILED"},
			Parameters: []ParameterSchema{
				{Name: "widgetName", Type: ParamString, Required: false, Description: "Widget package display name."},
			},
			Examples: []TaskSpec{
				{ID: "export-router-pkg", Name: "Export Router Widget ZIP", Skill: "export.widget_package", OutputPath: "router-widget-package.zip", Params: map[string]any{"widgetName": "Router Status Widget"}},
			},
		},
		{
			ID:              "export.dt_svg",
			Version:         "1.0.0",
			Category:        "exports",
			Summary:         "Export Digital Twin 0.5.0-rc1 compliant Safe-SVG (dt-scene-v1 compatible)",
			Description:     "Compiles the scene via Scene.CompileSVG(DTSafeMode: true) with pure CSS @keyframes, reduced-motion rules, zero <script>/SMIL/CSS-url(), and unique semantic DOM IDs.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeArtifact},
			SideEffects:     "Writes a DT-validated .svg artifact under outputs/.",
			Outputs:         []string{"image/svg+xml"},
			Errors:          []string{"DT_SAFE_SVG_FAILED"},
			Parameters: []ParameterSchema{
				{Name: "instancePrefix", Type: ParamString, Required: false, Description: "Optional DOM ID namespace prefix."},
				{Name: "includeBgRect", Type: ParamBoolean, Required: false, Default: true, Description: "Emit explicit canvas background <rect>."},
			},
			Examples: []TaskSpec{
				{ID: "export-dt-scene", Name: "Export DT-Safe Network Scene SVG", Skill: "export.dt_svg", OutputPath: "netmon-dt-scene.svg", Validations: []ValidationCheck{{Type: "dt_safe_svg"}, {Type: "sha256_recorded"}}, Params: map[string]any{"includeBgRect": true}},
			},
		},
		{
			ID:              "export.dtpack",
			Version:         "1.0.0",
			Category:        "exports",
			Summary:         "Export deterministic Digital Twin 0.5.0-rc1 .dtpack archive (dtpack.json + scene-manifest.yaml + DT-safe SVG)",
			Description:     "Packages a dt-pack-v1 ZIP archive verifiable directly by nigel/digital-twin pkg/dtpack, dt-designer sceneexport, and dt-presenter.",
			MinMacroVersion: SchemaVersion,
			Permissions:     []PermissionScope{ScopeExecute, ScopeArtifact},
			SideEffects:     "Writes a versioned .dtpack archive under outputs/.",
			Outputs:         []string{"application/vnd.dt-pack+zip"},
			Errors:          []string{"DTPACK_BUILD_FAILED", "DT_SAFE_SVG_FAILED"},
			Parameters: []ParameterSchema{
				{Name: "sceneKey", Type: ParamString, Required: true, Description: "DT scene_key identifier (^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$)."},
				{Name: "sceneTitle", Type: ParamString, Required: true, Description: "Human-readable DT scene title."},
				{Name: "svgFilename", Type: ParamString, Required: false, Default: "scene.svg", Description: "SVG filename inside the .dtpack archive."},
			},
			Examples: []TaskSpec{
				{ID: "export-netmon-dtpack", Name: "Export Network Monitor .dtpack", Skill: "export.dtpack", OutputPath: "scifi-netmon.dtpack", Params: map[string]any{"sceneKey": "scifi-netmon", "sceneTitle": "Sci-Fi Network Monitor", "svgFilename": "scifi-netmon.svg"}},
			},
		},
		// Stage 23 — Visual Design, Nested Components, Layout Constraints, Masks, Theme & Local Animation Skills
		{
			ID: "primitive.update", Version: "1.0.0", Category: "primitives",
			Summary:     "Edit an existing parametric primitive's geometry and styling in place.",
			Description: "Updates an existing parametric primitive node by slot/name/ID without changing its identity, preserving group membership and bindings.",
			Parameters: []ParameterSchema{
				{Name: "target", Type: ParamString, Required: true, Description: "Slot name, node name, or node ID to update."},
				{Name: "kind", Type: ParamString, Required: false, Description: "Optional new primitive kind."},
				{Name: "sides", Type: ParamInteger, Required: false, Min: f64(3), Max: f64(64)},
				{Name: "innerRatio", Type: ParamNumber, Required: false, Min: f64(0.05), Max: f64(0.95)},
				{Name: "cornerRadius", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(400)},
				{Name: "chamferTL", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(400)},
				{Name: "chamferTR", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(400)},
				{Name: "chamferBR", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(400)},
				{Name: "chamferBL", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(400)},
				{Name: "width", Type: ParamNumber, Required: false, Min: f64(8), Max: f64(4096)},
				{Name: "height", Type: ParamNumber, Required: false, Min: f64(8), Max: f64(4096)},
				{Name: "fill", Type: ParamColor, Required: false},
				{Name: "stroke", Type: ParamColor, Required: false},
				{Name: "strokeWidth", Type: ParamNumber, Required: false, Min: f64(0), Max: f64(64)},
				{Name: "rotation", Type: ParamNumber, Required: false, Min: f64(-360), Max: f64(360)},
			},
			Outputs: []string{"scene.node"}, Errors: []string{"TARGET_NOT_FOUND", "INVALID_PRIMITIVE"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "update-frame", Name: "Adjust panel chamfer", Skill: "primitive.update",
				Params: map[string]any{"target": "frame", "chamferTL": 18, "strokeWidth": 2.5},
			}},
		},
		{
			ID: "primitive.bezier_edit", Version: "1.0.0", Category: "primitives",
			Summary:     "Add, update, remove, or close editable cubic Bézier anchors on a path node.",
			Description: "Edits a node's structured BezierAnchor handles authoritatively in Go and recompiles its SVG path.",
			Parameters: []ParameterSchema{
				{Name: "target", Type: ParamString, Required: true, Description: "Slot name, node name, or node ID."},
				{Name: "action", Type: ParamString, Required: true, Enum: []string{"add", "update", "remove", "toggle_closed", "convert"}},
				{Name: "index", Type: ParamInteger, Required: false, Default: -1, Description: "Anchor index (-1 appends on add)."},
				{Name: "anchor", Type: ParamObject, Required: false, Description: "Anchor object: {x, y, inX, inY, outX, outY, smooth}."},
				{Name: "closed", Type: ParamBoolean, Required: false, Default: false, Description: "Closed path toggle when action is toggle_closed."},
			},
			Outputs: []string{"scene.node"}, Errors: []string{"TARGET_NOT_FOUND", "INVALID_BEZIER"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "add-bezier-anchor", Name: "Insert smooth midpoint anchor", Skill: "primitive.bezier_edit",
				Params: map[string]any{"target": "hud-curve", "action": "add", "index": 1, "anchor": map[string]any{"x": 0, "y": -16, "outX": 20, "outY": -16, "smooth": true}},
			}},
		},
		{
			ID: "primitive.boolean_update", Version: "1.0.0", Category: "primitives",
			Summary:     "Non-destructively change a Boolean node's operation or re-evaluate from its source shapes.",
			Description: "Recomputes an existing 2D Boolean compound node in place (union, difference, intersection, exclusion) preserving ID and styling.",
			Parameters: []ParameterSchema{
				{Name: "target", Type: ParamString, Required: true, Description: "Target Boolean node slot/name/ID."},
				{Name: "op", Type: ParamString, Required: true, Enum: []string{"union", "difference", "intersection", "exclusion"}},
				{Name: "nodeA", Type: ParamString, Required: false, Description: "Optional replacement operand A slot/name/ID."},
				{Name: "nodeB", Type: ParamString, Required: false, Description: "Optional replacement operand B slot/name/ID."},
			},
			Outputs: []string{"scene.node"}, Errors: []string{"TARGET_NOT_FOUND", "BOOLEAN_FAILED"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "switch-bool-op", Name: "Switch compound shape to difference", Skill: "primitive.boolean_update",
				Params: map[string]any{"target": "notched-plate", "op": "difference"},
			}},
		},
		{
			ID: "node.set_clip_mask", Version: "1.0.0", Category: "primitives",
			Summary:     "Pair or clear an SVG <clipPath> and/or <mask> target on a node.",
			Description: "Assigns another scene node as a clipPath or luminance/alpha/invert SVG mask target on the target node.",
			Parameters: []ParameterSchema{
				{Name: "target", Type: ParamString, Required: true, Description: "Node slot/name/ID to clip or mask."},
				{Name: "clipTarget", Type: ParamString, Required: false, Description: "Optional clipPath source node slot/name/ID."},
				{Name: "maskTarget", Type: ParamString, Required: false, Description: "Optional mask source node slot/name/ID."},
				{Name: "maskMode", Type: ParamString, Required: false, Default: "luminance", Enum: []string{"luminance", "alpha", "invert"}},
			},
			Outputs: []string{"scene.node"}, Errors: []string{"TARGET_NOT_FOUND", "INVALID_MASK"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "apply-invert-mask", Name: "Apply inverted hex mask", Skill: "node.set_clip_mask",
				Params: map[string]any{"target": "panel-bg", "maskTarget": "hex-cutout", "maskMode": "invert"},
			}},
		},
		{
			ID: "component.nest_child", Version: "1.0.0", Category: "components",
			Summary:     "Embed a reusable child component inside a parent component definition.",
			Description: "Attaches a versioned reusable child component slot into a parent ComponentDef with relative placement, active layout anchor, parameter forwarding (paramBindings: {childParam: parentParam}), and defaultOverrides. Persists updated parent component to workspace components/.",
			Parameters: []ParameterSchema{
				{Name: "parent", Type: ParamString, Required: true, Description: "Parent component qualifiedName (e.g. network.rack-card)."},
				{Name: "slot", Type: ParamString, Required: true, Description: "Unique child slot name inside parent (e.g. primary-gauge)."},
				{Name: "childComponent", Type: ParamString, Required: true, Description: "Child component qualifiedName (e.g. network.hex-status-gauge)."},
				{Name: "x", Type: ParamNumber, Required: false, Default: 0.0, Description: "Offset X in px relative to parent center."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 0.0, Description: "Offset Y in px relative to parent center."},
				{Name: "width", Type: ParamNumber, Required: false, Description: "Optional initial width in px for the nested child."},
				{Name: "height", Type: ParamNumber, Required: false, Description: "Optional initial height in px for the nested child."},
				{Name: "anchor", Type: ParamObject, Required: false, Description: "Optional AssemblyAnchor layout constraint ({pinLeft,pinRight,pinTop,pinBottom,centerX,centerY,preserveSize,preserveAspect,marginLeft,marginRight,marginTop,marginBottom})."},
				{Name: "paramBindings", Type: ParamObject, Required: false, Description: "Map of childParamName -> parentParamName forwarded on instantiation."},
				{Name: "defaultOverrides", Type: ParamObject, Required: false, Description: "Default child parameter override values."},
			},
			Outputs: []string{"scene.component"}, Errors: []string{"COMPONENT_NOT_FOUND", "CYCLE_DETECTED", "DEPTH_EXCEEDED"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "nest-hex-in-rack", Name: "Nest hex gauge inside rack panel", Skill: "component.nest_child",
				Params: map[string]any{
					"parent": "network.rack-panel", "slot": "primary-gauge", "childComponent": "network.hex-status-gauge",
					"x": 110, "y": 0, "width": 130, "height": 130,
					"anchor":        map[string]any{"pinRight": true, "centerY": true, "preserveSize": true, "marginRight": 18},
					"paramBindings": map[string]any{"utilization": "cpuLoad", "accent": "accentColor"},
				},
			}},
		},
		{
			ID: "component.set_layout_anchors", Version: "1.0.0", Category: "components",
			Summary:     "Configure active layout constraints (pinning, margins, preserveSize) on a component's slots.",
			Description: "Persists AssemblyAnchor rules onto a saved ComponentDef so resizing instances keeps pinned edges, margins, and icons crisp.",
			Parameters: []ParameterSchema{
				{Name: "component", Type: ParamString, Required: true, Description: "Target component qualifiedName."},
				{Name: "anchors", Type: ParamObject, Required: true, Description: "Map of slotName -> AssemblyAnchor object."},
			},
			Outputs: []string{"scene.component"}, Errors: []string{"COMPONENT_NOT_FOUND"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "set-rack-anchors", Name: "Pin badge and stretch frame", Skill: "component.set_layout_anchors",
				Params: map[string]any{"component": "network.rack-panel", "anchors": map[string]any{"badge": map[string]any{"pinLeft": true, "pinTop": true, "preserveSize": true, "marginLeft": 20, "marginTop": 20}}},
			}},
		},
		{
			ID: "component.resize", Version: "1.0.0", Category: "components",
			Summary:     "Resize a placed component instance using its active layout constraints.",
			Description: "Evaluates edge pinning, margins, and preserveSize constraints across direct slots and nested child component instances.",
			Parameters: []ParameterSchema{
				{Name: "instance", Type: ParamString, Required: true, Description: "Placed instance name or group ID."},
				{Name: "width", Type: ParamNumber, Required: true, Min: f64(16), Max: f64(8192)},
				{Name: "height", Type: ParamNumber, Required: true, Min: f64(16), Max: f64(8192)},
			},
			Outputs: []string{"scene.group", "image/svg+xml"}, Errors: []string{"INSTANCE_NOT_FOUND", "INVALID_DIMENSIONS"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "resize-rack", Name: "Resize rack panel to wide HUD layout", Skill: "component.resize",
				Params: map[string]any{"instance": "rack-alpha", "width": 520, "height": 200},
			}},
		},
		{
			ID: "component.define_anim_preset", Version: "1.0.0", Category: "components",
			Summary:     "Define a named component-local animation preset (e.g. nominal, warning, critical, idle).",
			Description: "Attaches a reusable animation state preset onto a ComponentDef controlling play, speed, color, opacity, and playbackMode across direct or nested child slots.",
			Parameters: []ParameterSchema{
				{Name: "component", Type: ParamString, Required: true, Description: "Component qualifiedName."},
				{Name: "name", Type: ParamString, Required: true, Description: "Preset state name (e.g. nominal, warning, critical, idle)."},
				{Name: "description", Type: ParamString, Required: false},
				{Name: "actions", Type: ParamArray, Required: true, Description: "Array of {slot, play, speed, color, opacity, playbackMode} actions (supports nested 'childSlot.innerSlot')."},
			},
			Outputs: []string{"scene.component"}, Errors: []string{"COMPONENT_NOT_FOUND", "INVALID_PRESET"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "define-critical-state", Name: "Define critical animation preset", Skill: "component.define_anim_preset",
				Params: map[string]any{"component": "network.rack-panel", "name": "critical", "actions": []any{map[string]any{"slot": "beacon", "play": true, "speed": 0.6, "color": "#ef4444"}}},
			}},
		},
		{
			ID: "component.set_anim_state", Version: "1.0.0", Category: "components",
			Summary:     "Activate a named component-local animation preset on a placed component instance.",
			Description: "Applies all slot animation mutations of the named preset atomically and emits data-animation-state in compiled SVG.",
			Parameters: []ParameterSchema{
				{Name: "instance", Type: ParamString, Required: true, Description: "Placed instance name or group ID."},
				{Name: "state", Type: ParamString, Required: true, Description: "Preset name defined on the component."},
			},
			Outputs: []string{"scene.group", "image/svg+xml"}, Errors: []string{"INSTANCE_NOT_FOUND", "PRESET_NOT_FOUND"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "set-critical-state", Name: "Switch rack-alpha to critical state", Skill: "component.set_anim_state",
				Params: map[string]any{"instance": "rack-alpha", "state": "critical"},
			}},
		},
		{
			ID: "theme.update_tokens", Version: "1.0.0", Category: "theme",
			Summary:     "Update authoritative scene theme design tokens and reapply bound objects.",
			Description: "Updates palette, typography, spacing, radii, or animationDefaults tokens on Scene.Theme and atomically resolves all object tokenBindings.",
			Parameters: []ParameterSchema{
				{Name: "category", Type: ParamString, Required: false, Default: "palette", Enum: []string{"palette", "typography", "spacing", "radii", "animationDefaults"}},
				{Name: "tokens", Type: ParamObject, Required: true, Description: "Key -> value map of theme tokens to update."},
				{Name: "applyNow", Type: ParamBoolean, Required: false, Default: true},
			},
			Outputs: []string{"scene.theme"}, Errors: []string{"INVALID_THEME"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "apply-amber-theme", Name: "Update theme accent token", Skill: "theme.update_tokens",
				Params: map[string]any{"category": "palette", "tokens": map[string]any{"accent": "#f59e0b"}, "applyNow": true},
			}},
		},
		// Stage 24 — Shared Versioned Component & Theme Libraries + Digital Twin Telemetry Bindings
		{
			ID: "library.publish", Version: "1.0.0", Category: "libraries",
			Summary:     "Publish a workspace reusable component to a cross-project versioned shared library.",
			Description: "Publishes an immutable versioned CompositeDef (with upgrade compatibility verification, SHA-256 integrity hash, and dependency provenance) into <WorkflowsRoot>/_libraries/<library>/.",
			Parameters: []ParameterSchema{
				{Name: "library", Type: ParamString, Required: true, Description: "Shared library identifier (e.g. scifi-netmon-lib)."},
				{Name: "component", Type: ParamString, Required: true, Description: "Workspace component qualifiedName to publish (e.g. network.hex-telemetry-gauge)."},
				{Name: "version", Type: ParamString, Required: false, Description: "Optional explicit SemVer override (e.g. 1.1.0)."},
				{Name: "force", Type: ParamBoolean, Required: false, Default: false, Description: "Allow publishing even if upgrade compatibility detects breaking parameter removals."},
			},
			Outputs: []string{"library.component"}, Errors: []string{"COMPONENT_NOT_FOUND", "INCOMPATIBLE_UPGRADE", "INVALID_LIBRARY"},
			Permissions: []PermissionScope{ScopeModify, ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "publish-hex-gauge", Name: "Publish hex gauge to shared library", Skill: "library.publish",
				Params: map[string]any{"library": "scifi-netmon-lib", "component": "network.hex-telemetry-gauge", "version": "1.0.0"},
			}},
		},
		{
			ID: "library.import", Version: "1.0.0", Category: "libraries",
			Summary:     "Import a version-pinned reusable component (and its dependencies) from a shared library.",
			Description: "Verifies SHA-256 integrity of a published shared library component, imports it (and optionally its transitive child component dependencies) into the workspace components/ registry, and loads it into the active stage scene.",
			Parameters: []ParameterSchema{
				{Name: "library", Type: ParamString, Required: true, Description: "Shared library identifier (e.g. scifi-netmon-lib)."},
				{Name: "component", Type: ParamString, Required: true, Description: "Component qualifiedName in the shared library."},
				{Name: "version", Type: ParamString, Required: false, Description: "Optional pinned SemVer (empty imports the library's active version)."},
				{Name: "includeDependencies", Type: ParamBoolean, Required: false, Default: true, Description: "Also import transitive child component dependencies from the same library."},
			},
			Outputs: []string{"scene.component"}, Errors: []string{"LIBRARY_NOT_FOUND", "COMPONENT_NOT_FOUND", "HASH_MISMATCH"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "import-hex-gauge", Name: "Import shared hex gauge v1.0.0", Skill: "library.import",
				Params: map[string]any{"library": "scifi-netmon-lib", "component": "network.hex-telemetry-gauge", "version": "1.0.0", "includeDependencies": true},
			}},
		},
		{
			ID: "library.publish_theme", Version: "1.0.0", Category: "libraries",
			Summary:     "Publish the current project theme configuration to a shared versioned theme library.",
			Description: "Stores an immutable SHA-256 verified ThemeConfig snapshot in <WorkflowsRoot>/_libraries/<library>/themes/ for reuse across projects.",
			Parameters: []ParameterSchema{
				{Name: "library", Type: ParamString, Required: true, Description: "Shared library identifier."},
				{Name: "name", Type: ParamString, Required: false, Description: "Optional theme name override (defaults to master theme name)."},
				{Name: "version", Type: ParamString, Required: false, Description: "Optional SemVer override (defaults to master theme version)."},
			},
			Outputs: []string{"library.theme"}, Errors: []string{"INVALID_LIBRARY", "INVALID_THEME"},
			Permissions: []PermissionScope{ScopeModify, ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "publish-aether-theme", Name: "Publish Aether Dark theme", Skill: "library.publish_theme",
				Params: map[string]any{"library": "scifi-netmon-lib", "name": "aether-dark", "version": "1.0.0"},
			}},
		},
		{
			ID: "library.import_theme", Version: "1.0.0", Category: "libraries",
			Summary:     "Import a version-pinned shared theme and apply its tokens to the current stage scene.",
			Description: "Loads a SHA-256 verified ThemeConfig from a shared library and updates Scene.Theme palette and typography tokens.",
			Parameters: []ParameterSchema{
				{Name: "library", Type: ParamString, Required: true, Description: "Shared library identifier."},
				{Name: "theme", Type: ParamString, Required: true, Description: "Theme name inside the shared library."},
				{Name: "version", Type: ParamString, Required: false, Description: "Optional pinned SemVer (empty imports active version)."},
				{Name: "applyNow", Type: ParamBoolean, Required: false, Default: true, Description: "Immediately apply resolved tokens to bound scene objects."},
			},
			Outputs: []string{"scene.theme"}, Errors: []string{"LIBRARY_NOT_FOUND", "THEME_NOT_FOUND", "HASH_MISMATCH"},
			Permissions: []PermissionScope{ScopeExecute}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "import-aether-theme", Name: "Import shared Aether Dark theme", Skill: "library.import_theme",
				Params: map[string]any{"library": "scifi-netmon-lib", "theme": "aether-dark", "version": "1.0.0", "applyNow": true},
			}},
		},
		{
			ID: "export.dt_telemetry_manifest", Version: "1.0.0", Category: "export",
			Summary:     "Export a versioned Digital Twin telemetry-binding manifest (dt-telemetry-bindings-v1) for the current scene.",
			Description: "Emits a machine-readable JSON manifest mapping placed component instances, semantic SVG targets, and exposed widget parameters to suggested Digital Twin telemetry topics alongside DT 0.5.0-rc1 Safe-SVG compatibility verification.",
			Parameters: []ParameterSchema{
				{Name: "sceneKey", Type: ParamString, Required: true, Description: "Unique DT scene key (e.g. scifi-rack-telemetry)."},
				{Name: "sceneTitle", Type: ParamString, Required: true, Description: "Human-readable DT scene title."},
			},
			Outputs: []string{"application/json"}, Errors: []string{"EXPORT_FAILED"},
			Permissions: []PermissionScope{ScopeExecute, ScopeArtifact}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "export-telemetry-manifest", Name: "Export DT Telemetry Binding Manifest", Skill: "export.dt_telemetry_manifest",
				OutputPath: "outputs/telemetry-bindings.json",
				Params:     map[string]any{"sceneKey": "scifi-rack-telemetry", "sceneTitle": "Sci-Fi Rack Telemetry"},
			}},
		},
		{
			ID: "slideshow.build", Version: "1.0.0", Category: "slideshow",
			Summary:     "Build a portable framed Ken Burns slideshow (SVG slides + optional MP4 with looped audio) natively in Go.",
			Description: "Discovers PNG/JPEG/WebP images in a workspace-relative directory (supporting spaces and Unicode filenames), computes frame-aligned hold and transition durations with exact complete audio loops when audio is configured, generates standalone animated mitered-frame SVG slides without any external dependencies, and optionally compiles a Full HD H.264/AAC MP4 using pure-Go frame rendering and optional FFmpeg.",
			Parameters: []ParameterSchema{
				{Name: "imageDir", Type: ParamString, Required: true, Description: "Workspace-relative directory containing source PNG/JPEG/WebP images."},
				{Name: "audioFile", Type: ParamString, Required: false, Description: "Optional workspace-relative audio file (.mp3, .wav, .m4a, .aac, .ogg, .flac) for MP4 compilation."},
				{Name: "loopAudio", Type: ParamBoolean, Required: false, Default: true, Description: "Loop audio for exact complete integer loops and extend hold/transition durations cleanly."},
				{Name: "minHoldSec", Type: ParamNumber, Required: false, Default: 5.0, Min: f64(1), Max: f64(60), Description: "Minimum solo visible hold time per image in seconds."},
				{Name: "minTransitionSec", Type: ParamNumber, Required: false, Default: 5.0, Min: f64(0), Max: f64(30), Description: "Minimum smooth crossfade transition duration between slides in seconds."},
				{Name: "fps", Type: ParamInteger, Required: false, Default: 24, Min: f64(1), Max: f64(60), Description: "Frames per second for MP4 compilation."},
				{Name: "canvasWidth", Type: ParamInteger, Required: false, Default: 1920, Min: f64(320), Max: f64(3840), Description: "Output video canvas width in pixels."},
				{Name: "canvasHeight", Type: ParamInteger, Required: false, Default: 1080, Min: f64(240), Max: f64(2160), Description: "Output video canvas height in pixels."},
				{Name: "maxImageHeight", Type: ParamInteger, Required: false, Default: 960, Min: f64(160), Max: f64(1080), Description: "Maximum framed picture height inside the canvas."},
				{Name: "bgColor", Type: ParamColor, Required: false, Default: "#0c0e14", Description: "Gallery canvas background colour."},
				{Name: "frameStyles", Type: ParamArray, Required: false, Description: "Array of mitered frame styles rotated across slides (none, walnut, gold, matte, obsidian)."},
				{Name: "frameDepth", Type: ParamNumber, Required: false, Default: 46.0, Min: f64(0), Max: f64(120), Description: "Mitered picture frame moulding depth in pixels."},
				{Name: "frameShadow", Type: ParamNumber, Required: false, Default: 0.68, Min: f64(0), Max: f64(1), Description: "Inner aperture drop shadow intensity (0..1)."},
				{Name: "kenBurns", Type: ParamBoolean, Required: false, Default: true, Description: "Apply smooth alternating Ken Burns zoom/pan camera trajectories."},
				{Name: "exportSvgSlides", Type: ParamBoolean, Required: false, Default: true, Description: "Write standalone animated SVG slides (zero external dependencies required)."},
				{Name: "exportMp4", Type: ParamBoolean, Required: false, Default: false, Description: "Compile H.264/AAC MP4 video (requires only optional FFmpeg; frame overlays are rendered in pure Go)."},
				{Name: "outputFilename", Type: ParamString, Required: false, Default: "slideshow.mp4", Description: "Filename for compiled MP4 inside versioned task outputs."},
				{Name: "maxWorkers", Type: ParamInteger, Required: false, Default: 2, Min: f64(1), Max: f64(4), Description: "Maximum concurrent slide clip render workers for MP4 compilation."},
			},
			Outputs: []string{"application/json", "image/svg+xml", "video/mp4"},
			Errors:  []string{"INVALID_PATH", "NO_IMAGES", "MISSING_DEPENDENCY", "MEDIA_RENDER_FAILED"},
			Permissions: []PermissionScope{ScopeExecute, ScopeArtifact}, MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "build-gallery-slideshow", Name: "Build Framed Ken Burns Slideshow", Skill: "slideshow.build",
				OutputPath: "slideshow-plan.json",
				Params: map[string]any{
					"imageDir":         "assets/slides",
					"audioFile":        "assets/soundtrack.mp3",
					"loopAudio":        true,
					"minHoldSec":       5.0,
					"minTransitionSec": 5.0,
					"frameStyles":      []any{"walnut", "gold", "obsidian", "matte"},
					"exportSvgSlides":  true,
					"exportMp4":        false,
				},
			}},
		},
		{
			ID: "applet.invoke", Version: "1.0.0", Category: "applets",
			Summary:     "Invoke a registered compiled Go applet to create or update a reusable graphical component",
			Description: "Executes a registered in-process compiled Go applet against the active stage Scene, producing or updating editable grouped Studio objects, semantic widget parameters, optional DT metric binding metadata, and optional compiled SVG output.",
			Parameters: []ParameterSchema{
				{Name: "applet", Type: ParamString, Required: true, Description: "Registered compiled Go applet identifier (e.g. 'cpu-server-status')."},
				{Name: "instance", Type: ParamString, Required: false, Description: "Logical component instance name for create/update targeting."},
				{Name: "mode", Type: ParamString, Required: false, Default: "upsert", Enum: []string{"upsert", "create", "update"}, Description: "Invocation mode: upsert (default), create, or update."},
				{Name: "params", Type: ParamObject, Required: false, Description: "Typed parameter map passed directly to the compiled applet."},
				{Name: "resizeCanvas", Type: ParamBoolean, Required: false, Default: false, Description: "Resize the active scene canvas to fit the applet dimensions."},
				{Name: "dtSafe", Type: ParamBoolean, Required: false, Default: false, Description: "Compile and validate Digital Twin 0.5.0-rc1 Safe-SVG output."},
				{Name: "metricTopic", Type: ParamString, Required: false, Description: "Optional future Digital Twin metric topic descriptor recorded on the component binding."},
				{Name: "metricSource", Type: ParamString, Required: false, Description: "Optional future telemetry source identifier."},
			},
			Outputs:         []string{"scene.group", "image/svg+xml"},
			Errors:          []string{"APPLET_NOT_FOUND", "INVALID_PARAM", "OUT_OF_RANGE", "CONSTRAINT_VIOLATION"},
			Permissions:     []PermissionScope{ScopeExecute},
			SideEffects:     "Creates or updates a persistent applet-managed Group and member objects in the active Go Scene.",
			MinMacroVersion: SchemaVersion,
			Examples: []TaskSpec{{
				ID: "render-cpu-status", Name: "Invoke CPU/Server Status Applet", Skill: "applet.invoke",
				OutputPath: "srv-01-cpu.svg",
				Params: map[string]any{
					"applet":       "cpu-server-status",
					"instance":     "rack-srv-01",
					"mode":         "upsert",
					"resizeCanvas": true,
					"dtSafe":       true,
					"params": map[string]any{
						"cpuPercent":    74.0,
						"serverName":    "SRV-01",
						"warnThreshold": 70.0,
						"critThreshold": 90.0,
						"width":         260.0,
						"height":        260.0,
						"theme":         "dark-blue-gold",
					},
				},
			}},
		},
	}

	cat := make(map[string]SkillSpec, len(skills))
	for _, sk := range skills {
		cat[sk.ID] = sk
	}
	return cat
}

var defaultCatalogue = buildSkillCatalogue()

// ListSkills returns all registered skills sorted deterministically by ID (optionally filtered by category).
func ListSkills(category string) []SkillSpec {
	catFilter := strings.ToLower(strings.TrimSpace(category))
	out := make([]SkillSpec, 0, len(defaultCatalogue))
	for _, sk := range defaultCatalogue {
		if catFilter != "" && strings.ToLower(sk.Category) != catFilter {
			continue
		}
		out = append(out, sk)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// GetSkill looks up a single authoritative SkillSpec by ID.
func GetSkill(skillID string) (SkillSpec, bool) {
	sk, ok := defaultCatalogue[strings.TrimSpace(skillID)]
	return sk, ok
}

// SkillIDs returns the sorted slice of all valid registered skill IDs.
func SkillIDs() []string {
	ids := make([]string, 0, len(defaultCatalogue))
	for id := range defaultCatalogue {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ProjectComponentSkill synthesizes a machine-readable SkillSpec ("component.use:<qualifiedName>")
// directly from a saved Level-3 CompositeDef so external AI agents can discover and instantiate
// project-scoped components without inspecting their internal primitives.
func ProjectComponentSkill(def scene.CompositeDef) SkillSpec {
	qName := strings.TrimSpace(def.QualifiedName)
	if qName == "" {
		qName = strings.TrimSpace(def.Name)
	}
	params := []ParameterSchema{
		{Name: "instanceName", Type: ParamString, Required: false, Description: "Unique display/DOM name for this placed instance."},
		{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Placement centre X percentage."},
		{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Placement centre Y percentage."},
		{Name: "width", Type: ParamNumber, Required: false, Min: f64(16), Max: f64(8192), Description: "Optional layout-constrained target width in px."},
		{Name: "height", Type: ParamNumber, Required: false, Min: f64(16), Max: f64(8192), Description: "Optional layout-constrained target height in px."},
		{Name: "animationState", Type: ParamString, Required: false, Description: "Optional component-local animation preset state to activate (e.g. nominal, warning, critical, idle)."},
		{Name: "standalone", Type: ParamBoolean, Required: false, Default: false, Description: "Render on an isolated canvas sized to this component."},
		{Name: "bgColor", Type: ParamColor, Required: false, Default: "#070b14", Description: "Background colour when standalone is true."},
		{Name: "dtSafe", Type: ParamBoolean, Required: false, Default: true, Description: "Validate output against Digital Twin 0.5.0-rc1 safe-SVG rules."},
	}
	exampleParams := map[string]any{
		"instanceName": qName + "-01",
		"standalone":   true,
	}
	for _, cp := range def.ComponentParameters {
		pt := ParamType(strings.ToLower(strings.TrimSpace(cp.Type)))
		if pt == "" {
			pt = ParamString
		}
		params = append(params, ParameterSchema{
			Name:        cp.Name,
			Type:        pt,
			Required:    false,
			Default:     cp.Default,
			Min:         cp.Min,
			Max:         cp.Max,
			Enum:        cp.Options,
			Description: cp.Description,
		})
		if cp.Default != nil {
			exampleParams[cp.Name] = cp.Default
		}
	}
	ver := def.Version
	if ver == "" {
		ver = "1.0.0"
	}
	return SkillSpec{
		ID:              "component.use:" + qName,
		Version:         ver,
		Category:        "project_components",
		Summary:         fmt.Sprintf("Instantiate reusable component %s (v%s)", qName, ver),
		Description:     def.Description,
		Parameters:      params,
		Outputs:         []string{"scene.group", "image/svg+xml"},
		Errors:          []string{"COMPONENT_NOT_FOUND", "INVALID_OVERRIDE"},
		Permissions:     []PermissionScope{ScopeExecute},
		SideEffects:     fmt.Sprintf("Instantiates %s v%s with per-instance parameter overrides.", qName, ver),
		MinMacroVersion: SchemaVersion,
		Examples: []TaskSpec{{
			ID:         "use-" + strings.ReplaceAll(qName, ".", "-"),
			Name:       "Instantiate " + qName,
			Skill:      "component.use:" + qName,
			OutputPath: strings.ReplaceAll(qName, ".", "-") + ".svg",
			Params:     exampleParams,
		}},
	}
}
