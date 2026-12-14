package ai

import (
	"context"
	"fmt"
	"math"
	"strings"

	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
)

// PresentationProposalRequest describes a user's request for an editable animated presentation.
type PresentationProposalRequest struct {
	Topic                 string `json:"topic"`
	Audience              string `json:"audience,omitempty"`
	SlideCount            int    `json:"slideCount"`
	TargetDurationSec     int    `json:"targetDurationSec"`
	Description           string `json:"description,omitempty"`
	IncludeSceneContext   bool   `json:"includeSceneContext"`
	SceneContextSummary   string `json:"sceneContextSummary,omitempty"`
	BaseRevision          int64  `json:"baseRevision"`
	ExplicitRemoteConsent bool   `json:"explicitRemoteConsent"`
}

// Normalize clamps slide count and target duration to safe Studio ranges.
func (r *PresentationProposalRequest) Normalize() {
	r.Topic = strings.TrimSpace(r.Topic)
	r.Audience = strings.TrimSpace(r.Audience)
	r.Description = strings.TrimSpace(r.Description)
	if r.Topic == "" && r.Description != "" {
		r.Topic = r.Description
		if len(r.Topic) > 64 {
			r.Topic = r.Topic[:64]
		}
	}
	if r.SlideCount < 1 {
		r.SlideCount = 4
	}
	if r.SlideCount > engineai.MaxSlidesPerPlan {
		r.SlideCount = engineai.MaxSlidesPerPlan
	}
	if r.TargetDurationSec < 5 {
		r.TargetDurationSec = 20
	}
	if r.TargetDurationSec > 180 {
		r.TargetDurationSec = 180
	}
}

// ProposePresentation asks the configured OpenAI-compatible provider to generate
// a strictly Go-validated multi-slide editable presentation Plan.
func (p *OpenAICompatibleProvider) ProposePresentation(ctx context.Context, req PresentationProposalRequest) (ProposalResponse, error) {
	req.Normalize()
	if req.Topic == "" {
		return ProposalResponse{}, fmt.Errorf("presentation topic or description is required")
	}

	prompt := fmt.Sprintf(
		"Generate a complete, editable %d-slide animated SVG Animator Studio presentation about %q (target audience: %q, approximate total duration: %d seconds). Additional instructions: %s.\n"+
			"Include: canvas.update, editable node.create shapes laid out cleanly across the canvas, flow.create animated connectors using $ref:<idx>, lite.create low-load effects, presentation.configure (with enabled:true, showCaptions:true, replaceExistingSlides:true), and %d presentation.slide.add actions with distinct titles, presenter notes, valid transitionType (camera-fly/crossfade/zoom-fade/slide-left), transitionDur, holdDur, opticalPreset, and camera focus targets ($ref:<idx>).",
		req.SlideCount, req.Topic, defaultStr(req.Audience, "general technical audience"), req.TargetDurationSec, defaultStr(req.Description, "clear visual storytelling"), req.SlideCount,
	)

	return p.ProposePlan(ctx, ProposalRequest{
		Prompt:                prompt,
		IncludeSceneContext:   req.IncludeSceneContext,
		SceneContextSummary:   req.SceneContextSummary,
		BaseRevision:          req.BaseRevision,
		ExplicitRemoteConsent: req.ExplicitRemoteConsent,
	})
}

// OfflineProposePresentation deterministically generates a complete, editable,
// multi-slide animated presentation Plan 100% offline using real Studio SVG nodes,
// animated flows, low-load effects, Camera Rig focus targets, and Stage 19 slides.
func OfflineProposePresentation(req PresentationProposalRequest) ProposalResponse {
	req.Normalize()
	topic := defaultStr(req.Topic, "Interactive System Overview")
	audience := defaultStr(req.Audience, "stakeholders")

	numNodes := req.SlideCount - 1
	if numNodes < 1 {
		numNodes = 1
	}
	if numNodes > 6 {
		numNodes = 6
	}

	transDur := 1.0
	perSlideTotal := float64(req.TargetDurationSec) / float64(req.SlideCount)
	holdDur := math.Round(math.Max(1.5, perSlideTotal-transDur)*10) / 10

	var actions []engineai.Action
	// Action 0: Canvas background & total duration
	actions = append(actions, engineai.Action{
		Type:        engineai.ActionCanvasUpdate,
		Description: fmt.Sprintf("Set 1280x720 dark studio canvas (%.1fs)", float64(req.TargetDurationSec)),
		Params: map[string]any{
			"width":    float64(1280),
			"height":   float64(720),
			"bgColor":  "#0f172a",
			"duration": float64(req.TargetDurationSec),
		},
	})

	// Create editable SVG nodes arranged horizontally across the canvas
	nodeAccents := []string{"#38bdf8", "#a855f7", "#22c55e", "#f59e0b", "#ec4899", "#14b8a6"}
	stageLabels := []string{"Overview & Goals", "Core Architecture", "Live Data Flow", "Verification & Metrics", "Deployment & Scale", "Next Steps"}
	nodeRefIndices := make([]int, 0, numNodes)

	for i := 0; i < numNodes; i++ {
		xPct := 50.0
		if numNodes > 1 {
			xPct = 16.0 + (68.0 * float64(i) / float64(numNodes-1))
		}
		yPct := 50.0
		if numNodes >= 4 && i%2 == 1 {
			yPct = 42.0
		}
		label := stageLabels[i%len(stageLabels)]
		if i == 0 {
			label = topic
			if len(label) > 28 {
				label = label[:28]
			}
		}
		stroke := nodeAccents[i%len(nodeAccents)]
		idx := len(actions)
		nodeRefIndices = append(nodeRefIndices, idx)
		actions = append(actions, engineai.Action{
			Type:        engineai.ActionNodeCreate,
			Description: fmt.Sprintf("Create editable node '%s'", label),
			Params: map[string]any{
				"shape":     "rounded",
				"name":      fmt.Sprintf("stage-%d", i+1),
				"text":      label,
				"x":         math.Round(xPct*10) / 10,
				"y":         yPct,
				"width":     float64(165),
				"height":    float64(74),
				"fill":      "#1e293b",
				"stroke":    stroke,
				"textColor": "#f8fafc",
				"animation": "pulse-border",
				"animDur":   float64(2.4),
			},
		})
	}

	// Connect consecutive nodes with animated data flows
	for i := 0; i < len(nodeRefIndices)-1; i++ {
		fromRef := fmt.Sprintf("$ref:%d", nodeRefIndices[i])
		toRef := fmt.Sprintf("$ref:%d", nodeRefIndices[i+1])
		actions = append(actions, engineai.Action{
			Type:        engineai.ActionFlowCreate,
			Description: fmt.Sprintf("Add animated flow from stage %d to stage %d", i+1, i+2),
			Params: map[string]any{
				"from":  fromRef,
				"to":    toRef,
				"color": nodeAccents[i%len(nodeAccents)],
				"speed": float64(2.0),
			},
		})
	}

	// Add a low-load pulse highlight on the primary focal node
	actions = append(actions, engineai.Action{
		Type:        engineai.ActionLiteCreate,
		Description: "Add low-load pulse emphasis effect",
		Params: map[string]any{
			"kind":   "pulse",
			"name":   "hero-pulse",
			"x":      float64(50),
			"y":      float64(50),
			"width":  float64(140),
			"height": float64(60),
			"color":  "#38bdf8",
			"speed":  float64(2.2),
		},
	})

	// Configure Stage 19 Presentation Deck
	actions = append(actions, engineai.Action{
		Type:        engineai.ActionPresentationConfigure,
		Description: fmt.Sprintf("Configure %d-slide presentation deck '%s'", req.SlideCount, topic),
		Params: map[string]any{
			"enabled":               true,
			"title":                 topic,
			"autoPlay":              true,
			"loopDeck":              false,
			"showCaptions":          true,
			"defaultHoldDur":        holdDur,
			"replaceExistingSlides": true,
		},
	})

	// Add ordered editable Presentation Slides with Camera Rig focus & transitions
	transitions := []string{"crossfade", "camera-fly", "zoom-fade", "slide-left"}
	for sIdx := 0; sIdx < req.SlideCount; sIdx++ {
		tr := transitions[sIdx%len(transitions)]
		if sIdx == 0 {
			actions = append(actions, engineai.Action{
				Type:        engineai.ActionPresentationSlideAdd,
				Description: fmt.Sprintf("Add Slide 1: %s (Overview)", topic),
				Params: map[string]any{
					"title":          topic,
					"notes":          fmt.Sprintf("Opening overview tailored for %s.", audience),
					"transitionType": "crossfade",
					"transitionDur":  transDur,
					"holdDur":        holdDur,
					"opticalPreset":  "vignette",
					"camera": map[string]any{
						"mode": "overview",
						"x":    float64(50),
						"y":    float64(50),
						"zoom": float64(1.0),
					},
				},
			})
		} else {
			nodeIdx := nodeRefIndices[(sIdx-1)%len(nodeRefIndices)]
			targetRef := fmt.Sprintf("$ref:%d", nodeIdx)
			slideTitle := stageLabels[(sIdx-1)%len(stageLabels)]
			if cycle := (sIdx - 1) / len(stageLabels); cycle > 0 {
				slideTitle = fmt.Sprintf("%s (Part %d)", slideTitle, cycle+1)
			}
			if sIdx == req.SlideCount-1 && req.SlideCount > 2 {
				slideTitle = "Summary & Key Takeaways"
			}
			actions = append(actions, engineai.Action{
				Type:        engineai.ActionPresentationSlideAdd,
				Description: fmt.Sprintf("Add Slide %d: %s (focus %s)", sIdx+1, slideTitle, targetRef),
				Params: map[string]any{
					"title":           slideTitle,
					"notes":           fmt.Sprintf("Focused walkthrough of %s for %s.", slideTitle, audience),
					"transitionType":  tr,
					"transitionDur":   transDur,
					"holdDur":         holdDur,
					"opticalPreset":   "spotlight-target",
					"spotlightTarget": targetRef,
					"camera": map[string]any{
						"mode":       "target",
						"targetType": "node",
						"targetId":   targetRef,
						"zoom":       float64(1.45),
					},
				},
			})
		}
	}

	plan := &engineai.Plan{
		SchemaVersion: engineai.SchemaVersion,
		Mode:          engineai.ModeProposal,
		Summary:       fmt.Sprintf("Generate %d-slide editable animated presentation '%s' (~%ds)", req.SlideCount, topic, req.TargetDurationSec),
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

func defaultStr(v, def string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}
