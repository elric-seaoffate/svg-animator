package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	MaxQuestionLength      = 2000
	MaxContextSummaryLen   = 4000
	MaxProviderRespBytes   = 512 * 1024 // 512 KiB response cap
)

// ErrRemoteConsentRequired is returned when a caller attempts to transmit project
// context to a non-loopback AI provider without explicit user consent.
var ErrRemoteConsentRequired = errors.New("explicit user consent is required before sending project content to a remote AI provider")

// GuidanceRequest represents a read-only Studio assistance query.
type GuidanceRequest struct {
	Question              string `json:"question"`
	IncludeSceneContext   bool   `json:"includeSceneContext"`
	SceneContextSummary   string `json:"sceneContextSummary,omitempty"`
	ExplicitRemoteConsent bool   `json:"explicitRemoteConsent"`
}

// GuidanceResponse is a read-only assistance reply (never mutates scene state).
type GuidanceResponse struct {
	Answer           string   `json:"answer"`
	Source           string   `json:"source"` // "offline_builtin", "local_provider", "remote_provider"
	Model            string   `json:"model,omitempty"`
	ContextSent      bool     `json:"contextSent"`
	ReadOnly         bool     `json:"readOnly"`
	SuggestedTopics  []string `json:"suggestedTopics,omitempty"`
}

// Provider defines the pluggable AI backend interface for Stage 21.
type Provider interface {
	AskGuidance(ctx context.Context, req GuidanceRequest) (GuidanceResponse, error)
}

// OpenAICompatibleProvider communicates with any local (Ollama, LM Studio, vLLM)
// or remote OpenAI-compatible /chat/completions endpoint.
type OpenAICompatibleProvider struct {
	Config ProviderConfig
	APIKey string
	Client *http.Client
}

const studioGuidanceSystemPrompt = `You are the read-only Studio Assistant inside SVG Animator Studio.
Answer questions accurately and concisely based on SVG Animator Studio's real capabilities:
- Go-authoritative engine with WASM bridge and standalone SVG / .sva project files.
- Diagram Nodes, Data Flows, Hotspot Glows, Liquid Ripples, Independent Images (with non-destructive Crop/Snip/Bake), Persistent Groups, and Unified Layers.
- Low-Load Effects: perimeter-tracer, pulse, flash, flow-lite, radar-lite, gauge-lite (4 thresholds), oscilloscope-lite, text-lite (curved text, ticker, typewriter, fade/blink/scramble).
- Stage 16F Widget/Component Builder for reusable, externally controllable SVG widgets.
- Stage 17-18 Deterministic Timeline Scrubbing, Animation Sequencing, Optical Effects, Extended Camera Rig, and Draft Preview.
- Stage 19-M1/M2 Auto-Recovery Drafts, Presentation Storyboard Decks, Presenter Mode, and Complete Presentation Exports.
- Stage 20 Desktop Distribution: optional FFmpeg (Gyan.FFmpeg GPL-3.0) and Headless Browser (Edge/Chrome/Chromium) for MP4, Animated WebP, and APNG exports; SVG, Still PNG/JPEG/WebP, Standalone HTML, Interactive Presentation HTML, and .sva work without FFmpeg.
IMPORTANT: You are in READ-ONLY guidance mode. Never output shell commands to attack the host, never claim to have modified the user's canvas, and provide clear step-by-step Studio UI instructions.`

// AskGuidance enforces privacy/consent rules and queries the configured OpenAI-compatible endpoint.
func (p *OpenAICompatibleProvider) AskGuidance(ctx context.Context, req GuidanceRequest) (GuidanceResponse, error) {
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return GuidanceResponse{}, fmt.Errorf("question is required")
	}
	if len(q) > MaxQuestionLength {
		return GuidanceResponse{}, fmt.Errorf("question exceeds maximum length of %d characters", MaxQuestionLength)
	}
	if err := ValidateEndpointURL(p.Config.EndpointURL); err != nil {
		return GuidanceResponse{}, err
	}

	isRemote := IsRemoteEndpoint(p.Config.EndpointURL)
	contextSummary := ""
	contextSent := false

	if req.IncludeSceneContext && strings.TrimSpace(req.SceneContextSummary) != "" {
		if isRemote && (!p.Config.RemoteConsentGranted || !req.ExplicitRemoteConsent) {
			return GuidanceResponse{}, ErrRemoteConsentRequired
		}
		// C-SEC-02: Enforce AllowContextSharing server-side so scene context is never
		// transmitted when persisted policy disables context sharing.
		if p.Config.AllowContextSharing {
			contextSummary = strings.TrimSpace(req.SceneContextSummary)
			if len(contextSummary) > MaxContextSummaryLen {
				contextSummary = contextSummary[:MaxContextSummaryLen]
			}
			contextSent = true
		}
	}

	userMsg := q
	if contextSent {
		userMsg = fmt.Sprintf("Current SVG Animator Studio project context (user-approved):\n%s\n\nUser question:\n%s", contextSummary, q)
	}

	modelName := strings.TrimSpace(p.Config.Model)
	if modelName == "" {
		modelName = "llama3.2"
	}

	payload := map[string]any{
		"model": modelName,
		"messages": []map[string]string{
			{"role": "system", "content": studioGuidanceSystemPrompt},
			{"role": "user", "content": userMsg},
		},
		"temperature": 0.3,
		"max_tokens":  800,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return GuidanceResponse{}, err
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
		return GuidanceResponse{}, err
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
		return GuidanceResponse{}, fmt.Errorf("AI provider request failed: %w", err)
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, MaxProviderRespBytes+1)
	rawResp, err := io.ReadAll(limited)
	if err != nil {
		return GuidanceResponse{}, fmt.Errorf("reading AI provider response: %w", err)
	}
	if len(rawResp) > MaxProviderRespBytes {
		return GuidanceResponse{}, fmt.Errorf("AI provider response exceeded %d bytes safety limit", MaxProviderRespBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return GuidanceResponse{}, fmt.Errorf("AI provider returned HTTP %d", resp.StatusCode)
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
		return GuidanceResponse{}, fmt.Errorf("malformed JSON from AI provider: %w", err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return GuidanceResponse{}, fmt.Errorf("AI provider returned an empty response")
	}

	src := "local_provider"
	if isRemote {
		src = "remote_provider"
	}
	usedModel := parsed.Model
	if usedModel == "" {
		usedModel = modelName
	}

	return GuidanceResponse{
		Answer:      strings.TrimSpace(parsed.Choices[0].Message.Content),
		Source:      src,
		Model:       usedModel,
		ContextSent: contextSent,
		ReadOnly:    true,
	}, nil
}

// OfflineStudioGuidance provides grounded, 100% offline read-only guidance when
// AI is disabled or unconfigured, ensuring Studio never requires network access.
func OfflineStudioGuidance(question string) GuidanceResponse {
	q := strings.ToLower(strings.TrimSpace(question))
	topics := []string{
		"How to export MP4 / WebP / APNG",
		"How to create a Presentation Storyboard",
		"How to use Low-Load Effects & Widgets",
		"How to configure Camera Rig & Optical Effects",
		"How .sva project files and auto-recovery work",
	}

	var answer string
	switch {
	case strings.Contains(q, "ffmpeg") || strings.Contains(q, "mp4") || strings.Contains(q, "webp") || strings.Contains(q, "apng") || strings.Contains(q, "export"):
		answer = "Media Exports (MP4, Animated WebP, APNG, Draft Preview):\n" +
			"1. Open the Export Studio or Draft Preview modal to view live FFmpeg and Rendering Browser status.\n" +
			"2. SVG, Still PNG/JPEG/WebP, Standalone HTML, Interactive Presentation HTML, and .sva projects work without FFmpeg.\n" +
			"3. For MP4/WebP/APNG on Windows, install optional FFmpeg via 'winget install --exact --id Gyan.FFmpeg --source winget' and click 'Recheck dependencies' (no reboot required)."
	case strings.Contains(q, "presentation") || strings.Contains(q, "slide") || strings.Contains(q, "storyboard") || strings.Contains(q, "presenter"):
		answer = "Presentation Storyboard & Presenter Mode (Stage 19-M2):\n" +
			"1. Open the Presentation Storyboard panel to add slides, set per-slide durations, transitions, and Camera Rig focus stops.\n" +
			"2. Use Presenter Mode to step through slides interactively, or export as Interactive Presentation HTML (works without FFmpeg) or Complete Presentation Video (requires browser + FFmpeg)."
	case strings.Contains(q, "camera") || strings.Contains(q, "ken burns") || strings.Contains(q, "zoom") || strings.Contains(q, "optical") || strings.Contains(q, "blur"):
		answer = "Camera Rig & Animated Optical Effects (Stage 18):\n" +
			"1. Configure Start/End Zoom, Pan (X/Y), Drift, Sway, and Tilt in the Camera Rig panel; Camera Move Duration is independent of total video length.\n" +
			"2. Add animated blur, focus pull, or tilt-shift in the Optical Effects panel, then scrub the Timeline or run Draft Preview to verify motion before full export."
	case strings.Contains(q, "widget") || strings.Contains(q, "lite") || strings.Contains(q, "gauge") || strings.Contains(q, "ticker") || strings.Contains(q, "oscilloscope"):
		answer = "Low-Load Effects & Reusable Widgets (Stages 16D–16F):\n" +
			"1. Use Low-Load Effects (perimeter-tracer, pulse, flash, flow-lite, radar-lite, gauge-lite, oscilloscope-lite, text-lite) for lightweight declarative animations.\n" +
			"2. Open the Component/Widget Builder to expose typed parameters (Boolean, Enum, Number, Color, Text) and export self-contained collision-free SVG widgets."
	case strings.Contains(q, "sva") || strings.Contains(q, "save") || strings.Contains(q, "backup") || strings.Contains(q, "recovery"):
		answer = "Projects, .sva Packages & Auto-Recovery (Stage 19-M1):\n" +
			"1. Projects save to your local SQLite library (%LOCALAPPDATA%\\SVG Animator Studio\\studio_library.db on Windows) with automatic recovery drafts.\n" +
			"2. Export portable .sva archives to share self-contained projects (including images) across Windows and Linux; AI API keys are NEVER stored inside .sva files."
	default:
		answer = "Offline Built-In Studio Guidance (Read-Only):\n" +
			"AI is currently disabled or running in offline mode. SVG Animator Studio works 100% offline.\n\n" +
			"You can ask about:\n" +
			"- Exporting MP4, Animated WebP, APNG, Draft Preview, or Standalone HTML\n" +
			"- Creating Presentation Storyboards & Presenter Mode decks\n" +
			"- Configuring Camera Rig, Optical Effects & Timeline Scrubbing\n" +
			"- Authoring Low-Load Effects & Stage 16F Reusable Widgets\n" +
			"- Managing .sva project files, SQLite storage & auto-recovery\n\n" +
			"To enable an optional local (Ollama/LM Studio) or OpenAI-compatible AI provider, open the 'Provider & Privacy' tab."
	}

	return GuidanceResponse{
		Answer:          answer,
		Source:          "offline_builtin",
		ContextSent:     false,
		ReadOnly:        true,
		SuggestedTopics: topics,
	}
}
