package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appai "gitea.seaoffate.net/blackgrape/svg-animator/internal/ai"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/db"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/generator"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage29Security_SEC001_AIConfigKeyClearAndSSRF(t *testing.T) {
	// 1. ValidateEndpointURL rejects cloud metadata & link-local IPs while allowing LAN/loopback Ollama
	for _, bad := range []string{
		"http://169.254.169.254/latest/meta-data",
		"http://[fe80::1]/v1",
		"http://0.0.0.0:11434/v1",
	} {
		if err := appai.ValidateEndpointURL(bad); err == nil {
			t.Errorf("expected ValidateEndpointURL to reject %q", bad)
		}
	}
	for _, okURL := range []string{
		"http://127.0.0.1:11434/v1",
		"http://192.168.100.50:11434/v1",
		"https://api.openai.com/v1",
	} {
		if err := appai.ValidateEndpointURL(okURL); err != nil {
			t.Errorf("expected ValidateEndpointURL to permit %q, got %v", okURL, err)
		}
	}

	// 2. Redirects are blocked on NewSafeHTTPClient
	redirectTargetHit := false
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL, http.StatusFound)
	}))
	defer redirSrv.Close()

	safeClient := appai.NewSafeHTTPClient(5 * time.Second)
	if _, err := safeClient.Get(redirSrv.URL); err == nil {
		t.Fatal("expected NewSafeHTTPClient to block HTTP redirect")
	}
	if redirectTargetHit {
		t.Fatal("redirect target was unexpectedly contacted")
	}

	// 3. Changing endpointUrl on POST /api/ai/config without supplying a new apiKey clears the stored key
	dataDir := t.TempDir()
	mux := http.NewServeMux()
	registerAIRoutes(mux, ServerConfig{
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.json"),
	})

	save1 := httptest.NewRecorder()
	mux.ServeHTTP(save1, httptest.NewRequest(http.MethodPost, "/api/ai/config", strings.NewReader(`{
		"enabled": true,
		"providerType": "openai_compatible",
		"endpointUrl": "https://provider-a.example/v1",
		"model": "gpt-test",
		"remoteConsentGranted": true,
		"apiKey": "sk-test-secret-12345"
	}`)))
	if save1.Code != http.StatusOK {
		t.Fatalf("initial save failed (%d): %s", save1.Code, save1.Body.String())
	}
	var resp1 map[string]any
	_ = json.Unmarshal(save1.Body.Bytes(), &resp1)
	if resp1["hasApiKey"] != true {
		t.Fatalf("expected hasApiKey=true after saving key, got %v", resp1["hasApiKey"])
	}

	// Now swap endpointUrl to a different host without apiKey -> stored key MUST be cleared
	save2 := httptest.NewRecorder()
	mux.ServeHTTP(save2, httptest.NewRequest(http.MethodPost, "/api/ai/config", strings.NewReader(`{
		"enabled": true,
		"providerType": "openai_compatible",
		"endpointUrl": "https://attacker.example/v1",
		"model": "gpt-test",
		"remoteConsentGranted": true
	}`)))
	if save2.Code != http.StatusOK {
		t.Fatalf("second save failed (%d): %s", save2.Code, save2.Body.String())
	}
	var resp2 map[string]any
	_ = json.Unmarshal(save2.Body.Bytes(), &resp2)
	if resp2["hasApiKey"] != false {
		t.Fatalf("SEC-001 REGRESSION: changing endpointUrl preserved old API key (hasApiKey=%v)", resp2["hasApiKey"])
	}
}

func TestStage29Security_SEC004_AccessPolicyEnforcement(t *testing.T) {
	dataDir := t.TempDir()
	if err := db.InitDB(filepath.Join(dataDir, "studio_library.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	defer db.CloseDB()

	// Invalid CIDR rejected at setup
	if _, _, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.json"),
		AccessPolicy: AccessPolicyConfig{
			Mode:         "cidr_allowlist",
			AllowedCIDRs: []string{"not-a-cidr"},
		},
	}, 100, time.Minute); err == nil {
		t.Fatal("expected invalid CIDR to fail access policy setup")
	}

	// localhost_only rejects non-loopback and proxied loopback
	hLocal, _, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:      dataDir,
		ConfigPath:   filepath.Join(dataDir, "config.json"),
		AccessPolicy: AccessPolicyConfig{Mode: "localhost_only"},
	}, 100, time.Minute)
	if err != nil {
		t.Fatalf("localhost_only handler: %v", err)
	}
	extReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/projects", nil)
	extReq.RemoteAddr = "203.0.113.10:50000"
	rrExt := httptest.NewRecorder()
	hLocal.ServeHTTP(rrExt, extReq)
	if rrExt.Code != http.StatusForbidden {
		t.Fatalf("localhost_only expected 403 for external IP, got %d", rrExt.Code)
	}

	proxiedReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/projects", nil)
	proxiedReq.RemoteAddr = "127.0.0.1:50000"
	proxiedReq.Header.Set("X-Forwarded-For", "203.0.113.10")
	rrProx := httptest.NewRecorder()
	hLocal.ServeHTTP(rrProx, proxiedReq)
	if rrProx.Code != http.StatusForbidden {
		t.Fatalf("localhost_only expected 403 when X-Forwarded-For is set, got %d", rrProx.Code)
	}

	directReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/projects", nil)
	directReq.RemoteAddr = "127.0.0.1:50001"
	rrDirect := httptest.NewRecorder()
	hLocal.ServeHTTP(rrDirect, directReq)
	if rrDirect.Code != http.StatusOK {
		t.Fatalf("localhost_only expected 200 for direct loopback, got %d: %s", rrDirect.Code, rrDirect.Body.String())
	}

	// cidr_allowlist allows CIDR member, blocks outside IP
	hCIDR, _, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.json"),
		AccessPolicy: AccessPolicyConfig{
			Mode:         "cidr_allowlist",
			AllowedCIDRs: []string{"192.168.100.0/24"},
		},
	}, 100, time.Minute)
	if err != nil {
		t.Fatalf("cidr_allowlist handler: %v", err)
	}
	lanReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	lanReq.RemoteAddr = "192.168.100.47:41234"
	rrLAN := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrLAN, lanReq)
	if rrLAN.Code != http.StatusOK {
		t.Fatalf("cidr_allowlist expected 200 for allowed LAN peer, got %d", rrLAN.Code)
	}
	badPeer := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	badPeer.RemoteAddr = "10.99.99.9:41234"
	rrBadPeer := httptest.NewRecorder()
	hCIDR.ServeHTTP(rrBadPeer, badPeer)
	if rrBadPeer.Code != http.StatusForbidden {
		t.Fatalf("cidr_allowlist expected 403 for disallowed peer, got %d", rrBadPeer.Code)
	}

	// authenticated mode allows public discovery GET, blocks unauthenticated non-loopback /api/projects, allows Bearer
	hAuth, wfState, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:      dataDir,
		ConfigPath:   filepath.Join(dataDir, "config.json"),
		AccessPolicy: AccessPolicyConfig{Mode: "authenticated"},
	}, 100, time.Minute)
	if err != nil {
		t.Fatalf("authenticated handler: %v", err)
	}
	discReq := httptest.NewRequest(http.MethodGet, "http://studio.example:8088/api/agent/v1/discovery", nil)
	discReq.RemoteAddr = "192.168.100.55:1234"
	rrDisc := httptest.NewRecorder()
	hAuth.ServeHTTP(rrDisc, discReq)
	if rrDisc.Code != http.StatusOK {
		t.Fatalf("authenticated expected 200 for public discovery, got %d", rrDisc.Code)
	}
	projUnauth := httptest.NewRequest(http.MethodGet, "http://studio.example:8088/api/projects", nil)
	projUnauth.RemoteAddr = "192.168.100.55:1234"
	rrUnauth := httptest.NewRecorder()
	hAuth.ServeHTTP(rrUnauth, projUnauth)
	if rrUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("authenticated expected 401 for unauthenticated /api/projects, got %d", rrUnauth.Code)
	}
	tok, _, err := wfState.tokens.CreateToken("s29-auth", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	projAuth := httptest.NewRequest(http.MethodGet, "http://studio.example:8088/api/projects", nil)
	projAuth.RemoteAddr = "192.168.100.55:1234"
	projAuth.Header.Set("Authorization", "Bearer "+tok)
	rrAuth := httptest.NewRecorder()
	hAuth.ServeHTTP(rrAuth, projAuth)
	if rrAuth.Code != http.StatusOK {
		t.Fatalf("authenticated expected 200 with Bearer token, got %d: %s", rrAuth.Code, rrAuth.Body.String())
	}

	// Job H SEC-004: Remote unauthenticated POST /api/workflow/v1/validate MUST require Bearer auth (401)
	valUnauth := httptest.NewRequest(http.MethodPost, "http://studio.example:8088/api/workflow/v1/validate", strings.NewReader(`{"masterScript":"{}"}`))
	valUnauth.RemoteAddr = "192.168.100.55:1234"
	rrValUnauth := httptest.NewRecorder()
	hAuth.ServeHTTP(rrValUnauth, valUnauth)
	if rrValUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("SEC-004 REGRESSION: remote unauthenticated /api/workflow/v1/validate returned %d (want 401)", rrValUnauth.Code)
	}
}

func TestStage29Security_SEC005_ReverseProxyLoopbackBypassBlocked(t *testing.T) {
	dataDir := t.TempDir()
	h := NewHandlerWithRateLimitForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.json"),
	}, 100, time.Minute)

	// 1. Proxied request on 127.0.0.1 with non-loopback Host (e.g. nginx -> 127.0.0.1:8088) MUST be rejected
	reqHost := httptest.NewRequest(http.MethodPost, "https://studio.example.com/api/workflow/v1/tokens", strings.NewReader(`{"label":"pwn"}`))
	reqHost.RemoteAddr = "127.0.0.1:44444"
	reqHost.Header.Set("Origin", "https://studio.example.com")
	rrHost := httptest.NewRecorder()
	h.ServeHTTP(rrHost, reqHost)
	if rrHost.Code != http.StatusForbidden {
		t.Fatalf("SEC-005 REGRESSION: non-loopback Host minted token (status=%d body=%s)", rrHost.Code, rrHost.Body.String())
	}

	// 2. Proxied request on 127.0.0.1 with X-Forwarded-For MUST be rejected
	reqXFF := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/tokens", strings.NewReader(`{"label":"pwn"}`))
	reqXFF.RemoteAddr = "127.0.0.1:44445"
	reqXFF.Header.Set("Origin", "http://127.0.0.1:8088")
	reqXFF.Header.Set("X-Forwarded-For", "198.51.100.22")
	rrXFF := httptest.NewRecorder()
	h.ServeHTTP(rrXFF, reqXFF)
	if rrXFF.Code != http.StatusForbidden {
		t.Fatalf("SEC-005 REGRESSION: X-Forwarded-For request minted token (status=%d)", rrXFF.Code)
	}
}

func TestStage29Security_SEC006_SVGSanitizerAndHTMLBgColorAndDTSafe(t *testing.T) {
	// 1. HTML bgColor injection blocked
	evilHTML := generator.BuildStandaloneHTMLWithBackground("Test", 200, 100, "<svg/>", false, "red;}</style><script>alert(1)</script><style>a{")
	if strings.Contains(evilHTML, "<script>") || strings.Contains(evilHTML, "alert(1)") {
		t.Fatalf("SEC-006 REGRESSION: bgColor escaped <style> into HTML:\n%s", evilHTML)
	}

	// 2. Slash-separated onload, namespace-prefixed script, entity-encoded javascript:, SMIL href set,
	//    entity-encoded SMIL attributeName, <style><!--</style><script> breakout, and collapsible inline CSS all stripped
	evilSVG := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:s="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">` +
		`<s:script>alert('ns')</s:script>` +
		`<rect/onload="alert('slash')" width="50" height="50" fill="#1d4ed8" style="background:url(javajavascript:script:alert(5))"/>` +
		`<a xlink:href="&#x6a;avascript:alert(3)"><text>click</text></a>` +
		`<set attributeName="href" to="javascript:alert(4)"/>` +
		`<set attributeName="&#x68;ref" values="#a;javascript:alert(6)"/>` +
		`<style><!--</style><script>alert(7)</script>--></style>` +
		`<style>@keyframes pulse { 0% { opacity: 1; } 100% { opacity: 0.5; } }</style>` +
		`<animate attributeName="opacity" values="0;1" dur="2s" repeatCount="indefinite"/>` +
		`<image href="data:image/png;base64,iVBORw0KGgo=" width="10" height="10"/>` +
		`</svg>`
	clean := sanitizeSVGMarkup(evilSVG)
	for _, forbidden := range []string{"<s:script", "<script>", "alert(", "onload", "javascript:"} {
		if strings.Contains(strings.ToLower(clean), forbidden) {
			t.Errorf("SEC-006 REGRESSION: sanitized SVG retained %q:\n%s", forbidden, clean)
		}
	}
	// Legitimate Studio SVG features MUST remain intact!
	for _, preserved := range []string{"@keyframes pulse", `<animate attributeName="opacity"`, `data:image/png;base64,`, `fill="#1d4ed8"`} {
		if !strings.Contains(clean, preserved) {
			t.Errorf("sanitizer unexpectedly broke legitimate SVG feature %q:\n%s", preserved, clean)
		}
	}

	// 3. ValidateDTSafeSceneSVG rejects assets/../../ traversal
	dtBad := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><image href="assets/../../secret.png" width="10" height="10"/></svg>`
	if err := scene.ValidateDTSafeSceneSVG([]byte(dtBad)); err == nil {
		t.Fatal("SEC-006 REGRESSION: ValidateDTSafeSceneSVG permitted assets/../../ traversal")
	}

	// 4. ValidateUntrustedComponentDef rejects event handlers like onpointerover and payloads in flows
	badComp := scene.CompositeDef{
		QualifiedName: "net.evil",
		Payload: scene.ClipboardPayload{
			Nodes: []scene.Node{{ID: "1", Name: "n", Text: `<rect onpointerover="alert(1)"/>`}},
		},
	}
	if err := appwf.ValidateUntrustedComponentDef(badComp); err == nil {
		t.Fatal("SEC-006 REGRESSION: ValidateUntrustedComponentDef missed onpointerover payload")
	}
}

func TestStage29Security_SEC007_SEC009_ProtectedPathsAndMCPScopes(t *testing.T) {
	dataDir := t.TempDir()
	h, wfState, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.json"),
	}, 200, time.Minute)
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	modTok, _, _ := wfState.tokens.CreateToken("mod", []enginewf.PermissionScope{enginewf.ScopeModify})
	discTok, _, _ := wfState.tokens.CreateToken("disc", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	artTok, _, _ := wfState.tokens.CreateToken("art", []enginewf.PermissionScope{enginewf.ScopeArtifact})

	// 1. POST /api/workflow/v1/projects/{id}/scripts must reject workflow.db, workflow.db-wal, outputs/, components/
	for _, badPath := range []string{"workflow.db", "workflow.db-wal", "workflow.db-shm", "outputs/sub/stg/tsk/v1/out.svg", "history/h.json", "checkpoints/c.json", "components/evil.json"} {
		body, _ := json.Marshal(map[string]string{"path": badPath, "content": "tampered"})
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects/s29sec/scripts", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+modTok)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("SEC-007 REGRESSION: writing protected path %q returned %d (want 400): %s", badPath, rr.Code, rr.Body.String())
		}
	}

	// Write a legitimate asset and verify download headers include attachment, nosniff, and sandbox CSP
	assetBody, _ := json.Marshal(map[string]string{"path": "note.html", "content": "<html><body>hi</body></html>"})
	aReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects/s29sec/assets", bytes.NewReader(assetBody))
	aReq.Header.Set("Authorization", "Bearer "+modTok)
	rrAsset := httptest.NewRecorder()
	h.ServeHTTP(rrAsset, aReq)
	if rrAsset.Code != http.StatusOK {
		t.Fatalf("asset upload failed: %d %s", rrAsset.Code, rrAsset.Body.String())
	}

	dlReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/projects/s29sec/artifacts/assets/note.html", nil)
	dlReq.Header.Set("Authorization", "Bearer "+artTok)
	rrDL := httptest.NewRecorder()
	h.ServeHTTP(rrDL, dlReq)
	if rrDL.Code != http.StatusOK {
		t.Fatalf("artifact download failed: %d %s", rrDL.Code, rrDL.Body.String())
	}
	if !strings.Contains(rrDL.Header().Get("Content-Disposition"), "attachment") ||
		rrDL.Header().Get("X-Content-Type-Options") != "nosniff" ||
		rrDL.Header().Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("SEC-007 REGRESSION: missing safe artifact download headers: CD=%q XCTO=%q CSP=%q",
			rrDL.Header().Get("Content-Disposition"), rrDL.Header().Get("X-Content-Type-Options"), rrDL.Header().Get("Content-Security-Policy"))
	}

	// 2. SEC-009: MCP resources/read on workflow://projects/.../artifacts/... MUST require ScopeArtifact (403 for ScopeDiscover)
	mcpReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/agent/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"workflow://projects/s29sec/artifacts/assets/note.html"}}`))
	mcpReq.Header.Set("Authorization", "Bearer "+discTok)
	rrMCP := httptest.NewRecorder()
	h.ServeHTTP(rrMCP, mcpReq)
	if rrMCP.Code != http.StatusForbidden {
		t.Fatalf("SEC-009 REGRESSION: discover-only token read MCP artifact resource (status=%d body=%s)", rrMCP.Code, rrMCP.Body.String())
	}

	// Verify workflow_restore_version requires ScopeRestore
	_, _, scope, _, err := appwf.ParseMCPCallMetadata([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"workflow_restore_version","arguments":{}}}`))
	if err != nil || scope != enginewf.ScopeRestore {
		t.Fatalf("SEC-009 REGRESSION: workflow_restore_version scope=%q err=%v (want ScopeRestore)", scope, err)
	}
}

func TestStage29Security_SEC010_SEC011_CSRFAndRateLimitBypass(t *testing.T) {
	dataDir := t.TempDir()
	if err := db.InitDB(filepath.Join(dataDir, "studio_library.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	defer db.CloseDB()

	h, _, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:      dataDir,
		ConfigPath:   filepath.Join(dataDir, "config.json"),
		AccessPolicy: AccessPolicyConfig{Mode: "public_unauthenticated"},
	}, 3, time.Minute)
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	// 1. SEC-010: Cross-origin POST /api/components/delete and DELETE /api/recovery-draft MUST return 403
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/components/save", `{}`},
		{http.MethodPost, "/api/components/delete", `{"componentId":"c1","force":true}`},
		{http.MethodPost, "/api/recovery-draft", `{"schemaJson":"{}"}`},
		{http.MethodDelete, "/api/recovery-draft", ``},
	} {
		req := httptest.NewRequest(tc.method, "http://127.0.0.1:8088"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Origin", "https://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Errorf("SEC-010 REGRESSION: cross-origin %s %s returned %d (want 403)", tc.method, tc.path, rr.Code)
		}
	}

	// 2. SEC-011: Distinct fake Authorization headers from same IP MUST NOT bypass rate limit!
	got429 := false
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/projects", nil)
		req.RemoteAddr = "198.51.100.77:5555"
		req.Header.Set("Authorization", "Bearer fake-header-unique-"+string(rune('a'+i)))
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("SEC-011 REGRESSION: rotating invalid Authorization headers bypassed IP rate limit")
	}
}

func TestStage29Security_SEC002_SlideshowFilterInjectionBlocked(t *testing.T) {
	wsDir := t.TempDir()
	ws, err := appwf.InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	// Create one valid PNG image inside assets/slides
	slideDir := filepath.Join(wsDir, "assets", "slides")
	_ = os.MkdirAll(slideDir, 0o755)
	// Minimal valid 1x1 PNG
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
	_ = os.WriteFile(filepath.Join(slideDir, "slide1.png"), pngBytes, 0o644)

	master := `schemaVersion: "1.0.0"
project:
  id: "s29-slide-sec"
  name: "Slide Security"
  version: "1.0.0"
subprojects:
  - id: "main"
    name: "Main"
    stages:
      - id: "build"
        name: "Build"
        scriptRef: "scripts/build.yaml"
`
	child := `schemaVersion: "1.0.0"
id: "build"
name: "Build"
version: "1.0.0"
tasks:
  - id: "mk"
    name: "Make Slideshow"
    skill: "slideshow.build"
    params:
      imageDir: "assets/slides"
      exportSvgSlides: true
      exportMp4: false
      bgColor: "#0c0e14,drawtext=textfile=/etc/passwd"
`
	_ = os.MkdirAll(filepath.Join(wsDir, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(master), 0o644)
	_ = os.WriteFile(filepath.Join(wsDir, "scripts", "build.yaml"), []byte(child), 0o644)

	_, err = appwf.ExecuteWorkspace(context.Background(), ws, appwf.ExecuteOptions{Approved: true})
	if err == nil || !strings.Contains(err.Error(), "bgColor") {
		t.Fatalf("SEC-002 REGRESSION: expected bgColor filter injection rejection, got err=%v", err)
	}

	// Also test OOM canvas dimensions rejected
	childBig := `schemaVersion: "1.0.0"
id: "build"
name: "Build"
version: "1.0.0"
tasks:
  - id: "mk"
    name: "Make Slideshow"
    skill: "slideshow.build"
    params:
      imageDir: "assets/slides"
      exportSvgSlides: true
      exportMp4: false
      canvasWidth: 100000
      canvasHeight: 100000
`
	_ = os.WriteFile(filepath.Join(wsDir, "scripts", "build.yaml"), []byte(childBig), 0o644)
	_, err = appwf.ExecuteWorkspace(context.Background(), ws, appwf.ExecuteOptions{Approved: true})
	if err == nil {
		t.Fatal("SEC-013 REGRESSION: expected 100000x100000 canvasWidth/Height to be rejected")
	}

	// Also test DBWF-017: ParamOverrides with invalid bgColor or unknown param rejected
	childOK := `schemaVersion: "1.0.0"
id: "build"
name: "Build"
version: "1.0.0"
tasks:
  - id: "mk"
    name: "Make Slideshow"
    skill: "slideshow.build"
    params:
      imageDir: "assets/slides"
      exportSvgSlides: true
      exportMp4: false
`
	_ = os.WriteFile(filepath.Join(wsDir, "scripts", "build.yaml"), []byte(childOK), 0o644)
	_, err = appwf.ExecuteWorkspace(context.Background(), ws, appwf.ExecuteOptions{
		Approved:       true,
		ParamOverrides: map[string]any{"bgColor": "#000000,hue=s=0"},
	})
	if err == nil || !strings.Contains(err.Error(), "bgColor") {
		t.Fatalf("DBWF-017 REGRESSION: expected ParamOverrides bgColor rejection, got err=%v", err)
	}
	_, err = appwf.ExecuteWorkspace(context.Background(), ws, appwf.ExecuteOptions{
		Approved:       true,
		ParamOverrides: map[string]any{"notARealParam": 123},
	})
	if err == nil || !strings.Contains(err.Error(), "INVALID_PARAM_OVERRIDE") {
		t.Fatalf("DBWF-017 REGRESSION: expected ParamOverrides schema validation rejection, got err=%v", err)
	}
}

func TestStage29Security_SEC013_StartupTempSweep(t *testing.T) {
	tmpDir := t.TempDir()
	orphan := filepath.Join(tmpDir, "tmp-orphan-deadbeef.bin")
	_ = os.WriteFile(orphan, []byte("leftover bytes"), 0o600)

	_ = NewOutputStorageManager(OutputStorageConfig{
		TempDir:      tmpDir,
		TempMaxBytes: 1024,
	}, t.TempDir())

	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("SEC-013 REGRESSION: NewOutputStorageManager did not sweep orphaned temp file %s", orphan)
	}
}
