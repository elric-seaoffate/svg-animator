// Package workflow defines the authoritative Stage 22 self-describing macro
// language, JSON Schema generator, Go skill catalogue, hierarchical project
// models, structured AI error contract, and deterministic DAG validator.
//
// Pure Go (zero OS/filesystem/network calls) — compiles for Linux, Windows, and WASM.
package workflow

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	SchemaVersion          = "1.0.0"
	EngineMacroLanguage    = "sva-macro"
	MaxScriptBytes         = 2 * 1024 * 1024 // 2 MiB hard safety limit
	MaxSubprojects         = 64
	MaxStagesPerSubproject = 64
	MaxTasksTotal          = 500
	MaxParamDepth          = 8
)

// SupportedSchemaVersions lists all macro-language schema versions accepted by this engine.
var SupportedSchemaVersions = []string{SchemaVersion}

// FailurePolicy determines how the executor responds when a task fails validation or execution.
type FailurePolicy string

const (
	FailurePolicyStop           FailurePolicy = "stop"
	FailurePolicyContinue       FailurePolicy = "continue"
	FailurePolicySkipDependents FailurePolicy = "skip_dependents"
)

// ConditionOperator defines the strictly allowlisted declarative comparison operators
// for conditional stage or task execution (no arbitrary code or expression evaluation).
type ConditionOperator string

const (
	CondEquals    ConditionOperator = "equals"
	CondNotEquals ConditionOperator = "not_equals"
	CondIn        ConditionOperator = "in"
	CondNotIn     ConditionOperator = "not_in"
	CondExists    ConditionOperator = "exists"
	CondTruthy    ConditionOperator = "truthy"
	CondGT        ConditionOperator = "gt"
	CondGTE       ConditionOperator = "gte"
	CondLT        ConditionOperator = "lt"
	CondLTE       ConditionOperator = "lte"
)

// ConditionSpec declares an allowlisted condition on theme.*, params.*, or capability.*.
type ConditionSpec struct {
	Field    string            `json:"field" yaml:"field"`
	Operator ConditionOperator `json:"operator" yaml:"operator"`
	Value    any               `json:"value,omitempty" yaml:"value,omitempty"`
}

// MasterScript is the root versioned specification for a hierarchical visual-generation workflow.
type MasterScript struct {
	SchemaVersion    string           `json:"schemaVersion" yaml:"schemaVersion"`
	Project          ProjectMeta      `json:"project" yaml:"project"`
	Theme            ThemeConfig      `json:"theme,omitempty" yaml:"theme,omitempty"`
	Assets           []AssetRef       `json:"assets,omitempty" yaml:"assets,omitempty"`
	Defaults         map[string]any   `json:"defaults,omitempty" yaml:"defaults,omitempty"`
	FailurePolicy    FailurePolicy    `json:"failurePolicy,omitempty" yaml:"failurePolicy,omitempty"`
	ApprovalRequired bool             `json:"approvalRequired,omitempty" yaml:"approvalRequired,omitempty"`
	Subprojects      []SubprojectSpec `json:"subprojects" yaml:"subprojects"`
}

// ProjectMeta describes the root project identity and metadata.
type ProjectMeta struct {
	ID          string `json:"id" yaml:"id"`
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	Version     string `json:"version" yaml:"version"`
	Author      string `json:"author,omitempty" yaml:"author,omitempty"`
	CreatedAt   string `json:"createdAt,omitempty" yaml:"createdAt,omitempty"`
}

// ThemeConfig defines reusable visual design tokens shared across subprojects and tasks.
type ThemeConfig struct {
	Name              string            `json:"name,omitempty" yaml:"name,omitempty"`
	Version           string            `json:"version,omitempty" yaml:"version,omitempty"`
	Palette           map[string]string `json:"palette,omitempty" yaml:"palette,omitempty"`
	Typography        map[string]any    `json:"typography,omitempty" yaml:"typography,omitempty"`
	Spacing           map[string]any    `json:"spacing,omitempty" yaml:"spacing,omitempty"`
	ShapeStyle        map[string]any    `json:"shapeStyle,omitempty" yaml:"shapeStyle,omitempty"`
	Backgrounds       map[string]string `json:"backgrounds,omitempty" yaml:"backgrounds,omitempty"`
	AnimationDefaults map[string]any    `json:"animationDefaults,omitempty" yaml:"animationDefaults,omitempty"`
	WidgetStyle       map[string]any    `json:"widgetStyle,omitempty" yaml:"widgetStyle,omitempty"`
	IconNaming        map[string]string `json:"iconNaming,omitempty" yaml:"iconNaming,omitempty"`
}

// AssetRef declares a named SVG or visual asset located inside the project workspace's assets/ directory.
type AssetRef struct {
	ID          string `json:"id" yaml:"id"`
	Path        string `json:"path" yaml:"path"`
	Version     string `json:"version,omitempty" yaml:"version,omitempty"`
	SHA256      string `json:"sha256,omitempty" yaml:"sha256,omitempty"`
	Category    string `json:"category,omitempty" yaml:"category,omitempty"`
	LicenseNote string `json:"licenseNote,omitempty" yaml:"licenseNote,omitempty"`
}

// SubprojectSpec groups related stages (e.g., Main Menu, Component Widgets, Animations, Exports).
type SubprojectSpec struct {
	ID            string       `json:"id" yaml:"id"`
	Name          string       `json:"name" yaml:"name"`
	Description   string       `json:"description,omitempty" yaml:"description,omitempty"`
	ThemeOverride *ThemeConfig `json:"themeOverride,omitempty" yaml:"themeOverride,omitempty"`
	DependsOn     []string     `json:"dependsOn,omitempty" yaml:"dependsOn,omitempty"`
	Stages        []StageSpec  `json:"stages" yaml:"stages"`
}

// StageSpec represents an ordered stage inside a subproject, containing inline tasks and/or a child scriptRef.
type StageSpec struct {
	ID               string         `json:"id" yaml:"id"`
	Name             string         `json:"name" yaml:"name"`
	Description      string         `json:"description,omitempty" yaml:"description,omitempty"`
	DependsOn        []string       `json:"dependsOn,omitempty" yaml:"dependsOn,omitempty"`
	When             *ConditionSpec `json:"when,omitempty" yaml:"when,omitempty"`
	FailurePolicy    FailurePolicy  `json:"failurePolicy,omitempty" yaml:"failurePolicy,omitempty"`
	ApprovalRequired *bool          `json:"approvalRequired,omitempty" yaml:"approvalRequired,omitempty"`
	ScriptRef        string         `json:"scriptRef,omitempty" yaml:"scriptRef,omitempty"`
	ParamOverrides   map[string]any `json:"paramOverrides,omitempty" yaml:"paramOverrides,omitempty"`
	Tasks            []TaskSpec     `json:"tasks,omitempty" yaml:"tasks,omitempty"`
}

// ChildScript is a reusable, versioned script referenced by a StageSpec.
type ChildScript struct {
	SchemaVersion string         `json:"schemaVersion" yaml:"schemaVersion"`
	ID            string         `json:"id" yaml:"id"`
	Name          string         `json:"name" yaml:"name"`
	Version       string         `json:"version" yaml:"version"`
	Description   string         `json:"description,omitempty" yaml:"description,omitempty"`
	Defaults      map[string]any `json:"defaults,omitempty" yaml:"defaults,omitempty"`
	Tasks         []TaskSpec     `json:"tasks" yaml:"tasks"`
}

// TaskSpec defines a single fine-grained visual-generation task invoking a registered Studio skill.
type TaskSpec struct {
	ID               string            `json:"id" yaml:"id"`
	Name             string            `json:"name,omitempty" yaml:"name,omitempty"`
	Skill            string            `json:"skill" yaml:"skill"`
	Description      string            `json:"description,omitempty" yaml:"description,omitempty"`
	DependsOn        []string          `json:"dependsOn,omitempty" yaml:"dependsOn,omitempty"`
	When             *ConditionSpec    `json:"when,omitempty" yaml:"when,omitempty"`
	Params           map[string]any    `json:"params,omitempty" yaml:"params,omitempty"`
	AssetRefs        []string          `json:"assetRefs,omitempty" yaml:"assetRefs,omitempty"`
	OutputPath       string            `json:"outputPath,omitempty" yaml:"outputPath,omitempty"`
	Validations      []ValidationCheck `json:"validations,omitempty" yaml:"validations,omitempty"`
	FailurePolicy    FailurePolicy     `json:"failurePolicy,omitempty" yaml:"failurePolicy,omitempty"`
	ApprovalRequired *bool             `json:"approvalRequired,omitempty" yaml:"approvalRequired,omitempty"`
}

// ValidationCheck declares an automated check a task's output must satisfy before being marked successful.
type ValidationCheck struct {
	Type   string         `json:"type" yaml:"type"`
	Params map[string]any `json:"params,omitempty" yaml:"params,omitempty"`
}

// TaskKey returns the canonical hierarchical identifier "<subprojectID>/<stageID>/<taskID>".
func TaskKey(subprojectID, stageID, taskID string) string {
	return strings.TrimSpace(subprojectID) + "/" + strings.TrimSpace(stageID) + "/" + strings.TrimSpace(taskID)
}

// ContentSHA256 computes a lowercase hex SHA-256 hash of raw script or artifact bytes.
func ContentSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ParseMasterScript decodes either YAML or JSON bytes into a MasterScript.
func ParseMasterScript(raw []byte) (*MasterScript, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("master script is empty")
	}
	if len(raw) > MaxScriptBytes {
		return nil, fmt.Errorf("master script exceeds maximum size of %d bytes", MaxScriptBytes)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	var ms MasterScript
	if len(trimmed) > 0 && trimmed[0] == '{' {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&ms); err != nil {
			return nil, fmt.Errorf("parsing JSON master script: %w", err)
		}
		return &ms, nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(trimmed))
	dec.KnownFields(true)
	if err := dec.Decode(&ms); err != nil {
		return nil, fmt.Errorf("parsing YAML master script: %w", err)
	}
	return &ms, nil
}

// ParseChildScript decodes either YAML or JSON bytes into a ChildScript.
func ParseChildScript(raw []byte) (*ChildScript, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("child script is empty")
	}
	if len(raw) > MaxScriptBytes {
		return nil, fmt.Errorf("child script exceeds maximum size of %d bytes", MaxScriptBytes)
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	var cs ChildScript
	if len(trimmed) > 0 && trimmed[0] == '{' {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cs); err != nil {
			return nil, fmt.Errorf("parsing JSON child script: %w", err)
		}
		return &cs, nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(trimmed))
	dec.KnownFields(true)
	if err := dec.Decode(&cs); err != nil {
		return nil, fmt.Errorf("parsing YAML child script: %w", err)
	}
	return &cs, nil
}
