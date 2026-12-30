package workflow

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

var safeProjectIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// WorkflowTokenRecord persists only the SHA-256 hash and metadata of a scoped Bearer token.
// Plaintext tokens are returned ONCE at creation and never written to disk or logs.
type WorkflowTokenRecord struct {
	TokenID     string                     `json:"tokenId"`
	Label       string                     `json:"label"`
	SHA256      string                     `json:"sha256"`
	Scopes      []enginewf.PermissionScope `json:"scopes"`
	CreatedAt   string                     `json:"createdAt"`
	ExpiresAt   string                     `json:"expiresAt,omitempty"`
	RotatedFrom string                     `json:"rotatedFrom,omitempty"`
	RevokedAt   string                     `json:"revokedAt,omitempty"`
}

type tokenStoreFile struct {
	SchemaVersion string                `json:"schemaVersion"`
	Tokens        []WorkflowTokenRecord `json:"tokens"`
}

// TokenManager manages least-privilege scoped Bearer tokens stored with 0600 permissions.
// It automatically reloads workflow_tokens.json when modified externally (e.g. via CLI -workflow-token-create).
type TokenManager struct {
	mu          sync.Mutex
	filePath    string
	records     []WorkflowTokenRecord
	lastModTime time.Time
	lastSize    int64
	loadedOnce  bool
}

// NewTokenManager loads or initializes a scoped Bearer token store at filePath.
func NewTokenManager(filePath string) (*TokenManager, error) {
	if strings.TrimSpace(filePath) == "" {
		return nil, errors.New("token store file path is required")
	}
	if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
		return nil, fmt.Errorf("creating token store dir: %w", err)
	}
	tm := &TokenManager{filePath: filePath}
	tm.reloadIfChangedLocked()
	return tm, nil
}

func (tm *TokenManager) reloadIfChangedLocked() {
	fi, err := os.Stat(tm.filePath)
	if err != nil {
		return
	}
	if tm.loadedOnce && fi.ModTime().Equal(tm.lastModTime) && fi.Size() == tm.lastSize {
		return
	}
	raw, err := os.ReadFile(tm.filePath)
	if err != nil || len(raw) == 0 {
		return
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var tf tokenStoreFile
	if uerr := json.Unmarshal(raw, &tf); uerr == nil {
		tm.records = tf.Tokens
		tm.lastModTime = fi.ModTime()
		tm.lastSize = fi.Size()
		tm.loadedOnce = true
	}
}

// CreateToken generates a high-entropy Bearer token, stores ONLY its SHA-256 digest on disk (0600),
// and returns the plaintext token once alongside the persisted metadata record.
func (tm *TokenManager) CreateToken(label string, scopes []enginewf.PermissionScope) (string, WorkflowTokenRecord, error) {
	return tm.CreateTokenWithTTL(label, scopes, 0)
}

// CreateTokenWithTTL generates a scoped Bearer token with an optional expiry duration (0 = no expiry, max 365 days).
func (tm *TokenManager) CreateTokenWithTTL(label string, scopes []enginewf.PermissionScope, ttl time.Duration) (string, WorkflowTokenRecord, error) {
	if ttl < 0 || ttl > 365*24*time.Hour {
		return "", WorkflowTokenRecord{}, errors.New("token TTL must be between 0 and 365 days")
	}
	if len(scopes) == 0 {
		return "", WorkflowTokenRecord{}, errors.New("at least one permission scope is required")
	}
	validScopes := map[enginewf.PermissionScope]bool{}
	for _, s := range enginewf.AllPermissionScopes() {
		validScopes[s] = true
	}
	dedup := make([]enginewf.PermissionScope, 0, len(scopes))
	seen := map[enginewf.PermissionScope]bool{}
	for _, sc := range scopes {
		if !validScopes[sc] {
			return "", WorkflowTokenRecord{}, fmt.Errorf("unsupported permission scope %q", sc)
		}
		if !seen[sc] {
			seen[sc] = true
			dedup = append(dedup, sc)
		}
	}

	var rnd [32]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", WorkflowTokenRecord{}, fmt.Errorf("generating secure token: %w", err)
	}
	var idBytes [6]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return "", WorkflowTokenRecord{}, fmt.Errorf("generating token id: %w", err)
	}
	plaintext := "svawf_" + hex.EncodeToString(rnd[:])
	digest := sha256Hex(plaintext)
	now := time.Now().UTC()

	rec := WorkflowTokenRecord{
		TokenID:   "tok_" + hex.EncodeToString(idBytes[:]),
		Label:     strings.TrimSpace(label),
		SHA256:    digest,
		Scopes:    dedup,
		CreatedAt: now.Format(time.RFC3339),
	}
	if ttl > 0 {
		rec.ExpiresAt = now.Add(ttl).Format(time.RFC3339)
	}

	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.reloadIfChangedLocked()
	prevLen := len(tm.records)
	tm.records = append(tm.records, rec)
	if err := tm.saveLocked(); err != nil {
		tm.records = tm.records[:prevLen]
		return "", WorkflowTokenRecord{}, err
	}
	cp := rec
	cp.Scopes = append([]enginewf.PermissionScope(nil), rec.Scopes...)
	return plaintext, cp, nil
}

// RotateToken atomically revokes an existing active token and mints a replacement with identical scopes and label (Stage 25).
func (tm *TokenManager) RotateToken(tokenID string, ttl time.Duration) (string, WorkflowTokenRecord, error) {
	if ttl < 0 || ttl > 365*24*time.Hour {
		return "", WorkflowTokenRecord{}, errors.New("token TTL must be between 0 and 365 days")
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.reloadIfChangedLocked()
	idx := -1
	for i := range tm.records {
		if tm.records[i].TokenID == tokenID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return "", WorkflowTokenRecord{}, fmt.Errorf("token %q not found", tokenID)
	}
	if tm.records[idx].RevokedAt != "" {
		return "", WorkflowTokenRecord{}, fmt.Errorf("token %q is already revoked", tokenID)
	}

	var rnd [32]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", WorkflowTokenRecord{}, fmt.Errorf("generating secure token: %w", err)
	}
	var idBytes [6]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return "", WorkflowTokenRecord{}, fmt.Errorf("generating token id: %w", err)
	}
	plaintext := "svawf_" + hex.EncodeToString(rnd[:])
	digest := sha256Hex(plaintext)
	now := time.Now().UTC()

	newRec := WorkflowTokenRecord{
		TokenID:     "tok_" + hex.EncodeToString(idBytes[:]),
		Label:       tm.records[idx].Label,
		SHA256:      digest,
		Scopes:      append([]enginewf.PermissionScope{}, tm.records[idx].Scopes...),
		CreatedAt:   now.Format(time.RFC3339),
		RotatedFrom: tokenID,
	}
	if ttl > 0 {
		newRec.ExpiresAt = now.Add(ttl).Format(time.RFC3339)
	}
	prevRevoked := tm.records[idx].RevokedAt
	prevLen := len(tm.records)
	tm.records[idx].RevokedAt = now.Format(time.RFC3339)
	tm.records = append(tm.records, newRec)
	if err := tm.saveLocked(); err != nil {
		tm.records = tm.records[:prevLen]
		tm.records[idx].RevokedAt = prevRevoked
		return "", WorkflowTokenRecord{}, err
	}
	cp := newRec
	cp.Scopes = append([]enginewf.PermissionScope(nil), newRec.Scopes...)
	return plaintext, cp, nil
}

// Verify checks a plaintext Bearer token in constant time and confirms it is active, non-expired, and holds requiredScope.
func (tm *TokenManager) Verify(plaintext string, requiredScope enginewf.PermissionScope) (*WorkflowTokenRecord, error) {
	tok := strings.TrimSpace(plaintext)
	if tok == "" {
		return nil, errors.New("missing bearer token")
	}
	gotDigest := sha256Hex(tok)
	now := time.Now().UTC()

	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.reloadIfChangedLocked()
	for i := range tm.records {
		rec := tm.records[i]
		if rec.RevokedAt != "" {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(rec.SHA256), []byte(gotDigest)) == 1 {
			if rec.ExpiresAt != "" {
				exp, err := time.Parse(time.RFC3339, rec.ExpiresAt)
				if err != nil {
					return nil, fmt.Errorf("TOKEN_EXPIRED: token %q has malformed expiration timestamp", rec.TokenID)
				}
				if !now.Before(exp) {
					return nil, fmt.Errorf("TOKEN_EXPIRED: token %q expired at %s", rec.TokenID, rec.ExpiresAt)
				}
			}
			if requiredScope == "" {
				cp := rec
				cp.Scopes = append([]enginewf.PermissionScope(nil), rec.Scopes...)
				return &cp, nil
			}
			for _, sc := range rec.Scopes {
				if sc == requiredScope {
					cp := rec
					cp.Scopes = append([]enginewf.PermissionScope(nil), rec.Scopes...)
					return &cp, nil
				}
			}
			return nil, fmt.Errorf("INSUFFICIENT_SCOPE: token %q lacks required scope %q", rec.TokenID, requiredScope)
		}
	}
	return nil, errors.New("INVALID_TOKEN: bearer token is unknown or revoked")
}

// Revoke disables a token by TokenID without deleting audit metadata.
func (tm *TokenManager) Revoke(tokenID string) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.reloadIfChangedLocked()
	for i := range tm.records {
		if tm.records[i].TokenID == tokenID {
			prevRevoked := tm.records[i].RevokedAt
			tm.records[i].RevokedAt = time.Now().UTC().Format(time.RFC3339)
			if err := tm.saveLocked(); err != nil {
				tm.records[i].RevokedAt = prevRevoked
				return err
			}
			return nil
		}
	}
	return fmt.Errorf("token %q not found", tokenID)
}

// List returns non-secret metadata for all tokens.
func (tm *TokenManager) List() []WorkflowTokenRecord {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.reloadIfChangedLocked()
	out := make([]WorkflowTokenRecord, len(tm.records))
	for i, rec := range tm.records {
		cp := rec
		cp.Scopes = append([]enginewf.PermissionScope(nil), rec.Scopes...)
		out[i] = cp
	}
	return out
}

func (tm *TokenManager) saveLocked() error {
	tf := tokenStoreFile{
		SchemaVersion: enginewf.SchemaVersion,
		Tokens:        tm.records,
	}
	raw, err := json.MarshalIndent(tf, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmpFile, err := os.CreateTemp(filepath.Dir(tm.filePath), ".workflow_tokens-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(raw); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, tm.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if fi, serr := os.Stat(tm.filePath); serr == nil {
		tm.lastModTime = fi.ModTime()
		tm.lastSize = fi.Size()
		tm.loadedOnce = true
	}
	return nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// ValidateSafePathSegment rejects Windows reserved device names (CON, PRN, AUX, NUL, COM1-9, LPT1-9),
// trailing dots or spaces (which Win32 strips silently, bypassing protected-path checks), colons/ADS,
// and ASCII control characters on every path segment (D-HIGH-01).
func ValidateSafePathSegment(seg string) error {
	if seg == "" || seg == "." || seg == ".." {
		return fmt.Errorf("unsafe path segment %q", seg)
	}
	if strings.Contains(seg, ":") {
		return fmt.Errorf("colon/ADS rejected in path segment %q", seg)
	}
	for i := 0; i < len(seg); i++ {
		if seg[i] < 0x20 || seg[i] == 0x7f {
			return fmt.Errorf("control character rejected in path segment %q", seg)
		}
	}
	if strings.HasPrefix(seg, " ") || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
		return fmt.Errorf("leading/trailing space or trailing dot rejected in path segment %q", seg)
	}
	stem := strings.ToUpper(seg)
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	// D-ASSURE-MED-01: Win32 RtlIsDosDeviceName_U strips spaces/dots before the first extension dot (e.g. "CON .svg").
	stem = strings.TrimRight(stem, " .")
	switch stem {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return fmt.Errorf("reserved Windows device name rejected in path segment %q", seg)
	}
	return nil
}

// ValidateProjectSlug validates a safe single-segment project directory ID.
func ValidateProjectSlug(id string) error {
	if id == "" || id != strings.TrimSpace(id) {
		return fmt.Errorf("invalid project id %q (leading/trailing whitespace rejected)", id)
	}
	if !safeProjectIDRe.MatchString(id) {
		return fmt.Errorf("invalid project id %q (must match %s)", id, safeProjectIDRe.String())
	}
	if err := ValidateSafePathSegment(id); err != nil {
		return fmt.Errorf("invalid project id %q: %w", id, err)
	}
	return nil
}

// ResolveSandboxedWorkspace guarantees a workspace directory stays strictly inside allowedRoot,
// rejecting path traversal, absolute escapes, and any symlink component along the path.
func ResolveSandboxedWorkspace(allowedRoot, projectID string) (string, error) {
	if err := ValidateProjectSlug(projectID); err != nil {
		return "", err
	}
	absRoot, err := filepath.Abs(allowedRoot)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absRoot, 0o755); err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		realRoot = absRoot
	}
	candidate := filepath.Join(realRoot, projectID)
	rel, err := filepath.Rel(realRoot, candidate)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("workspace path escapes sandbox root")
	}
	if info, err := os.Lstat(candidate); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("refusing symlinked workspace %q", projectID)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("workspace path %q is not a directory", projectID)
		}
	}
	return candidate, nil
}

// ResolveSandboxedSubpath guarantees relPath inside workspaceDir contains no NUL bytes, no "..", no absolute root,
// and no symlink in any existing path segment.
func ResolveSandboxedSubpath(workspaceDir, relPath string) (string, error) {
	if strings.ContainsRune(relPath, '\x00') {
		return "", fmt.Errorf("unsafe NUL byte in path")
	}
	if relPath == "" || relPath != strings.TrimSpace(relPath) {
		return "", fmt.Errorf("unsafe relative path %q (empty or leading/trailing whitespace)", relPath)
	}
	cleanSlash := strings.ReplaceAll(relPath, "\\", "/")
	if cleanSlash == "" || strings.HasPrefix(cleanSlash, "/") || strings.Contains(cleanSlash, ":") {
		return "", fmt.Errorf("unsafe relative path %q", relPath)
	}
	// D-HIGH-01: Validate every raw segment BEFORE cleaning so trailing dots/spaces (e.g. "outputs./x")
	// and Windows reserved device names (CON.svg, NUL.json) are rejected uniformly on Linux and Windows.
	for _, rawSeg := range strings.Split(cleanSlash, "/") {
		if rawSeg == "" || rawSeg == "." {
			continue
		}
		if err := ValidateSafePathSegment(rawSeg); err != nil {
			return "", fmt.Errorf("unsafe relative path %q: %w", relPath, err)
		}
	}
	cleanRel := filepath.Clean(filepath.FromSlash(cleanSlash))
	if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path traversal rejected: %q", relPath)
	}
	absBase, err := filepath.Abs(workspaceDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absBase, cleanRel)
	relCheck, err := filepath.Rel(absBase, target)
	if err != nil || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) || relCheck == ".." {
		return "", fmt.Errorf("path %q escapes workspace sandbox", relPath)
	}
	// Walk every existing intermediate segment to reject symlink escapes
	cur := absBase
	for _, seg := range strings.Split(filepath.ToSlash(relCheck), "/") {
		if seg == "" || seg == "." {
			continue
		}
		cur = filepath.Join(cur, seg)
		if info, err := os.Lstat(cur); err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("symlink rejected in sandbox path %q", relPath)
			}
		}
	}
	return target, nil
}

// ValidateWritableWorkspacePath ensures relPath resolves inside workspaceDir and does NOT target
// protected internal state paths (workflow.db*, outputs/, history/, checkpoints/, components/).
func ValidateWritableWorkspacePath(workspaceDir, relPath string) (string, string, error) {
	target, err := ResolveSandboxedSubpath(workspaceDir, relPath)
	if err != nil {
		return "", "", err
	}
	absBase, err := filepath.Abs(workspaceDir)
	if err != nil {
		return "", "", err
	}
	relClean, err := filepath.Rel(absBase, target)
	if err != nil {
		return "", "", err
	}
	slashRel := filepath.ToSlash(filepath.Clean(relClean))
	lowerRel := strings.ToLower(slashRel)
	if lowerRel == "workflow.db" ||
		strings.HasPrefix(lowerRel, "workflow.db-") ||
		strings.HasPrefix(lowerRel, "workflow.db.") ||
		lowerRel == "outputs" || strings.HasPrefix(lowerRel, "outputs/") ||
		lowerRel == "checkpoints" || strings.HasPrefix(lowerRel, "checkpoints/") ||
		lowerRel == "history" || strings.HasPrefix(lowerRel, "history/") ||
		lowerRel == "components" || strings.HasPrefix(lowerRel, "components/") {
		return "", "", fmt.Errorf("refusing to overwrite protected workspace path %q", relPath)
	}
	return target, slashRel, nil
}
