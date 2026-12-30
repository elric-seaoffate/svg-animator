package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPersistenceExcludesAPIKeys(t *testing.T) {
	dir := t.TempDir()
	cfg := ProviderConfig{
		Enabled:              true,
		ProviderType:         ProviderLocalOllama,
		EndpointURL:          "http://127.0.0.1:11434/v1/",
		Model:                "llama3.2",
		RemoteConsentGranted: false,
		TimeoutSeconds:       45,
	}
	if err := SaveConfig(dir, cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	loaded := LoadConfig(dir)
	if !loaded.Enabled || loaded.EndpointURL != "http://127.0.0.1:11434/v1" || loaded.Model != "llama3.2" {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "ai_config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "apikey") || strings.Contains(strings.ToLower(string(raw)), "secret") {
		t.Fatalf("ai_config.json must not contain API key fields: %s", string(raw))
	}
}

func TestIsRemoteEndpointAndValidation(t *testing.T) {
	if IsRemoteEndpoint("http://127.0.0.1:11434/v1") {
		t.Fatalf("127.0.0.1 must be treated as local")
	}
	if IsRemoteEndpoint("http://localhost:1234/v1") {
		t.Fatalf("localhost must be treated as local")
	}
	if IsRemoteEndpoint("http://[::1]:11434/v1") {
		t.Fatalf("::1 must be treated as local")
	}
	if !IsRemoteEndpoint("https://api.example.com/v1") {
		t.Fatalf("api.example.com must be treated as remote")
	}
	if err := ValidateEndpointURL("file:///etc/passwd"); err == nil {
		t.Fatalf("expected file:// scheme to be rejected")
	}
}

func TestRemoteConsentHardBlock(t *testing.T) {
	p := &OpenAICompatibleProvider{
		Config: ProviderConfig{
			Enabled:              true,
			ProviderType:         ProviderOpenAICompatible,
			EndpointURL:          "https://api.example.com/v1",
			Model:                "gpt-test",
			RemoteConsentGranted: false,
			TimeoutSeconds:       10,
		},
	}
	_, err := p.AskGuidance(context.Background(), GuidanceRequest{
		Question:              "How should I animate these nodes?",
		IncludeSceneContext:   true,
		SceneContextSummary:   "Canvas 1280x720, 4 nodes",
		ExplicitRemoteConsent: false,
	})
	if !errors.Is(err, ErrRemoteConsentRequired) {
		t.Fatalf("expected ErrRemoteConsentRequired, got %v", err)
	}
}

func TestOpenAICompatibleLocalProviderAndMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-secret-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "local-test-model",
			"choices": []map[string]any{
				{"message": map[string]string{"content": "Open the Camera Rig panel and set Start/End Zoom."}},
			},
		})
	}))
	defer srv.Close()

	p := &OpenAICompatibleProvider{
		Config: ProviderConfig{
			Enabled:             true,
			ProviderType:        ProviderLocalOllama,
			EndpointURL:         srv.URL + "/v1",
			Model:               "local-test-model",
			AllowContextSharing: true,
			TimeoutSeconds:      10,
		},
		APIKey: "test-secret-key",
		Client: srv.Client(),
	}

	resp, err := p.AskGuidance(context.Background(), GuidanceRequest{
		Question:            "How do I add a zoom effect?",
		IncludeSceneContext: true,
		SceneContextSummary: "Canvas 1280x720, 2 nodes",
	})
	if err != nil {
		t.Fatalf("AskGuidance failed: %v", err)
	}
	if resp.Source != "local_provider" || !resp.ReadOnly || !resp.ContextSent {
		t.Fatalf("unexpected response metadata: %+v", resp)
	}
	if !strings.Contains(resp.Answer, "Camera Rig") {
		t.Fatalf("unexpected answer: %q", resp.Answer)
	}
}

func TestOfflineStudioGuidanceAlwaysWorks(t *testing.T) {
	resp := OfflineStudioGuidance("How do I export MP4 with FFmpeg?")
	if resp.Source != "offline_builtin" || !resp.ReadOnly || resp.ContextSent {
		t.Fatalf("unexpected offline response: %+v", resp)
	}
	if !strings.Contains(resp.Answer, "Gyan.FFmpeg") {
		t.Fatalf("expected FFmpeg guidance, got %q", resp.Answer)
	}
}

func TestCredentialStoreRoundTrip(t *testing.T) {
	store := NewCredentialStore(t.TempDir())
	if err := store.SetAPIKey("sk-test-12345"); err != nil {
		t.Fatalf("SetAPIKey failed: %v", err)
	}
	got, err := store.GetAPIKey()
	if err != nil || got != "sk-test-12345" {
		t.Fatalf("GetAPIKey = (%q, %v), want (sk-test-12345, nil)", got, err)
	}
	if err := store.DeleteAPIKey(); err != nil {
		t.Fatalf("DeleteAPIKey failed: %v", err)
	}
	got2, err := store.GetAPIKey()
	if err != nil || got2 != "" {
		t.Fatalf("expected empty key after delete, got (%q, %v)", got2, err)
	}
}

func TestOfflineProposePresentation_SupportsUpTo20Slides(t *testing.T) {
	for _, count := range []int{3, 12, 16, 20} {
		prop := OfflineProposePresentation(PresentationProposalRequest{
			Topic:             "Endurance Scale Architecture",
			Audience:          "engineers",
			SlideCount:        count,
			TargetDurationSec: count * 4,
		})
		if !prop.Validation.Valid {
			t.Fatalf("slideCount=%d produced invalid plan: %+v", count, prop.Validation.Errors)
		}
		slideActions := 0
		for _, a := range prop.Plan.Actions {
			if a.Type == "presentation.slide.add" {
				slideActions++
			}
		}
		if slideActions != count {
			t.Fatalf("slideCount=%d: got %d presentation.slide.add actions, want %d", count, slideActions, count)
		}
	}
}

func TestExtractJSONPayload_StripsLLMCommentsAndPreservesURLs(t *testing.T) {
	raw := "```json\n{\n  // inline comment emitted by local LLM\n  \"schemaVersion\": \"1.0.0\",\n  \"mode\": \"proposal\",\n  /* block comment */\n  \"summary\": \"Menu button with http://example.com//path\",\n  \"actions\": [\n    {\"type\": \"canvas.update\", \"description\": \"Set 120x25\", \"params\": {\"width\": 120, \"height\": 25,}},\n  ],\n}\n```"
	cleaned := extractJSONPayload(raw)
	if !strings.Contains(cleaned, `http://example.com//path`) {
		t.Fatalf("expected URL inside JSON string to be preserved, got: %s", cleaned)
	}
	if strings.Contains(cleaned, "inline comment") || strings.Contains(cleaned, "block comment") {
		t.Fatalf("expected comments to be stripped, got: %s", cleaned)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(cleaned), &obj); err != nil {
		t.Fatalf("expected valid JSON after stripping comments/trailing commas, got err=%v\ncleaned=%s", err, cleaned)
	}
}

func TestStage31D_OfflineProposePlanGaugeAndFallback(t *testing.T) {
	prop := OfflineProposePlan(ProposalRequest{
		Prompt:       "Create a 240 × 240 circular CPU gauge displaying 74%, labelled CORE CPU, with dark-blue and gold styling.",
		BaseRevision: 4,
	})
	if !prop.Validation.Valid || prop.Plan == nil || len(prop.Plan.Actions) != 2 {
		t.Fatalf("expected valid 2-action gauge proposal, got %+v", prop)
	}
	if prop.Plan.Actions[0].Type != "canvas.update" {
		t.Fatalf("expected first action canvas.update, got %q", prop.Plan.Actions[0].Type)
	}
	if prop.Plan.Actions[0].Params["width"] != float64(240) || prop.Plan.Actions[0].Params["height"] != float64(240) {
		t.Fatalf("expected 240x240 canvas.update, got %+v", prop.Plan.Actions[0].Params)
	}
	act := prop.Plan.Actions[1]
	if act.Type != "lite.create" || act.Params["kind"] != "gauge-lite" || act.Params["variant"] != "ring" {
		t.Fatalf("unexpected gauge action: %+v", act)
	}
	if act.Params["value"] != float64(74) || act.Params["labelText"] != "CORE CPU" {
		t.Fatalf("unexpected gauge value/label: %+v", act.Params)
	}
	if act.Params["color"] != "#f5c542" || act.Params["x"] != float64(120) || act.Params["y"] != float64(120) {
		t.Fatalf("unexpected gauge colour/center: %+v", act.Params)
	}
	if prop.Validation.DiffPreview[1].Category != "create" {
		t.Fatalf("expected lite.create DiffPreview category 'create', got %q", prop.Validation.DiffPreview[1].Category)
	}

	// Default fallback must NOT hardcode x:50, y:50 raw pixels on lite.create
	fb := OfflineProposePlan(ProposalRequest{Prompt: "Create a stylish spotlight callout banner", BaseRevision: 1})
	if !fb.Validation.Valid || len(fb.Plan.Actions) < 2 {
		t.Fatalf("expected valid fallback proposal: %+v", fb)
	}
	liteAct := fb.Plan.Actions[1]
	if _, hasX := liteAct.Params["x"]; hasX {
		t.Fatalf("expected fallback lite.create to omit hardcoded x, got %+v", liteAct.Params)
	}

	// Gauge prompt without dimensions must omit hardcoded x/y so Go centers on canvas, and handle quoted labels
	noDims := OfflineProposePlan(ProposalRequest{Prompt: `Create a circular CPU gauge displaying 82% labelled "GPU TEMP" with green styling`, BaseRevision: 2})
	if !noDims.Validation.Valid || len(noDims.Plan.Actions) != 1 {
		t.Fatalf("expected 1-action gauge proposal without resize, got %+v", noDims)
	}
	noDimsAct := noDims.Plan.Actions[0]
	if noDimsAct.Params["labelText"] != "GPU TEMP" || noDimsAct.Params["value"] != float64(82) {
		t.Fatalf("expected quoted label GPU TEMP and value 82, got %+v", noDimsAct.Params)
	}
	if _, hasX := noDimsAct.Params["x"]; hasX {
		t.Fatalf("expected gauge without canvas resize to omit hardcoded x, got %+v", noDimsAct.Params)
	}
}
