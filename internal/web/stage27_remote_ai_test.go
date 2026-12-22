package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/db"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
	"gitea.seaoffate.net/blackgrape/svg-animator/skills"
)

func setupStage27TestMux(t *testing.T, tempMaxBytes int64) (*http.ServeMux, *workflowAPIState, *OutputStorageManager, string, string) {
	t.Helper()
	root := t.TempDir()
	dbPath := filepath.Join(root, "studio_library.db")
	if err := db.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = db.CloseDB() })

	tempDir := filepath.Join(root, "tmpfs_artifacts")
	scratchDir := filepath.Join(root, "scratch")
	destDir := filepath.Join(root, "shared_outputs")
	_ = os.MkdirAll(destDir, 0o755)

	cfg := ServerConfig{
		DataDir:    root,
		CacheDir:   filepath.Join(root, "cache"),
		ConfigPath: filepath.Join(root, "config.json"),
		Mode:       "server",
		Version:    "1.4.0-s27test",
		GitCommit:  "testcommit",
		BuildDate:  "2026-12-15T18:30:00Z",
		GoVersion:  "go1.26.0",
		OutputStorage: OutputStorageConfig{
			TempDir:              tempDir,
			TempMaxBytes:         tempMaxBytes,
			TempTTLSeconds:       60,
			ScratchDir:           scratchDir,
			MaxConcurrentExports: 2,
			NamedDestinations: map[string]string{
				"shared-exports": destDir,
			},
		},
		AccessPolicy: AccessPolicyConfig{
			Mode:         "authenticated",
			AllowedCIDRs: []string{"192.168.100.0/24"},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/export/widget-package", handleExportWidgetPackage)
	mux.HandleFunc("/api/projects", handleProjectsList)
	mux.HandleFunc("/api/projects/get", handleProjectGet)
	mux.HandleFunc("/api/projects/save", handleProjectSave)

	wfState := newWorkflowAPIState(cfg)
	registerWorkflowRoutesWithState(mux, cfg, wfState)
	storage := NewOutputStorageManager(cfg.OutputStorage, cfg.CacheDir)
	registerAgentRoutes(mux, cfg, wfState, storage)

	return mux, wfState, storage, tempDir, destDir
}

func TestStage27DiscoveryOpenAPIAndSkillParityGate(t *testing.T) {
	mux, _, _, _, _ := setupStage27TestMux(t, 10*1024*1024)

	// 1. Discovery endpoint
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/agent/v1/discovery", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("discovery expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var disc map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &disc); err != nil {
		t.Fatalf("decoding discovery JSON: %v", err)
	}
	wfInfo := disc["workflowEngine"].(map[string]any)
	if int(wfInfo["skillCount"].(float64)) != len(enginewf.ListSkills("")) {
		t.Fatalf("discovery skillCount mismatch: got %v want %d", wfInfo["skillCount"], len(enginewf.ListSkills("")))
	}
	mcpInfo := disc["mcp"].(map[string]any)
	if int(mcpInfo["toolCount"].(float64)) != len(appwf.MCPToolCatalog()) {
		t.Fatalf("discovery mcp toolCount mismatch: got %v want %d", mcpInfo["toolCount"], len(appwf.MCPToolCatalog()))
	}
	skillInfo := disc["skill"].(map[string]any)
	advertisedSHA := skillInfo["sha256"].(string)

	// 2. Skill bundle ZIP matches advertised SHA-256 exactly
	rrZip := httptest.NewRecorder()
	mux.ServeHTTP(rrZip, httptest.NewRequest(http.MethodGet, "/api/agent/v1/skill/bundle.zip", nil))
	if rrZip.Code != http.StatusOK {
		t.Fatalf("skill bundle expected 200, got %d", rrZip.Code)
	}
	sum := sha256.Sum256(rrZip.Body.Bytes())
	gotSHA := hex.EncodeToString(sum[:])
	if gotSHA != advertisedSHA || rrZip.Header().Get("X-Content-SHA256") != advertisedSHA {
		t.Fatalf("skill bundle SHA-256 mismatch: advertised=%s header=%s actual=%s", advertisedSHA, rrZip.Header().Get("X-Content-SHA256"), gotSHA)
	}

	// 3. OpenAPI spec valid and covers agent endpoints
	rrOA := httptest.NewRecorder()
	mux.ServeHTTP(rrOA, httptest.NewRequest(http.MethodGet, "/api/agent/v1/openapi.json", nil))
	if rrOA.Code != http.StatusOK {
		t.Fatalf("openapi expected 200, got %d", rrOA.Code)
	}
	var oa map[string]any
	if err := json.Unmarshal(rrOA.Body.Bytes(), &oa); err != nil {
		t.Fatalf("decoding openapi: %v", err)
	}
	paths := oa["paths"].(map[string]any)
	for _, ep := range []string{"/api/agent/v1/discovery", "/api/agent/v1/skill/bundle.zip", "/api/agent/v1/export", "/api/agent/v1/mcp"} {
		if _, ok := paths[ep]; !ok {
			t.Errorf("openapi missing advertised endpoint %s", ep)
		}
	}

	// 4. Permanent CI Gate: Every MCP tool in MCPToolCatalog() is documented in skills/svg-animator/references/api.md
	apiDocBytes, err := skills.FS.ReadFile("svg-animator/references/api.md")
	if err != nil {
		t.Fatalf("reading embedded api.md: %v", err)
	}
	apiDoc := string(apiDocBytes)
	for _, tool := range appwf.MCPToolCatalog() {
		if !strings.Contains(apiDoc, tool.Name) {
			t.Errorf("MCP tool %q exists in Go engine but is missing from skills/svg-animator/references/api.md", tool.Name)
		}
	}
}

func TestStage27Project36ServerSVGCompilationAndOutputDeliveryModes(t *testing.T) {
	// Small 4 KiB temp quota so we can verify HTTP 507 TEMP_STORAGE_FULL deterministically
	mux, wfState, storage, tempDir, destDir := setupStage27TestMux(t, 4096)

	// Save exact Project 36 ("Fleet Sanctum Test Button") schema into SQLite
	p36Schema := `{"version":"1.2.0","background":{"mode":"solid","color":"#0d1117"},"liteEffects":[{"id":"1","kind":"text-lite","variant":"rounded","x":120,"y":32,"width":212,"height":46,"cornerRadius":10,"bgColor":"#1d4ed8","bgOpacity":0.95,"borderColor":"#f5c542","color":"#f5c542","strokeWidth":2,"labelText":"Fleet Sanctum","fontSize":20,"fontWeight":"700","opacity":1,"play":true,"visible":true},{"id":"2","kind":"perimeter-tracer","variant":"rounded","x":120,"y":32,"width":218,"height":52,"cornerRadius":12,"color":"#ffd700","strokeWidth":2.5,"speed":3,"opacity":0.95,"play":true,"visible":true}],"canvas":{"width":240,"height":64}}`
	saved, err := db.SaveProject(db.ProjectRecord{
		ProjectSummary: db.ProjectSummary{
			Name:         "Fleet Sanctum Test Button",
			Description:  "Stage 27 parity test",
			CanvasWidth:  240,
			CanvasHeight: 64,
		},
		SchemaJSON: p36Schema,
	})
	if err != nil {
		t.Fatalf("SaveProject: %v", err)
	}

	// 1. Verify fixed GET /api/export/widget-package?id=N produces NON-EMPTY valid SVG
	rrWP := httptest.NewRecorder()
	mux.ServeHTTP(rrWP, httptest.NewRequest(http.MethodGet, "/api/export/widget-package?id=1", nil))
	if rrWP.Code != http.StatusOK {
		t.Fatalf("widget-package expected 200, got %d: %s", rrWP.Code, rrWP.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(rrWP.Body.Bytes()), int64(rrWP.Body.Len()))
	if err != nil {
		t.Fatalf("opening widget-package zip: %v", err)
	}
	svgFoundNonEmpty := false
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "fleet-sanctum-test-button.svg") && f.UncompressedSize64 > 200 {
			svgFoundNonEmpty = true
		}
	}
	if !svgFoundNonEmpty {
		t.Fatalf("expected non-empty compiled SVG inside GET /api/export/widget-package?id=1")
	}

	// 2. Direct Streaming Export (default delivery=stream)
	reqBody := `{"projectId":1,"format":"svg","delivery":"stream"}`
	rrStream := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/v1/export", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rrStream, req)
	if rrStream.Code != http.StatusOK {
		t.Fatalf("stream export expected 200, got %d: %s", rrStream.Code, rrStream.Body.String())
	}
	svgOut := rrStream.Body.String()
	for _, want := range []string{`viewBox="0 0 240 64"`, `Fleet Sanctum`, `#1d4ed8`, `#f5c542`, `#ffd700`, `sva-tracer-cw`, `A 12 12`} {
		if !strings.Contains(svgOut, want) {
			t.Errorf("streamed Project 36 SVG missing %q\nSVG:\n%s", want, svgOut)
		}
	}
	sum := sha256.Sum256(rrStream.Body.Bytes())
	if rrStream.Header().Get("X-Artifact-SHA256") != hex.EncodeToString(sum[:]) {
		t.Fatalf("X-Artifact-SHA256 header mismatch")
	}
	// Confirm stream mode left ZERO files in tempDir
	if entries, _ := os.ReadDir(tempDir); len(entries) != 0 {
		t.Fatalf("stream mode should not retain files in tempDir, found %d", len(entries))
	}

	// 3. Temporary Storage Export + Download + TTL Expiry + Quota 507 Enforcement
	rrTemp := httptest.NewRecorder()
	mux.ServeHTTP(rrTemp, httptest.NewRequest(http.MethodPost, "/api/agent/v1/export", strings.NewReader(`{"projectId":1,"format":"svg","delivery":"temp","ttlSeconds":2}`)))
	if rrTemp.Code != http.StatusOK {
		t.Fatalf("temp export expected 200, got %d: %s", rrTemp.Code, rrTemp.Body.String())
	}
	var tempMeta map[string]any
	_ = json.Unmarshal(rrTemp.Body.Bytes(), &tempMeta)
	dlURL := tempMeta["downloadUrl"].(string)
	if !strings.HasPrefix(dlURL, "/api/agent/v1/temp/tmp-") {
		t.Fatalf("unexpected downloadUrl: %q", dlURL)
	}

	rrDL := httptest.NewRecorder()
	mux.ServeHTTP(rrDL, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if rrDL.Code != http.StatusOK || rrDL.Header().Get("X-Artifact-SHA256") != tempMeta["sha256"].(string) {
		t.Fatalf("temp download failed: status=%d", rrDL.Code)
	}

	// Exceed 4 KiB temp quota with a 5 KiB SVG payload -> MUST return HTTP 507 with zero disk fallback
	bigSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><!--` + strings.Repeat("A", 5000) + `--></svg>`
	bigPayload, _ := json.Marshal(map[string]any{"svgMarkup": bigSVG, "format": "svg", "delivery": "temp"})
	rrFull := httptest.NewRecorder()
	mux.ServeHTTP(rrFull, httptest.NewRequest(http.MethodPost, "/api/agent/v1/export", bytes.NewReader(bigPayload)))
	if rrFull.Code != http.StatusInsufficientStorage || !strings.Contains(rrFull.Body.String(), "TEMP_STORAGE_FULL") {
		t.Fatalf("expected HTTP 507 TEMP_STORAGE_FULL, got %d: %s", rrFull.Code, rrFull.Body.String())
	}

	// Expire temp item and confirm HTTP 410 Gone
	storage.PurgeExpired(time.Now().UTC().Add(5 * time.Minute))
	rrGone := httptest.NewRecorder()
	mux.ServeHTTP(rrGone, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if rrGone.Code != http.StatusGone {
		t.Fatalf("expected HTTP 410 Gone after TTL purge, got %d", rrGone.Code)
	}

	// 4. Named Destination + Invalid Destination + Path Traversal Rejection (requires workflow:artifact Bearer token)
	artToken, _, err := wfState.tokens.CreateToken("s27-dest", []enginewf.PermissionScope{enginewf.ScopeArtifact})
	if err != nil {
		t.Fatalf("create artifact token: %v", err)
	}
	rrDestUnauth := httptest.NewRecorder()
	mux.ServeHTTP(rrDestUnauth, httptest.NewRequest(http.MethodPost, "/api/agent/v1/export", strings.NewReader(`{"projectId":1,"format":"svg","delivery":"destination","destination":"shared-exports","relativePath":"buttons/fleet.svg"}`)))
	if rrDestUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated destination export, got %d: %s", rrDestUnauth.Code, rrDestUnauth.Body.String())
	}

	destReq := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/agent/v1/export", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+artToken)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		return rr
	}
	rrDest := destReq(`{"projectId":1,"format":"svg","delivery":"destination","destination":"shared-exports","relativePath":"buttons/fleet.svg"}`)
	if rrDest.Code != http.StatusOK {
		t.Fatalf("named destination export expected 200, got %d: %s", rrDest.Code, rrDest.Body.String())
	}
	if _, err := os.Stat(filepath.Join(destDir, "buttons", "fleet.svg")); err != nil {
		t.Fatalf("expected written destination file: %v", err)
	}
	// Temp purge must NEVER delete named destination files
	storage.PurgeExpired(time.Now().UTC().Add(24 * time.Hour))
	if _, err := os.Stat(filepath.Join(destDir, "buttons", "fleet.svg")); err != nil {
		t.Fatalf("temp purge unexpectedly removed named destination file: %v", err)
	}

	rrBadDest := destReq(`{"projectId":1,"format":"svg","delivery":"destination","destination":"nonexistent","relativePath":"a.svg"}`)
	if rrBadDest.Code != http.StatusBadRequest || !strings.Contains(rrBadDest.Body.String(), "INVALID_DESTINATION") {
		t.Fatalf("expected 400 INVALID_DESTINATION, got %d: %s", rrBadDest.Code, rrBadDest.Body.String())
	}

	rrTrav := destReq(`{"projectId":1,"format":"svg","delivery":"destination","destination":"shared-exports","relativePath":"../../escape.svg"}`)
	if rrTrav.Code != http.StatusBadRequest || !strings.Contains(rrTrav.Body.String(), "UNSAFE_PATH") {
		t.Fatalf("expected 400 UNSAFE_PATH on traversal, got %d: %s", rrTrav.Code, rrTrav.Body.String())
	}

	rrBadExt := destReq(`{"projectId":1,"format":"svg","delivery":"destination","destination":"shared-exports","relativePath":"buttons/evil.html"}`)
	if rrBadExt.Code != http.StatusBadRequest || !strings.Contains(rrBadExt.Body.String(), "INVALID_DESTINATION_EXTENSION") {
		t.Fatalf("SEC-003 REGRESSION: expected 400 INVALID_DESTINATION_EXTENSION for .html on svg export, got %d: %s", rrBadExt.Code, rrBadExt.Body.String())
	}

	// Verify SQLite project 1 remains intact
	gotProj, err := db.GetProject(saved.ID)
	if err != nil || gotProj.Name != "Fleet Sanctum Test Button" {
		t.Fatalf("SQLite project damaged: %v", err)
	}
}

func TestStage27AuthenticatedMCPOverHTTP(t *testing.T) {
	mux, wfState, _, _, _ := setupStage27TestMux(t, 1024*1024)

	// 1. Unauthenticated MCP call rejected with 401
	rr401 := httptest.NewRecorder()
	mux.ServeHTTP(rr401, httptest.NewRequest(http.MethodPost, "/api/agent/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)))
	if rr401.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated MCP call, got %d", rr401.Code)
	}

	// 2. Discover-only token allowed on tools/list, blocked (403) on workflow_execute_project
	discTok, _, err := wfState.tokens.CreateToken("disc-only", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	reqList := httptest.NewRequest(http.MethodPost, "/api/agent/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	reqList.Header.Set("Authorization", "Bearer "+discTok)
	rrList := httptest.NewRecorder()
	mux.ServeHTTP(rrList, reqList)
	if rrList.Code != http.StatusOK || !strings.Contains(rrList.Body.String(), "workflow_execute_project") {
		t.Fatalf("expected 200 tools/list, got %d: %s", rrList.Code, rrList.Body.String())
	}

	reqExecDenied := httptest.NewRequest(http.MethodPost, "/api/agent/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"workflow_execute_project","arguments":{"projectId":"demo"}}}`))
	reqExecDenied.Header.Set("Authorization", "Bearer "+discTok)
	rrDenied := httptest.NewRecorder()
	mux.ServeHTTP(rrDenied, reqExecDenied)
	if rrDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 INSUFFICIENT_SCOPE for discover-only token on execute, got %d: %s", rrDenied.Code, rrDenied.Body.String())
	}

	// 3. Full-scope token executes workflow_discover_capabilities cleanly over HTTP MCP
	fullTok, _, err := wfState.tokens.CreateToken("full-agent", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatalf("CreateToken full: %v", err)
	}
	reqCap := httptest.NewRequest(http.MethodPost, "/api/agent/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"workflow_discover_capabilities","arguments":{}}}`))
	reqCap.Header.Set("Authorization", "Bearer "+fullTok)
	rrCap := httptest.NewRecorder()
	mux.ServeHTTP(rrCap, reqCap)
	wantSkillsStr := fmt.Sprintf(`"skillCount":%d`, len(enginewf.ListSkills("")))
	if rrCap.Code != http.StatusOK || !strings.Contains(rrCap.Body.String(), wantSkillsStr) {
		t.Fatalf("expected 200 MCP workflow_discover_capabilities with %s, got %d: %s", wantSkillsStr, rrCap.Code, rrCap.Body.String())
	}
}
