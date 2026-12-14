package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStage21M1AIEndpointsOfflineConsentAndValidator(t *testing.T) {
	tmpDir := t.TempDir()
	mux := http.NewServeMux()
	registerAIRoutes(mux, ServerConfig{
		ConfigPath: filepath.Join(tmpDir, "config.json"),
		DataDir:    tmpDir,
	})

	// 1. GET /api/ai/config defaults to disabled + offlineAvailable=true
	recGet := httptest.NewRecorder()
	mux.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/ai/config", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /api/ai/config status = %d", recGet.Code)
	}
	var cfgResp map[string]any
	if err := json.Unmarshal(recGet.Body.Bytes(), &cfgResp); err != nil {
		t.Fatal(err)
	}
	if cfgResp["enabled"] != false || cfgResp["offlineAvailable"] != true {
		t.Fatalf("unexpected default AI config: %+v", cfgResp)
	}

	// 2. POST /api/ai/guidance works 100% offline when AI is disabled
	recOff := httptest.NewRecorder()
	reqOff := httptest.NewRequest(http.MethodPost, "/api/ai/guidance", bytes.NewBufferString(`{"question":"How do I export MP4 with FFmpeg?"}`))
	mux.ServeHTTP(recOff, reqOff)
	if recOff.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/guidance offline status = %d (%s)", recOff.Code, recOff.Body.String())
	}
	var offResp map[string]any
	_ = json.Unmarshal(recOff.Body.Bytes(), &offResp)
	if offResp["source"] != "offline_builtin" || offResp["readOnly"] != true {
		t.Fatalf("expected offline_builtin readOnly guidance, got %+v", offResp)
	}

	// 3. Configure remote endpoint WITHOUT remoteConsentGranted and verify HTTP 428 block
	recSave := httptest.NewRecorder()
	saveBody := `{"enabled":true,"providerType":"openai_compatible","endpointUrl":"https://api.example.com/v1","model":"gpt-test","remoteConsentGranted":false,"apiKey":"sk-never-echoed"}`
	mux.ServeHTTP(recSave, httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewBufferString(saveBody)))
	if recSave.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/config status = %d (%s)", recSave.Code, recSave.Body.String())
	}
	if strings.Contains(recSave.Body.String(), "sk-never-echoed") {
		t.Fatalf("API key must NEVER be echoed in HTTP response")
	}

	recBlock := httptest.NewRecorder()
	blockBody := `{"question":"Review my nodes","includeSceneContext":true,"sceneContextSummary":"Canvas 1280x720, 5 nodes","explicitRemoteConsent":false}`
	mux.ServeHTTP(recBlock, httptest.NewRequest(http.MethodPost, "/api/ai/guidance", bytes.NewBufferString(blockBody)))
	if recBlock.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected HTTP 428 when remote context consent is missing, got %d (%s)", recBlock.Code, recBlock.Body.String())
	}

	// 4. POST /api/ai/validate-plan accepts valid plan and rejects malicious plan
	recValOK := httptest.NewRecorder()
	validPlan := `{"schemaVersion":"1.0.0","mode":"proposal","summary":"Create node","actions":[{"type":"node.create","params":{"text":"Server"}}]}`
	mux.ServeHTTP(recValOK, httptest.NewRequest(http.MethodPost, "/api/ai/validate-plan", bytes.NewBufferString(validPlan)))
	if recValOK.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 for valid plan, got %d (%s)", recValOK.Code, recValOK.Body.String())
	}

	recValBad := httptest.NewRecorder()
	badPlan := `{"schemaVersion":"1.0.0","mode":"proposal","summary":"Shell","actions":[{"type":"os.exec","params":{"command":"whoami"}}]}`
	mux.ServeHTTP(recValBad, httptest.NewRequest(http.MethodPost, "/api/ai/validate-plan", bytes.NewBufferString(badPlan)))
	if recValBad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected HTTP 422 for malicious plan, got %d (%s)", recValBad.Code, recValBad.Body.String())
	}

	// 5. Stage 21-M2 POST /api/ai/propose offline deterministic proposal & remote consent block
	recPropBlock := httptest.NewRecorder()
	propBlockBody := `{"prompt":"Highlight selected node","selectedObjects":[{"type":"node","id":"node-1"}],"baseRevision":1,"explicitRemoteConsent":false}`
	mux.ServeHTTP(recPropBlock, httptest.NewRequest(http.MethodPost, "/api/ai/propose", bytes.NewBufferString(propBlockBody)))
	if recPropBlock.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected HTTP 428 on remote /api/ai/propose without consent, got %d (%s)", recPropBlock.Code, recPropBlock.Body.String())
	}

	// Disable AI -> verify 100% offline deterministic proposal works with categorized DiffPreview
	recOffCfg := httptest.NewRecorder()
	mux.ServeHTTP(recOffCfg, httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewBufferString(`{"enabled":false,"providerType":"disabled"}`)))
	recPropOff := httptest.NewRecorder()
	mux.ServeHTTP(recPropOff, httptest.NewRequest(http.MethodPost, "/api/ai/propose", bytes.NewBufferString(`{"prompt":"Create a network diagram with zoom","baseRevision":3}`)))
	if recPropOff.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 for offline proposal, got %d (%s)", recPropOff.Code, recPropOff.Body.String())
	}
	var propResp map[string]any
	if err := json.Unmarshal(recPropOff.Body.Bytes(), &propResp); err != nil {
		t.Fatal(err)
	}
	if propResp["source"] != "offline_deterministic" || propResp["applied"] != false {
		t.Fatalf("unexpected offline proposal response: %+v", propResp)
	}

	// 6. Stage 21-M3 POST /api/ai/propose-presentation offline multi-slide deck
	recPres := httptest.NewRecorder()
	presReq := `{"topic":"Zero-Trust Network","audience":"Architects","slideCount":4,"targetDurationSec":20,"baseRevision":5}`
	mux.ServeHTTP(recPres, httptest.NewRequest(http.MethodPost, "/api/ai/propose-presentation", bytes.NewBufferString(presReq)))
	if recPres.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 for offline presentation proposal, got %d (%s)", recPres.Code, recPres.Body.String())
	}
	var presResp map[string]any
	if err := json.Unmarshal(recPres.Body.Bytes(), &presResp); err != nil {
		t.Fatal(err)
	}
	valMap, _ := presResp["validation"].(map[string]any)
	ppMap, _ := valMap["presentationPreview"].(map[string]any)
	if ppMap == nil || ppMap["slideCount"] != float64(4) {
		t.Fatalf("expected 4-slide presentationPreview, got %+v", valMap)
	}
}
