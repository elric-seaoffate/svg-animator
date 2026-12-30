package web

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

type proxyContextKey struct{}

// RequestProxyContext carries validated peer, proxy-chain, scheme, and host metadata
// for the current HTTP request. Untrusted forwarding headers never populate trusted fields.
type RequestProxyContext struct {
	PeerIP                 netip.Addr
	PeerIPValid            bool
	FromTrustedProxy       bool
	HasForwardingHeaders   bool
	ClientIP               netip.Addr
	ClientIPValid          bool
	ForwardingConflict     bool
	ConflictReason         string
	EffectiveScheme        string
	EffectiveHost          string
	AllowedExternalOrigins map[string]bool
}

type compiledProxyTrust struct {
	trustedPrefixes []netip.Prefix
	externalOrigins map[string]bool
	proxyAuth       TrustedProxyAuthConfig
	sessionTTLHours int
	sessionIdleMins int
}

func parseCIDRorIPList(rawList []string, fieldName string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(rawList))
	for _, raw := range rawList {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(trimmed); err == nil {
			addr := pfx.Addr()
			if addr.Is4In6() {
				bits := pfx.Bits() - 96
				if bits < 0 {
					bits = 0
				}
				pfx = netip.PrefixFrom(addr.Unmap(), bits)
			}
			prefixes = append(prefixes, pfx.Masked())
			continue
		}
		if addr, err := netip.ParseAddr(trimmed); err == nil {
			addr = addr.Unmap()
			prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
			continue
		}
		return nil, fmt.Errorf("invalid %s entry %q: expected IP or CIDR", fieldName, raw)
	}
	return prefixes, nil
}

func normalizeExternalOrigin(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	trimmed = strings.TrimRight(trimmed, "/")
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid external_origins entry %q: %w", raw, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("invalid external_origins entry %q: scheme must be http or https", raw)
	}
	if u.User != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid external_origins entry %q: expected scheme://host[:port] with no path or query", raw)
	}
	host := strings.ToLower(u.Host)
	if (scheme == "https" && u.Port() == "443") || (scheme == "http" && u.Port() == "80") {
		h := strings.ToLower(u.Hostname())
		if strings.Contains(h, ":") {
			host = "[" + h + "]"
		} else {
			host = h
		}
	}
	return scheme + "://" + host, nil
}

func isValidHeaderName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func isValidEnvVarName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

func compileProxyTrust(policy AccessPolicyConfig) (*compiledProxyTrust, error) {
	trustedPrefixes, err := parseCIDRorIPList(policy.TrustedProxies, "trusted_proxies")
	if err != nil {
		return nil, err
	}

	origins := make(map[string]bool)
	for _, raw := range policy.ExternalOrigins {
		norm, oerr := normalizeExternalOrigin(raw)
		if oerr != nil {
			return nil, oerr
		}
		if norm != "" {
			origins[norm] = true
		}
	}

	auth := policy.TrustedProxyAuth
	auth.UserHeader = strings.TrimSpace(auth.UserHeader)
	auth.SharedSecretHeader = strings.TrimSpace(auth.SharedSecretHeader)
	auth.SharedSecretEnv = strings.TrimSpace(auth.SharedSecretEnv)
	if auth.Enabled {
		if len(trustedPrefixes) == 0 {
			return nil, fmt.Errorf("access_policy.trusted_proxy_auth cannot be enabled without at least one entry in trusted_proxies")
		}
		if !isValidHeaderName(auth.UserHeader) {
			return nil, fmt.Errorf("access_policy.trusted_proxy_auth requires a valid user_header")
		}
		if (auth.SharedSecretHeader != "") != (auth.SharedSecretEnv != "") {
			return nil, fmt.Errorf("access_policy.trusted_proxy_auth requires both shared_secret_header and shared_secret_env when either is set")
		}
		if auth.SharedSecretHeader != "" && !isValidHeaderName(auth.SharedSecretHeader) {
			return nil, fmt.Errorf("access_policy.trusted_proxy_auth invalid shared_secret_header %q", auth.SharedSecretHeader)
		}
		if auth.SharedSecretEnv != "" && !isValidEnvVarName(auth.SharedSecretEnv) {
			return nil, fmt.Errorf("access_policy.trusted_proxy_auth invalid shared_secret_env %q", auth.SharedSecretEnv)
		}
	}

	ttlHours := policy.SessionTTLHours
	if ttlHours < 0 || ttlHours > 72 {
		return nil, fmt.Errorf("access_policy.session_ttl_hours must be between 1 and 72 (got %d)", ttlHours)
	}
	if ttlHours == 0 {
		ttlHours = 8
	}

	idleMins := policy.SessionIdleMins
	if idleMins < 0 || idleMins > 1440 {
		return nil, fmt.Errorf("access_policy.session_idle_minutes must be between 1 and 1440 (got %d)", idleMins)
	}
	if idleMins == 0 {
		idleMins = 120
	}

	return &compiledProxyTrust{
		trustedPrefixes: trustedPrefixes,
		externalOrigins: origins,
		proxyAuth:       auth,
		sessionTTLHours: ttlHours,
		sessionIdleMins: idleMins,
	}, nil
}

func (t *compiledProxyTrust) isTrustedAddr(addr netip.Addr) bool {
	if t == nil || !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	for _, pfx := range t.trustedPrefixes {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

func withProxyContext(r *http.Request, pctx RequestProxyContext) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), proxyContextKey{}, pctx))
}

func proxyContextFromRequest(r *http.Request) (RequestProxyContext, bool) {
	if r == nil {
		return RequestProxyContext{}, false
	}
	pctx, ok := r.Context().Value(proxyContextKey{}).(RequestProxyContext)
	return pctx, ok
}

func parseIPTokenStrict(raw string) (netip.Addr, bool) {
	tok := strings.TrimSpace(raw)
	if tok == "" || strings.ContainsAny(tok, "\"' \t\r\n") {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(tok); err == nil {
		return addr.Unmap(), true
	}
	if host, _, err := net.SplitHostPort(tok); err == nil {
		host = strings.Trim(host, "[]")
		if addr, aerr := netip.ParseAddr(host); aerr == nil {
			return addr.Unmap(), true
		}
	}
	return netip.Addr{}, false
}

func parseForwardedAddrToken(raw string) (netip.Addr, bool) {
	tok := strings.TrimSpace(raw)
	if len(tok) >= 2 && tok[0] == '"' && tok[len(tok)-1] == '"' {
		tok = tok[1 : len(tok)-1]
	}
	if tok == "" || strings.HasPrefix(tok, "_") || strings.EqualFold(tok, "unknown") {
		return netip.Addr{}, false
	}
	if strings.HasPrefix(tok, "[") {
		if host, _, err := net.SplitHostPort(tok); err == nil {
			tok = host
		}
		tok = strings.Trim(tok, "[]")
	}
	return parseIPTokenStrict(tok)
}

func isValidForwardedHost(raw string) (string, bool) {
	tok := strings.TrimSpace(raw)
	if len(tok) >= 2 && tok[0] == '"' && tok[len(tok)-1] == '"' {
		tok = tok[1 : len(tok)-1]
	}
	if tok == "" || len(tok) > 255 || strings.ContainsAny(tok, " \t\r\n/@\\?#") {
		return "", false
	}
	u, err := url.Parse("http://" + tok)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" {
		return "", false
	}
	return strings.ToLower(u.Host), true
}

func splitForwardedElements(raw string) []string {
	var out []string
	var cur strings.Builder
	inQuotes := false
	escaped := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' && inQuotes {
			cur.WriteByte(c)
			escaped = true
			continue
		}
		if c == '"' {
			inQuotes = !inQuotes
			cur.WriteByte(c)
			continue
		}
		if c == ',' && !inQuotes {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	out = append(out, cur.String())
	return out
}

func splitForwardedParams(elem string) []string {
	var out []string
	var cur strings.Builder
	inQuotes := false
	escaped := false
	for i := 0; i < len(elem); i++ {
		c := elem[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' && inQuotes {
			cur.WriteByte(c)
			escaped = true
			continue
		}
		if c == '"' {
			inQuotes = !inQuotes
			cur.WriteByte(c)
			continue
		}
		if c == ';' && !inQuotes {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	out = append(out, cur.String())
	return out
}

func unquoteRFC7239(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		v = v[1 : len(v)-1]
	}
	return v
}

func buildProxyContext(r *http.Request, trust *compiledProxyTrust) RequestProxyContext {
	pctx := RequestProxyContext{
		HasForwardingHeaders: hasProxyForwardingHeaders(r),
		EffectiveScheme:      "http",
	}
	if r == nil {
		return pctx
	}
	if r.TLS != nil {
		pctx.EffectiveScheme = "https"
	}
	pctx.EffectiveHost = strings.TrimSpace(r.Host)
	if trust != nil && len(trust.externalOrigins) > 0 {
		pctx.AllowedExternalOrigins = trust.externalOrigins
	}

	peerIP, peerOK := parseRemoteAddrIP(r.RemoteAddr)
	pctx.PeerIP = peerIP
	pctx.PeerIPValid = peerOK
	if !peerOK || trust == nil || !trust.isTrustedAddr(peerIP) {
		return pctx
	}
	pctx.FromTrustedProxy = true

	// Parse X-Forwarded-For right-to-left peeling trusted proxy hops.
	var xffHops []netip.Addr
	var xffPresent bool
	for _, hdr := range r.Header.Values("X-Forwarded-For") {
		xffPresent = true
		parts := strings.Split(hdr, ",")
		for _, part := range parts {
			ip, ok := parseIPTokenStrict(part)
			if !ok {
				pctx.ForwardingConflict = true
				pctx.ConflictReason = "malformed X-Forwarded-For IP entry"
				return pctx
			}
			xffHops = append(xffHops, ip)
		}
	}
	var xffClient netip.Addr
	var xffClientValid bool
	if xffPresent {
		for i := len(xffHops) - 1; i >= 0; i-- {
			if !trust.isTrustedAddr(xffHops[i]) {
				xffClient = xffHops[i]
				xffClientValid = true
				break
			}
		}
	}

	// Parse RFC 7239 Forwarded headers.
	var fwdHops []netip.Addr
	var fwdForPresent bool
	var fwdProto string
	var fwdHost string
	for _, hdr := range r.Header.Values("Forwarded") {
		for _, elem := range splitForwardedElements(hdr) {
			if strings.TrimSpace(elem) == "" {
				continue
			}
			for _, param := range splitForwardedParams(elem) {
				kv := strings.SplitN(param, "=", 2)
				if len(kv) != 2 {
					continue
				}
				key := strings.ToLower(strings.TrimSpace(kv[0]))
				val := strings.TrimSpace(kv[1])
				switch key {
				case "for":
					fwdForPresent = true
					ip, ok := parseForwardedAddrToken(val)
					if !ok {
						pctx.ForwardingConflict = true
						pctx.ConflictReason = "malformed Forwarded for= entry"
						return pctx
					}
					fwdHops = append(fwdHops, ip)
				case "proto":
					p := strings.ToLower(unquoteRFC7239(val))
					if p != "http" && p != "https" {
						pctx.ForwardingConflict = true
						pctx.ConflictReason = "invalid Forwarded proto= value"
						return pctx
					}
					if fwdProto != "" && fwdProto != p {
						pctx.ForwardingConflict = true
						pctx.ConflictReason = "conflicting Forwarded proto= headers"
						return pctx
					}
					fwdProto = p
				case "host":
					h, ok := isValidForwardedHost(val)
					if !ok {
						pctx.ForwardingConflict = true
						pctx.ConflictReason = "invalid Forwarded host= value"
						return pctx
					}
					if fwdHost != "" && !strings.EqualFold(fwdHost, h) {
						pctx.ForwardingConflict = true
						pctx.ConflictReason = "conflicting Forwarded host= headers"
						return pctx
					}
					fwdHost = h
				}
			}
		}
	}
	var fwdClient netip.Addr
	var fwdClientValid bool
	if fwdForPresent {
		for i := len(fwdHops) - 1; i >= 0; i-- {
			if !trust.isTrustedAddr(fwdHops[i]) {
				fwdClient = fwdHops[i]
				fwdClientValid = true
				break
			}
		}
	}

	// Parse X-Real-IP headers.
	var realIP netip.Addr
	var realIPValid bool
	for _, hdr := range r.Header.Values("X-Real-IP") {
		ip, ok := parseIPTokenStrict(hdr)
		if !ok {
			pctx.ForwardingConflict = true
			pctx.ConflictReason = "malformed X-Real-IP header"
			return pctx
		}
		if realIPValid && realIP != ip {
			pctx.ForwardingConflict = true
			pctx.ConflictReason = "conflicting duplicate X-Real-IP headers"
			return pctx
		}
		realIP = ip
		realIPValid = true
	}

	// Reconcile client IP across forwarding headers.
	if xffPresent && fwdForPresent {
		if xffClientValid != fwdClientValid || (xffClientValid && xffClient != fwdClient) {
			pctx.ForwardingConflict = true
			pctx.ConflictReason = "conflicting X-Forwarded-For and Forwarded headers"
			return pctx
		}
	}
	if xffClientValid {
		pctx.ClientIP = xffClient
		pctx.ClientIPValid = true
	} else if fwdClientValid {
		pctx.ClientIP = fwdClient
		pctx.ClientIPValid = true
	} else if realIPValid && !trust.isTrustedAddr(realIP) {
		pctx.ClientIP = realIP
		pctx.ClientIPValid = true
	}

	if realIPValid && pctx.ClientIPValid && !trust.isTrustedAddr(realIP) && realIP != pctx.ClientIP {
		pctx.ForwardingConflict = true
		pctx.ConflictReason = "conflicting X-Real-IP and forwarding chain client IP"
		pctx.ClientIPValid = false
		return pctx
	}

	// Validate X-Forwarded-Proto against Forwarded proto=.
	var xfp string
	for _, hdr := range r.Header.Values("X-Forwarded-Proto") {
		for _, part := range strings.Split(hdr, ",") {
			p := strings.ToLower(strings.TrimSpace(part))
			if p != "http" && p != "https" {
				pctx.ForwardingConflict = true
				pctx.ConflictReason = "invalid X-Forwarded-Proto value"
				return pctx
			}
			if xfp != "" && xfp != p {
				pctx.ForwardingConflict = true
				pctx.ConflictReason = "conflicting X-Forwarded-Proto values"
				return pctx
			}
			xfp = p
		}
	}
	if xfp != "" && fwdProto != "" && xfp != fwdProto {
		pctx.ForwardingConflict = true
		pctx.ConflictReason = "conflicting X-Forwarded-Proto and Forwarded proto= headers"
		return pctx
	}
	if r.TLS == nil {
		if xfp != "" {
			pctx.EffectiveScheme = xfp
		} else if fwdProto != "" {
			pctx.EffectiveScheme = fwdProto
		}
	}

	// Validate X-Forwarded-Host against Forwarded host=.
	var xfh string
	for _, hdr := range r.Header.Values("X-Forwarded-Host") {
		for _, part := range strings.Split(hdr, ",") {
			h, ok := isValidForwardedHost(part)
			if !ok {
				pctx.ForwardingConflict = true
				pctx.ConflictReason = "invalid X-Forwarded-Host value"
				return pctx
			}
			if xfh != "" && !strings.EqualFold(xfh, h) {
				pctx.ForwardingConflict = true
				pctx.ConflictReason = "conflicting X-Forwarded-Host values"
				return pctx
			}
			xfh = h
		}
	}
	if xfh != "" && fwdHost != "" && !strings.EqualFold(xfh, fwdHost) {
		pctx.ForwardingConflict = true
		pctx.ConflictReason = "conflicting X-Forwarded-Host and Forwarded host= headers"
		return pctx
	}
	if xfh != "" {
		pctx.EffectiveHost = xfh
	} else if fwdHost != "" {
		pctx.EffectiveHost = fwdHost
	}

	return pctx
}

func isRequestHTTPS(r *http.Request) bool {
	if r != nil && r.TLS != nil {
		return true
	}
	if pctx, ok := proxyContextFromRequest(r); ok {
		return strings.EqualFold(pctx.EffectiveScheme, "https")
	}
	return false
}

func effectiveClientIPForRateLimit(r *http.Request) string {
	if pctx, ok := proxyContextFromRequest(r); ok {
		if pctx.FromTrustedProxy && pctx.ClientIPValid && !pctx.ForwardingConflict {
			return pctx.ClientIP.String()
		}
		if pctx.PeerIPValid {
			return pctx.PeerIP.String()
		}
	}
	if r == nil {
		return "unknown"
	}
	if ip, ok := parseRemoteAddrIP(r.RemoteAddr); ok {
		return ip.String()
	}
	host := strings.TrimSpace(r.RemoteAddr)
	if host == "" {
		return "unknown"
	}
	return host
}

func isSafeProxyUsername(name string) bool {
	if len(name) == 0 || len(name) > 128 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x21 || c == 0x7f {
			return false
		}
	}
	return true
}

func verifyTrustedProxyAuth(r *http.Request, trust *compiledProxyTrust) (string, bool) {
	if r == nil || trust == nil || !trust.proxyAuth.Enabled {
		return "", false
	}
	pctx, ok := proxyContextFromRequest(r)
	if !ok || !pctx.FromTrustedProxy || pctx.ForwardingConflict {
		return "", false
	}
	vals := r.Header.Values(trust.proxyAuth.UserHeader)
	if len(vals) != 1 {
		return "", false
	}
	user := strings.TrimSpace(vals[0])
	if !isSafeProxyUsername(user) {
		return "", false
	}
	if trust.proxyAuth.SharedSecretHeader != "" {
		expected := os.Getenv(trust.proxyAuth.SharedSecretEnv)
		if expected == "" {
			return "", false
		}
		gotVals := r.Header.Values(trust.proxyAuth.SharedSecretHeader)
		if len(gotVals) != 1 || subtle.ConstantTimeCompare([]byte(gotVals[0]), []byte(expected)) != 1 {
			return "", false
		}
	}
	if len(trust.proxyAuth.AllowedUsers) > 0 {
		matched := false
		for _, allowed := range trust.proxyAuth.AllowedUsers {
			if strings.EqualFold(strings.TrimSpace(allowed), user) {
				matched = true
				break
			}
		}
		if !matched {
			return "", false
		}
	}
	return user, true
}
