package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/web"
)

func TestStage305_ConfigLoadingAndValidation(t *testing.T) {
	// 1. Existing legacy Kiwiberry config (no access_policy, relative data_dir=".")
	legacyDir := t.TempDir()
	legacyCfgPath := filepath.Join(legacyDir, "config.json")
	if err := os.WriteFile(legacyCfgPath, []byte(`{"host":"0.0.0.0","port":8088,"data_dir":"."}`), 0o644); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	cfg, err := loadOrCreateConfig(legacyCfgPath, legacyDir, true)
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	if cfg.Host != "0.0.0.0" || cfg.Port != 8088 || cfg.DataDir != "." {
		t.Fatalf("unexpected legacy cfg: %+v", cfg)
	}
	// Missing access_policy MUST normalize to authenticated (fail-closed)
	effPol, err := web.ValidateAccessPolicy(cfg.AccessPolicy)
	if err != nil {
		t.Fatalf("ValidateAccessPolicy empty: %v", err)
	}
	if effPol.Mode != "authenticated" {
		t.Fatalf("empty access_policy mode normalized to %q, want authenticated", effPol.Mode)
	}

	// 2. Alternate working directory: relative data_dir="." in config.json anchors to config.json's dir (NOT CWD!)
	altCWD := t.TempDir()
	origWD, _ := os.Getwd()
	defer func() { _ = os.Chdir(origWD) }()
	if err := os.Chdir(altCWD); err != nil {
		t.Fatalf("chdir altCWD: %v", err)
	}
	paths := appruntime.ResolvePaths("server", "", legacyCfgPath)
	resolvedDataDir := resolveEffectiveDataDir(cfg.DataDir, "", paths)
	if resolvedDataDir != legacyDir {
		t.Fatalf("relative data_dir='.' from alternate CWD resolved to %q, want %q", resolvedDataDir, legacyDir)
	}

	// 3. Explicit -datadir overrides config.json data_dir
	overrideDir := t.TempDir()
	if got := resolveEffectiveDataDir(cfg.DataDir, overrideDir, paths); got != overrideDir {
		t.Fatalf("explicit -datadir override: got %q, want %q", got, overrideDir)
	}

	// 4. Unknown fields in config.json are ignored predictably (forward-compatible)
	unkPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(unkPath, []byte(`{"host":"127.0.0.1","port":8090,"future_experimental_key":true}`), 0o644); err != nil {
		t.Fatalf("write unknown-field config: %v", err)
	}
	unkCfg, err := loadOrCreateConfig(unkPath, filepath.Dir(unkPath), true)
	if err != nil || unkCfg.Port != 8090 {
		t.Fatalf("unknown field config failed: cfg=%+v err=%v", unkCfg, err)
	}

	// 5. Missing explicit config MUST fail cleanly (not silently create)
	missingPath := filepath.Join(t.TempDir(), "does-not-exist.json")
	if _, err := loadOrCreateConfig(missingPath, t.TempDir(), true); err == nil {
		t.Fatal("expected error for missing explicit config file")
	}

	// 6. Default non-explicit missing config auto-creates a safe localhost default
	autoDir := t.TempDir()
	autoPath := filepath.Join(autoDir, "config.json")
	autoCfg, err := loadOrCreateConfig(autoPath, autoDir, false)
	if err != nil {
		t.Fatalf("auto-create config: %v", err)
	}
	if autoCfg.Host != "127.0.0.1" || autoCfg.Port != 8088 {
		t.Fatalf("unexpected auto-created defaults: %+v", autoCfg)
	}
	if _, statErr := os.Stat(autoPath); statErr != nil {
		t.Fatalf("expected auto-created config at %s: %v", autoPath, statErr)
	}

	// 7. Malformed JSON config MUST fail cleanly (never weaken security)
	badPath := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(badPath, []byte(`{"host": "0.0.0.0", invalid`), 0o644); err != nil {
		t.Fatalf("write bad json: %v", err)
	}
	if _, err := loadOrCreateConfig(badPath, t.TempDir(), true); err == nil {
		t.Fatal("expected error for malformed JSON config")
	}

	// 8. Invalid access_policy mode & invalid CIDR rejected
	if _, err := web.ValidateAccessPolicy(web.AccessPolicyConfig{Mode: "allow_everything"}); err == nil {
		t.Fatal("expected unsupported access_policy mode to fail validation")
	}
	if _, err := web.ValidateAccessPolicy(web.AccessPolicyConfig{Mode: "cidr_allowlist"}); err == nil {
		t.Fatal("expected empty allowed_cidrs to fail validation")
	}
	if _, err := web.ValidateAccessPolicy(web.AccessPolicyConfig{Mode: "cidr_allowlist", AllowedCIDRs: []string{"999.999.0.0/24"}}); err == nil {
		t.Fatal("expected invalid CIDR to fail validation")
	}
	validCIDR, err := web.ValidateAccessPolicy(web.AccessPolicyConfig{Mode: "cidr_allowlist", AllowedCIDRs: []string{"192.168.100.0/24"}})
	if err != nil || validCIDR.Mode != "cidr_allowlist" {
		t.Fatalf("valid cidr_allowlist failed: %+v %v", validCIDR, err)
	}
}

func TestStage305_TokenStoreEnvAndSpacedPathsAndRedaction(t *testing.T) {
	// 9. SVG_ANIMATOR_CONFIG honored identically by server AND -workflow-token-create
	spacedRoot := filepath.Join(t.TempDir(), "SVG Animator Service Dir")
	if err := os.MkdirAll(spacedRoot, 0o755); err != nil {
		t.Fatalf("mkdir spacedRoot: %v", err)
	}
	envCfgPath := filepath.Join(spacedRoot, "config.json")
	if err := os.WriteFile(envCfgPath, []byte(`{
		"host": "0.0.0.0",
		"port": 8088,
		"data_dir": ".",
		"access_policy": {
			"mode": "cidr_allowlist",
			"allowed_cidrs": ["192.168.100.0/24"],
			"allow_lan_ai_config": false
		},
		"output_storage": {
			"temp_dir": "/tmp/s305-temp",
			"temp_max_bytes": 67108864,
			"temp_ttl_seconds": 300,
			"named_destinations": {
				"exports": "/srv/secret-host-path/exports"
			}
		}
	}`), 0o644); err != nil {
		t.Fatalf("write spaced config: %v", err)
	}

	t.Setenv("SVG_ANIMATOR_CONFIG", envCfgPath)
	if got := resolveWorkflowTokenStoreDir("", "", "", "auto"); got != spacedRoot {
		t.Fatalf("SVG_ANIMATOR_CONFIG token store dir: got %q, want %q", got, spacedRoot)
	}

	paths := appruntime.ResolvePaths("server", "", envCfgPath)
	cfg, err := loadOrCreateConfig(paths.ConfigFile, paths.DataDir, true)
	if err != nil {
		t.Fatalf("load spaced config: %v", err)
	}
	effPol, err := web.ValidateAccessPolicy(cfg.AccessPolicy)
	if err != nil {
		t.Fatalf("ValidateAccessPolicy: %v", err)
	}
	dataDir := resolveEffectiveDataDir(cfg.DataDir, "", paths)
	if dataDir != spacedRoot {
		t.Fatalf("spaced dataDir: got %q, want %q", dataDir, spacedRoot)
	}

	// 10. -print-config summary MUST NOT expose raw named destination host paths or credentials
	summary := buildEffectiveConfigSummary("server", paths, cfg, effPol, "0.0.0.0:8088", dataDir, true)
	rawBytes, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	rawStr := string(rawBytes)
	if strings.Contains(rawStr, "/srv/secret-host-path/exports") {
		t.Fatalf("print-config summary leaked raw named_destination host path: %s", rawStr)
	}
	if !strings.Contains(rawStr, `"exports"`) {
		t.Fatalf("print-config summary missing namedDestinationKeys entry 'exports': %s", rawStr)
	}
	if !strings.Contains(rawStr, "studio_library.db") || !strings.Contains(rawStr, "workflow_tokens.json") {
		t.Fatalf("print-config summary missing resolved DB/token paths: %s", rawStr)
	}

	// 11. WIN-01: Windows PowerShell 5.1 / Notepad UTF-8 BOM (0xEF 0xBB 0xBF) in config.json must parse cleanly
	bomCfgPath := filepath.Join(t.TempDir(), "bom_config.json")
	bomJSON := append([]byte("\xef\xbb\xbf"), []byte(`{"host":"127.0.0.1","port":18095,"data_dir":"./data"}`)...)
	if err := os.WriteFile(bomCfgPath, bomJSON, 0o600); err != nil {
		t.Fatalf("write bom_config.json: %v", err)
	}
	bomCfg, err := loadOrCreateConfig(bomCfgPath, t.TempDir(), true)
	if err != nil || bomCfg.Port != 18095 {
		t.Fatalf("expected UTF-8 BOM config.json to parse cleanly (WIN-01), got port=%d err=%v", bomCfg.Port, err)
	}
}
