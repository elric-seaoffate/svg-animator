package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
)

var (
	ErrTempStorageDisabled = errors.New("temporary artifact storage is not enabled on this server")
	ErrTempStorageFull     = errors.New("temporary artifact storage capacity exceeded")
	ErrTempArtifactExpired = errors.New("temporary artifact has expired or does not exist")
	ErrInvalidDestination  = errors.New("requested output destination is not configured")
	ErrUnsafeDestination   = errors.New("unsafe relative path for output destination")
	ErrExportCapacityFull  = errors.New("server is at maximum concurrent remote export capacity")
)

// OutputStorageConfig configures optional temporary artifact storage, separate
// internal scratch storage, concurrency ceilings, and administrator-approved
// named persistent destinations (stored in config.json).
type OutputStorageConfig struct {
	TempDir              string            `json:"temp_dir,omitempty"`
	TempMaxBytes         int64             `json:"temp_max_bytes,omitempty"`         // Default 256 MiB when TempDir is set
	TempTTLSeconds       int               `json:"temp_ttl_seconds,omitempty"`       // Default 900s (15 min)
	ScratchDir           string            `json:"scratch_dir,omitempty"`            // Kept separate from TempDir
	MaxConcurrentExports int               `json:"max_concurrent_exports,omitempty"` // Default 2
	NamedDestinations    map[string]string `json:"named_destinations,omitempty"`     // name -> admin-approved directory
}

// TrustedProxyAuthConfig configures optional upstream reverse-proxy identity
// header authentication (for example Authelia, Authentik, or vouch-proxy).
// Disabled by default and strictly gated on TrustedProxies membership.
type TrustedProxyAuthConfig struct {
	Enabled            bool     `json:"enabled,omitempty"`
	UserHeader         string   `json:"user_header,omitempty"`
	AllowedUsers       []string `json:"allowed_users,omitempty"`
	SharedSecretHeader string   `json:"shared_secret_header,omitempty"`
	SharedSecretEnv    string   `json:"shared_secret_env,omitempty"`
}

// AccessPolicyConfig records the server's external access policy in config.json.
// Conservative default is "authenticated" (non-loopback access requires Bearer token).
type AccessPolicyConfig struct {
	Mode             string                 `json:"mode,omitempty"` // "authenticated" (default) | "localhost_only" | "cidr_allowlist" | "public_unauthenticated"
	AllowedCIDRs     []string               `json:"allowed_cidrs,omitempty"`
	AllowLanAIConfig bool                   `json:"allow_lan_ai_config,omitempty"` // Under cidr_allowlist, permit POST /api/ai/config without Bearer auth (default false)
	TrustedProxies   []string               `json:"trusted_proxies,omitempty"`
	TrustedProxyAuth TrustedProxyAuthConfig `json:"trusted_proxy_auth,omitempty"`
	ExternalOrigins  []string               `json:"external_origins,omitempty"`
	SessionTTLHours  int                    `json:"session_ttl_hours,omitempty"`
	SessionIdleMins  int                    `json:"session_idle_minutes,omitempty"`
}

// TempArtifactRecord tracks one bounded temporary artifact awaiting download.
type TempArtifactRecord struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	Format      string    `json:"format"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
	SHA256      string    `json:"sha256"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
	filePath    string
}

// OutputStorageManager enforces strict capacity ceilings, TTL expiry, scratch
// separation, concurrency limits, and sandboxed named destinations.
type OutputStorageManager struct {
	mu               sync.Mutex
	tempDir          string
	tempMaxBytes     int64
	tempTTL          time.Duration
	scratchDir       string
	namedDest        map[string]string
	items            map[string]*TempArtifactRecord
	usedBytes        int64
	exportSem        chan struct{}
	maxConcurrent    int
}

// NewOutputStorageManager builds a manager from config, cleanly separating
// scratch storage from optional temporary artifact storage.
func NewOutputStorageManager(cfg OutputStorageConfig, defaultCacheDir string) *OutputStorageManager {
	maxConc := cfg.MaxConcurrentExports
	if maxConc <= 0 {
		maxConc = 2
	}
	if maxConc > 16 {
		maxConc = 16
	}
	maxBytes := cfg.TempMaxBytes
	if maxBytes <= 0 {
		maxBytes = 256 * 1024 * 1024 // 256 MiB conservative default
	}
	ttlSec := cfg.TempTTLSeconds
	if ttlSec <= 0 {
		ttlSec = 900 // 15 minutes
	}
	if ttlSec > 86400 {
		ttlSec = 86400
	}

	var initialUsedBytes int64
	tempDir := strings.TrimSpace(cfg.TempDir)
	if tempDir != "" {
		if abs, err := filepath.Abs(tempDir); err == nil {
			tempDir = abs
		}
		_ = os.MkdirAll(tempDir, 0o700)
		// Sweep orphaned temporary artifacts left behind by prior server runs so restarts never leak disk quota,
		// and account for any remaining regular files inside tempDir against initialUsedBytes (SEC-06).
		if entries, err := os.ReadDir(tempDir); err == nil {
			for _, ent := range entries {
				name := ent.Name()
				full := filepath.Join(tempDir, name)
				if !ent.IsDir() && strings.HasPrefix(name, "tmp-") && (strings.HasSuffix(name, ".bin") || strings.HasSuffix(name, ".part")) {
					_ = os.Remove(full)
					continue
				}
				if info, serr := ent.Info(); serr == nil && info.Mode().IsRegular() {
					initialUsedBytes += info.Size()
				}
			}
		}
	}

	scratchDir := strings.TrimSpace(cfg.ScratchDir)
	if scratchDir == "" {
		if strings.TrimSpace(defaultCacheDir) != "" {
			scratchDir = filepath.Join(defaultCacheDir, "agent_export_scratch")
		} else {
			scratchDir = filepath.Join(os.TempDir(), "svg-animator-agent-scratch")
		}
	}
	if abs, err := filepath.Abs(scratchDir); err == nil {
		scratchDir = abs
	}
	// Guarantee scratchDir is never identical to tempDir so tool scratch cannot bypass temp artifact quota
	if tempDir != "" && filepath.Clean(scratchDir) == filepath.Clean(tempDir) {
		scratchDir = filepath.Join(os.TempDir(), "svg-animator-agent-scratch")
	}
	_ = os.MkdirAll(scratchDir, 0o700)
	// Sweep orphaned agent-render-* scratch directories left behind by unclean shutdowns (D-13)
	if entries, err := os.ReadDir(scratchDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() && strings.HasPrefix(ent.Name(), "agent-render-") {
				_ = os.RemoveAll(filepath.Join(scratchDir, ent.Name()))
			}
		}
	}

	named := make(map[string]string, len(cfg.NamedDestinations))
	for k, v := range cfg.NamedDestinations {
		key := strings.TrimSpace(k)
		dir := strings.TrimSpace(v)
		if key != "" && dir != "" {
			if abs, err := filepath.Abs(dir); err == nil {
				named[key] = abs
			}
		}
	}

	return &OutputStorageManager{
		tempDir:       tempDir,
		tempMaxBytes:  maxBytes,
		tempTTL:       time.Duration(ttlSec) * time.Second,
		scratchDir:    scratchDir,
		namedDest:     named,
		items:         make(map[string]*TempArtifactRecord),
		usedBytes:     initialUsedBytes,
		exportSem:     make(chan struct{}, maxConc),
		maxConcurrent: maxConc,
	}
}

// RestrictProtectedDirectories prunes or rejects any named_destinations entry that overlaps
// (including via symlinks) with the server's protected DataDir or ConfigFile directory (SEC-06).
func (m *OutputStorageManager) RestrictProtectedDirectories(protectedDirs ...string) {
	if m == nil || len(m.namedDest) == 0 {
		return
	}
	canonical := func(p string) string {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return ""
		}
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			return filepath.Clean(trimmed)
		}
		cur := filepath.Clean(abs)
		var suffix []string
		for {
			if resolved, err := filepath.EvalSymlinks(cur); err == nil {
				out := resolved
				for i := len(suffix) - 1; i >= 0; i-- {
					out = filepath.Join(out, suffix[i])
				}
				return filepath.Clean(out)
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			suffix = append(suffix, filepath.Base(cur))
			cur = parent
		}
		return filepath.Clean(abs)
	}
	prot := make([]string, 0, len(protectedDirs))
	for _, p := range protectedDirs {
		if c := canonical(p); c != "" {
			prot = append(prot, c)
		}
	}
	isSameOrAncestor := func(ancestor, target string) bool {
		rel, err := filepath.Rel(ancestor, target)
		if err != nil {
			return false
		}
		return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
	}
	for key, dest := range m.namedDest {
		cDest := canonical(dest)
		for _, pDir := range prot {
			wfDir := filepath.Join(pDir, "workflows")
			// Disallow named destination equal to or ancestor of DataDir/ConfigDir, or inside workflows/database internals.
			if isSameOrAncestor(cDest, pDir) || isSameOrAncestor(wfDir, cDest) {
				delete(m.namedDest, key)
				break
			}
		}
	}
}

// AcquireExportSlot enforces the configured concurrency ceiling for remote exports.
func (m *OutputStorageManager) AcquireExportSlot() (func(), error) {
	select {
	case m.exportSem <- struct{}{}:
		return func() { <-m.exportSem }, nil
	default:
		return nil, ErrExportCapacityFull
	}
}

// NewScratchDir creates an isolated private scratch folder for FFmpeg/Chromium
// outside the temporary artifact quota area; callers MUST defer os.RemoveAll.
func (m *OutputStorageManager) NewScratchDir(prefix string) (string, error) {
	if err := os.MkdirAll(m.scratchDir, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(m.scratchDir, prefix)
}

// PurgeExpired removes all expired temporary artifacts and reclaims quota.
// Never touches named destinations or SQLite databases.
func (m *OutputStorageManager) PurgeExpired(now time.Time) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.purgeExpiredLocked(now)
}

func (m *OutputStorageManager) purgeExpiredLocked(now time.Time) int {
	removed := 0
	for id, rec := range m.items {
		if now.After(rec.ExpiresAt) {
			_ = os.Remove(rec.filePath)
			m.usedBytes -= rec.SizeBytes
			if m.usedBytes < 0 {
				m.usedBytes = 0
			}
			delete(m.items, id)
			removed++
		}
	}
	return removed
}

// StoreTemp writes an artifact atomically into the dedicated TempDir, enforcing
// strict tempMaxBytes capacity with ZERO silent fallback to persistent disk.
func (m *OutputStorageManager) StoreTemp(filename, format, contentType string, data []byte, ttlOverrideSec int) (*TempArtifactRecord, error) {
	if m.tempDir == "" {
		return nil, ErrTempStorageDisabled
	}

	now := time.Now().UTC()
	ttl := m.tempTTL
	if ttlOverrideSec > 0 && time.Duration(ttlOverrideSec)*time.Second < ttl {
		ttl = time.Duration(ttlOverrideSec) * time.Second
	}

	size := int64(len(data))
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])

	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return nil, fmt.Errorf("generating temp artifact id: %w", err)
	}
	id := "tmp-" + hex.EncodeToString(idBytes)

	m.mu.Lock()
	defer m.mu.Unlock()

	m.purgeExpiredLocked(now)

	// Strict capacity ceiling — never silently fall back to persistent disk
	if size > m.tempMaxBytes || m.usedBytes+size > m.tempMaxBytes {
		return nil, fmt.Errorf("%w (requested=%d bytes, used=%d bytes, max=%d bytes)", ErrTempStorageFull, size, m.usedBytes, m.tempMaxBytes)
	}

	if err := os.MkdirAll(m.tempDir, 0o700); err != nil {
		return nil, fmt.Errorf("temp directory unavailable: %w", err)
	}

	finalPath := filepath.Join(m.tempDir, id+".bin")
	tmpFile, err := os.CreateTemp(m.tempDir, id+".*.part")
	if err != nil {
		return nil, fmt.Errorf("%w: creating temp artifact failed (%v)", ErrTempStorageFull, err)
	}
	partPath := tmpFile.Name()
	_, werr := tmpFile.Write(data)
	cerr := tmpFile.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(partPath)
		if werr != nil {
			return nil, fmt.Errorf("%w: writing to temp storage failed (%v)", ErrTempStorageFull, werr)
		}
		return nil, fmt.Errorf("%w: closing temp storage failed (%v)", ErrTempStorageFull, cerr)
	}
	_ = os.Chmod(partPath, 0o600)
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return nil, fmt.Errorf("finalizing temp artifact: %w", err)
	}

	rec := &TempArtifactRecord{
		ID:          id,
		Filename:    filepath.Base(filename),
		Format:      format,
		ContentType: contentType,
		SizeBytes:   size,
		SHA256:      shaHex,
		CreatedAt:   now,
		ExpiresAt:   now.Add(ttl),
		filePath:    finalPath,
	}
	m.items[id] = rec
	m.usedBytes += size
	cp := *rec
	return &cp, nil
}

// GetTemp returns an unexpired temporary artifact record and its on-disk bytes.
func (m *OutputStorageManager) GetTemp(id string) (*TempArtifactRecord, []byte, error) {
	if m.tempDir == "" {
		return nil, nil, ErrTempStorageDisabled
	}
	now := time.Now().UTC()

	m.mu.Lock()
	m.purgeExpiredLocked(now)
	rec, ok := m.items[strings.TrimSpace(id)]
	if !ok {
		m.mu.Unlock()
		return nil, nil, ErrTempArtifactExpired
	}
	cp := *rec
	m.mu.Unlock()

	raw, err := os.ReadFile(cp.filePath)
	if err != nil {
		return nil, nil, ErrTempArtifactExpired
	}
	return &cp, raw, nil
}

// WriteNamedDestination atomically writes an artifact inside an administrator-approved
// named output directory using strict relative-path sandboxing.
func (m *OutputStorageManager) WriteNamedDestination(destName, relPath string, data []byte) (cleanRel string, shaHex string, sizeBytes int64, err error) {
	key := strings.TrimSpace(destName)
	baseDir, ok := m.namedDest[key]
	if !ok {
		return "", "", 0, fmt.Errorf("%w: %q", ErrInvalidDestination, key)
	}
	rel := strings.TrimSpace(relPath)
	if rel == "" {
		return "", "", 0, fmt.Errorf("%w: relativePath is required", ErrUnsafeDestination)
	}
	target, serr := appwf.ResolveSandboxedSubpath(baseDir, rel)
	if serr != nil {
		return "", "", 0, fmt.Errorf("%w: %v", ErrUnsafeDestination, serr)
	}
	lowerBase := strings.ToLower(strings.TrimRight(filepath.Base(target), ". "))
	if strings.HasSuffix(lowerBase, ".db") || strings.HasSuffix(lowerBase, ".db-wal") || strings.HasSuffix(lowerBase, ".db-shm") ||
		lowerBase == "config.json" || lowerBase == "workflow_tokens.json" || lowerBase == "studio_users.json" || lowerBase == "ai_config.json" {
		return "", "", 0, fmt.Errorf("%w: refusing to overwrite protected database or configuration filename %q", ErrUnsafeDestination, filepath.Base(target))
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", "", 0, fmt.Errorf("creating destination directory: %w", err)
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(target), ".sva-dest-*.part")
	if err != nil {
		return "", "", 0, fmt.Errorf("creating destination temp file: %w", err)
	}
	part := tmpFile.Name()
	_, werr := tmpFile.Write(data)
	cerr := tmpFile.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(part)
		if werr != nil {
			return "", "", 0, fmt.Errorf("writing destination artifact: %w", werr)
		}
		return "", "", 0, fmt.Errorf("closing destination artifact: %w", cerr)
	}
	_ = os.Chmod(part, 0o644)
	if err := os.Rename(part, target); err != nil {
		_ = os.Remove(part)
		return "", "", 0, fmt.Errorf("committing destination artifact: %w", err)
	}

	sum := sha256.Sum256(data)
	relOut, _ := filepath.Rel(baseDir, target)
	return filepath.ToSlash(relOut), hex.EncodeToString(sum[:]), int64(len(data)), nil
}

// Status returns safe public read-only metadata about output storage limits
// and configured destination keys without revealing internal server paths.
func (m *OutputStorageManager) Status() map[string]any {
	now := time.Now().UTC()
	m.mu.Lock()
	m.purgeExpiredLocked(now)
	used := m.usedBytes
	count := len(m.items)
	m.mu.Unlock()

	destNames := make([]string, 0, len(m.namedDest))
	for k := range m.namedDest {
		destNames = append(destNames, k)
	}
	sort.Strings(destNames)

	return map[string]any{
		"defaultDelivery":      "stream",
		"maxConcurrentExports": m.maxConcurrent,
		"tempStorage": map[string]any{
			"enabled":        m.tempDir != "",
			"maxBytes":       m.tempMaxBytes,
			"usedBytes":      used,
			"availableBytes": maxInt64(0, m.tempMaxBytes-used),
			"activeItems":    count,
			"ttlSeconds":     int(m.tempTTL.Seconds()),
			"diskFallback":   false,
		},
		"namedDestinations": destNames,
		"scratchSeparated":  true,
	}
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
