//go:build !windows

package ai

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStage36A1_CREV02_UnixDeleteAPIKeyFailsClosedOnSecretToolError(t *testing.T) {
	binDir := t.TempDir()
	stub := filepath.Join(binDir, "secret-tool")
	// Simulate locked keyring / D-Bus failure: secret-tool clear exits 1 immediately.
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	origPath := os.Getenv("PATH")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+origPath)
	store := &unixCredentialStore{configDir: t.TempDir(), hasSecretTool: true}
	if err := store.DeleteAPIKey(); err == nil {
		t.Fatalf("C-REV-02 regression: DeleteAPIKey failed open when secret-tool clear exited non-zero")
	}
}
