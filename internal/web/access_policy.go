package web

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func hasProxyForwardingHeaders(r *http.Request) bool {
	if r == nil {
		return false
	}
	return strings.TrimSpace(r.Header.Get("X-Forwarded-For")) != "" ||
		strings.TrimSpace(r.Header.Get("X-Real-IP")) != "" ||
		strings.TrimSpace(r.Header.Get("Forwarded")) != ""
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
// the HTTP Host header targets loopback, and no reverse-proxy forwarding headers are present.
func isDirectLoopbackRequest(r *http.Request) bool {
	if r == nil {
		return false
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
		strings.HasPrefix(p, "/assets/") {
		return true
	}
	switch p {
	case "/api/system/health",
		"/api/system/diagnostics",
		"/api/agent/v1/discovery",
		"/api/agent/v1/openapi.json",
		"/api/workflow/v1/capabilities",
		"/api/workflow/v1/skills",
		"/api/workflow/v1/examples":
		return true
	}
	if strings.HasPrefix(p, "/api/agent/v1/skill/") || strings.HasPrefix(p, "/api/workflow/v1/schemas/") {
		return true
	}
	return false
}

// wrapAccessPolicy enforces ServerConfig.AccessPolicy (localhost_only, cidr_allowlist,
// authenticated, or public_unauthenticated) at the HTTP server boundary.
func wrapAccessPolicy(next http.Handler, policy AccessPolicyConfig, wfState *workflowAPIState) (http.Handler, error) {
	mode := strings.ToLower(strings.TrimSpace(policy.Mode))
	if mode == "" || mode == "public_unauthenticated" {
		return next, nil
	}

	var prefixes []netip.Prefix
	if mode == "cidr_allowlist" {
		if len(policy.AllowedCIDRs) == 0 {
			return nil, fmt.Errorf("access_policy mode cidr_allowlist requires at least one entry in allowed_cidrs")
		}
		for _, raw := range policy.AllowedCIDRs {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			pfx, err := netip.ParsePrefix(raw)
			if err != nil {
				// Also accept a bare IP address by converting to /32 or /128
				if addr, aerr := netip.ParseAddr(raw); aerr == nil {
					addr = addr.Unmap()
					pfx = netip.PrefixFrom(addr, addr.BitLen())
				} else {
					return nil, fmt.Errorf("invalid access_policy CIDR %q: %w", raw, err)
				}
			}
			prefixes = append(prefixes, pfx)
		}
		if len(prefixes) == 0 {
			return nil, fmt.Errorf("access_policy mode cidr_allowlist requires at least one valid CIDR")
		}
	} else if mode != "localhost_only" && mode != "authenticated" {
		return nil, fmt.Errorf("unsupported access_policy mode %q", policy.Mode)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			peerIP, ok := parseRemoteAddrIP(r.RemoteAddr)
			if !ok {
				writeWFError(w, http.StatusForbidden, "ACCESS_POLICY_DENIED", "Unable to verify client IP against cidr_allowlist")
				return
			}
			allowed := false
			for _, pfx := range prefixes {
				if pfx.Contains(peerIP) {
					allowed = true
					break
				}
			}
			if !allowed {
				writeWFError(w, http.StatusForbidden, "ACCESS_POLICY_DENIED", "Client IP is not permitted by server access_policy cidr_allowlist")
				return
			}
			next.ServeHTTP(w, r)
			return

		case "authenticated":
			if isDirectLoopbackRequest(r) || isPublicAuthenticatedDiscoveryRoute(r) {
				next.ServeHTTP(w, r)
				return
			}
			// Workflow & MCP endpoints perform their own fine-grained Bearer scope authorization
			if strings.HasPrefix(r.URL.Path, "/api/workflow/v1/") || r.URL.Path == "/api/agent/v1/mcp" {
				next.ServeHTTP(w, r)
				return
			}
			requiredScope := enginewf.ScopeDiscover
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				requiredScope = enginewf.ScopeModify
			}
			if strings.HasPrefix(r.URL.Path, "/api/agent/v1/export") || strings.HasPrefix(r.URL.Path, "/api/agent/v1/temp/") || strings.HasPrefix(r.URL.Path, "/api/export") {
				requiredScope = enginewf.ScopeArtifact
			}
			if wfState == nil || !wfState.authorize(w, r, requiredScope) {
				return
			}
			next.ServeHTTP(w, r)
			return
		}
	}), nil
}

// NewAccessPolicyHandlerForTest constructs an http.Handler wrapped with wrapAccessPolicy
// for security and access-policy verification tests.
func NewAccessPolicyHandlerForTest(cfg ServerConfig, maxReq int, window time.Duration) (http.Handler, *workflowAPIState, error) {
	mux := http.NewServeMux()
	wfState := newWorkflowAPIStateWithRateLimit(cfg, maxReq, window)
	storage := NewOutputStorageManager(cfg.OutputStorage, cfg.CacheDir)
	registerWorkflowRoutesWithState(mux, cfg, wfState)
	registerAgentRoutes(mux, cfg, wfState, storage)
	registerAIRoutesWithLimiter(mux, cfg, wfState.rateLimiter)
	mux.HandleFunc("/api/projects", handleProjectsList)
	mux.HandleFunc("/api/projects/save", handleProjectSave)
	mux.HandleFunc("/api/projects/delete", handleProjectDelete)
	mux.HandleFunc("/api/components/save", handleComponentSave)
	mux.HandleFunc("/api/components/delete", handleComponentDelete)
	mux.HandleFunc("/api/recovery-draft", handleRecoveryDraft)
	mux.HandleFunc("/api/export/widget-package", handleExportWidgetPackage)
	h, err := wrapAccessPolicy(mux, cfg.AccessPolicy, wfState)
	if err != nil {
		return nil, nil, err
	}
	return h, wfState, nil
}
