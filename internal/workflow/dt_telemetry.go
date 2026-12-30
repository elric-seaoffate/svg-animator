package workflow

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

// DTTelemetryInstance describes a placed component/group instance addressable in Digital Twin scenes.
type DTTelemetryInstance struct {
	InstanceID       string `json:"instanceId"`
	InstanceName     string `json:"instanceName"`
	ComponentName    string `json:"componentName,omitempty"`
	ComponentVersion string `json:"componentVersion,omitempty"`
	AnimationState   string `json:"animationState,omitempty"`
	SemanticTarget   string `json:"semanticTarget"`
}

// DTTelemetryBinding describes one externally controllable visual parameter mapped for DT live telemetry ingestion.
type DTTelemetryBinding struct {
	ParameterID    string   `json:"parameterId"`
	DisplayName    string   `json:"displayName"`
	TargetID       string   `json:"targetId"`
	Property       string   `json:"property"`
	Type           string   `json:"type"`
	Default        any      `json:"default,omitempty"`
	Min            *float64 `json:"min,omitempty"`
	Max            *float64 `json:"max,omitempty"`
	Unit           string   `json:"unit,omitempty"`
	Options        []string `json:"options,omitempty"`
	SuggestedTopic string   `json:"suggestedTopic"`
}

// DTTelemetryManifest is a versioned machine-readable telemetry binding companion for Digital Twin 0.5.0-rc1.
type DTTelemetryManifest struct {
	SchemaVersion     string                `json:"schemaVersion"`
	DTCompatTarget    string                `json:"dtCompatTarget"`
	SceneKey          string                `json:"sceneKey"`
	SceneTitle        string                `json:"sceneTitle"`
	GeneratedAt       string                `json:"generatedAt"`
	CanvasWidth       float64               `json:"canvasWidth"`
	CanvasHeight      float64               `json:"canvasHeight"`
	DurationSec       float64               `json:"durationSec"`
	NodeCount         int                   `json:"nodeCount"`
	LiteEffectCount   int                   `json:"liteEffectCount"`
	Instances         []DTTelemetryInstance `json:"instances"`
	Bindings          []DTTelemetryBinding  `json:"bindings"`
	SafeSVGCompatible bool                  `json:"safeSvgCompatible"`
}

// BuildDTTelemetryManifest deterministically extracts semantic targets, placed component instances,
// and exposed widget parameters from the authoritative Go Scene for Digital Twin telemetry binding.
func BuildDTTelemetryManifest(s *scene.Scene, sceneKey, sceneTitle string) (*DTTelemetryManifest, []byte, error) {
	if s == nil {
		return nil, nil, fmt.Errorf("scene is nil")
	}
	snap := s.GetSnapshot()
	key := strings.TrimSpace(sceneKey)
	if key == "" {
		key = "scene"
	}
	title := strings.TrimSpace(sceneTitle)
	if title == "" {
		title = key
	}

	compByID := make(map[scene.StringID]scene.CompositeDef)
	for _, c := range snap.Composites {
		compByID[c.ID] = c
	}

	instances := make([]DTTelemetryInstance, 0, len(snap.Groups))
	for _, g := range snap.Groups {
		semTarget := string(g.ID)
		if !strings.HasPrefix(semTarget, "group-") {
			semTarget = "group-" + semTarget
		}
		inst := DTTelemetryInstance{
			InstanceID:     string(g.ID),
			InstanceName:   g.Name,
			AnimationState: g.ActiveAnimationState,
			SemanticTarget: semTarget,
		}
		if g.CompositeID != "" {
			if c, ok := compByID[g.CompositeID]; ok {
				inst.ComponentName = c.QualifiedName
				if inst.ComponentName == "" {
					inst.ComponentName = c.Name
				}
				inst.ComponentVersion = c.Version
			}
		}
		instances = append(instances, inst)
	}
	sort.Slice(instances, func(i, j int) bool {
		return instances[i].InstanceName < instances[j].InstanceName
	})

	bindings := make([]DTTelemetryBinding, 0, len(snap.Parameters))
	for _, wp := range snap.Parameters {
		slug := strings.ToLower(strings.ReplaceAll(wp.Name, " ", "_"))
		disp := wp.Label
		if disp == "" {
			disp = wp.Name
		}
		bindings = append(bindings, DTTelemetryBinding{
			ParameterID:    wp.Name,
			DisplayName:    disp,
			TargetID:       wp.Target,
			Property:       wp.Property,
			Type:           wp.Type,
			Default:        wp.Default,
			Min:            wp.Min,
			Max:            wp.Max,
			Unit:           wp.Unit,
			Options:        wp.Options,
			SuggestedTopic: fmt.Sprintf("dt/%s/%s", key, slug),
		})
	}
	sort.Slice(bindings, func(i, j int) bool {
		return bindings[i].ParameterID < bindings[j].ParameterID
	})

	// Validate compiled SVG against DT 0.5.0-rc1 Safe-SVG rules
	svgStr, _ := s.CompileSVG(scene.SVGCompileOptions{WidgetIsolated: true, DTSafeMode: true, IncludeBgRect: true})
	dtErr := scene.ValidateDTSafeSceneSVG([]byte(svgStr))

	manifest := &DTTelemetryManifest{
		SchemaVersion:     "dt-telemetry-bindings-v1",
		DTCompatTarget:    "0.5.0-rc1",
		SceneKey:          key,
		SceneTitle:        title,
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
		CanvasWidth:       snap.Canvas.Width,
		CanvasHeight:      snap.Canvas.Height,
		DurationSec:       snap.Canvas.Duration,
		NodeCount:         len(snap.Nodes),
		LiteEffectCount:   len(snap.LiteEffects),
		Instances:         instances,
		Bindings:          bindings,
		SafeSVGCompatible: dtErr == nil,
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return manifest, raw, nil
}
