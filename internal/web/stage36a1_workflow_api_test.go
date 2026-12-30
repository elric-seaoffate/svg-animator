package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage36A1_WorkflowREST_NoSideEffectReadAndProtectedDTExport(t *testing.T) {
	tmp := t.TempDir()
	cfg := ServerConfig{
		BindAddr:   "127.0.0.1:8088",
		DataDir:    tmp,
		ConfigPath: filepath.Join(tmp, "config.json"),
		Version:    "1.4.2-stage36a1-test",
	}
	mux := http.NewServeMux()
	registerWorkflowRoutes(mux, cfg)

	// Mint a read-only workflow:discover token and a full-scope token (so dt-export tests the path guard, not 403 scope)
	tm, err := appwf.NewTokenManager(filepath.Join(tmp, "workflow_tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := tm.CreateToken("s36a1-reader", []enginewf.PermissionScope{enginewf.ScopeDiscover})
	if err != nil {
		t.Fatal(err)
	}
	fullTok, _, err := tm.CreateToken("s36a1-full", enginewf.AllPermissionScopes())
	if err != nil {
		t.Fatal(err)
	}

	// 1. C-SEC-05 & REV-E-09: GET /api/workflow/v1/skills?projectId=ghost-proj&category=export
	// must NOT create workflows/ghost-proj on disk and should return 404 PROJECT_NOT_FOUND.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/skills?projectId=ghost-proj&category=export", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /skills for nonexistent project expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, statErr := os.Stat(filepath.Join(tmp, "workflows", "ghost-proj")); !os.IsNotExist(statErr) {
		t.Fatalf("C-SEC-05 regression: read-only GET /skills created workspace directory for nonexistent ghost-proj")
	}

	// 1b. C-REV-01: GET /api/workflow/v1/components?projectId=ghost-comp-proj must return 404 and NOT create a directory.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/components?projectId=ghost-comp-proj", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("C-REV-01 regression: GET /components for nonexistent project expected 404, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, statErr := os.Stat(filepath.Join(tmp, "workflows", "ghost-comp-proj")); !os.IsNotExist(statErr) {
		t.Fatalf("C-REV-01 regression: read-only GET /components created workspace directory for nonexistent ghost-comp-proj")
	}

	// 2. C-SEC-05: GET /api/workflow/v1/projects/ghost-proj/history must NOT create workflows/ghost-proj.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/projects/ghost-proj/history", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("expected error for nonexistent project history, got 200")
	}
	if _, statErr := os.Stat(filepath.Join(tmp, "workflows", "ghost-proj")); !os.IsNotExist(statErr) {
		t.Fatalf("C-SEC-05 regression: GET /projects/ghost-proj/history created workspace directory")
	}

	// 3. C-SEC-01 & REV-E-09: Create a real project, verify GET /skills?projectId=real-proj&category=export returns 200,
	// and verify dt-export rejects protected DB paths (including backslash variants).
	realProjDir := filepath.Join(tmp, "workflows", "real-proj")
	ws, err := appwf.InitWorkspace(realProjDir)
	if err != nil {
		t.Fatal(err)
	}
	ws.Close()

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/skills?projectId=real-proj&category=export", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /skills for existing project expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	for _, badPath := range []string{"workflow.db", `.\workflow.db`, "workflow.db-wal", "WORKFLOW.DB."} {
		body, _ := json.Marshal(map[string]any{"svgArtifactPath": badPath, "sceneKey": "test"})
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/workflow/v1/projects/real-proj/dt-export", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+fullTok)
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("C-SEC-01 regression: dt-export path %q returned HTTP %d (expected 403 PROTECTED_PATH): %s", badPath, rec.Code, rec.Body.String())
		}
	}
}

func TestStage36A1_DHIGH02_AudioInspectRejectsHLSDisguisedAsOGG(t *testing.T) {
	hlsPlaylist := "#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:1.0,\nfile:///etc/passwd\n#EXT-X-ENDLIST\n"
	// D-ASSURE-LOW-01: Use exact audioInspectRequest JSON keys ("audioName", "audioB64") so
	// handleAudioInspect decodes the payload and reaches ProbeAudioFile / DetectSafeAudioDemuxer!
	payload, _ := json.Marshal(map[string]any{
		"audioName": "evil.ogg",
		"audioB64":  base64.StdEncoding.EncodeToString([]byte(hlsPlaylist)),
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/export/audio/inspect", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	handleAudioInspect(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("D-HIGH-02 regression: expected HTTP 400/422 for disguised HLS playlist, got %d (%s)", rec.Code, rec.Body.String())
	}
	body := strings.ToLower(rec.Body.String())
	if strings.Contains(body, "/etc/passwd") || strings.Contains(body, "ffmpeg") {
		t.Fatalf("D-HIGH-02 regression: error response leaked internal path or ffmpeg details: %s", rec.Body.String())
	}
}

func TestStage36A1_ADV_B03_RateLimiterPinnedKeyCapPreventsUnboundedGrowth(t *testing.T) {
	rl := NewAPIRateLimiter(5, time.Minute)
	rl.maxBuckets = 64
	rl.isPinKey = func(k string) bool { return strings.HasPrefix(k, "pin:") }
	// Fill all 64 slots with pinned keys; further distinct keys must fail closed without unbounded map growth.
	for i := 0; i < 64; i++ {
		if ok, _ := rl.Allow(fmt.Sprintf("pin:%d", i)); !ok {
			t.Fatalf("expected initial pinned key %d to be allowed", i)
		}
	}
	for i := 64; i < 120; i++ {
		if ok, _ := rl.Allow(fmt.Sprintf("pin:%d", i)); ok {
			t.Fatalf("ADV-B-03 regression: rate limiter allowed new pinned key %d past maxBuckets ceiling", i)
		}
	}
	rl.mu.Lock()
	count := len(rl.buckets)
	rl.mu.Unlock()
	if count > 64 {
		t.Fatalf("ADV-B-03 regression: rate limiter map grew to %d > maxBuckets (64)", count)
	}
}
