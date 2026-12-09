package workflow

import (
	"sort"
	"strings"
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
				{Name: "x", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Centre X percentage (0..100)."},
				{Name: "y", Type: ParamNumber, Required: false, Default: 50.0, Min: f64(0), Max: f64(100), Description: "Centre Y percentage (0..100)."},
				{Name: "width", Type: ParamNumber, Required: false, Default: 180.0, Min: f64(12), Max: f64(2400), Description: "Width in pixels."},
				{Name: "height", Type: ParamNumber, Required: false, Default: 120.0, Min: f64(12), Max: f64(2400), Description: "Height in pixels."},
				{Name: "color", Type: ParamColor, Required: false, Default: "#38bdf8", Description: "Primary indicator/text colour."},
				{Name: "speed", Type: ParamNumber, Required: false, Default: 2.0, Min: f64(0.1), Max: f64(30), Description: "Cycle duration in seconds."},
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
				{Name: "vignette", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(1), Description: "Vignette strength (0..1)."},
				{Name: "filmGrain", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(1), Description: "Film grain intensity (0..1)."},
				{Name: "chromaticAberration", Type: ParamNumber, Required: false, Default: 0.0, Min: f64(0), Max: f64(1), Description: "Chromatic aberration intensity (0..1)."},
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
