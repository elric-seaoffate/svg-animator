package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/db"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage33AppletsDiscoveryOpenAPIRESTAndSQLiteReload(t *testing.T) {
	h, st, _, _ := setupStage32TestEnv(t, AccessPolicyConfig{
		Mode:            "cidr_allowlist",
		AllowedCIDRs:    []string{"192.168.100.0/24"},
		TrustedProxies:  []string{"192.168.100.9/32"},
		ExternalOrigins: []string{"https://echo4svg.seaoffate.net"},
	}, 200)

	execTok, _, err := st.tokens.CreateToken("s33-exec", []enginewf.PermissionScope{enginewf.ScopeExecute, enginewf.ScopeValidate, enginewf.ScopeDiscover})
	if err != nil {
		t.Fatalf("CreateToken exec: %v", err)
	}
	discTok, _, err := st.tokens.CreateToken("s33-disc", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	if err != nil {
		t.Fatalf("CreateToken disc: %v", err)
	}

	proxiedReq := func(method, path string, body any, token string) *httptest.ResponseRecorder {
		var rBody *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rBody = bytes.NewReader(b)
		} else {
			rBody = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rBody)
		req.RemoteAddr = "192.168.100.9:54321"
		req.Host = "echo4svg.seaoffate.net"
		req.Header.Set("X-Forwarded-Host", "echo4svg.seaoffate.net")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-For", "203.0.113.42")
		req.Header.Set("Origin", "https://echo4svg.seaoffate.net")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. Public discovery advertises applets.supported == true & OpenAPI documents applet routes
	rrDisc := proxiedReq(http.MethodGet, "/api/agent/v1/discovery", nil, "")
	if rrDisc.Code != http.StatusOK {
		t.Fatalf("discovery failed: %d %s", rrDisc.Code, rrDisc.Body.String())
	}
	var disc map[string]any
	_ = json.Unmarshal(rrDisc.Body.Bytes(), &disc)
	appInfo, ok := disc["applets"].(map[string]any)
	if !ok || appInfo["supported"] != true || int(appInfo["count"].(float64)) < 1 {
		t.Fatalf("unexpected discovery applets section: %+v", disc["applets"])
	}

	rrOA := proxiedReq(http.MethodGet, "/api/agent/v1/openapi.json", nil, "")
	if rrOA.Code != http.StatusOK {
		t.Fatalf("openapi failed: %d", rrOA.Code)
	}
	var oa map[string]any
	_ = json.Unmarshal(rrOA.Body.Bytes(), &oa)
	paths := oa["paths"].(map[string]any)
	for _, ep := range []string{
		"/api/agent/v1/applets",
		"/api/agent/v1/applets/{id}",
		"/api/agent/v1/applets/{id}/validate",
		"/api/agent/v1/applets/{id}/invoke",
	} {
		if _, ok := paths[ep]; !ok {
			t.Fatalf("OpenAPI missing endpoint %s", ep)
		}
	}

	// 2. Public read-only applet listing and manifest retrieval
	if rr := proxiedReq(http.MethodGet, "/api/agent/v1/applets", nil, ""); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "cpu-server-status") {
		t.Fatalf("GET /api/agent/v1/applets unexpected: %d %s", rr.Code, rr.Body.String())
	}
	if rr := proxiedReq(http.MethodGet, "/api/agent/v1/applets/cpu-server-status", nil, ""); rr.Code != http.StatusOK {
		t.Fatalf("GET /api/agent/v1/applets/cpu-server-status unexpected: %d %s", rr.Code, rr.Body.String())
	}
	if rr := proxiedReq(http.MethodGet, "/api/agent/v1/applets/does-not-exist", nil, ""); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown applet, got %d", rr.Code)
	}

	// 3. Access-policy & Bearer scope enforcement on /invoke and /validate
	if rr := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/invoke", map[string]any{"mode": "create"}, ""); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthenticated proxied invoke, got %d: %s", rr.Code, rr.Body.String())
	}
	if rr := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/invoke", map[string]any{"mode": "create"}, discTok); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for discover-only Bearer invoke, got %d: %s", rr.Code, rr.Body.String())
	}
	if rr := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/validate", map[string]any{"params": map[string]any{"cpuPercent": 120}}, execTok); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on out-of-range validate, got %d: %s", rr.Code, rr.Body.String())
	}

	// 4. Invoke create -> save to SQLite -> reload -> invoke update cleanly
	rrCreate := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/invoke", map[string]any{
		"instanceName": "api-node-1",
		"mode":         "create",
		"dtSafe":       true,
		"params": map[string]any{
			"cpuPercent": 38,
			"serverName": "API-HOST",
			"theme":      "slate-cyan",
		},
	}, execTok)
	if rrCreate.Code != http.StatusOK {
		t.Fatalf("POST invoke create failed: %d %s", rrCreate.Code, rrCreate.Body.String())
	}
	var createPayload struct {
		Result   applets.InvokeResult `json:"result"`
		Snapshot json.RawMessage      `json:"snapshot"`
	}
	if err := json.Unmarshal(rrCreate.Body.Bytes(), &createPayload); err != nil {
		t.Fatalf("decoding create payload: %v", err)
	}
	if createPayload.Result.Operation != "created" || !strings.Contains(createPayload.Result.SVG, "API-HOST") {
		t.Fatalf("unexpected REST create output: %+v", createPayload.Result)
	}

	saved, err := db.SaveProject(db.ProjectRecord{
		ProjectSummary: db.ProjectSummary{
			Name:         "Stage 33 Applet SQLite Project",
			CanvasWidth:  280,
			CanvasHeight: 280,
		},
		SchemaJSON: string(createPayload.Snapshot),
	})
	if err != nil {
		t.Fatalf("db.SaveProject: %v", err)
	}
	reloaded, err := db.GetProject(saved.ID)
	if err != nil {
		t.Fatalf("db.GetProject: %v", err)
	}

	rrUpd := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/invoke", map[string]any{
		"instanceName": "api-node-1",
		"mode":         "update",
		"dtSafe":       true,
		"schemaJson":   json.RawMessage(reloaded.SchemaJSON),
		"params": map[string]any{
			"cpuPercent": 93,
			"serverName": "API-HOST",
		},
	}, execTok)
	if rrUpd.Code != http.StatusOK {
		t.Fatalf("POST invoke update failed: %d %s", rrUpd.Code, rrUpd.Body.String())
	}
	var updPayload struct {
		Result applets.InvokeResult `json:"result"`
	}
	_ = json.Unmarshal(rrUpd.Body.Bytes(), &updPayload)
	if updPayload.Result.Operation != "updated" || updPayload.Result.GroupID != createPayload.Result.GroupID || updPayload.Result.Outputs["statusLabel"] != "CRITICAL" {
		t.Fatalf("expected updated CRITICAL result with same groupId, got %+v", updPayload.Result)
	}

	// 5. Studio session cookie + CSRF authorization works while missing CSRF fails
	if _, err := st.studioAuth.users.CreateUser("s33editor", "VeryStrongPass!99", "editor"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	rrLogin := proxiedReq(http.MethodPost, "/api/auth/login", map[string]any{
		"username": "s33editor",
		"password": "VeryStrongPass!99",
	}, "")
	if rrLogin.Code != http.StatusOK {
		t.Fatalf("studio login failed: %d %s", rrLogin.Code, rrLogin.Body.String())
	}
	var loginResp struct {
		CSRFToken string `json:"csrfToken"`
	}
	_ = json.Unmarshal(rrLogin.Body.Bytes(), &loginResp)
	cookies := rrLogin.Result().Cookies()

	bInvoke, _ := json.Marshal(map[string]any{
		"instanceName": "csrf-srv",
		"mode":         "create",
		"params":       map[string]any{"cpuPercent": 51, "serverName": "CSRF-BOX"},
	})
	reqNoCSRF := httptest.NewRequest(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/invoke", bytes.NewReader(bInvoke))
	reqNoCSRF.RemoteAddr = "192.168.100.9:54321"
	reqNoCSRF.Host = "echo4svg.seaoffate.net"
	reqNoCSRF.Header.Set("Origin", "https://echo4svg.seaoffate.net")
	for _, c := range cookies {
		reqNoCSRF.AddCookie(c)
	}
	rrNoCSRF := httptest.NewRecorder()
	h.ServeHTTP(rrNoCSRF, reqNoCSRF)
	if rrNoCSRF.Code != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF token for Studio session invoke, got %d", rrNoCSRF.Code)
	}

	reqCSRF := httptest.NewRequest(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/invoke", bytes.NewReader(bInvoke))
	reqCSRF.RemoteAddr = "192.168.100.9:54321"
	reqCSRF.Host = "echo4svg.seaoffate.net"
	reqCSRF.Header.Set("Origin", "https://echo4svg.seaoffate.net")
	reqCSRF.Header.Set("X-CSRF-Token", loginResp.CSRFToken)
	for _, c := range cookies {
		reqCSRF.AddCookie(c)
	}
	rrCSRF := httptest.NewRecorder()
	h.ServeHTTP(rrCSRF, reqCSRF)
	if rrCSRF.Code != http.StatusOK {
		t.Fatalf("expected 200 for Studio session invoke with valid CSRF, got %d: %s", rrCSRF.Code, rrCSRF.Body.String())
	}

	// 6. Stage 34: /api/agent/v1/applets lists all 3 built-in applets & /preview validates scope without mutating DB
	rrAll := proxiedReq(http.MethodGet, "/api/agent/v1/applets", nil, "")
	if rrAll.Code != http.StatusOK || !strings.Contains(rrAll.Body.String(), "network-link-status") || !strings.Contains(rrAll.Body.String(), "server-rack-status") {
		t.Fatalf("expected network-link-status and server-rack-status in /api/agent/v1/applets, got %d %s", rrAll.Code, rrAll.Body.String())
	}
	// Discovery token cannot preview without validate scope? Actually ScopeDiscover fails ScopeValidate!
	rrPrevDenied := proxiedReq(http.MethodPost, "/api/agent/v1/applets/network-link-status/preview", map[string]any{
		"params": map[string]any{"linkName": "CORE-01"},
	}, discTok)
	if rrPrevDenied.Code != http.StatusForbidden {
		t.Fatalf("expected ScopeDiscover token to fail /preview (requires validate scope), got %d", rrPrevDenied.Code)
	}
	// Missing CSRF on Studio session fails /preview
	reqPrevNoCSRF := httptest.NewRequest(http.MethodPost, "/api/agent/v1/applets/network-link-status/preview", bytes.NewReader([]byte(`{"params":{"linkName":"CORE-01"}}`)))
	reqPrevNoCSRF.RemoteAddr = "192.168.100.9:54321"
	reqPrevNoCSRF.Host = "echo4svg.seaoffate.net"
	reqPrevNoCSRF.Header.Set("Origin", "https://echo4svg.seaoffate.net")
	for _, c := range cookies {
		reqPrevNoCSRF.AddCookie(c)
	}
	rrPrevNoCSRF := httptest.NewRecorder()
	h.ServeHTTP(rrPrevNoCSRF, reqPrevNoCSRF)
	if rrPrevNoCSRF.Code != http.StatusForbidden {
		t.Fatalf("expected missing CSRF to block /preview with 403, got %d", rrPrevNoCSRF.Code)
	}
	// Authorized execute/validate Bearer token succeeds on /preview and returns valid SVG
	rrPrevOK := proxiedReq(http.MethodPost, "/api/agent/v1/applets/server-rack-status/preview", map[string]any{
		"instanceName": "prev-rack",
		"params":       map[string]any{"rackId": "RACK-Z9", "slotCount": 3, "slotStates": "ok,warn,crit"},
	}, execTok)
	if rrPrevOK.Code != http.StatusOK || !strings.Contains(rrPrevOK.Body.String(), "RACK-Z9") || !strings.Contains(rrPrevOK.Body.String(), "CRITICAL") {
		t.Fatalf("expected 200 OK preview for server-rack-status, got %d %s", rrPrevOK.Code, rrPrevOK.Body.String())
	}

	// Trailing-slash route normalization prevents scope downgrade on /invoke/ and /preview/
	modTok, _, err := st.tokens.CreateToken("s34-mod-only", []enginewf.PermissionScope{enginewf.ScopeModify})
	if err != nil {
		t.Fatalf("CreateToken mod: %v", err)
	}
	if rr := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/invoke/", map[string]any{
		"instanceName": "slash-bypass",
		"mode":         "create",
	}, modTok); rr.Code != http.StatusForbidden {
		t.Fatalf("expected ScopeModify token to be denied 403 on trailing-slash /invoke/, got %d", rr.Code)
	}
	if rr := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/preview/", map[string]any{
		"params": map[string]any{"cpuPercent": 50},
	}, modTok); rr.Code != http.StatusForbidden {
		t.Fatalf("expected ScopeModify token to be denied 403 on trailing-slash /preview/, got %d", rr.Code)
	}
	if rr := proxiedReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/preview/", map[string]any{
		"params": map[string]any{"cpuPercent": 50},
	}, execTok); rr.Code != http.StatusOK {
		t.Fatalf("expected execute token (with ScopeValidate) to succeed on trailing-slash /preview/, got %d %s", rr.Code, rr.Body.String())
	}
}
