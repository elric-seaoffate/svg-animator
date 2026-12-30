package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStage36A1_CSEC02_AllowContextSharingEnforcedServerSide(t *testing.T) {
	var capturedBodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		capturedBodies = append(capturedBodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "local-test",
			"choices": []map[string]any{
				{"message": map[string]string{"content": `{"schemaVersion":"1.0.0","mode":"proposal","summary":"ok","actions":[{"type":"canvas.update","description":"size","params":{"width":200,"height":100}}]}`}},
			},
		})
	}))
	defer srv.Close()

	p := &OpenAICompatibleProvider{
		Config: ProviderConfig{
			Enabled:             true,
			ProviderType:        ProviderLocalOllama,
			EndpointURL:         srv.URL + "/v1",
			Model:               "local-test",
			AllowContextSharing: false, // Policy explicitly disables context sharing!
			TimeoutSeconds:      10,
		},
		Client: srv.Client(),
	}

	gResp, err := p.AskGuidance(context.Background(), GuidanceRequest{
		Question:            "How do I pulse a rect?",
		IncludeSceneContext: true,
		SceneContextSummary: "SECRET_SCENE_CONTEXT_DO_NOT_SEND",
	})
	if err != nil {
		t.Fatalf("AskGuidance failed: %v", err)
	}
	if gResp.ContextSent {
		t.Fatalf("C-SEC-02 regression: AskGuidance reported ContextSent=true despite AllowContextSharing=false")
	}

	pResp, err := p.ProposePlan(context.Background(), ProposalRequest{
		Prompt:              "Make a 200x100 canvas",
		IncludeSceneContext: true,
		SceneContextSummary: "SECRET_PROPOSE_CONTEXT_DO_NOT_SEND",
		SelectedObjects:     []SelectedObjectRef{{Type: "node", ID: "n1", Name: "SECRET_SELECTED_OBJ"}},
	})
	if err != nil {
		t.Fatalf("ProposePlan failed: %v", err)
	}
	if pResp.ContextSent {
		t.Fatalf("C-SEC-02 regression: ProposePlan reported ContextSent=true despite AllowContextSharing=false")
	}

	for i, body := range capturedBodies {
		for _, secret := range []string{"SECRET_SCENE_CONTEXT_DO_NOT_SEND", "SECRET_PROPOSE_CONTEXT_DO_NOT_SEND", "SECRET_SELECTED_OBJ"} {
			if strings.Contains(body, secret) {
				t.Fatalf("C-SEC-02 regression: request %d leaked %q despite AllowContextSharing=false", i, secret)
			}
		}
	}
}

func TestStage36A1_CSEC10_ValidateEndpointURLRejectsEmbeddedCredentials(t *testing.T) {
	if err := ValidateEndpointURL("https://user:pass@api.example.com/v1"); err == nil {
		t.Fatalf("expected endpoint URL with embedded credentials to be rejected")
	}
	if err := ValidateEndpointURL("http://127.0.0.1:11434/v1"); err != nil {
		t.Fatalf("expected clean local endpoint URL to pass, got %v", err)
	}
}
