package main

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/web"
)

func TestStage35B_InitConfigConservativeDefaultsAndIdempotency(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "etc", "config.json")
	dataDir := filepath.Join(tmpDir, "var", "lib", "svg-animator")

	created, err := writeFirstRunConfig(cfgPath, dataDir)
	if err != nil || !created {
		t.Fatalf("writeFirstRunConfig initial failed: created=%v err=%v", created, err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read created config: %v", err)
	}
	var parsed AppConfig
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("parse created config: %v", err)
	}
	if parsed.Host != "127.0.0.1" || parsed.Port != 8088 || parsed.DataDir != dataDir {
		t.Fatalf("unexpected first-run config values: %+v", parsed)
	}
	if parsed.AccessPolicy.Mode != "localhost_only" || parsed.AccessPolicy.AllowLanAIConfig {
		t.Fatalf("expected conservative localhost_only access_policy, got %+v", parsed.AccessPolicy)
	}
	// Ensure zero embedded credentials or private hostnames in generated config
	lower := strings.ToLower(string(raw))
	for _, forbidden := range []string{"password", "secret", "token", "kiwiberry", "blackgrape", "hazelnut", "raisin", "quince"} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("first-run config unexpectedly contains %q: %s", forbidden, string(raw))
		}
	}

	// Second call must NOT overwrite customized config
	custom := `{"host":"127.0.0.1","port":9099,"data_dir":"./custom","access_policy":{"mode":"localhost_only"}}`
	if err := os.WriteFile(cfgPath, []byte(custom), 0o640); err != nil {
		t.Fatalf("overwrite custom config: %v", err)
	}
	created2, err := writeFirstRunConfig(cfgPath, dataDir)
	if err != nil || created2 {
		t.Fatalf("expected idempotent no-op when config exists, got created=%v err=%v", created2, err)
	}
	after, _ := os.ReadFile(cfgPath)
	if string(after) != custom {
		t.Fatalf("writeFirstRunConfig clobbered existing config file")
	}
}

func TestStage35B_ResolveEffectiveCacheDirSystemdAndServerDataDir(t *testing.T) {
	paths := appruntime.AppPaths{
		Mode:      "server",
		CacheDir:  "/nonexistent/.cache/svg-animator",
		LegacyCWD: false,
	}
	// 1. Server mode without CACHE_DIRECTORY anchors inside dataDir/cache (never /nonexistent)
	t.Setenv("CACHE_DIRECTORY", "")
	got := resolveEffectiveCacheDir("server", "/var/lib/svg-animator", paths)
	want := filepath.Join("/var/lib/svg-animator", "cache")
	if got != want {
		t.Fatalf("server cache dir: got %q, want %q", got, want)
	}

	// 2. systemd CACHE_DIRECTORY takes precedence when set
	sysCache := t.TempDir()
	t.Setenv("CACHE_DIRECTORY", sysCache)
	gotSys := resolveEffectiveCacheDir("server", "/var/lib/svg-animator", paths)
	if gotSys != sysCache {
		t.Fatalf("systemd CACHE_DIRECTORY: got %q, want %q", gotSys, sysCache)
	}
}

func TestStage35B_BusyPortHandlingDesktopFallbackAndServerError(t *testing.T) {
	// Occupy an ephemeral localhost port cleanly
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen blocker: %v", err)
	}
	defer blocker.Close()
	busyAddr := blocker.Addr().String()

	// Desktop mode must fall back cleanly to another free loopback port without failing
	deskLn, err := web.ListenWithBusyPortHandling("desktop", busyAddr)
	if err != nil {
		t.Fatalf("expected desktop mode to fall back cleanly when %s is busy, got err: %v", busyAddr, err)
	}
	if deskLn.Addr().String() == busyAddr {
		_ = deskLn.Close()
		t.Fatalf("desktop fallback unexpectedly bound same busy address %s", busyAddr)
	}
	_ = deskLn.Close()

	// Server mode must return a clear, actionable port-conflict error
	if _, err := web.ListenWithBusyPortHandling("server", busyAddr); err == nil {
		t.Fatalf("expected server mode to fail on busy port %s", busyAddr)
	} else if !strings.Contains(strings.ToLower(err.Error()), "already in use") || !strings.Contains(err.Error(), "-port") {
		t.Fatalf("expected actionable server port-conflict error mentioning -port, got: %v", err)
	}
}

func TestStage35B_BuiltInFunctionalSmokeTest(t *testing.T) {
	rep := runSmokeTest()
	if !rep.Passed {
		t.Fatalf("built-in -smoke-test failed: %+v", rep)
	}
	if len(rep.Checks) < 9 {
		t.Fatalf("expected >= 9 smoke checks, got %d: %+v", len(rep.Checks), rep.Checks)
	}
}

func TestStage35B_ExampleConfigsDecodeStrictlyWithZeroUnknownFields(t *testing.T) {
	examples := []string{
		filepath.Join("..", "..", "packaging", "linux", "config.server.example.json"),
		filepath.Join("..", "..", "packaging", "linux", "config.lan-example.json"),
	}
	for _, ex := range examples {
		raw, err := os.ReadFile(ex)
		if err != nil {
			t.Fatalf("read %s: %v", ex, err)
		}
		var parsed AppConfig
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&parsed); err != nil {
			t.Fatalf("example config %s has unknown or invalid JSON field: %v", ex, err)
		}
		if _, err := web.ValidateAccessPolicy(parsed.AccessPolicy); err != nil {
			t.Fatalf("example config %s failed ValidateAccessPolicy: %v", ex, err)
		}
	}
}

func TestStage35B_QueuePendingOpenAcceptsFileURIAndLocalPath(t *testing.T) {
	tmp := t.TempDir()
	svaFile := filepath.Join(tmp, "sample project.sva")
	if err := os.WriteFile(svaFile, []byte("PK"), 0o600); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(tmp, "cache")
	uri := "file://" + filepath.ToSlash(svaFile)
	if !strings.HasPrefix(uri, "file:///") {
		uri = "file:///" + strings.TrimPrefix(filepath.ToSlash(svaFile), "/")
	}
	uri = strings.ReplaceAll(uri, " ", "%20")
	if err := appruntime.QueuePendingOpen(cacheDir, uri); err != nil {
		t.Fatalf("QueuePendingOpen(file:// URI) failed: %v", err)
	}
	got, err := appruntime.ConsumePendingOpen(cacheDir)
	if err != nil || got != svaFile {
		t.Fatalf("ConsumePendingOpen got (%q, %v), want (%q, nil)", got, err, svaFile)
	}
}

func TestStage35C_InstallationManualJSONExamplesParseStrictly(t *testing.T) {
	reJSONBlock := regexp.MustCompile("(?s)```json\\r?\\n(.*?)\\r?\\n```")
	cfgDoc := filepath.Join("..", "..", "docs", "installation", "CONFIGURATION-AND-SECURITY.md")
	raw, err := os.ReadFile(cfgDoc)
	if err != nil {
		t.Fatalf("read %s: %v", cfgDoc, err)
	}
	matches := reJSONBlock.FindAllStringSubmatch(string(raw), -1)
	if len(matches) < 3 {
		t.Fatalf("expected >= 3 JSON configuration examples in %s, found %d", cfgDoc, len(matches))
	}
	for i, m := range matches {
		var parsed AppConfig
		dec := json.NewDecoder(strings.NewReader(m[1]))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&parsed); err != nil {
			t.Fatalf("JSON example #%d in %s failed strict AppConfig decode: %v", i+1, cfgDoc, err)
		}
		if _, err := web.ValidateAccessPolicy(parsed.AccessPolicy); err != nil {
			t.Fatalf("JSON example #%d in %s failed ValidateAccessPolicy: %v", i+1, cfgDoc, err)
		}
	}
}
