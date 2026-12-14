package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestTokenManager_CreateVerifyScopeRevokeAndNoPlaintext(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "workflow_tokens.json")
	tm, err := NewTokenManager(tokenFile)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	plain, rec, err := tm.CreateToken("antigrav-agent", []enginewf.PermissionScope{
		enginewf.ScopeDiscover,
		enginewf.ScopeExecute,
	})
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if !strings.HasPrefix(plain, "svawf_") || rec.TokenID == "" {
		t.Fatalf("unexpected token/record: %+v", rec)
	}

	// Plaintext token must NEVER appear on disk
	rawDisk, err := os.ReadFile(tokenFile)
	if err != nil {
		t.Fatalf("ReadFile token store: %v", err)
	}
	if strings.Contains(string(rawDisk), plain) {
		t.Fatalf("SECURITY VIOLATION: plaintext bearer token found in %s", tokenFile)
	}

	// Reload from disk and verify scopes
	tm2, err := NewTokenManager(tokenFile)
	if err != nil {
		t.Fatalf("reload NewTokenManager: %v", err)
	}
	if _, err := tm2.Verify(plain, enginewf.ScopeExecute); err != nil {
		t.Fatalf("expected ScopeExecute allowed, got %v", err)
	}
	if _, err := tm2.Verify(plain, enginewf.ScopeRestore); err == nil || !strings.Contains(err.Error(), "INSUFFICIENT_SCOPE") {
		t.Fatalf("expected INSUFFICIENT_SCOPE for ScopeRestore, got %v", err)
	}
	if _, err := tm2.Verify("svawf_bogus", enginewf.ScopeDiscover); err == nil {
		t.Fatalf("expected bogus token rejection")
	}

	// Revoke token
	if err := tm2.Revoke(rec.TokenID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := tm2.Verify(plain, enginewf.ScopeDiscover); err == nil {
		t.Fatalf("expected revoked token to fail verification")
	}
}

func TestSandboxResolution_RejectsTraversalAndSymlinks(t *testing.T) {
	root := t.TempDir()
	wsDir, err := ResolveSandboxedWorkspace(root, "scifi-netmon")
	if err != nil {
		t.Fatalf("ResolveSandboxedWorkspace valid: %v", err)
	}
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, badID := range []string{"../etc", "..", "/tmp/evil", "a/b", "a\\b", ""} {
		if _, err := ResolveSandboxedWorkspace(root, badID); err == nil {
			t.Fatalf("expected ResolveSandboxedWorkspace to reject %q", badID)
		}
	}

	// Symlink workspace directory must be rejected
	outside := t.TempDir()
	symWS := filepath.Join(root, "sym-proj")
	if err := os.Symlink(outside, symWS); err == nil {
		if _, err := ResolveSandboxedWorkspace(root, "sym-proj"); err == nil {
			t.Fatalf("expected symlinked workspace rejection")
		}
	}

	// Subpath traversal & symlink inside workspace
	if _, err := ResolveSandboxedSubpath(wsDir, "../../etc/passwd"); err == nil {
		t.Fatalf("expected subpath traversal rejection")
	}
	symFile := filepath.Join(wsDir, "evil.yaml")
	if err := os.Symlink(filepath.Join(outside, "target.yaml"), symFile); err == nil {
		if _, err := ResolveSandboxedSubpath(wsDir, "evil.yaml"); err == nil {
			t.Fatalf("expected symlink subpath rejection")
		}
	}
}
