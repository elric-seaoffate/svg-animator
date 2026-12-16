package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveWorkflowTokenStoreDir_INT010(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "custom-cfg", "config.json")
	if got := resolveWorkflowTokenStoreDir("", cfgPath, "", "auto"); got != filepath.Dir(cfgPath) {
		t.Fatalf("explicit -config: got %q, want %q", got, filepath.Dir(cfgPath))
	}
	if got := resolveWorkflowTokenStoreDir("", "", tmp, "auto"); got != tmp {
		t.Fatalf("explicit -datadir: got %q, want %q", got, tmp)
	}
	if got := resolveWorkflowTokenStoreDir("/explicit/root", cfgPath, tmp, "auto"); got != "/explicit/root" {
		t.Fatalf("explicit -workflow-root: got %q, want /explicit/root", got)
	}

	// Legacy CWD server deployment (e.g., Kiwiberry /home/nigel with config.json + studio_library.db)
	legacyDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(`{"host":"0.0.0.0","port":8088}`), 0o644); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	defer func() { _ = os.Chdir(origWD) }()
	if err := os.Chdir(legacyDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	got := resolveWorkflowTokenStoreDir("", "", "", "auto")
	if got != legacyDir {
		t.Fatalf("legacy CWD server deployment: got %q, want %q", got, legacyDir)
	}
}
