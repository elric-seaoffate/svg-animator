package workflow

// GenerateMasterJSONSchema produces the authoritative JSON Schema (Draft 2020-12)
// for a Stage 22 MasterScript directly from the live Go macro-language constants and SkillCatalogue.
func GenerateMasterJSONSchema() map[string]any {
	return map[string]any{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"$id":                  "https://svg-animator.local/schemas/workflow/v1/master-script.schema.json",
		"title":                "SVG Animator Studio Stage 22 Master Workflow Script",
		"description":          "Authoritative machine-readable contract for hierarchical visual-generation master scripts (YAML or JSON).",
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"schemaVersion", "project", "subprojects"},
		"properties": map[string]any{
			"schemaVersion": map[string]any{
				"type":        "string",
				"enum":        SupportedSchemaVersions,
				"description": "Macro-language semantic version.",
			},
			"project": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"id", "name", "version"},
				"properties": map[string]any{
					"id":          map[string]any{"type": "string", "pattern": validIDRe.String()},
					"name":        map[string]any{"type": "string", "minLength": 1},
					"description": map[string]any{"type": "string"},
					"version":     map[string]any{"type": "string", "minLength": 1},
					"author":      map[string]any{"type": "string"},
					"createdAt":   map[string]any{"type": "string"},
				},
			},
			"theme":            themeJSONSchema(),
			"assets":           map[string]any{"type": "array", "items": assetRefJSONSchema()},
			"defaults":         map[string]any{"type": "object"},
			"failurePolicy":    map[string]any{"type": "string", "enum": []string{"stop", "continue", "skip_dependents"}},
			"approvalRequired": map[string]any{"type": "boolean"},
			"subprojects": map[string]any{
				"type":     "array",
				"minItems": 1,
				"maxItems": MaxSubprojects,
				"items":    subprojectJSONSchema(),
			},
		},
	}
}

// GenerateChildJSONSchema produces the authoritative JSON Schema (Draft 2020-12)
// for a Stage 22 ChildScript directly from the live Go SkillCatalogue.
func GenerateChildJSONSchema() map[string]any {
	return map[string]any{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"$id":                  "https://svg-animator.local/schemas/workflow/v1/child-script.schema.json",
		"title":                "SVG Animator Studio Stage 22 Child Workflow Script",
		"description":          "Authoritative machine-readable contract for reusable fine-grained visual-generation child scripts.",
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"schemaVersion", "id", "name", "version", "tasks"},
		"properties": map[string]any{
			"schemaVersion": map[string]any{"type": "string", "enum": SupportedSchemaVersions},
			"id":            map[string]any{"type": "string", "pattern": validIDRe.String()},
			"name":          map[string]any{"type": "string", "minLength": 1},
			"version":       map[string]any{"type": "string", "minLength": 1},
			"description":   map[string]any{"type": "string"},
			"defaults":      map[string]any{"type": "object"},
			"tasks": map[string]any{
				"type":     "array",
				"minItems": 1,
				"maxItems": MaxTasksTotal,
				"items":    taskJSONSchema(),
			},
		},
	}
}

func themeJSONSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"name":              map[string]any{"type": "string"},
			"version":           map[string]any{"type": "string"},
			"palette":           map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
			"typography":        map[string]any{"type": "object"},
			"spacing":           map[string]any{"type": "object"},
			"shapeStyle":        map[string]any{"type": "object"},
			"backgrounds":       map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
			"animationDefaults": map[string]any{"type": "object"},
			"widgetStyle":       map[string]any{"type": "object"},
			"iconNaming":        map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		},
	}
}

func assetRefJSONSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"id", "path"},
		"properties": map[string]any{
			"id":          map[string]any{"type": "string", "pattern": validIDRe.String()},
			"path":        map[string]any{"type": "string", "minLength": 1},
			"version":     map[string]any{"type": "string"},
			"sha256":      map[string]any{"type": "string"},
			"category":    map[string]any{"type": "string"},
			"licenseNote": map[string]any{"type": "string"},
		},
	}
}

func conditionJSONSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"field", "operator"},
		"properties": map[string]any{
			"field": map[string]any{
				"type":        "string",
				"description": "Allowlisted context path: theme.*, params.*, or capability.*",
			},
			"operator": map[string]any{
				"type": "string",
				"enum": []string{"equals", "not_equals", "in", "not_in", "exists", "truthy", "gt", "gte", "lt", "lte"},
			},
			"value": map[string]any{},
		},
	}
}

func subprojectJSONSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"id", "name", "stages"},
		"properties": map[string]any{
			"id":            map[string]any{"type": "string", "pattern": validIDRe.String()},
			"name":          map[string]any{"type": "string", "minLength": 1},
			"description":   map[string]any{"type": "string"},
			"themeOverride": themeJSONSchema(),
			"dependsOn":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"stages": map[string]any{
				"type":     "array",
				"minItems": 1,
				"maxItems": MaxStagesPerSubproject,
				"items":    stageJSONSchema(),
			},
		},
	}
}

func stageJSONSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"id", "name"},
		"properties": map[string]any{
			"id":               map[string]any{"type": "string", "pattern": validIDRe.String()},
			"name":             map[string]any{"type": "string", "minLength": 1},
			"description":      map[string]any{"type": "string"},
			"dependsOn":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"when":             conditionJSONSchema(),
			"failurePolicy":    map[string]any{"type": "string", "enum": []string{"stop", "continue", "skip_dependents"}},
			"approvalRequired": map[string]any{"type": "boolean"},
			"scriptRef":        map[string]any{"type": "string"},
			"paramOverrides":   map[string]any{"type": "object"},
			"tasks":            map[string]any{"type": "array", "items": taskJSONSchema()},
		},
	}
}

func taskJSONSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"id", "skill"},
		"properties": map[string]any{
			"id":               map[string]any{"type": "string", "pattern": validIDRe.String()},
			"name":             map[string]any{"type": "string"},
			"skill":            map[string]any{"type": "string", "enum": SkillIDs()},
			"description":      map[string]any{"type": "string"},
			"dependsOn":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"when":             conditionJSONSchema(),
			"params":           map[string]any{"type": "object"},
			"assetRefs":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"outputPath":       map[string]any{"type": "string"},
			"failurePolicy":    map[string]any{"type": "string", "enum": []string{"stop", "continue", "skip_dependents"}},
			"approvalRequired": map[string]any{"type": "boolean"},
			"validations": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"type"},
					"properties": map[string]any{
						"type":   map[string]any{"type": "string", "enum": []string{"non_empty", "valid_svg", "dt_safe_svg", "bounds_check", "contrast_min", "object_count_min", "file_exists", "sha256_recorded"}},
						"params": map[string]any{"type": "object"},
					},
				},
			},
		},
	}
}

// DiscoveryExampleBundle provides a self-contained, validated starter workflow
// (master script + child scripts + theme) so external AI agents can discover
// exact working syntax without inspecting Go source code.
type DiscoveryExampleBundle struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	MasterYAML  string            `json:"masterYaml"`
	ChildYAMLs  map[string]string `json:"childYamls"`
}

// BuiltinDiscoveryExamples returns validated working master + child script examples.
func BuiltinDiscoveryExamples() []DiscoveryExampleBundle {
	master := `schemaVersion: "1.0.0"
project:
  id: scifi-netmon-starter
  name: Science-Fiction Network Monitor Starter
  version: "1.0.0"
  description: Self-describing Stage 22 starter workflow using fantasy-sci-fi theme
theme:
  name: fantasy-sci-fi
  version: "1.0.0"
  palette:
    bg: "#070b14"
    panel: "#0f172a"
    accent: "#38bdf8"
    success: "#22c55e"
    warning: "#f59e0b"
    text: "#f8fafc"
assets:
  - id: router
    path: router.svg
    version: "1.0.0"
    category: network
failurePolicy: stop
approvalRequired: true
subprojects:
  - id: main-menu
    name: Main Menu
    stages:
      - id: menu-buttons
        name: Menu Buttons
        scriptRef: scripts/main-menu.yaml
  - id: component-widgets
    name: Component Widgets
    dependsOn: [main-menu]
    stages:
      - id: status-cards
        name: Status Cards
        scriptRef: scripts/widgets.yaml
`
	menuChild := `schemaVersion: "1.0.0"
id: main-menu-script
name: Main Menu Buttons
version: "1.0.0"
tasks:
  - id: menu-canvas
    name: Configure Menu Canvas
    skill: canvas.configure
    params:
      width: 320
      height: 80
      bgColor: "${theme.palette.bg}"
  - id: dashboard-btn
    name: Dashboard Button
    skill: node.create
    dependsOn: [menu-canvas]
    params:
      name: btn-dashboard
      shape: pill
      text: DASHBOARD
      x: 50
      y: 50
      width: 260
      height: 54
      fill: "${theme.palette.panel}"
      stroke: "${theme.palette.accent}"
      textColor: "${theme.palette.text}"
      animation: pulse-border
  - id: export-dashboard-btn
    name: Export Dashboard Button SVG
    skill: export.svg
    dependsOn: [dashboard-btn]
    outputPath: dashboard-button.svg
    validations:
      - type: valid_svg
      - type: sha256_recorded
    params:
      widgetIsolated: true
`
	widgetChild := `schemaVersion: "1.0.0"
id: widgets-script
name: Router Status Widget
version: "1.0.0"
tasks:
  - id: router-canvas
    name: Configure Router Card Canvas
    skill: canvas.configure
    params:
      width: 360
      height: 180
      bgColor: "${theme.palette.panel}"
  - id: router-icon
    name: Place Router SVG Icon
    skill: asset.place_svg
    dependsOn: [router-canvas]
    assetRefs: [router]
    params:
      assetId: router
      name: router-svg
      x: 20
      y: 50
      width: 56
      height: 56
  - id: router-load-gauge
    name: Router Load Gauge
    skill: lite.create
    dependsOn: [router-icon]
    params:
      kind: gauge-lite
      name: router-cpu
      gaugeStyle: ring
      x: 72
      y: 50
      width: 120
      height: 120
      value: 64
      minValue: 0
      maxValue: 100
      unit: "%"
      color: "${theme.palette.accent}"
  - id: export-router-widget
    name: Export Router Status Widget SVG
    skill: export.svg
    dependsOn: [router-load-gauge]
    outputPath: router-status-widget.svg
    when:
      field: capability.svg
      operator: truthy
    validations:
      - type: valid_svg
      - type: sha256_recorded
    params:
      widgetIsolated: true
`
	return []DiscoveryExampleBundle{
		{
			ID:          "fantasy-sci-fi-starter",
			Title:       "Fantasy Sci-Fi Network Monitor (Starter Master + Child Scripts)",
			Description: "Demonstrates theme tokens, named SVG icon placement, low-load gauge widget, allowlisted conditional execution, and versioned SVG export.",
			MasterYAML:  master,
			ChildYAMLs: map[string]string{
				"scripts/main-menu.yaml": menuChild,
				"scripts/widgets.yaml":   widgetChild,
			},
		},
	}
}
