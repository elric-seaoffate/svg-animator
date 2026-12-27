package web

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func hasProxyForwardingHeaders(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, hdr := range []string{"X-Forwarded-For", "X-Real-IP", "Forwarded"} {
		for _, v := range r.Header.Values(hdr) {
			if strings.TrimSpace(v) != "" {
				return true
			}
		}
	}
	return false
}

func isLoopbackHost(hostPort string) bool {
	h := strings.TrimSpace(hostPort)
	if h == "" {
		return false
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// isDirectLoopbackRequest returns true only when the TCP peer is loopback,
// the HTTP Host header targets loopback, no reverse-proxy forwarding headers are present,
// and the socket peer is not configured as a trusted reverse proxy.
func isDirectLoopbackRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if pctx, ok := proxyContextFromRequest(r); ok {
		if pctx.FromTrustedProxy || pctx.HasForwardingHeaders {
			return false
		}
	}
	return isLoopbackRemote(r.RemoteAddr) && isLoopbackHost(r.Host) && !hasProxyForwardingHeaders(r)
}

func parseRemoteAddrIP(remoteAddr string) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	host = strings.Trim(host, "[]")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func isPublicAuthenticatedDiscoveryRoute(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := r.URL.Path
	if p == "/" || p == "/index.html" ||
		strings.HasPrefix(p, "/css/") ||
		strings.HasPrefix(p, "/js/") ||
		strings.HasPrefix(p, "/wasm/") ||
		strings.HasPrefix(p, "/assets/") ||
		p == "/api/auth/session" {
		return true
	}
	switch p {
	case "/api/system/health",
		"/api/system/diagnostics",
		"/api/system/notices",
		"/api/agent/v1/discovery",
		"/api/agent/v1/openapi.json",
		"/api/agent/v1/storage/status",
		"/api/agent/v1/applets",
		"/api/workflow/v1/capabilities",
		"/api/workflow/v1/schemas",
		"/api/workflow/v1/skills",
		"/api/workflow/v1/examples":
		return true
	}
	if strings.HasPrefix(p, "/api/agent/v1/skill/") ||
		strings.HasPrefix(p, "/api/agent/v1/applets/") ||
		strings.HasPrefix(p, "/api/workflow/v1/schemas/") ||
		strings.HasPrefix(p, "/api/workflow/v1/skills/") {
		return true
	}
	return false
}

// ValidateAccessPolicy validates an AccessPolicyConfig and returns its normalized form.
// Empty mode normalizes to "authenticated" (fail-closed default on non-loopback).
func ValidateAccessPolicy(policy AccessPolicyConfig) (AccessPolicyConfig, error) {
	norm := normalizeAccessPolicy(policy)
	switch norm.Mode {
	case "authenticated", "localhost_only", "public_unauthenticated":
	case "cidr_allowlist":
		prefixes, err := parseCIDRorIPList(norm.AllowedCIDRs, "allowed_cidrs")
		if err != nil {
			return norm, fmt.Errorf("invalid access_policy CIDR: %w", err)
		}
		if len(prefixes) == 0 {
			return norm, fmt.Errorf("access_policy mode cidr_allowlist requires at least one valid entry in allowed_cidrs")
		}
	default:
		return norm, fmt.Errorf("unsupported access_policy mode %q", policy.Mode)
	}
	trust, err := compileProxyTrust(norm)
	if err != nil {
		return norm, err
	}
	norm.SessionTTLHours = trust.sessionTTLHours
	norm.SessionIdleMins = trust.sessionIdleMins
	return norm, nil
}

// normalizeAccessPolicy ensures empty mode defaults consistently to "authenticated"
// across production startup, discovery reporting, and access-policy test handlers.
func normalizeAccessPolicy(policy AccessPolicyConfig) AccessPolicyConfig {
	out := policy
	out.Mode = strings.ToLower(strings.TrimSpace(out.Mode))
	if out.Mode == "" {
		out.Mode = "authenticated"
	}
	return out
}

// requiredScopeForRoute maps HTTP routes to their least-privilege Bearer permission scope.
// Crucially, legacy project CRUD aliases (/api/export/projects*) map to ScopeDiscover/ScopeModify
// rather than ScopeArtifact (INT-002), and /api/export/cancel maps to ScopeExecute.
func requiredScopeForRoute(r *http.Request) enginewf.PermissionScope {
	p := strings.TrimRight(r.URL.Path, "/")
	if p == "" {
		p = "/"
	}
	isRead := r.Method == http.MethodGet || r.Method == http.MethodHead

	if strings.HasPrefix(p, "/api/export/projects") {
		if isRead {
			return enginewf.ScopeDiscover
		}
		return enginewf.ScopeModify
	}
	if p == "/api/export/cancel" || (strings.HasPrefix(p, "/api/agent/v1/applets/") && strings.HasSuffix(p, "/invoke")) {
		return enginewf.ScopeExecute
	}
	if strings.HasPrefix(p, "/api/agent/v1/applets/") && (strings.HasSuffix(p, "/validate") || strings.HasSuffix(p, "/preview")) {
		return enginewf.ScopeValidate
	}
	if strings.HasPrefix(p, "/api/agent/v1/export") ||
		strings.HasPrefix(p, "/api/agent/v1/temp/") ||
		p == "/api/export" ||
		p == "/api/export/progress" ||
		p == "/api/export/bundle" ||
		p == "/api/export/audio/inspect" ||
		p == "/api/export/sva" ||
		p == "/api/projects/export-sva" ||
		p == "/api/export/widget-package" {
		return enginewf.ScopeArtifact
	}
	if isRead {
		return enginewf.ScopeDiscover
	}
	return enginewf.ScopeModify
}

// wrapAccessPolicy enforces ServerConfig.AccessPolicy (localhost_only, cidr_allowlist,
// authenticated, or public_unauthenticated) at the HTTP server boundary along with
// explicit trusted-proxy validation and optional browser Studio session enforcement.
func wrapAccessPolicy(next http.Handler, policy AccessPolicyConfig, wfState *workflowAPIState) (http.Handler, error) {
	var studioAuth *studioSessionManager
	if wfState != nil {
		studioAuth = wfState.studioAuth
	}
	return wrapAccessPolicyWithAuth(next, policy, wfState, studioAuth)
}

func wrapAccessPolicyWithAuth(next http.Handler, policy AccessPolicyConfig, wfState *workflowAPIState, studioAuth *studioSessionManager) (http.Handler, error) {
	policy, err := ValidateAccessPolicy(policy)
	if err != nil {
		return nil, err
	}
	mode := policy.Mode

	trust, err := compileProxyTrust(policy)
	if err != nil {
		return nil, err
	}

	var prefixes []netip.Prefix
	if mode == "cidr_allowlist" {
		prefixes, err = parseCIDRorIPList(policy.AllowedCIDRs, "allowed_cidrs")
		if err != nil {
			return nil, err
		}
	}

	authorizeBearer := func(w http.ResponseWriter, r *http.Request) bool {
		// Workflow & MCP endpoints perform their own fine-grained Bearer scope authorization
		if strings.HasPrefix(r.URL.Path, "/api/workflow/v1/") || r.URL.Path == "/api/agent/v1/mcp" {
			next.ServeHTTP(w, r)
			return true
		}
		requiredScope := requiredScopeForRoute(r)
		if wfState == nil || !wfState.authorize(w, r, requiredScope) {
			return true
		}
		next.ServeHTTP(w, r)
		return true
	}

	tryAuthorizeBrowser := func(w http.ResponseWriter, r *http.Request) (handled bool) {
		if studioAuth == nil {
			return false
		}
		ident, ok := studioAuth.authenticateRequest(r)
		if !ok {
			return false
		}
		allowed, bearerOnly, forbiddenMsg := isBrowserSessionRouteAllowed(r, ident.Role)
		if !allowed {
			if bearerOnly {
				writeWFError(w, http.StatusUnauthorized, "UNAUTHORIZED", forbiddenMsg)
				return true
			}
			writeWFError(w, http.StatusForbidden, "ACCESS_POLICY_DENIED", forbiddenMsg)
			return true
		}
		if okMut, code, errCode, errMsg := studioAuth.verifyBrowserMutation(r, ident); !okMut {
			writeWFError(w, code, errCode, errMsg)
			return true
		}
		next.ServeHTTP(w, r)
		return true
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pctx := buildProxyContext(r, trust)
		r = withProxyContext(r, pctx)

		if shouldSetNoStoreHeader(r.URL.Path) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Pragma", "no-cache")
		}

		// Fail closed whenever a trusted proxy sends malformed or conflicting forwarding headers.
		if pctx.ForwardingConflict {
			writeWFError(w, http.StatusBadRequest, "INVALID_PROXY_HEADERS", "Conflicting or malformed reverse-proxy forwarding headers: "+pctx.ConflictReason)
			return
		}

		// Rate-limit non-loopback public API discovery & diagnostic endpoints so unauthenticated external callers cannot flood them.
		if strings.HasPrefix(r.URL.Path, "/api/") && !isDirectLoopbackRequest(r) && isPublicAuthenticatedDiscoveryRoute(r) {
			if wfState != nil && wfState.rateLimiter != nil && !wfState.rateLimiter.enforceHTTP(w, r) {
				return
			}
		}

		if mode == "public_unauthenticated" {
			if r.URL.Path == "/api/ai/config" && r.Method != http.MethodGet && r.Method != http.MethodHead && !isDirectLoopbackRequest(r) && !policy.AllowLanAIConfig {
				if wfState == nil || !wfState.authorize(w, r, enginewf.ScopeModify) {
					return
				}
			}
			next.ServeHTTP(w, r)
			return
		}

		switch mode {
		case "localhost_only":
			if !isDirectLoopbackRequest(r) {
				writeWFError(w, http.StatusForbidden, "ACCESS_POLICY_DENIED", "Server access_policy is localhost_only; direct loopback access required")
				return
			}
			next.ServeHTTP(w, r)
			return

		case "cidr_allowlist":
			if isDirectLoopbackRequest(r) {
				next.ServeHTTP(w, r)
				return
			}
			if isAuthPublicRoute(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			isProxied := pctx.FromTrustedProxy || pctx.HasForwardingHeaders
			allowedCIDR := false
			if !isProxied && pctx.PeerIPValid && peerInPrefixes(pctx.PeerIP, prefixes) {
				allowedCIDR = true
			}
			if allowedCIDR {
				// Distinguish normal LAN Studio editing from privileged AI provider/credential reconfiguration:
				// POST /api/ai/config requires Bearer workflow:modify unless allow_lan_ai_config is explicitly enabled.
				if r.URL.Path == "/api/ai/config" && r.Method != http.MethodGet && r.Method != http.MethodHead && !policy.AllowLanAIConfig {
					if wfState == nil || !wfState.authorize(w, r, enginewf.ScopeModify) {
						return
					}
				}
				next.ServeHTTP(w, r)
				return
			}
			// Explicit Bearer authentication always takes precedence for external AI agents/CLI tools.
			if strings.TrimSpace(r.Header.Get("Authorization")) != "" {
				authorizeBearer(w, r)
				return
			}
			// Read-only Studio assets, discovery, OpenAPI, skill downloads & health remain reachable behind a proxy.
			if isPublicAuthenticatedDiscoveryRoute(r) {
				next.ServeHTTP(w, r)
				return
			}
			// Authenticated browser Studio session (cookie+CSRF or verified trusted_proxy_auth).
			if tryAuthorizeBrowser(w, r) {
				return
			}
			if isProxied {
				writeWFError(w, http.StatusForbidden, "ACCESS_POLICY_DENIED", "Proxied requests cannot inherit cidr_allowlist trust; Bearer authentication or Studio login required")
				return
			}
			writeWFError(w, http.StatusForbidden, "ACCESS_POLICY_DENIED", "Client IP is not permitted by server access_policy cidr_allowlist")
			return

		case "authenticated":
			if isDirectLoopbackRequest(r) || isPublicAuthenticatedDiscoveryRoute(r) || isAuthPublicRoute(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			if strings.TrimSpace(r.Header.Get("Authorization")) != "" {
				authorizeBearer(w, r)
				return
			}
			if tryAuthorizeBrowser(w, r) {
				return
			}
			authorizeBearer(w, r)
			return
		}
	}), nil
}

// NewAccessPolicyHandlerForTest constructs an http.Handler wrapped with wrapAccessPolicy
// for security and access-policy verification tests.
func NewAccessPolicyHandlerForTest(cfg ServerConfig, maxReq int, window time.Duration) (http.Handler, *workflowAPIState, error) {
	normPolicy, err := ValidateAccessPolicy(cfg.AccessPolicy)
	if err != nil {
		return nil, nil, err
	}
	trust, err := compileProxyTrust(normPolicy)
	if err != nil {
		return nil, nil, err
	}
	var allowedPrefixes []netip.Prefix
	if normPolicy.Mode == "cidr_allowlist" {
		allowedPrefixes, err = parseCIDRorIPList(normPolicy.AllowedCIDRs, "allowed_cidrs")
		if err != nil {
			return nil, nil, err
		}
	}

	mux := http.NewServeMux()
	wfState := newWorkflowAPIStateWithRateLimit(cfg, maxReq, window)
	wfState.studioAuth = newStudioSessionManager(cfg, normPolicy, trust)

	storage := NewOutputStorageManager(cfg.OutputStorage, cfg.CacheDir)
	storage.RestrictProtectedDirectories(cfg.DataDir, filepath.Dir(cfg.ConfigPath))
	registerStudioAuthRoutes(mux, wfState.studioAuth, normPolicy, allowedPrefixes)
	registerWorkflowRoutesWithState(mux, cfg, wfState)
	registerAgentRoutes(mux, cfg, wfState, storage)
	registerAIRoutesWithLimiter(mux, cfg, wfState.rateLimiter)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!DOCTYPE html><html><head><title>SVG Animator Studio</title></head><body></body></html>"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/js/") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write([]byte("// static js stub\n"))
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/api/system/health", func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"status":  "ok",
			"app":     appruntime.AppSlug,
			"mode":    cfg.Mode,
			"version": cfg.Version,
		}
		if isDirectLoopbackRequest(r) {
			resp["pid"] = os.Getpid()
		}
		writeWFJSON(w, http.StatusOK, resp)
	})
	mux.HandleFunc("/api/system/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		diag := appruntime.DiscoverDependencies(r.Context())
		if !isDirectLoopbackRequest(r) {
			diag.Browser.Path = ""
			diag.FFmpeg.Path = ""
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version":      cfg.Version,
			"browser":      diag.Browser,
			"ffmpeg":       diag.FFmpeg,
			"mediaReady":   diag.MediaReady,
			"capabilities": diag.Capabilities,
		})
	})
	mux.HandleFunc("/api/system/notices", func(w http.ResponseWriter, r *http.Request) {
		writeWFJSON(w, http.StatusOK, map[string]any{"notices": []string{}})
	})
	mux.HandleFunc("/api/projects", handleProjectsList)
	mux.HandleFunc("/api/projects/get", handleProjectGet)
	mux.HandleFunc("/api/projects/save", handleProjectSave)
	mux.HandleFunc("/api/projects/delete", handleProjectDelete)
	mux.HandleFunc("/api/projects/export-sva", handleExportSVA)
	mux.HandleFunc("/api/export/sva", handleExportSVA)
	mux.HandleFunc("/api/export/progress", handleExportProgress)
	mux.HandleFunc("/api/export/bundle", handleExportBundle)
	mux.HandleFunc("/api/export/projects", handleProjectsList)
	mux.HandleFunc("/api/export/projects/get", handleProjectGet)
	mux.HandleFunc("/api/export/projects/save", handleProjectSave)
	mux.HandleFunc("/api/export/projects/delete", handleProjectDelete)
	mux.HandleFunc("/api/export/cancel", handleExportCancel)
	mux.HandleFunc("/api/components", handleComponentsList)
	mux.HandleFunc("/api/components/save", handleComponentSave)
	mux.HandleFunc("/api/components/delete", handleComponentDelete)
	mux.HandleFunc("/api/recovery-draft", handleRecoveryDraft)
	mux.HandleFunc("/api/export/widget-package", handleExportWidgetPackage)
	h, err := wrapAccessPolicyWithAuth(mux, normPolicy, wfState, wfState.studioAuth)
	if err != nil {
		return nil, nil, err
	}
	return h, wfState, nil
}
