package web

import (
	"bytes"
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
)

func TestStage30_AccessPolicyLANAndProxyCompatibilityMatrix(t *testing.T) {
	dataDir := t.TempDir()
	destDir := filepath.Join(dataDir, "approved-out")
	tempDir := filepath.Join(dataDir, "temp-out")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatalf("mkdir destDir: %v", err)
	}
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatalf("mkdir tempDir: %v", err)
	}
	if err := db.InitDB(filepath.Join(dataDir, "studio_library.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	defer db.CloseDB()

	seedProj, err := db.SaveProject(db.ProjectRecord{
		ProjectSummary: db.ProjectSummary{
			Name:         "S30 Seed",
			Description:  "seed",
			CanvasWidth:  400,
			CanvasHeight: 200,
		},
		SchemaJSON: `{"version":"1.2.0","controls":{},"nodes":[],"flows":[],"glows":[],"ripples":[],"images":[],"groups":[],"liteEffects":[],"layers":[]}`,
	})
	if err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	seedID := seedProj.ID

	makeHandler := func(policy AccessPolicyConfig) (http.Handler, *workflowAPIState) {
		t.Helper()
		h, st, err := NewAccessPolicyHandlerForTest(ServerConfig{
			DataDir:    dataDir,
			ConfigPath: filepath.Join(dataDir, "config.json"),
			Mode:       "server",
			Version:    "1.4.0-s30",
			AccessPolicy: policy,
			OutputStorage: OutputStorageConfig{
				TempDir:           tempDir,
				TempMaxBytes:      8 * 1024 * 1024,
				TempTTLSeconds:    60,
				NamedDestinations: map[string]string{"out": destDir},
			},
		}, 200, time.Minute)
		if err != nil {
			t.Fatalf("NewAccessPolicyHandlerForTest(%+v): %v", policy, err)
		}
		return h, st
	}

	// 1. Default unset mode ("") MUST normalize to "authenticated" and block unauthenticated LAN API calls (INT-001)
	hDefault, stDef := makeHandler(AccessPolicyConfig{})
	reqLANDefault := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	reqLANDefault.RemoteAddr = "192.168.100.50:44444"
	rr := httptest.NewRecorder()
	hDefault.ServeHTTP(rr, reqLANDefault)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("INT-001: unset mode expected 401 on LAN /api/projects, got %d", rr.Code)
	}
	// Public discovery, notices, storage status, workflow schemas & per-skill schema remain accessible in authenticated mode (INT-006 + NBD-1)
	for _, pubPath := range []string{
		"/api/agent/v1/discovery",
		"/api/system/notices",
		"/api/agent/v1/storage/status",
		"/api/workflow/v1/schemas",
		"/api/workflow/v1/skills",
		"/api/workflow/v1/skills/slideshow.build",
	} {
		pr := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088"+pubPath, nil)
		pr.RemoteAddr = "192.168.100.50:44445"
		prr := httptest.NewRecorder()
		hDefault.ServeHTTP(prr, pr)
		if prr.Code != http.StatusOK {
			t.Fatalf("INT-006: expected 200 on public route %s under authenticated mode, got %d: %s", pubPath, prr.Code, prr.Body.String())
		}
	}
	// INT-006: discovery capabilityMatrix in authenticated mode MUST NOT list stateless-workflow-validation or sqlite-project-read-and-export as public
	discReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/agent/v1/discovery", nil)
	discReq.RemoteAddr = "192.168.100.50:44445"
	discRR := httptest.NewRecorder()
	hDefault.ServeHTTP(discRR, discReq)
	var discBody struct {
		CapabilityMatrix struct {
			Public []string `json:"remotelyUsablePublic"`
			Auth   []string `json:"remotelyUsableAuthenticated"`
		} `json:"capabilityMatrix"`
	}
	if err := json.Unmarshal(discRR.Body.Bytes(), &discBody); err != nil {
		t.Fatalf("unmarshal discovery: %v", err)
	}
	for _, capName := range discBody.CapabilityMatrix.Public {
		if capName == "stateless-workflow-validation" || capName == "sqlite-project-read-and-export" {
			t.Fatalf("INT-006: discovery falsely advertised %q as remotelyUsablePublic in authenticated mode", capName)
		}
	}

	// 2. INT-002: ScopeArtifact-only token MUST NOT be able to save or delete projects via /api/export/projects/*
	artTok, _, err := stDef.tokens.CreateToken("artifact-only", []enginewf.PermissionScope{enginewf.ScopeArtifact})
	if err != nil {
		t.Fatalf("CreateToken artifact: %v", err)
	}
	delAlias := httptest.NewRequest(http.MethodPost, fmt.Sprintf("http://192.168.100.40:8088/api/export/projects/delete?id=%d", seedID), nil)
	delAlias.RemoteAddr = "192.168.100.77:51000"
	delAlias.Header.Set("Authorization", "Bearer "+artTok)
	rrDel := httptest.NewRecorder()
	hDefault.ServeHTTP(rrDel, delAlias)
	if rrDel.Code != http.StatusForbidden {
		t.Fatalf("INT-002 REGRESSION: ScopeArtifact token on POST /api/export/projects/delete got %d (want 403): %s", rrDel.Code, rrDel.Body.String())
	}
	saveAlias := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/export/projects/save", strings.NewReader(`{"name":"hacked","schemaJson":"{}"}`))
	saveAlias.RemoteAddr = "192.168.100.77:51001"
	saveAlias.Header.Set("Authorization", "Bearer "+artTok)
	rrSave := httptest.NewRecorder()
	hDefault.ServeHTTP(rrSave, saveAlias)
	if rrSave.Code != http.StatusForbidden {
		t.Fatalf("INT-002 REGRESSION: ScopeArtifact token on POST /api/export/projects/save got %d (want 403): %s", rrSave.Code, rrSave.Body.String())
	}
	cancelReq := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/export/cancel?jobId=none", nil)
	cancelReq.RemoteAddr = "192.168.100.77:51002"
	cancelReq.Header.Set("Authorization", "Bearer "+artTok)
	rrCancel := httptest.NewRecorder()
	hDefault.ServeHTTP(rrCancel, cancelReq)
	if rrCancel.Code != http.StatusForbidden {
		t.Fatalf("INT-002 REGRESSION: ScopeArtifact token on POST /api/export/cancel got %d (want 403)", rrCancel.Code)
	}

	// 3. cidr_allowlist: LAN browser editing works, privileged admin/tokens blocked, proxy spoofing blocked, authenticated outside-CIDR works!
	hCIDR, stCIDR := makeHandler(AccessPolicyConfig{
		Mode:         "cidr_allowlist",
		AllowedCIDRs: []string{"192.168.100.0/24"},
	})
	fullTok, _, err := stCIDR.tokens.CreateToken("remote-full", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatalf("CreateToken full: %v", err)
	}

	// 3a. Direct LAN browser GET/POST Studio routes succeed (same-origin)
	lanSave := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/projects/save", strings.NewReader(`{"name":"LAN Edit","width":400,"height":200,"schemaJson":"{\"version\":\"1.2.0\",\"nodes\":[]}"}`))
	lanSave.RemoteAddr = "192.168.100.55:40100"
	lanSave.Header.Set("Origin", "http://192.168.100.40:8088")
	rrLanSave := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrLanSave, lanSave)
	if rrLanSave.Code != http.StatusOK {
		t.Fatalf("cidr_allowlist LAN project save expected 200, got %d: %s", rrLanSave.Code, rrLanSave.Body.String())
	}

	// 3b. Direct LAN browser GET /api/ai/config succeeds, but POST /api/ai/config requires Bearer workflow:modify unless allow_lan_ai_config=true
	lanAIGet := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/ai/config", nil)
	lanAIGet.RemoteAddr = "192.168.100.55:40101"
	rrAIGet := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrAIGet, lanAIGet)
	if rrAIGet.Code != http.StatusOK {
		t.Fatalf("cidr_allowlist LAN GET /api/ai/config expected 200, got %d", rrAIGet.Code)
	}
	lanAIPost := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/ai/config", strings.NewReader(`{"enabled":false}`))
	lanAIPost.RemoteAddr = "192.168.100.55:40102"
	lanAIPost.Header.Set("Origin", "http://192.168.100.40:8088")
	rrAIPost := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrAIPost, lanAIPost)
	if rrAIPost.Code != http.StatusUnauthorized {
		t.Fatalf("cidr_allowlist LAN POST /api/ai/config without Bearer expected 401, got %d: %s", rrAIPost.Code, rrAIPost.Body.String())
	}
	// With Bearer workflow:modify, POST /api/ai/config succeeds
	lanAIPostAuth := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/ai/config", strings.NewReader(`{"enabled":false}`))
	lanAIPostAuth.RemoteAddr = "192.168.100.55:40103"
	lanAIPostAuth.Header.Set("Origin", "http://192.168.100.40:8088")
	lanAIPostAuth.Header.Set("Authorization", "Bearer "+fullTok)
	rrAIPostAuth := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrAIPostAuth, lanAIPostAuth)
	if rrAIPostAuth.Code != http.StatusOK {
		t.Fatalf("cidr_allowlist LAN POST /api/ai/config with Bearer expected 200, got %d: %s", rrAIPostAuth.Code, rrAIPostAuth.Body.String())
	}

	// 3c. Token management remains strictly loopback-only (403 from LAN)
	lanTokList := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/workflow/v1/tokens", nil)
	lanTokList.RemoteAddr = "192.168.100.55:40104"
	rrTokList := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrTokList, lanTokList)
	if rrTokList.Code != http.StatusForbidden {
		t.Fatalf("cidr_allowlist LAN GET /api/workflow/v1/tokens expected 403, got %d", rrTokList.Code)
	}

	// 3d. INT-009: Reverse proxy sitting INSIDE allowed CIDR forwarding X-Forwarded-For / X-Real-IP / Forwarded MUST NOT inherit CIDR trust!
	for _, hdr := range [][2]string{
		{"X-Forwarded-For", "203.0.113.99"},
		{"X-Real-IP", "203.0.113.99"},
		{"Forwarded", "for=203.0.113.99"},
	} {
		prox := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
		prox.RemoteAddr = "192.168.100.10:52000" // proxy IP is INSIDE allowed_cidrs!
		prox.Header.Set(hdr[0], hdr[1])
		rrProx := httptest.NewRecorder()
		hCIDR.ServeHTTP(rrProx, prox)
		if rrProx.Code != http.StatusForbidden {
			t.Fatalf("INT-009 PROXY BYPASS: cidr_allowlist allowed proxied request with %s from inside-CIDR proxy (%d)", hdr[0], rrProx.Code)
		}
	}

	// 3e. Authenticated Bearer client OUTSIDE allowed_cidrs (or via proxy) IS permitted with valid scope
	extAuth := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	extAuth.RemoteAddr = "10.99.99.9:53000"
	extAuth.Header.Set("Authorization", "Bearer "+fullTok)
	rrExtAuth := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrExtAuth, extAuth)
	if rrExtAuth.Code != http.StatusOK {
		t.Fatalf("cidr_allowlist authenticated Bearer outside CIDR expected 200, got %d: %s", rrExtAuth.Code, rrExtAuth.Body.String())
	}

	// 3f. Named destination under cidr_allowlist STILL requires Bearer workflow:artifact
	lanDest := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/agent/v1/export", strings.NewReader(
		fmt.Sprintf(`{"projectId":%d,"format":"svg","delivery":"destination","destination":"out","relativePath":"lan.svg"}`, seedID),
	))
	lanDest.RemoteAddr = "192.168.100.55:40105"
	lanDest.Header.Set("Origin", "http://192.168.100.40:8088")
	rrLanDest := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrLanDest, lanDest)
	if rrLanDest.Code != http.StatusUnauthorized {
		t.Fatalf("cidr_allowlist unauthenticated delivery=destination expected 401, got %d", rrLanDest.Code)
	}

	// 4. Isolated public_unauthenticated mode: LAN editing works, tokens still 403, MCP still 401
	hPub, _ := makeHandler(AccessPolicyConfig{Mode: "public_unauthenticated"})
	pubProj := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	pubProj.RemoteAddr = "198.51.100.12:55000"
	rrPub := httptest.NewRecorder()
	hPub.ServeHTTP(rrPub, pubProj)
	if rrPub.Code != http.StatusOK {
		t.Fatalf("public_unauthenticated /api/projects expected 200, got %d", rrPub.Code)
	}
	pubTok := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/workflow/v1/tokens", nil)
	pubTok.RemoteAddr = "198.51.100.12:55001"
	rrPubTok := httptest.NewRecorder()
	hPub.ServeHTTP(rrPubTok, pubTok)
	if rrPubTok.Code != http.StatusForbidden {
		t.Fatalf("public_unauthenticated /api/workflow/v1/tokens expected 403, got %d", rrPubTok.Code)
	}
	pubMCP := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/agent/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	pubMCP.RemoteAddr = "198.51.100.12:55002"
	rrPubMCP := httptest.NewRecorder()
	hPub.ServeHTTP(rrPubMCP, pubMCP)
	if rrPubMCP.Code != http.StatusUnauthorized {
		t.Fatalf("public_unauthenticated /api/agent/v1/mcp without Bearer expected 401, got %d", rrPubMCP.Code)
	}
}

func TestStage30_IntegrationSecurityFixes_INT003_INT004_INT007(t *testing.T) {
	dataDir := t.TempDir()
	if err := db.InitDB(filepath.Join(dataDir, "studio_library.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	defer db.CloseDB()

	h, st, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:      dataDir,
		ConfigPath:   filepath.Join(dataDir, "config.json"),
		Mode:         "server",
		Version:      "1.4.0-s30",
		AccessPolicy: AccessPolicyConfig{Mode: "authenticated"},
	}, 20, time.Minute)
	if err != nil {
		t.Fatalf("NewAccessPolicyHandlerForTest: %v", err)
	}

	// Create a real workflow workspace with workflow.db and an adversarial assets/evil.svg
	wsDir := filepath.Join(dataDir, "workflows", "s30-sec")
	ws, err := appwf.InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()
	if err := os.MkdirAll(filepath.Join(wsDir, "assets"), 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	evilSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><script>alert(1)</script><rect width="50" height="50" fill="#22d3ee"/></svg>`
	if err := os.WriteFile(filepath.Join(wsDir, "assets", "evil.svg"), []byte(evilSVG), 0o644); err != nil {
		t.Fatalf("write evil.svg: %v", err)
	}

	tok, _, err := st.tokens.CreateToken("s30-agent", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}

	// INT-003a: POST /api/agent/v1/export MUST refuse workflow.db
	for _, dbFile := range []string{"workflow.db", "workflow.db-wal", "workflow.db-shm"} {
		body := fmt.Sprintf(`{"workflowProjectId":"s30-sec","artifactPath":%q,"format":"raw"}`, dbFile)
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/agent/v1/export", strings.NewReader(body))
		req.RemoteAddr = "192.168.100.77:60001"
		req.Header.Set("Authorization", "Bearer "+tok)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("INT-003 REGRESSION: /api/agent/v1/export allowed %s (got %d, want 403): %s", dbFile, rr.Code, rr.Body.String())
		}
	}

	// INT-003b: MCP tool workflow_read_artifact MUST refuse workflow.db
	mcpBody := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"workflow_read_artifact","arguments":{"projectId":"s30-sec","path":"workflow.db"}}}`
	mcpReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/agent/v1/mcp", strings.NewReader(mcpBody))
	mcpReq.RemoteAddr = "192.168.100.77:60002"
	mcpReq.Header.Set("Authorization", "Bearer "+tok)
	rrMCP := httptest.NewRecorder()
	h.ServeHTTP(rrMCP, mcpReq)
	if !strings.Contains(rrMCP.Body.String(), `"isError":true`) {
		t.Fatalf("INT-003 REGRESSION: MCP workflow_read_artifact did not block workflow.db: %s", rrMCP.Body.String())
	}

	// INT-004: Workflow SVG export MUST sanitize <script> and set nosniff + sandbox headers
	svgReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/agent/v1/export", strings.NewReader(`{"workflowProjectId":"s30-sec","artifactPath":"assets/evil.svg","format":"svg"}`))
	svgReq.RemoteAddr = "192.168.100.77:60003"
	svgReq.Header.Set("Authorization", "Bearer "+tok)
	rrSVG := httptest.NewRecorder()
	h.ServeHTTP(rrSVG, svgReq)
	if rrSVG.Code != http.StatusOK {
		t.Fatalf("INT-004 workflow svg export failed (%d): %s", rrSVG.Code, rrSVG.Body.String())
	}
	if bytes.Contains(bytes.ToLower(rrSVG.Body.Bytes()), []byte("<script")) {
		t.Fatalf("INT-004 REGRESSION: workflow SVG export leaked <script>: %s", rrSVG.Body.String())
	}
	if rrSVG.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("INT-004 REGRESSION: missing X-Content-Type-Options: nosniff")
	}
	if rrSVG.Header().Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("INT-004 REGRESSION: missing Content-Security-Policy: sandbox on SVG response")
	}

	// INT-007: Repeated malformed JSON to /api/agent/v1/mcp MUST hit 429 Too Many Requests
	hit429 := false
	for i := 0; i < 25; i++ {
		badReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/agent/v1/mcp", strings.NewReader(`{malformed`))
		badReq.RemoteAddr = "203.0.113.55:41000"
		rrBad := httptest.NewRecorder()
		h.ServeHTTP(rrBad, badReq)
		if rrBad.Code == http.StatusTooManyRequests {
			hit429 = true
			break
		}
	}
	if !hit429 {
		t.Fatalf("INT-007 REGRESSION: repeated malformed JSON to /api/agent/v1/mcp bypassed rate limiter")
	}

	// RB-1: External CLI token minting (separate TokenManager writing workflow_tokens.json) MUST be recognized immediately by live server without restart!
	cliTM, err := appwf.NewTokenManager(filepath.Join(dataDir, "workflow_tokens.json"))
	if err != nil {
		t.Fatalf("NewTokenManager(CLI): %v", err)
	}
	cliTok, _, err := cliTM.CreateToken("live-cli-minted", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	if err != nil {
		t.Fatalf("CLI CreateToken: %v", err)
	}
	liveReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	liveReq.RemoteAddr = "192.168.100.77:60050"
	liveReq.Header.Set("Authorization", "Bearer "+cliTok)
	rrLive := httptest.NewRecorder()
	h.ServeHTTP(rrLive, liveReq)
	if rrLive.Code != http.StatusOK {
		t.Fatalf("RB-1 REGRESSION: live server did not hot-reload externally CLI-minted token (got %d, want 200): %s", rrLive.Code, rrLive.Body.String())
	}
}
