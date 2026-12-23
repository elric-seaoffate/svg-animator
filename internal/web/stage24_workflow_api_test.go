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
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage24WorkflowRESTEndpointsAndSecurity(t *testing.T) {
	dataDir := t.TempDir()
	cfgPath := filepath.Join(dataDir, "config.json")
	tm, err := appwf.NewTokenManager(filepath.Join(dataDir, "workflow_tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	fullTok, _, err := tm.CreateToken("s24-full", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatal(err)
	}
	readOnlyTok, _, err := tm.CreateToken("s24-readonly", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	if err != nil {
		t.Fatal(err)
	}

	h := NewHandlerForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: cfgPath,
		Version:    "1.3.0-stage24",
	})

	doReq := func(method, path, tok string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. Capabilities advertises Stage 24/26 MCP resources + built-in skills (incl. slideshow.build & applet.invoke) + libraries endpoint
	capRR := doReq("GET", "/api/workflow/v1/capabilities", "", nil)
	if capRR.Code != http.StatusOK {
		t.Fatalf("capabilities expected 200, got %d", capRR.Code)
	}
	var capObj map[string]any
	_ = json.Unmarshal(capRR.Body.Bytes(), &capObj)
	if int(capObj["skillCount"].(float64)) != len(enginewf.ListSkills("")) || int(capObj["skillCount"].(float64)) < 43 {
		t.Fatalf("expected >=43 built-in skills matching live catalogue, got %v", capObj["skillCount"])
	}

	// 2. Security: unauthenticated & insufficient-scope requests denied
	if rr := doReq("GET", "/api/workflow/v1/libraries", "", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /libraries, got %d", rr.Code)
	}
	if rr := doReq("POST", "/api/workflow/v1/libraries/components", readOnlyTok, map[string]any{"library": "lib1"}); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on read-only token POST /libraries/components, got %d", rr.Code)
	}

	// 3. Create project, run /impact, run interrupted /execute, check /checkpoints, /recover, /resume
	masterYAML := `schemaVersion: "1.0.0"
approvalRequired: true
project:
  id: "rest-s24"
  name: "REST S24 Test"
  version: "1.0.0"
subprojects:
  - id: "core"
    name: "Core"
    stages:
      - id: "s1"
        name: "S1"
        scriptRef: "scripts/s1.yaml"
`
	childYAML := `schemaVersion: "1.0.0"
id: "s1"
name: "S1"
version: "1.0.0"
tasks:
  - id: "c"
    name: "Canvas"
    skill: "canvas.configure"
    params:
      width: 200
      height: 120
      bgColor: "#070b14"
  - id: "p"
    name: "Panel"
    skill: "primitive.create"
    dependsOn: ["c"]
    params:
      slot: "panel"
      name: "panel"
      kind: "chamfered-panel"
      x: 50
      y: 50
      width: 150
      height: 80
      fill: "#0f172a"
      stroke: "#38bdf8"
  - id: "e"
    name: "Export"
    skill: "export.svg"
    dependsOn: ["p"]
    outputPath: "outputs/panel.svg"
`
	initRR := doReq("POST", "/api/workflow/v1/projects", fullTok, map[string]any{
		"projectId":    "rest-s24",
		"masterScript": masterYAML,
		"childScripts": map[string]string{"scripts/s1.yaml": childYAML},
	})
	if initRR.Code != http.StatusCreated && initRR.Code != http.StatusOK {
		t.Fatalf("init project failed (%d): %s", initRR.Code, initRR.Body.String())
	}

	// Impact dry-run
	impRR := doReq("POST", "/api/workflow/v1/projects/rest-s24/impact", fullTok, map[string]any{"scope": "full"})
	if impRR.Code != http.StatusOK {
		t.Fatalf("impact failed (%d): %s", impRR.Code, impRR.Body.String())
	}
	var impObj appwf.ImpactReport
	_ = json.Unmarshal(impRR.Body.Bytes(), &impObj)
	if len(impObj.TasksToCreate) != 3 {
		t.Fatalf("expected 3 tasksToCreate, got %d", len(impObj.TasksToCreate))
	}

	// Execute interrupted after 2 tasks
	execRR := doReq("POST", "/api/workflow/v1/projects/rest-s24/execute", fullTok, map[string]any{
		"scope":               "full",
		"approved":            true,
		"interruptAfterTasks": 2,
	})
	if execRR.Code != http.StatusOK {
		t.Fatalf("interrupted execute failed (%d): %s", execRR.Code, execRR.Body.String())
	}
	var execRes appwf.ExecuteResult
	_ = json.Unmarshal(execRR.Body.Bytes(), &execRes)
	if execRes.Run.Status != enginewf.StatusPaused {
		t.Fatalf("expected paused status, got %s", execRes.Run.Status)
	}

	// Inspect checkpoints & recover
	cpRR := doReq("GET", "/api/workflow/v1/projects/rest-s24/checkpoints?runId="+execRes.Run.RunID, fullTok, nil)
	if cpRR.Code != http.StatusOK {
		t.Fatalf("checkpoints failed (%d): %s", cpRR.Code, cpRR.Body.String())
	}
	recRR := doReq("POST", "/api/workflow/v1/projects/rest-s24/recover", fullTok, nil)
	if recRR.Code != http.StatusOK {
		t.Fatalf("recover failed (%d): %s", recRR.Code, recRR.Body.String())
	}

	// Resume interrupted run -> must skip 2 verified tasks and export panel.svg
	resRR := doReq("POST", "/api/workflow/v1/projects/rest-s24/resume", fullTok, map[string]any{
		"runId":    execRes.Run.RunID,
		"approved": true,
	})
	if resRR.Code != http.StatusOK {
		t.Fatalf("resume failed (%d): %s", resRR.Code, resRR.Body.String())
	}
	var resumeRes appwf.ExecuteResult
	_ = json.Unmarshal(resRR.Body.Bytes(), &resumeRes)
	if resumeRes.SkippedVerifiedTasks != 2 || resumeRes.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("unexpected resume result: skipped=%d status=%s", resumeRes.SkippedVerifiedTasks, resumeRes.Run.Status)
	}

	// DEF-S24-001: Verify GET /runs/{runId} works across process restart via durable SQLite fallback
	hRestarted := NewHandlerForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: cfgPath,
		Version:    "1.3.0-stage24",
	})
	runReq := httptest.NewRequest("GET", "/api/workflow/v1/runs/"+execRes.Run.RunID, nil)
	runReq.Header.Set("Authorization", "Bearer "+fullTok)
	runRR := httptest.NewRecorder()
	hRestarted.ServeHTTP(runRR, runReq)
	if runRR.Code != http.StatusOK || !strings.Contains(runRR.Body.String(), `"durable":true`) {
		t.Fatalf("DEF-S24-001 durable /runs/{runId} fallback after restart failed (%d): %s", runRR.Code, runRR.Body.String())
	}

	// Read generated artifact via GET /artifacts/{relPath}
	artPath := resumeRes.TaskResults[0].Outputs[0].Path
	artRR := doReq("GET", "/api/workflow/v1/projects/rest-s24/artifacts/"+artPath, fullTok, nil)
	if artRR.Code != http.StatusOK || !strings.Contains(artRR.Body.String(), "<svg") {
		t.Fatalf("GET /artifacts/{relPath} failed (%d)", artRR.Code)
	}

	// Atomic batch update: invalid rejected with 422, valid accepted with 200
	badBatchRR := doReq("POST", "/api/workflow/v1/projects/rest-s24/scripts/batch", fullTok, map[string]any{
		"childScripts": map[string]string{"scripts/s1.yaml": strings.Replace(childYAML, "primitive.create", "invalid.skill", 1)},
	})
	if badBatchRR.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on invalid batch, got %d", badBatchRR.Code)
	}
	goodBatchRR := doReq("POST", "/api/workflow/v1/projects/rest-s24/scripts/batch", fullTok, map[string]any{
		"childScripts": map[string]string{"scripts/s1.yaml": strings.Replace(childYAML, "width: 150", "width: 170", 1)},
	})
	if goodBatchRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid batch, got %d: %s", goodBatchRR.Code, goodBatchRR.Body.String())
	}

	// Shared library publish v1.0.0 & v1.1.0 + restore v1.0.0 via REST
	def1 := scene.CompositeDef{QualifiedName: "net.card", Name: "card", Version: "1.0.0"}
	pub1 := doReq("POST", "/api/workflow/v1/libraries/components", fullTok, map[string]any{
		"library": "shared-ops", "projectId": "rest-s24", "definition": def1,
	})
	if pub1.Code != http.StatusCreated {
		t.Fatalf("publish v1.0.0 failed (%d): %s", pub1.Code, pub1.Body.String())
	}
	def2 := scene.CompositeDef{QualifiedName: "net.card", Name: "card", Version: "1.1.0"}
	pub2 := doReq("POST", "/api/workflow/v1/libraries/components", fullTok, map[string]any{
		"library": "shared-ops", "projectId": "rest-s24", "definition": def2,
	})
	if pub2.Code != http.StatusCreated {
		t.Fatalf("publish v1.1.0 failed (%d): %s", pub2.Code, pub2.Body.String())
	}
	restLib := doReq("POST", "/api/workflow/v1/libraries/components/restore", fullTok, map[string]any{
		"library": "shared-ops", "component": "net.card", "version": "1.0.0",
	})
	if restLib.Code != http.StatusOK {
		t.Fatalf("restore library component failed (%d): %s", restLib.Code, restLib.Body.String())
	}
	listLib := doReq("GET", "/api/workflow/v1/libraries/shared-ops", fullTok, nil)
	if listLib.Code != http.StatusOK || !strings.Contains(listLib.Body.String(), `"activeVersion":"1.0.0"`) {
		t.Fatalf("GET /libraries/shared-ops unexpected (%d): %s", listLib.Code, listLib.Body.String())
	}
}
