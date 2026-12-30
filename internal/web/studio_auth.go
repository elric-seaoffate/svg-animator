package web

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	studioSessionCookieName = "sva_studio_session"
	studioCSRFHeaderName    = "X-CSRF-Token"
	studioPBKDF2Iterations  = 600000
	studioPBKDF2KeyLen      = 32
	studioMaxSessions       = 512
	studioMinPasswordLen    = 10
	studioMaxPasswordLen    = 256
)

var (
	studioUsernameRe = regexp.MustCompile(`^[a-zA-Z0-9._@-]{2,64}$`)
	// Fixed dummy salt/hash used for constant-time PBKDF2 timing equalization on unknown usernames.
	studioDummySalt = []byte{0x41, 0x73, 0x76, 0x61, 0x2d, 0x64, 0x75, 0x6d, 0x6d, 0x79, 0x2d, 0x73, 0x61, 0x6c, 0x74, 0x31}
	studioDummyHash = make([]byte, studioPBKDF2KeyLen)
)

// StudioUserRecord stores one provisioned browser Studio user in studio_users.json.
type StudioUserRecord struct {
	Username     string    `json:"username"`
	Role         string    `json:"role"` // "editor" | "admin"
	PasswordHash string    `json:"passwordHash"`
	CreatedAt    time.Time `json:"createdAt"`
}

// StudioUserSummary omits password hashes for safe CLI/status listings.
type StudioUserSummary struct {
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type studioUsersFile struct {
	Version int                `json:"version"`
	Users   []StudioUserRecord `json:"users"`
}

// StudioUserStore manages file-backed Studio browser users with hot-reload on disk change.
type StudioUserStore struct {
	mu          sync.RWMutex
	path        string
	users       map[string]StudioUserRecord // lowercased username -> record
	lastModTime time.Time
	lastSize    int64
}

// NewStudioUserStore opens or initializes studio_users.json in the config directory.
func NewStudioUserStore(storePath string) (*StudioUserStore, error) {
	s := &StudioUserStore{
		path:  storePath,
		users: make(map[string]StudioUserRecord),
	}
	if err := s.reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func ValidateStudioUsername(username string) (string, error) {
	u := strings.TrimSpace(username)
	if !studioUsernameRe.MatchString(u) {
		return "", fmt.Errorf("invalid Studio username %q (allowed: 2-64 chars of a-z, A-Z, 0-9, ., _, @, -)", username)
	}
	return u, nil
}

func ValidateStudioRole(role string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == "" {
		r = "editor"
	}
	if r != "editor" && r != "admin" {
		return "", fmt.Errorf("invalid Studio user role %q (allowed: editor, admin)", role)
	}
	return r, nil
}

func hashStudioPassword(password string) (string, error) {
	if len(password) < studioMinPasswordLen || len(password) > studioMaxPasswordLen {
		return "", fmt.Errorf("password must be between %d and %d bytes", studioMinPasswordLen, studioMaxPasswordLen)
	}
	for i := 0; i < len(password); i++ {
		if password[i] == '\r' || password[i] == '\n' || password[i] == 0 {
			return "", errors.New("password cannot contain newlines or NUL bytes")
		}
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generating password salt: %w", err)
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, studioPBKDF2Iterations, studioPBKDF2KeyLen)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", studioPBKDF2Iterations, hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

func verifyStudioPasswordHash(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iters, err := strconv.Atoi(parts[1])
	if err != nil || iters < 100000 || iters > 5000000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) < 8 {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil || len(expected) < 16 {
		return false
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, iters, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(dk, expected) == 1
}

func (s *StudioUserStore) reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reloadLocked()
}

func (s *StudioUserStore) reloadIfChangedLocked() {
	if s == nil || s.path == "" {
		return
	}
	info, err := os.Stat(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.users = make(map[string]StudioUserRecord)
			s.lastModTime = time.Time{}
			s.lastSize = 0
		}
		return
	}
	if !info.ModTime().Equal(s.lastModTime) || info.Size() != s.lastSize {
		_ = s.reloadLocked()
	}
}

func (s *StudioUserStore) reloadLocked() error {
	info, err := os.Stat(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			s.users = make(map[string]StudioUserRecord)
			s.lastModTime = time.Time{}
			s.lastSize = 0
			return nil
		}
		return err
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(strings.TrimSpace(string(raw))) == 0 {
		s.users = make(map[string]StudioUserRecord)
		s.lastModTime = info.ModTime()
		s.lastSize = info.Size()
		return nil
	}
	var payload studioUsersFile
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("parsing studio users store %s: %w", s.path, err)
	}
	next := make(map[string]StudioUserRecord, len(payload.Users))
	for _, rec := range payload.Users {
		u := strings.ToLower(strings.TrimSpace(rec.Username))
		if u == "" {
			continue
		}
		next[u] = rec
	}
	s.users = next
	s.lastModTime = info.ModTime()
	s.lastSize = info.Size()
	return nil
}

func (s *StudioUserStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	payload := studioUsersFile{
		Version: 1,
		Users:   make([]StudioUserRecord, 0, len(s.users)),
	}
	for _, rec := range s.users {
		payload.Users = append(payload.Users, rec)
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmpFile, err := os.CreateTemp(filepath.Dir(s.path), ".studio_users.*.tmp")
	if err != nil {
		return err
	}
	tmp := tmpFile.Name()
	_ = tmpFile.Chmod(0o600)
	_, wErr := tmpFile.Write(data)
	cErr := tmpFile.Close()
	if wErr != nil || cErr != nil {
		_ = os.Remove(tmp)
		if wErr != nil {
			return wErr
		}
		return cErr
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if info, serr := os.Stat(s.path); serr == nil {
		s.lastModTime = info.ModTime()
		s.lastSize = info.Size()
	}
	return nil
}

// CreateUser provisions a new browser Studio user with PBKDF2-SHA256 hashed credentials.
func (s *StudioUserStore) CreateUser(username, password, role string) (StudioUserSummary, error) {
	cleanUser, err := ValidateStudioUsername(username)
	if err != nil {
		return StudioUserSummary{}, err
	}
	cleanRole, err := ValidateStudioRole(role)
	if err != nil {
		return StudioUserSummary{}, err
	}
	hash, err := hashStudioPassword(password)
	if err != nil {
		return StudioUserSummary{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	key := strings.ToLower(cleanUser)
	if _, exists := s.users[key]; exists {
		return StudioUserSummary{}, fmt.Errorf("Studio user %q already exists (delete first before recreating)", cleanUser)
	}
	rec := StudioUserRecord{
		Username:     cleanUser,
		Role:         cleanRole,
		PasswordHash: hash,
		CreatedAt:    time.Now().UTC(),
	}
	s.users[key] = rec
	if err := s.saveLocked(); err != nil {
		delete(s.users, key)
		return StudioUserSummary{}, err
	}
	return StudioUserSummary{
		Username:  rec.Username,
		Role:      rec.Role,
		CreatedAt: rec.CreatedAt,
	}, nil
}

// DeleteUser removes a browser Studio user by username.
func (s *StudioUserStore) DeleteUser(username string) error {
	cleanUser, err := ValidateStudioUsername(username)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	key := strings.ToLower(cleanUser)
	if _, exists := s.users[key]; !exists {
		return fmt.Errorf("Studio user %q not found", cleanUser)
	}
	prev := s.users[key]
	delete(s.users, key)
	if err := s.saveLocked(); err != nil {
		s.users[key] = prev
		return err
	}
	return nil
}

// ListUsers returns non-secret summaries of all provisioned Studio users.
func (s *StudioUserStore) ListUsers() []StudioUserSummary {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]StudioUserSummary, 0, len(s.users))
	for _, rec := range s.users {
		out = append(out, StudioUserSummary{
			Username:  rec.Username,
			Role:      rec.Role,
			CreatedAt: rec.CreatedAt,
		})
	}
	return out
}

func (s *StudioUserStore) HasUsers() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	return len(s.users) > 0
}

func (s *StudioUserStore) HasUser(username string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	_, ok := s.users[strings.ToLower(strings.TrimSpace(username))]
	return ok
}

// HasUserCached checks the in-memory user map without hitting the filesystem (safe inside hot rate-limiter eviction loops).
func (s *StudioUserStore) HasUserCached(username string) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.users[strings.ToLower(strings.TrimSpace(username))]
	return ok
}

func (s *StudioUserStore) RoleForUser(username string) (string, bool) {
	if s == nil {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	rec, ok := s.users[strings.ToLower(strings.TrimSpace(username))]
	if !ok {
		return "", false
	}
	role, err := ValidateStudioRole(rec.Role)
	if err != nil {
		return "editor", true
	}
	return role, true
}

func (s *StudioUserStore) VerifyCredentials(username, password string) (StudioUserRecord, bool) {
	if s == nil || len(password) == 0 || len(password) > studioMaxPasswordLen {
		return StudioUserRecord{}, false
	}
	cleanUser := strings.ToLower(strings.TrimSpace(username))

	s.mu.Lock()
	s.reloadIfChangedLocked()
	rec, exists := s.users[cleanUser]
	s.mu.Unlock()

	if !exists {
		// Equalize verification latency even when the username does not exist.
		dk, err := pbkdf2.Key(sha256.New, password, studioDummySalt, studioPBKDF2Iterations, studioPBKDF2KeyLen)
		if err == nil {
			_ = subtle.ConstantTimeCompare(dk, studioDummyHash)
		}
		return StudioUserRecord{}, false
	}
	if !verifyStudioPasswordHash(rec.PasswordHash, password) {
		return StudioUserRecord{}, false
	}
	return rec, true
}

type studioSession struct {
	ID          string
	CSRFToken   string
	Username    string
	Role        string
	CreatedAt   time.Time
	LastSeen    time.Time
	ExpiresAt   time.Time
	IdleTimeout time.Duration
}

type studioAuthIdentity struct {
	Authenticated bool
	AuthMethod    string // "session" | "proxy_auth"
	Username      string
	Role          string
	CSRFToken     string
}

type studioSessionManager struct {
	mu             sync.Mutex
	users          *StudioUserStore
	trust          *compiledProxyTrust
	policy         AccessPolicyConfig
	sessions       map[string]*studioSession
	loginLimiter   *APIRateLimiter
	ipLoginLimiter *APIRateLimiter
	ttl            time.Duration
	idleTimeout    time.Duration
}

func newStudioSessionManager(cfg ServerConfig, policy AccessPolicyConfig, trust *compiledProxyTrust) *studioSessionManager {
	cfgDir := resolveAIConfigDir(cfg)
	userStore, err := NewStudioUserStore(filepath.Join(cfgDir, "studio_users.json"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "[studio-auth] WARNING: failed to initialize studio user store: %v\n", err)
	}
	ttl := 8 * time.Hour
	idle := 120 * time.Minute
	if trust != nil {
		if trust.sessionTTLHours > 0 {
			ttl = time.Duration(trust.sessionTTLHours) * time.Hour
		}
		if trust.sessionIdleMins > 0 {
			idle = time.Duration(trust.sessionIdleMins) * time.Minute
		}
	}
	loginLim := NewAPIRateLimiter(10, 5*time.Minute)
	if userStore != nil {
		loginLim.isPinKey = func(k string) bool {
			if idx := strings.Index(k, "|user:"); idx >= 0 {
				return userStore.HasUserCached(k[idx+len("|user:"):])
			}
			return false
		}
	}
	return &studioSessionManager{
		users:          userStore,
		trust:          trust,
		policy:         policy,
		sessions:       make(map[string]*studioSession),
		loginLimiter:   loginLim,
		ipLoginLimiter: NewAPIRateLimiter(30, 5*time.Minute),
		ttl:            ttl,
		idleTimeout:    idle,
	}
}

func randomHexToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (m *studioSessionManager) createSession(username, role string) (*studioSession, error) {
	sid, err := randomHexToken(32)
	if err != nil {
		return nil, err
	}
	csrf, err := randomHexToken(32)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	sess := &studioSession{
		ID:          sid,
		CSRFToken:   csrf,
		Username:    username,
		Role:        role,
		CreatedAt:   now,
		LastSeen:    now,
		ExpiresAt:   now.Add(m.ttl),
		IdleTimeout: m.idleTimeout,
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked(now)
	const studioMaxSessionsPerUser = 16
	userCount := 0
	var oldestUserSID string
	var oldestUserSeen time.Time
	for id, s := range m.sessions {
		if strings.EqualFold(s.Username, username) {
			userCount++
			if oldestUserSID == "" || s.LastSeen.Before(oldestUserSeen) {
				oldestUserSID = id
				oldestUserSeen = s.LastSeen
			}
		}
	}
	if userCount >= studioMaxSessionsPerUser && oldestUserSID != "" {
		delete(m.sessions, oldestUserSID)
	}
	if len(m.sessions) >= studioMaxSessions {
		var oldestID string
		var oldestSeen time.Time
		for id, s := range m.sessions {
			if oldestID == "" || s.LastSeen.Before(oldestSeen) {
				oldestID = id
				oldestSeen = s.LastSeen
			}
		}
		if oldestID != "" {
			delete(m.sessions, oldestID)
		}
	}
	m.sessions[sid] = sess
	return sess, nil
}

func (m *studioSessionManager) pruneLocked(now time.Time) {
	for id, s := range m.sessions {
		if now.After(s.ExpiresAt) || now.Sub(s.LastSeen) > s.IdleTimeout {
			delete(m.sessions, id)
		}
	}
}

func (m *studioSessionManager) lookupSession(r *http.Request) (*studioSession, bool) {
	if m == nil || r == nil {
		return nil, false
	}
	cookie, err := r.Cookie(studioSessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return nil, false
	}
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked(now)
	sess, ok := m.sessions[cookie.Value]
	if !ok {
		return nil, false
	}
	if now.After(sess.ExpiresAt) || now.Sub(sess.LastSeen) > sess.IdleTimeout {
		delete(m.sessions, cookie.Value)
		return nil, false
	}
	if m.users != nil {
		liveRole, exists := m.users.RoleForUser(sess.Username)
		if !exists {
			delete(m.sessions, cookie.Value)
			return nil, false
		}
		sess.Role = liveRole
	}
	sess.LastSeen = now
	copySess := *sess
	return &copySess, true
}

func (m *studioSessionManager) deleteSessionByID(id string) {
	if m == nil || id == "" {
		return
	}
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
}

func (m *studioSessionManager) authenticateRequest(r *http.Request) (studioAuthIdentity, bool) {
	if m == nil || r == nil {
		return studioAuthIdentity{}, false
	}
	if sess, ok := m.lookupSession(r); ok {
		return studioAuthIdentity{
			Authenticated: true,
			AuthMethod:    "session",
			Username:      sess.Username,
			Role:          sess.Role,
			CSRFToken:     sess.CSRFToken,
		}, true
	}
	if proxyUser, ok := verifyTrustedProxyAuth(r, m.trust); ok {
		if m.trust != nil && len(m.trust.proxyAuth.AllowedUsers) == 0 && m.users != nil && m.users.HasUsers() && !m.users.HasUser(proxyUser) {
			return studioAuthIdentity{}, false
		}
		role := "editor"
		if m.users != nil {
			if provisionedRole, exists := m.users.RoleForUser(proxyUser); exists {
				role = provisionedRole
			}
		}
		return studioAuthIdentity{
			Authenticated: true,
			AuthMethod:    "proxy_auth",
			Username:      proxyUser,
			Role:          role,
		}, true
	}
	return studioAuthIdentity{}, false
}

func isMutatingHTTPMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (m *studioSessionManager) verifyBrowserMutation(r *http.Request, ident studioAuthIdentity) (bool, int, string, string) {
	if !isMutatingHTTPMethod(r.Method) {
		return true, 0, "", ""
	}
	if strings.TrimSpace(r.Header.Get("Origin")) == "" && strings.TrimSpace(r.Header.Get("Referer")) == "" {
		if pctx, ok := proxyContextFromRequest(r); ok && pctx.FromTrustedProxy && len(pctx.AllowedExternalOrigins) > 0 {
			effOrigin := strings.ToLower(strings.TrimSpace(pctx.EffectiveScheme)) + "://" + strings.ToLower(strings.TrimSpace(pctx.EffectiveHost))
			if !pctx.AllowedExternalOrigins[effOrigin] {
				return false, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Request external host is not permitted by configured external_origins"
			}
		}
	}
	if !checkSameOrigin(r) {
		return false, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Cross-origin browser request blocked"
	}
	if ident.AuthMethod == "proxy_auth" && !strings.HasPrefix(r.URL.Path, "/api/agent/v1/") {
		hasOrigin := strings.TrimSpace(r.Header.Get("Origin")) != "" || strings.TrimSpace(r.Header.Get("Referer")) != ""
		sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
		if !hasOrigin && sfs != "same-origin" {
			return false, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Origin, Referer, or Sec-Fetch-Site: same-origin header required for proxy-authenticated Studio mutations"
		}
	}
	if ident.AuthMethod == "session" {
		gotCSRF := strings.TrimSpace(r.Header.Get(studioCSRFHeaderName))
		if gotCSRF == "" || subtle.ConstantTimeCompare([]byte(gotCSRF), []byte(ident.CSRFToken)) != 1 {
			return false, http.StatusForbidden, "INVALID_CSRF_TOKEN", "Valid X-CSRF-Token header required for authenticated browser mutations"
		}
	}
	return true, 0, "", ""
}

// isBrowserSessionRouteAllowed enforces the boundary between interactive Studio GUI routes
// (permitted for authenticated human Studio sessions) and automation/credential-management routes
// (reserved strictly for scoped Bearer tokens or loopback administrators).
func isBrowserSessionRouteAllowed(r *http.Request, role string) (allowed bool, bearerOnly bool, forbiddenMsg string) {
	p := r.URL.Path
	if strings.HasPrefix(p, "/api/workflow/v1/tokens") {
		return false, false, "Token management is restricted to direct loopback access"
	}
	if strings.HasPrefix(p, "/api/workflow/v1/") || p == "/api/agent/v1/mcp" {
		return false, true, "Workflow and MCP automation endpoints require a scoped Bearer token"
	}
	if p == "/api/ai/config" && r.Method != http.MethodGet && r.Method != http.MethodHead {
		if !strings.EqualFold(role, "admin") {
			return false, false, "AI provider reconfiguration requires an admin Studio user or Bearer workflow:modify token"
		}
	}
	switch {
	case p == "/" || p == "/index.html",
		strings.HasPrefix(p, "/css/"),
		strings.HasPrefix(p, "/js/"),
		strings.HasPrefix(p, "/wasm/"),
		strings.HasPrefix(p, "/assets/"),
		strings.HasPrefix(p, "/api/auth/"),
		strings.HasPrefix(p, "/api/system/"),
		strings.HasPrefix(p, "/api/projects"),
		strings.HasPrefix(p, "/api/export"),
		strings.HasPrefix(p, "/api/import/sva"),
		strings.HasPrefix(p, "/api/components"),
		p == "/api/recovery-draft",
		strings.HasPrefix(p, "/api/ai/"),
		strings.HasPrefix(p, "/api/agent/v1/"):
		return true, false, ""
	default:
		return false, false, "Endpoint is not permitted for browser sessions"
	}
}

func isAuthPublicRoute(p string) bool {
	return p == "/api/auth/session" || p == "/api/auth/login" || p == "/api/auth/logout"
}

func shouldSetNoStoreHeader(p string) bool {
	return strings.HasPrefix(p, "/api/auth/") ||
		strings.HasPrefix(p, "/api/projects") ||
		strings.HasPrefix(p, "/api/components") ||
		p == "/api/recovery-draft" ||
		strings.HasPrefix(p, "/api/ai/") ||
		strings.HasPrefix(p, "/api/workflow/v1/") ||
		strings.HasPrefix(p, "/api/export") ||
		p == "/api/import/sva" ||
		strings.HasPrefix(p, "/api/agent/v1/")
}

func registerStudioAuthRoutes(mux *http.ServeMux, mgr *studioSessionManager, policy AccessPolicyConfig, allowedPrefixes []netip.Prefix) {
	if mgr == nil {
		return
	}
	mode := normalizeAccessPolicy(policy).Mode

	mux.HandleFunc("/api/auth/session", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")

		pctx, _ := proxyContextFromRequest(r)
		isProxied := pctx.FromTrustedProxy || pctx.HasForwardingHeaders
		browserAuthConfigured := mgr.users.HasUsers()
		proxyAuthEnabled := mgr.trust != nil && mgr.trust.proxyAuth.Enabled

		// Report current non-secret authentication state for Studio UI bootstrap.
		switch {
		case mode == "public_unauthenticated":
			writeWFJSON(w, http.StatusOK, map[string]any{
				"authenticated":         true,
				"authMethod":            "public",
				"loginRequired":         false,
				"browserAuthConfigured": browserAuthConfigured,
				"proxyAuthEnabled":      proxyAuthEnabled,
				"logoutSupported":       false,
				"accessPolicyMode":      mode,
			})
			return

		case isDirectLoopbackRequest(r):
			writeWFJSON(w, http.StatusOK, map[string]any{
				"authenticated":         true,
				"authMethod":            "loopback",
				"loginRequired":         false,
				"browserAuthConfigured": browserAuthConfigured,
				"proxyAuthEnabled":      proxyAuthEnabled,
				"logoutSupported":       false,
				"accessPolicyMode":      mode,
			})
			return

		case mode == "cidr_allowlist" && !isProxied && pctx.PeerIPValid && peerInPrefixes(pctx.PeerIP, allowedPrefixes):
			writeWFJSON(w, http.StatusOK, map[string]any{
				"authenticated":         true,
				"authMethod":            "lan",
				"loginRequired":         false,
				"browserAuthConfigured": browserAuthConfigured,
				"proxyAuthEnabled":      proxyAuthEnabled,
				"logoutSupported":       false,
				"accessPolicyMode":      mode,
			})
			return

		case mode == "localhost_only":
			writeWFJSON(w, http.StatusOK, map[string]any{
				"authenticated":         false,
				"authMethod":            "none",
				"loginRequired":         false,
				"browserAuthConfigured": browserAuthConfigured,
				"proxyAuthEnabled":      false,
				"logoutSupported":       false,
				"accessPolicyMode":      mode,
			})
			return
		}

		if ident, ok := mgr.authenticateRequest(r); ok {
			resp := map[string]any{
				"authenticated":         true,
				"authMethod":            ident.AuthMethod,
				"username":              ident.Username,
				"role":                  ident.Role,
				"loginRequired":         false,
				"browserAuthConfigured": browserAuthConfigured,
				"proxyAuthEnabled":      proxyAuthEnabled,
				"logoutSupported":       ident.AuthMethod == "session",
				"accessPolicyMode":      mode,
			}
			if ident.AuthMethod == "session" {
				resp["csrfToken"] = ident.CSRFToken
			}
			writeWFJSON(w, http.StatusOK, resp)
			return
		}

		writeWFJSON(w, http.StatusOK, map[string]any{
			"authenticated":         false,
			"authMethod":            "none",
			"loginRequired":         true,
			"browserAuthConfigured": browserAuthConfigured,
			"proxyAuthEnabled":      proxyAuthEnabled,
			"logoutSupported":       false,
			"accessPolicyMode":      mode,
		})
	})

	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")

		if !checkSameOrigin(r) {
			writeWFError(w, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Cross-origin login request blocked")
			return
		}
		pctx, _ := proxyContextFromRequest(r)
		if pctx.ForwardingConflict {
			writeWFError(w, http.StatusBadRequest, "INVALID_PROXY_HEADERS", "Conflicting or malformed forwarding headers")
			return
		}
		if pctx.FromTrustedProxy && len(pctx.AllowedExternalOrigins) > 0 {
			effOrigin := strings.ToLower(strings.TrimSpace(pctx.EffectiveScheme)) + "://" + strings.ToLower(strings.TrimSpace(pctx.EffectiveHost))
			if !pctx.AllowedExternalOrigins[effOrigin] {
				writeWFError(w, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Request external host is not permitted by configured external_origins")
				return
			}
		}
		if mode == "localhost_only" && !isDirectLoopbackRequest(r) {
			writeWFError(w, http.StatusForbidden, "ACCESS_POLICY_DENIED", "Server access_policy is localhost_only")
			return
		}

		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
			writeWFError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid login payload")
			return
		}
		peerIPKey := "loginip:" + effectiveClientIPForRateLimit(r)
		if mgr.ipLoginLimiter != nil && !mgr.ipLoginLimiter.enforceKey(w, peerIPKey) {
			return
		}
		if !mgr.users.HasUsers() {
			writeWFError(w, http.StatusServiceUnavailable, "BROWSER_AUTH_NOT_CONFIGURED", "No Studio browser users are provisioned; administrator must run -studio-user-create")
			return
		}
		clientKey := effectiveClientIPForRateLimit(r) + "|user:" + strings.ToLower(strings.TrimSpace(req.Username))
		if mgr.loginLimiter != nil && !mgr.loginLimiter.enforceKey(w, clientKey) {
			return
		}

		rec, ok := mgr.users.VerifyCredentials(req.Username, req.Password)
		if !ok {
			writeWFError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid username or password")
			return
		}

		// Rotate any previous session cookie cleanly on login.
		if oldCookie, cerr := r.Cookie(studioSessionCookieName); cerr == nil && oldCookie.Value != "" {
			mgr.deleteSessionByID(oldCookie.Value)
		}

		sess, err := mgr.createSession(rec.Username, rec.Role)
		if err != nil {
			writeWFError(w, http.StatusInternalServerError, "SESSION_CREATE_FAILED", "Failed to create browser session")
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     studioSessionCookieName,
			Value:    sess.ID,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isRequestHTTPS(r),
			MaxAge:   int(mgr.ttl.Seconds()),
		})
		writeWFJSON(w, http.StatusOK, map[string]any{
			"authenticated": true,
			"authMethod":    "session",
			"username":      sess.Username,
			"role":          sess.Role,
			"csrfToken":     sess.CSRFToken,
			"expiresAt":     sess.ExpiresAt.Format(time.RFC3339),
		})
	})

	mux.HandleFunc("/api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")

		if !checkSameOrigin(r) {
			writeWFError(w, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Cross-origin logout request blocked")
			return
		}
		if ident, ok := mgr.authenticateRequest(r); ok && ident.AuthMethod == "session" {
			gotCSRF := strings.TrimSpace(r.Header.Get(studioCSRFHeaderName))
			if gotCSRF == "" || subtle.ConstantTimeCompare([]byte(gotCSRF), []byte(ident.CSRFToken)) != 1 {
				writeWFError(w, http.StatusForbidden, "INVALID_CSRF_TOKEN", "Valid X-CSRF-Token header required for logout")
				return
			}
			if cookie, err := r.Cookie(studioSessionCookieName); err == nil && cookie.Value != "" {
				mgr.deleteSessionByID(cookie.Value)
			}
		}

		http.SetCookie(w, &http.Cookie{
			Name:     studioSessionCookieName,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isRequestHTTPS(r),
			MaxAge:   -1,
		})
		writeWFJSON(w, http.StatusOK, map[string]any{"loggedOut": true})
	})
}

func peerInPrefixes(addr netip.Addr, prefixes []netip.Prefix) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	for _, pfx := range prefixes {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}
