package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage22WorkflowDiscoveryAndValidationEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	registerWorkflowRoutes(mux, ServerConfig{Version: "1.3.0-stage22m1"})

	// 1. Capabilities
	reqCap := httptest.NewRequest(http.MethodGet, "/api/workflow/v1/capabilities", nil)
	recCap := httptest.NewRecorder()
	mux.ServeHTTP(recCap, reqCap)
	if recCap.Code != http.StatusOK {
		t.Fatalf("GET /capabilities returned %d", recCap.Code)
	}
	var capBody map[string]any
	if err := json.Unmarshal(recCap.Body.Bytes(), &capBody); err != nil {
		t.Fatal(err)
	}
	if capBody["currentSchemaVersion"] != enginewf.SchemaVersion {
		t.Fatalf("unexpected schema version: %v", capBody["currentSchemaVersion"])
	}
	mcp := capBody["mcpAdapter"].(map[string]any)
	if mcp["available"] != false {
		t.Fatalf("MCP adapter must not claim availability before M3: %+v", mcp)
	}

	// 2. JSON Schemas
	reqSch := httptest.NewRequest(http.MethodGet, "/api/workflow/v1/schemas", nil)
	recSch := httptest.NewRecorder()
	mux.ServeHTTP(recSch, reqSch)
	if recSch.Code != http.StatusOK {
		t.Fatalf("GET /schemas returned %d", recSch.Code)
	}

	// 3. Skill Catalogue & Skill Detail
	reqSk := httptest.NewRequest(http.MethodGet, "/api/workflow/v1/skills/lite.create", nil)
	recSk := httptest.NewRecorder()
	mux.ServeHTTP(recSk, reqSk)
	if recSk.Code != http.StatusOK {
		t.Fatalf("GET /skills/lite.create returned %d", recSk.Code)
	}
	var sk enginewf.SkillSpec
	if err := json.Unmarshal(recSk.Body.Bytes(), &sk); err != nil || sk.ID != "lite.create" {
		t.Fatalf("unexpected skill detail: %+v (%v)", sk, err)
	}

	// 4. Builtin Examples -> Validate dry-run plan end-to-end (external AI discovery flow!)
	reqEx := httptest.NewRequest(http.MethodGet, "/api/workflow/v1/examples", nil)
	recEx := httptest.NewRecorder()
	mux.ServeHTTP(recEx, reqEx)
	if recEx.Code != http.StatusOK {
		t.Fatalf("GET /examples returned %d", recEx.Code)
	}
	var exResp struct {
		Examples []enginewf.DiscoveryExampleBundle `json:"examples"`
	}
	if err := json.Unmarshal(recEx.Body.Bytes(), &exResp); err != nil || len(exResp.Examples) == 0 {
		t.Fatalf("decode examples: %v", err)
	}

	validPayload, _ := json.Marshal(map[string]any{
		"masterScript": exResp.Examples[0].MasterYAML,
		"childScripts": exResp.Examples[0].ChildYAMLs,
	})
	reqVal := httptest.NewRequest(http.MethodPost, "/api/workflow/v1/validate", bytes.NewReader(validPayload))
	recVal := httptest.NewRecorder()
	mux.ServeHTTP(recVal, reqVal)
	if recVal.Code != http.StatusOK {
		t.Fatalf("POST /validate valid bundle returned %d: %s", recVal.Code, recVal.Body.String())
	}
	var valResp struct {
		Validation enginewf.ValidationResult `json:"validation"`
		DryRunPlan struct {
			TotalTasks int `json:"totalTasks"`
		} `json:"dryRunPlan"`
	}
	if err := json.Unmarshal(recVal.Body.Bytes(), &valResp); err != nil || !valResp.Validation.Valid || valResp.DryRunPlan.TotalTasks != 7 {
		t.Fatalf("unexpected dry-run response: %+v (%v)", valResp, err)
	}

	// 5. Invalid script returns HTTP 422 with structured correction guidance
	badPayload, _ := json.Marshal(map[string]any{
		"masterScript": `schemaVersion: "1.0.0"
project: { id: "bad", name: "Bad", version: "1.0.0" }
subprojects:
  - id: s1
    name: Sub
    stages:
      - id: st1
        name: Stg
        tasks:
          - id: t1
            skill: bash.exec
`,
	})
	reqBad := httptest.NewRequest(http.MethodPost, "/api/workflow/v1/validate", bytes.NewReader(badPayload))
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected HTTP 422 for forbidden skill, got %d", recBad.Code)
	}
}
