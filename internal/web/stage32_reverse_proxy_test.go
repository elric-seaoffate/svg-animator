package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/db"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func setupStage32TestEnv(t *testing.T, policy AccessPolicyConfig, maxReq int) (http.Handler, *workflowAPIState, string, int64) {
	t.Helper()
	dataDir := t.TempDir()
	tempDir := filepath.Join(dataDir, "temp-out")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		t.Fatalf("mkdir tempDir: %v", err)
	}
	if err := db.InitDB(filepath.Join(dataDir, "studio_library.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = db.CloseDB() })

	proj, err := db.SaveProject(db.ProjectRecord{
		ProjectSummary: db.ProjectSummary{
			Name:         "S32 Seed",
			Description:  "reverse proxy test project",
			CanvasWidth:  320,
			CanvasHeight: 160,
		},
		SchemaJSON: `{"version":"1.2.0","controls":{},"nodes":[],"flows":[],"glows":[],"ripples":[],"images":[],"groups":[],"liteEffects":[],"layers":[]}`,
	})
	if err != nil {
		t.Fatalf("SaveProject: %v", err)
	}

	h, st, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.json"),
		Mode:       "server",
		Version:    "1.4.0-s32",
		AccessPolicy: policy,
		OutputStorage: OutputStorageConfig{
			TempDir:        tempDir,
			TempMaxBytes:   4 * 1024 * 1024,
			TempTTLSeconds: 120,
		},
	}, maxReq, time.Minute)
	if err != nil {
		t.Fatalf("NewAccessPolicyHandlerForTest(%+v): %v", policy, err)
	}
	return h, st, dataDir, proj.ID
}

func TestStage32_TrustedProxyCIDRAndHeaderSecurity(t *testing.T) {
	h, st, _, seedID := setupStage32TestEnv(t, AccessPolicyConfig{
		Mode:            "cidr_allowlist",
		AllowedCIDRs:    []string{"192.168.100.0/24"},
		TrustedProxies:  []string{"192.168.100.9/32", "173.245.48.0/20", "10.50.0.2/32", "127.0.0.1/32"},
		ExternalOrigins: []string{"https://svg.example.test"},
	}, 100)

	fullTok, _, err := st.tokens.CreateToken("s32-full", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatalf("CreateToken full: %v", err)
	}
	discoverTok, _, err := st.tokens.CreateToken("s32-discover", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	if err != nil {
		t.Fatalf("CreateToken discover: %v", err)
	}

	// 1. Trusted proxy sitting INSIDE allowed_cidrs (192.168.100.9) WITH forwarding headers:
	//    Public discovery, health, OpenAPI, skill downloads & static UI succeed (200),
	//    without leaking internal proxy IPs, while /api/projects stays blocked (403).
	for _, pubPath := range []string{
		"/",
		"/js/app.js",
		"/api/system/health",
		"/api/agent/v1/discovery",
		"/api/agent/v1/openapi.json",
		"/api/agent/v1/skill/manifest.json",
		"/api/agent/v1/skill/bundle.zip",
		"/api/auth/session",
	} {
		req := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088"+pubPath, nil)
		req.RemoteAddr = "192.168.100.9:51234"
		req.Host = "svg.example.test"
		req.Header.Set("X-Forwarded-For", "203.0.113.44")
		req.Header.Set("X-Real-IP", "203.0.113.44")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", "svg.example.test")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("proxied public route %s expected 200, got %d: %s", pubPath, rr.Code, rr.Body.String())
		}
		if pubPath == "/api/agent/v1/discovery" {
			body := rr.Body.String()
			if strings.Contains(body, "192.168.100.9") || strings.Contains(body, "173.245.48.0") {
				t.Fatalf("discovery leaked internal trusted_proxies IPs: %s", body)
			}
			if !strings.Contains(body, `"trustedProxiesConfigured":true`) {
				t.Fatalf("discovery missing trustedProxiesConfigured=true: %s", body)
			}
		}
	}

	// Unauthenticated /api/projects via trusted proxy inside allowed_cidrs MUST return 403!
	proxProj := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	proxProj.RemoteAddr = "192.168.100.9:51235"
	proxProj.Header.Set("X-Forwarded-For", "203.0.113.44")
	proxProj.Header.Set("X-Forwarded-Proto", "https")
	rrProxProj := httptest.NewRecorder()
	h.ServeHTTP(rrProxProj, proxProj)
	if rrProxProj.Code != http.StatusForbidden {
		t.Fatalf("proxied unauthenticated /api/projects expected 403, got %d", rrProxProj.Code)
	}
	if cc := rrProxProj.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store on API response, got %q", cc)
	}

	// 2. Trusted proxy inside allowed_cidrs WITHOUT any forwarding headers MUST NOT inherit LAN privileges!
	noHdrProxy := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	noHdrProxy.RemoteAddr = "192.168.100.9:51236"
	rrNoHdr := httptest.NewRecorder()
	h.ServeHTTP(rrNoHdr, noHdrProxy)
	if rrNoHdr.Code != http.StatusForbidden {
		t.Fatalf("trusted proxy without forwarding headers inherited LAN trust! got %d", rrNoHdr.Code)
	}

	// 3. Trusted proxy on 127.0.0.1 MUST NOT inherit direct loopback trust!
	loopProxy := httptest.NewRequest(http.MethodGet, "http://localhost:8088/api/workflow/v1/tokens", nil)
	loopProxy.RemoteAddr = "127.0.0.1:51237"
	loopProxy.Host = "localhost:8088"
	rrLoopProxy := httptest.NewRecorder()
	h.ServeHTTP(rrLoopProxy, loopProxy)
	if rrLoopProxy.Code != http.StatusForbidden {
		t.Fatalf("trusted proxy on loopback accessed /api/workflow/v1/tokens (%d)", rrLoopProxy.Code)
	}

	// 3b. Non-canonical hostname (e.g. e3animator.seaoffate.net when ExternalOrigins=["https://svg.example.test"]) MUST be rejected on login & mutations!
	if _, err := st.studioAuth.users.CreateUser("canoncheck", "stage32-canonical-pw!", "editor"); err != nil {
		t.Fatalf("CreateUser canoncheck: %v", err)
	}
	nonCanonLogin := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/auth/login",
		strings.NewReader(`{"username":"canoncheck","password":"stage32-canonical-pw!"}`))
	nonCanonLogin.RemoteAddr = "192.168.100.9:51237"
	nonCanonLogin.Host = "alt.example.test"
	nonCanonLogin.Header.Set("X-Forwarded-For", "203.0.113.44")
	nonCanonLogin.Header.Set("X-Forwarded-Proto", "https")
	nonCanonLogin.Header.Set("Origin", "https://alt.example.test")
	rrNonCanon := httptest.NewRecorder()
	h.ServeHTTP(rrNonCanon, nonCanonLogin)
	if rrNonCanon.Code != http.StatusForbidden {
		t.Fatalf("non-canonical external origin login expected 403, got %d: %s", rrNonCanon.Code, rrNonCanon.Body.String())
	}

	nonCanonHeaderlessLogin := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/auth/login",
		strings.NewReader(`{"username":"canoncheck","password":"stage32-canonical-pw!"}`))
	nonCanonHeaderlessLogin.RemoteAddr = "192.168.100.9:51237"
	nonCanonHeaderlessLogin.Host = "alt.example.test"
	nonCanonHeaderlessLogin.Header.Set("X-Forwarded-For", "203.0.113.44")
	nonCanonHeaderlessLogin.Header.Set("X-Forwarded-Proto", "https")
	rrNonCanonHL := httptest.NewRecorder()
	h.ServeHTTP(rrNonCanonHL, nonCanonHeaderlessLogin)
	if rrNonCanonHL.Code != http.StatusForbidden {
		t.Fatalf("non-canonical Host headerless login expected 403, got %d: %s", rrNonCanonHL.Code, rrNonCanonHL.Body.String())
	}

	nonCanonSave := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/projects/save",
		strings.NewReader(`{"name":"AltBlocked","width":100,"height":100,"schemaJson":"{\"version\":\"1.2.0\"}"}`))
	nonCanonSave.RemoteAddr = "192.168.100.9:51237"
	nonCanonSave.Host = "alt.example.test"
	nonCanonSave.Header.Set("X-Forwarded-For", "203.0.113.44")
	nonCanonSave.Header.Set("X-Forwarded-Proto", "https")
	nonCanonSave.Header.Set("Origin", "https://alt.example.test")
	nonCanonSave.Header.Set("Authorization", "Bearer "+fullTok)
	rrNonCanonSave := httptest.NewRecorder()
	h.ServeHTTP(rrNonCanonSave, nonCanonSave)
	if rrNonCanonSave.Code != http.StatusForbidden {
		t.Fatalf("non-canonical Origin save expected 403, got %d: %s", rrNonCanonSave.Code, rrNonCanonSave.Body.String())
	}

	// 4. Direct non-proxy LAN client (192.168.100.55) STILL works directly!
	lanReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	lanReq.RemoteAddr = "192.168.100.55:44001"
	rrLan := httptest.NewRecorder()
	h.ServeHTTP(rrLan, lanReq)
	if rrLan.Code != http.StatusOK {
		t.Fatalf("direct LAN client expected 200 on /api/projects, got %d", rrLan.Code)
	}

	// 5. Proxy OUTSIDE allowed_cidrs (10.50.0.2) behaves identically: unauth /api/projects 403, valid Bearer 200.
	extProxyUnauth := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	extProxyUnauth.RemoteAddr = "10.50.0.2:41000"
	extProxyUnauth.Header.Set("X-Forwarded-For", "198.51.100.99")
	rrExtUnauth := httptest.NewRecorder()
	h.ServeHTTP(rrExtUnauth, extProxyUnauth)
	if rrExtUnauth.Code != http.StatusForbidden {
		t.Fatalf("outside-CIDR proxy unauth expected 403, got %d", rrExtUnauth.Code)
	}

	// 6. Valid Bearer authentication & scope enforcement through trusted proxy (and X-Accel-Buffering / no-store).
	bearerRead := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	bearerRead.RemoteAddr = "192.168.100.9:51238"
	bearerRead.Header.Set("X-Forwarded-For", "198.51.100.99")
	bearerRead.Header.Set("Authorization", "Bearer "+discoverTok)
	rrBRead := httptest.NewRecorder()
	h.ServeHTTP(rrBRead, bearerRead)
	if rrBRead.Code != http.StatusOK {
		t.Fatalf("discover Bearer via proxy expected 200, got %d: %s", rrBRead.Code, rrBRead.Body.String())
	}

	bearerWriteDenied := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/projects/save",
		strings.NewReader(`{"name":"blocked","width":100,"height":100,"schemaJson":"{\"version\":\"1.2.0\"}"}`))
	bearerWriteDenied.RemoteAddr = "192.168.100.9:51239"
	bearerWriteDenied.Header.Set("X-Forwarded-For", "198.51.100.99")
	bearerWriteDenied.Header.Set("Authorization", "Bearer "+discoverTok)
	rrBWD := httptest.NewRecorder()
	h.ServeHTTP(rrBWD, bearerWriteDenied)
	if rrBWD.Code != http.StatusForbidden {
		t.Fatalf("discover-only Bearer POST /api/projects/save expected 403, got %d", rrBWD.Code)
	}

	// Invalid Bearer via proxy -> 401
	badBearer := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	badBearer.RemoteAddr = "192.168.100.9:51240"
	badBearer.Header.Set("Authorization", "Bearer totally-invalid-token")
	rrBadB := httptest.NewRecorder()
	h.ServeHTTP(rrBadB, badBearer)
	if rrBadB.Code != http.StatusUnauthorized {
		t.Fatalf("invalid Bearer expected 401, got %d", rrBadB.Code)
	}

	// MCP tools/list & streaming export with temp retrieval via trusted proxy
	mcpReq := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/agent/v1/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	mcpReq.RemoteAddr = "192.168.100.9:51241"
	mcpReq.Header.Set("Authorization", "Bearer "+fullTok)
	rrMCP := httptest.NewRecorder()
	h.ServeHTTP(rrMCP, mcpReq)
	if rrMCP.Code != http.StatusOK {
		t.Fatalf("MCP tools/list via proxy expected 200, got %d: %s", rrMCP.Code, rrMCP.Body.String())
	}

	expReq := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/agent/v1/export",
		strings.NewReader(fmt.Sprintf(`{"projectId":%d,"format":"svg","delivery":"stream"}`, seedID)))
	expReq.RemoteAddr = "192.168.100.9:51242"
	expReq.Header.Set("X-Forwarded-Proto", "https")
	expReq.Header.Set("X-Forwarded-Host", "svg.example.test")
	expReq.Header.Set("Origin", "https://svg.example.test")
	expReq.Header.Set("Authorization", "Bearer "+fullTok)
	rrExp := httptest.NewRecorder()
	h.ServeHTTP(rrExp, expReq)
	if rrExp.Code != http.StatusOK {
		t.Fatalf("stream export via proxy expected 200, got %d: %s", rrExp.Code, rrExp.Body.String())
	}
	if rrExp.Header().Get("X-Accel-Buffering") != "no" {
		t.Fatalf("expected X-Accel-Buffering: no on streamed export, got %q", rrExp.Header().Get("X-Accel-Buffering"))
	}
	if rrExp.Header().Get("Content-Security-Policy") != "sandbox" {
		t.Fatalf("expected Content-Security-Policy: sandbox on SVG export, got %q", rrExp.Header().Get("Content-Security-Policy"))
	}

	// 7. Forged forwarding headers from untrusted remote client -> ignored and rejected!
	for _, hdr := range [][2]string{
		{"X-Forwarded-For", "192.168.100.55"},
		{"X-Real-IP", "127.0.0.1"},
		{"Forwarded", "for=127.0.0.1;proto=https"},
	} {
		forged := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
		forged.RemoteAddr = "203.0.113.88:59001"
		forged.Header.Set(hdr[0], hdr[1])
		rrF := httptest.NewRecorder()
		h.ServeHTTP(rrF, forged)
		if rrF.Code != http.StatusForbidden {
			t.Fatalf("untrusted forged %s expected 403, got %d", hdr[0], rrF.Code)
		}
	}

	// 8. Conflicting / duplicate forwarding headers from trusted proxy MUST fail closed (400 INVALID_PROXY_HEADERS)!
	conflictCases := []struct {
		name string
		hdrs map[string][]string
	}{
		{"XFF_vs_Forwarded", map[string][]string{"X-Forwarded-For": {"198.51.100.1"}, "Forwarded": {"for=198.51.100.2"}}},
		{"Duplicate_XRealIP", map[string][]string{"X-Real-IP": {"198.51.100.1", "198.51.100.2"}}},
		{"Duplicate_XProto", map[string][]string{"X-Forwarded-Proto": {"https", "http"}}},
		{"Malformed_XFF", map[string][]string{"X-Forwarded-For": {"not-an-ip"}}},
		{"Duplicate_XHost", map[string][]string{"X-Forwarded-Host": {"a.example.test", "b.example.test"}}},
	}
	for _, tc := range conflictCases {
		req := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
		req.RemoteAddr = "192.168.100.9:51250"
		req.Header.Set("Authorization", "Bearer "+fullTok)
		for k, vals := range tc.hdrs {
			for _, v := range vals {
				req.Header.Add(k, v)
			}
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("conflict case %s expected 400 INVALID_PROXY_HEADERS even with Bearer, got %d: %s", tc.name, rr.Code, rr.Body.String())
		}
	}

	// 9. Multi-hop IPv4/IPv6 + rate-limit key isolation:
	//    Cloudflare (173.245.48.10) -> Raisin (192.168.100.9) -> Kiwiberry, with leftmost spoofed hop.
	multiReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	multiReq.RemoteAddr = "[::ffff:192.168.100.9]:51260"
	multiReq.Header.Set("Forwarded", `for="[2001:db8::5]:443";proto=https;host=svg.example.test, for=173.245.48.10`)
	multiReq.Header.Set("X-Forwarded-For", "192.168.100.55, 2001:db8::5, 173.245.48.10")
	multiReq.Header.Set("X-Real-IP", "173.245.48.10")
	pctx := buildProxyContext(multiReq, mustCompileTrust(t, AccessPolicyConfig{
		TrustedProxies: []string{"192.168.100.9/32", "173.245.48.0/20"},
	}))
	if !pctx.FromTrustedProxy || pctx.ForwardingConflict || !pctx.ClientIPValid || pctx.ClientIP.String() != "2001:db8::5" {
		t.Fatalf("unexpected multi-hop IPv6 proxy resolution: %+v", pctx)
	}
	if pctx.EffectiveScheme != "https" || pctx.EffectiveHost != "svg.example.test" {
		t.Fatalf("unexpected scheme/host: %+v", pctx)
	}
}

func mustCompileTrust(t *testing.T, p AccessPolicyConfig) *compiledProxyTrust {
	t.Helper()
	tr, err := compileProxyTrust(p)
	if err != nil {
		t.Fatalf("compileProxyTrust: %v", err)
	}
	return tr
}

func TestStage32_BrowserSessionCSRFAndProxyAuth(t *testing.T) {
	h, st, _, _ := setupStage32TestEnv(t, AccessPolicyConfig{
		Mode:           "cidr_allowlist",
		AllowedCIDRs:   []string{"192.168.100.0/24"},
		TrustedProxies: []string{"192.168.100.9/32"},
	}, 200)

	if _, err := st.studioAuth.users.CreateUser("editor1", "correct-horse-battery-1", "editor"); err != nil {
		t.Fatalf("CreateUser editor1: %v", err)
	}
	if _, err := st.studioAuth.users.CreateUser("admin1", "correct-horse-battery-2", "admin"); err != nil {
		t.Fatalf("CreateUser admin1: %v", err)
	}

	// 1. Proxied GET /api/auth/session reports loginRequired=true
	sessReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/auth/session", nil)
	sessReq.RemoteAddr = "192.168.100.9:50001"
	sessReq.Header.Set("X-Forwarded-For", "198.51.100.25")
	sessReq.Header.Set("X-Forwarded-Proto", "https")
	sessReq.Header.Set("X-Forwarded-Host", "svg.example.test")
	rrSess := httptest.NewRecorder()
	h.ServeHTTP(rrSess, sessReq)
	if rrSess.Code != http.StatusOK || !strings.Contains(rrSess.Body.String(), `"loginRequired":true`) {
		t.Fatalf("expected loginRequired=true, got %d: %s", rrSess.Code, rrSess.Body.String())
	}

	// Helper to log in as a Studio user through the trusted HTTPS proxy
	loginUser := func(username, password string) (*http.Cookie, string, *httptest.ResponseRecorder) {
		req := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/auth/login",
			strings.NewReader(fmt.Sprintf(`{"username":%q,"password":%q}`, username, password)))
		req.RemoteAddr = "192.168.100.9:50002"
		req.Header.Set("X-Forwarded-For", "198.51.100.25")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", "svg.example.test")
		req.Header.Set("Origin", "https://svg.example.test")
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			return nil, "", rr
		}
		var body struct {
			CSRFToken string `json:"csrfToken"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &body)
		for _, c := range rr.Result().Cookies() {
			if c.Name == studioSessionCookieName {
				return c, body.CSRFToken, rr
			}
		}
		return nil, body.CSRFToken, rr
	}

	edCookie, edCSRF, rrEdLogin := loginUser("editor1", "correct-horse-battery-1")
	if rrEdLogin.Code != http.StatusOK || edCookie == nil || edCSRF == "" {
		t.Fatalf("editor1 login failed: %d %s", rrEdLogin.Code, rrEdLogin.Body.String())
	}
	if !edCookie.HttpOnly || !edCookie.Secure || edCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie security flags incorrect: HttpOnly=%v Secure=%v SameSite=%v", edCookie.HttpOnly, edCookie.Secure, edCookie.SameSite)
	}

	// 2. Editor reads /api/projects (200)
	projReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	projReq.RemoteAddr = "192.168.100.9:50003"
	projReq.Header.Set("X-Forwarded-For", "198.51.100.25")
	projReq.AddCookie(edCookie)
	rrProj := httptest.NewRecorder()
	h.ServeHTTP(rrProj, projReq)
	if rrProj.Code != http.StatusOK {
		t.Fatalf("authenticated browser /api/projects expected 200, got %d", rrProj.Code)
	}

	// 3. Mutation WITHOUT X-CSRF-Token -> 403 INVALID_CSRF_TOKEN
	noCSRF := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/projects/save",
		strings.NewReader(`{"name":"NoCSRF","width":200,"height":100,"schemaJson":"{\"version\":\"1.2.0\"}"}`))
	noCSRF.RemoteAddr = "192.168.100.9:50004"
	noCSRF.Header.Set("X-Forwarded-Proto", "https")
	noCSRF.Header.Set("X-Forwarded-Host", "svg.example.test")
	noCSRF.Header.Set("Origin", "https://svg.example.test")
	noCSRF.AddCookie(edCookie)
	rrNoCSRF := httptest.NewRecorder()
	h.ServeHTTP(rrNoCSRF, noCSRF)
	if rrNoCSRF.Code != http.StatusForbidden {
		t.Fatalf("missing X-CSRF-Token expected 403, got %d", rrNoCSRF.Code)
	}

	// 4. Mutation with Cross-Origin OR HTTP->HTTPS Downgrade Origin -> 403 CROSS_ORIGIN_BLOCKED
	for _, badOrigin := range []string{"https://evil.example", "http://svg.example.test"} {
		badOrigReq := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/projects/save",
			strings.NewReader(`{"name":"BadOrig","width":200,"height":100,"schemaJson":"{\"version\":\"1.2.0\"}"}`))
		badOrigReq.RemoteAddr = "192.168.100.9:50005"
		badOrigReq.Header.Set("X-Forwarded-Proto", "https")
		badOrigReq.Header.Set("X-Forwarded-Host", "svg.example.test")
		badOrigReq.Header.Set("Origin", badOrigin)
		badOrigReq.Header.Set("X-CSRF-Token", edCSRF)
		badOrigReq.AddCookie(edCookie)
		rrBadO := httptest.NewRecorder()
		h.ServeHTTP(rrBadO, badOrigReq)
		if rrBadO.Code != http.StatusForbidden {
			t.Fatalf("origin %q expected 403, got %d", badOrigin, rrBadO.Code)
		}
	}

	// 5. Valid CSRF + HTTPS Origin -> 200
	goodSave := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/projects/save",
		strings.NewReader(`{"name":"ProxiedEdit","width":200,"height":100,"schemaJson":"{\"version\":\"1.2.0\"}"}`))
	goodSave.RemoteAddr = "192.168.100.9:50006"
	goodSave.Header.Set("X-Forwarded-Proto", "https")
	goodSave.Header.Set("X-Forwarded-Host", "svg.example.test")
	goodSave.Header.Set("Origin", "https://svg.example.test")
	goodSave.Header.Set("X-CSRF-Token", edCSRF)
	goodSave.AddCookie(edCookie)
	rrGS := httptest.NewRecorder()
	h.ServeHTTP(rrGS, goodSave)
	if rrGS.Code != http.StatusOK {
		t.Fatalf("valid session+CSRF save expected 200, got %d: %s", rrGS.Code, rrGS.Body.String())
	}

	// 6. Role boundary & Bearer-only boundary:
	//    editor blocked from POST /api/ai/config (403); admin allowed POST /api/ai/config (200);
	//    admin STILL blocked from /api/workflow/v1/tokens (403) & /api/agent/v1/mcp without Bearer (401).
	edAI := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/ai/config", strings.NewReader(`{"enabled":false}`))
	edAI.RemoteAddr = "192.168.100.9:50007"
	edAI.Header.Set("X-Forwarded-Proto", "https")
	edAI.Header.Set("X-Forwarded-Host", "svg.example.test")
	edAI.Header.Set("Origin", "https://svg.example.test")
	edAI.Header.Set("X-CSRF-Token", edCSRF)
	edAI.AddCookie(edCookie)
	rrEdAI := httptest.NewRecorder()
	h.ServeHTTP(rrEdAI, edAI)
	if rrEdAI.Code != http.StatusForbidden {
		t.Fatalf("editor POST /api/ai/config expected 403, got %d", rrEdAI.Code)
	}

	admCookie, admCSRF, rrAdm := loginUser("admin1", "correct-horse-battery-2")
	if rrAdm.Code != http.StatusOK || admCookie == nil {
		t.Fatalf("admin1 login failed: %d", rrAdm.Code)
	}

	admAI := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/ai/config", strings.NewReader(`{"enabled":false}`))
	admAI.RemoteAddr = "192.168.100.9:50008"
	admAI.Header.Set("X-Forwarded-Proto", "https")
	admAI.Header.Set("X-Forwarded-Host", "svg.example.test")
	admAI.Header.Set("Origin", "https://svg.example.test")
	admAI.Header.Set("X-CSRF-Token", admCSRF)
	admAI.AddCookie(admCookie)
	rrAdmAI := httptest.NewRecorder()
	h.ServeHTTP(rrAdmAI, admAI)
	if rrAdmAI.Code != http.StatusOK {
		t.Fatalf("admin POST /api/ai/config expected 200, got %d: %s", rrAdmAI.Code, rrAdmAI.Body.String())
	}

	admTok := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/workflow/v1/tokens", nil)
	admTok.RemoteAddr = "192.168.100.9:50009"
	admTok.AddCookie(admCookie)
	rrAdmTok := httptest.NewRecorder()
	h.ServeHTTP(rrAdmTok, admTok)
	if rrAdmTok.Code != http.StatusForbidden {
		t.Fatalf("proxied admin GET /api/workflow/v1/tokens expected 403, got %d", rrAdmTok.Code)
	}

	admMCP := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/agent/v1/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	admMCP.RemoteAddr = "192.168.100.9:50010"
	admMCP.Header.Set("X-Forwarded-Proto", "https")
	admMCP.Header.Set("X-Forwarded-Host", "svg.example.test")
	admMCP.Header.Set("Origin", "https://svg.example.test")
	admMCP.Header.Set("X-CSRF-Token", admCSRF)
	admMCP.AddCookie(admCookie)
	rrAdmMCP := httptest.NewRecorder()
	h.ServeHTTP(rrAdmMCP, admMCP)
	if rrAdmMCP.Code != http.StatusUnauthorized {
		t.Fatalf("cookie session MUST NOT access Bearer-only MCP, expected 401, got %d", rrAdmMCP.Code)
	}

	// 7. Logout revokes session immediately
	logoutReq := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/auth/logout", nil)
	logoutReq.RemoteAddr = "192.168.100.9:50011"
	logoutReq.Header.Set("X-Forwarded-Proto", "https")
	logoutReq.Header.Set("X-Forwarded-Host", "svg.example.test")
	logoutReq.Header.Set("Origin", "https://svg.example.test")
	logoutReq.Header.Set("X-CSRF-Token", edCSRF)
	logoutReq.AddCookie(edCookie)
	rrLogout := httptest.NewRecorder()
	h.ServeHTTP(rrLogout, logoutReq)
	if rrLogout.Code != http.StatusOK {
		t.Fatalf("logout expected 200, got %d", rrLogout.Code)
	}
	afterLogout := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	afterLogout.RemoteAddr = "192.168.100.9:50012"
	afterLogout.AddCookie(edCookie)
	rrAfter := httptest.NewRecorder()
	h.ServeHTTP(rrAfter, afterLogout)
	if rrAfter.Code != http.StatusForbidden {
		t.Fatalf("revoked cookie expected 403 after logout, got %d", rrAfter.Code)
	}

	// 8. Brute-force login rate limit -> 429
	got429 := false
	for i := 0; i < 12; i++ {
		_, _, rr := loginUser("editor1", "wrong-password-12345")
		if rr.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatalf("expected 429 Too Many Requests on brute-force login attempts")
	}
}

func TestStage32_TrustedProxyAuthAndRateLimitIsolation(t *testing.T) {
	t.Setenv("SVA_TEST_PROXY_SECRET", "stage32-shared-secret-value")

	// ValidateAccessPolicy rejects trusted_proxy_auth without trusted_proxies.
	if _, err := ValidateAccessPolicy(AccessPolicyConfig{
		Mode: "authenticated",
		TrustedProxyAuth: TrustedProxyAuthConfig{
			Enabled:    true,
			UserHeader: "Remote-User",
		},
	}); err == nil {
		t.Fatalf("expected ValidateAccessPolicy to reject trusted_proxy_auth without trusted_proxies")
	}

	h, _, _, _ := setupStage32TestEnv(t, AccessPolicyConfig{
		Mode:           "authenticated",
		TrustedProxies: []string{"192.168.100.9/32"},
		TrustedProxyAuth: TrustedProxyAuthConfig{
			Enabled:            true,
			UserHeader:         "Remote-User",
			AllowedUsers:       []string{"alice"},
			SharedSecretHeader: "X-SVA-Proxy-Secret",
			SharedSecretEnv:    "SVA_TEST_PROXY_SECRET",
		},
	}, 3)

	// Trusted proxy + valid Remote-User + matching shared secret -> 200
	okReq := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	okReq.RemoteAddr = "192.168.100.9:42001"
	okReq.Header.Set("X-Forwarded-For", "198.51.100.10")
	okReq.Header.Set("Remote-User", "alice")
	okReq.Header.Set("X-SVA-Proxy-Secret", "stage32-shared-secret-value")
	rrOK := httptest.NewRecorder()
	h.ServeHTTP(rrOK, okReq)
	if rrOK.Code != http.StatusOK {
		t.Fatalf("valid trusted_proxy_auth expected 200, got %d: %s", rrOK.Code, rrOK.Body.String())
	}

	// Wrong secret, unallowed user, duplicate header, or untrusted peer -> 401
	badCases := []struct {
		name       string
		remoteAddr string
		user       []string
		secret     string
	}{
		{"WrongSecret", "192.168.100.9:42002", []string{"alice"}, "wrong"},
		{"UnallowedUser", "192.168.100.9:42002", []string{"bob"}, "stage32-shared-secret-value"},
		{"DuplicateUser", "192.168.100.9:42002", []string{"alice", "bob"}, "stage32-shared-secret-value"},
		{"UntrustedPeer", "198.51.100.88:42002", []string{"alice"}, "stage32-shared-secret-value"},
	}
	for _, tc := range badCases {
		req := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
		req.RemoteAddr = tc.remoteAddr
		for _, u := range tc.user {
			req.Header.Add("Remote-User", u)
		}
		if tc.secret != "" {
			req.Header.Set("X-SVA-Proxy-Secret", tc.secret)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("proxy_auth %s expected 401, got %d", tc.name, rr.Code)
		}
	}

	// Rate-limit isolation behind trusted proxy: client 198.51.100.11 hitting cap=3 (with spoofed leftmost hop)
	// must NOT exhaust the quota of client 198.51.100.22 behind the same proxy IP!
	for i := 0; i < 3; i++ {
		r1 := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/agent/v1/export", strings.NewReader(`{}`))
		r1.RemoteAddr = "192.168.100.9:42010"
		r1.Header.Set("X-Forwarded-For", fmt.Sprintf("10.0.0.%d, 198.51.100.11", i+1))
		r1.Header.Set("Remote-User", "alice")
		r1.Header.Set("X-SVA-Proxy-Secret", "stage32-shared-secret-value")
		rr1 := httptest.NewRecorder()
		h.ServeHTTP(rr1, r1)
	}
	r1Blocked := httptest.NewRequest(http.MethodPost, "http://192.168.100.40:8088/api/agent/v1/export", strings.NewReader(`{}`))
	r1Blocked.RemoteAddr = "192.168.100.9:42010"
	r1Blocked.Header.Set("X-Forwarded-For", "10.0.0.99, 198.51.100.11")
	r1Blocked.Header.Set("Remote-User", "alice")
	r1Blocked.Header.Set("X-SVA-Proxy-Secret", "stage32-shared-secret-value")
	rr1B := httptest.NewRecorder()
	h.ServeHTTP(rr1B, r1Blocked)
	if rr1B.Code != http.StatusTooManyRequests {
		t.Fatalf("client1 expected 429 after exhausting cap=3 even with spoofed leftmost XFF, got %d", rr1B.Code)
	}

	r2Fresh := httptest.NewRequest(http.MethodGet, "http://192.168.100.40:8088/api/projects", nil)
	r2Fresh.RemoteAddr = "192.168.100.9:42011"
	r2Fresh.Header.Set("X-Forwarded-For", "198.51.100.22")
	r2Fresh.Header.Set("Remote-User", "alice")
	r2Fresh.Header.Set("X-SVA-Proxy-Secret", "stage32-shared-secret-value")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, r2Fresh)
	if rr2.Code != http.StatusOK {
		t.Fatalf("independent client2 expected 200 (not 429 from client1), got %d", rr2.Code)
	}

	// Client disconnect cancellation test
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, errStatus, errCode, _ := executeAgentExport(ctx, agentExportRequest{
		Format:    "png",
		Width:     100,
		Height:    100,
		SVGMarkup: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect width="100" height="100"/></svg>`,
	}, "png", nil, NewOutputStorageManager(OutputStorageConfig{}, t.TempDir()))
	if errCode != "" && errStatus != http.StatusInternalServerError && errStatus != http.StatusUnprocessableEntity {
		t.Fatalf("unexpected error status on canceled context: %d %s", errStatus, errCode)
	}
}

func TestStage32_LiveTLSReverseProxyEndToEnd(t *testing.T) {
	h, st, _, seedID := setupStage32TestEnv(t, AccessPolicyConfig{
		Mode:           "cidr_allowlist",
		AllowedCIDRs:   []string{"192.168.100.0/24"},
		TrustedProxies: []string{"127.0.0.1/32"},
	}, 200)

	if _, err := st.studioAuth.users.CreateUser("proxybrowser", "stage32-browser-pass!", "editor"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	fullTok, _, err := st.tokens.CreateToken("proxy-agent", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}

	backendSrv := httptest.NewServer(h)
	defer backendSrv.Close()
	backendURL, _ := url.Parse(backendSrv.URL)

	proxy := httputil.NewSingleHostReverseProxy(backendURL)
	origDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		origDirector(req)
		peerHost, _, err := net.SplitHostPort(req.RemoteAddr)
		if err != nil {
			peerHost = req.RemoteAddr
		}
		if prior := req.Header.Get("X-Forwarded-For"); prior != "" {
			req.Header.Set("X-Forwarded-For", prior+", "+peerHost)
		} else {
			req.Header.Set("X-Forwarded-For", peerHost)
		}
		req.Header.Set("X-Real-IP", peerHost)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", req.Host)
	}

	tlsProxy := httptest.NewTLSServer(proxy)
	defer tlsProxy.Close()

	// 1. Real TLS Cookie-Jar Browser Client through the TLS reverse proxy
	jar, _ := cookiejar.New(nil)
	browserClient := tlsProxy.Client()
	browserClient.Jar = jar

	// Unauth /api/projects blocked (403)
	respUnauth, err := browserClient.Get(tlsProxy.URL + "/api/projects")
	if err != nil {
		t.Fatalf("browser unauth GET: %v", err)
	}
	respUnauth.Body.Close()
	if respUnauth.StatusCode != http.StatusForbidden {
		t.Fatalf("TLS proxy unauth /api/projects expected 403, got %d", respUnauth.StatusCode)
	}

	// Public Studio HTML loads cleanly (200)
	respRoot, err := browserClient.Get(tlsProxy.URL + "/")
	if err != nil {
		t.Fatalf("browser root GET: %v", err)
	}
	respRoot.Body.Close()
	if respRoot.StatusCode != http.StatusOK {
		t.Fatalf("TLS proxy GET / expected 200, got %d", respRoot.StatusCode)
	}

	// Login sets Secure/HttpOnly cookie and CSRF token
	loginReq, _ := http.NewRequest(http.MethodPost, tlsProxy.URL+"/api/auth/login",
		strings.NewReader(`{"username":"proxybrowser","password":"stage32-browser-pass!"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("Origin", tlsProxy.URL)
	respLogin, err := browserClient.Do(loginReq)
	if err != nil {
		t.Fatalf("browser login: %v", err)
	}
	var loginData struct {
		Authenticated bool   `json:"authenticated"`
		CSRFToken     string `json:"csrfToken"`
	}
	_ = json.NewDecoder(respLogin.Body).Decode(&loginData)
	respLogin.Body.Close()
	if respLogin.StatusCode != http.StatusOK || !loginData.Authenticated || loginData.CSRFToken == "" {
		t.Fatalf("TLS proxy login failed: status=%d data=%+v", respLogin.StatusCode, loginData)
	}

	// Authenticated browser save via TLS proxy
	saveReq, _ := http.NewRequest(http.MethodPost, tlsProxy.URL+"/api/projects/save",
		strings.NewReader(`{"name":"TLSE2E","width":240,"height":120,"schemaJson":"{\"version\":\"1.2.0\"}"}`))
	saveReq.Header.Set("Content-Type", "application/json")
	saveReq.Header.Set("Origin", tlsProxy.URL)
	saveReq.Header.Set("X-CSRF-Token", loginData.CSRFToken)
	respSave, err := browserClient.Do(saveReq)
	if err != nil {
		t.Fatalf("browser save: %v", err)
	}
	respSave.Body.Close()
	if respSave.StatusCode != http.StatusOK {
		t.Fatalf("TLS proxy authenticated save expected 200, got %d", respSave.StatusCode)
	}

	// 2. Real Bearer AI Client through TLS reverse proxy (discovery, skill ZIP, stream export + temp download, MCP)
	aiClient := tlsProxy.Client()
	discResp, err := aiClient.Get(tlsProxy.URL + "/api/agent/v1/discovery")
	if err != nil {
		t.Fatalf("AI discovery: %v", err)
	}
	discBytes, _ := io.ReadAll(discResp.Body)
	discResp.Body.Close()
	if discResp.StatusCode != http.StatusOK || !bytes.Contains(discBytes, []byte(`"mcpProtocol":"2024-11-05"`)) {
		t.Fatalf("AI discovery failed: %d", discResp.StatusCode)
	}

	tempExpReq, _ := http.NewRequest(http.MethodPost, tlsProxy.URL+"/api/agent/v1/export",
		strings.NewReader(fmt.Sprintf(`{"projectId":%d,"format":"svg","delivery":"temp"}`, seedID)))
	tempExpReq.Header.Set("Content-Type", "application/json")
	tempExpReq.Header.Set("Authorization", "Bearer "+fullTok)
	tempExpResp, err := aiClient.Do(tempExpReq)
	if err != nil {
		t.Fatalf("AI temp export: %v", err)
	}
	var tempOut struct {
		DownloadURL string `json:"downloadUrl"`
	}
	_ = json.NewDecoder(tempExpResp.Body).Decode(&tempOut)
	tempExpResp.Body.Close()
	if tempExpResp.StatusCode != http.StatusOK || !strings.HasPrefix(tempOut.DownloadURL, "/api/agent/v1/temp/") {
		t.Fatalf("AI temp export failed: %d %+v", tempExpResp.StatusCode, tempOut)
	}

	dlReq, _ := http.NewRequest(http.MethodGet, tlsProxy.URL+tempOut.DownloadURL, nil)
	dlReq.Header.Set("Authorization", "Bearer "+fullTok)
	dlResp, err := aiClient.Do(dlReq)
	if err != nil {
		t.Fatalf("AI temp download: %v", err)
	}
	dlBody, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || !bytes.Contains(dlBody, []byte("<svg")) {
		t.Fatalf("AI temp download failed: %d", dlResp.StatusCode)
	}
}
