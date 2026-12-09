package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestWorkflowAPI_AuthEnforcementAndEndToEndFlow(t *testing.T) {
	tmp := t.TempDir()
	cfg := ServerConfig{
		BindAddr:   "127.0.0.1:8088",
		DataDir:    tmp,
		ConfigPath: filepath.Join(tmp, "config.json"),
		Version:    "1.3.0-stage22-test",
	}
	mux := http.NewServeMux()
	registerWorkflowRoutes(mux, cfg)

	// 1. Capabilities endpoint reports mcpAdapter.available == true
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/capabilities", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("capabilities expected 200, got %d", rec.Code)
	}
	var caps map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &caps)
	mcpMap := caps["mcpAdapter"].(map[string]any)
	if mcpMap["available"] != true {
		t.Fatalf("expected mcpAdapter.available=true, got %+v", mcpMap)
	}

	// 2. External call without Bearer token & without browser Origin must get 401
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/projects", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer token, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Mint a discover-only token and a full-scope token via TokenManager
	tm, err := appwf.NewTokenManager(filepath.Join(tmp, "workflow_tokens.json"))
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	readOnlyTok, _, err := tm.CreateToken("readonly", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	if err != nil {
		t.Fatalf("CreateToken readonly: %v", err)
	}
	fullTok, _, err := tm.CreateToken("full", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatalf("CreateToken full: %v", err)
	}

	// Re-register mux so TokenManager reloads the created tokens cleanly
	mux = http.NewServeMux()
	registerWorkflowRoutes(mux, cfg)

	// 4. Read-only token calling POST /projects must receive 403 INSUFFICIENT_SCOPE
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects", strings.NewReader(`{"projectId":"api-demo"}`))
	req.Header.Set("Authorization", "Bearer "+readOnlyTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for insufficient scope, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Full token creates workspace, executes approved workflow, retrieves artifact, and builds .dtpack
	masterYAML := `schemaVersion: "1.0.0"
approvalRequired: true
project:
  id: "api-demo"
  name: "API Demo"
  version: "1.0.0"
subprojects:
  - id: "ui"
    name: "UI"
    stages:
      - id: "badge"
        name: "Badge"
        tasks:
          - id: "canvas"
            skill: "canvas.configure"
            params: { width: 200, height: 120, bgColor: "#0a0e1a" }
          - id: "hex"
            skill: "primitive.create"
            dependsOn: ["canvas"]
            params: { kind: "regular-polygon", sides: 6, width: 96, height: 96, fill: "#1e293b", stroke: "#38bdf8" }
          - id: "svg"
            skill: "export.dt_svg"
            dependsOn: ["hex"]
            outputPath: "badge.svg"
            validations: [{ type: "dt_safe_svg" }]
`
	initBody, _ := json.Marshal(map[string]any{"projectId": "api-demo", "masterScript": masterYAML})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects", bytes.NewReader(initBody))
	req.Header.Set("Authorization", "Bearer "+fullTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("init project expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Unapproved execution must return 428 Precondition Required
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects/api-demo/execute", strings.NewReader(`{"approved":false}`))
	req.Header.Set("Authorization", "Bearer "+fullTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 when approvalRequired=true and approved=false, got %d: %s", rec.Code, rec.Body.String())
	}

	// Approved execution must succeed
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects/api-demo/execute", strings.NewReader(`{"approved":true}`))
	req.Header.Set("Authorization", "Bearer "+fullTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on approved execute, got %d: %s", rec.Code, rec.Body.String())
	}

	// Export .dtpack from generated SVG artifact
	dtReq := `{"svgArtifactPath":"outputs/ui/badge/svg/v1/badge.svg","sceneKey":"api-badge","sceneTitle":"API Badge","svgFilename":"api-badge.svg"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects/api-demo/dt-export", strings.NewReader(dtReq))
	req.Header.Set("Authorization", "Bearer "+fullTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(rec.Body.Bytes()) < 100 {
		t.Fatalf("expected 200 and non-empty .dtpack, got %d len=%d body=%s", rec.Code, rec.Body.Len(), rec.Body.String())
	}
}
