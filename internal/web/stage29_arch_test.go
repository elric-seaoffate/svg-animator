package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/db"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/protocol"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage29Arch_ARCH005_ARCH007_ARCH017_WidgetExportAndRunMethods(t *testing.T) {
	dataDir := t.TempDir()
	if err := db.InitDB(filepath.Join(dataDir, "studio_library.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	defer db.CloseDB()

	h, wfState, err := NewAccessPolicyHandlerForTest(ServerConfig{
		DataDir:      dataDir,
		ConfigPath:   filepath.Join(dataDir, "config.json"),
		AccessPolicy: AccessPolicyConfig{Mode: "public_unauthenticated"},
	}, 200, time.Minute)
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	// 1. ARCH-005: GET /api/export/widget-package?id=999999 returns 404 (not 500)
	rr404 := httptest.NewRecorder()
	h.ServeHTTP(rr404, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/export/widget-package?id=999999", nil))
	if rr404.Code != http.StatusNotFound {
		t.Fatalf("ARCH-005 REGRESSION: missing project widget-package returned %d (want 404)", rr404.Code)
	}

	// 2. ARCH-005: POST /api/export/widget-package handles Studio v1.2.0 schemaJson with "overlays": []
	body := `{"name":"StudioV12","schemaJson":{"version":"1.2.0","overlays":[],"canvas":{"width":200,"height":80},"nodes":[{"id":"1","name":"btn","shape":"rounded","x":50,"y":50,"width":120,"height":40,"text":"OK"}]}}`
	rrWP := httptest.NewRecorder()
	h.ServeHTTP(rrWP, httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8088/api/export/widget-package", strings.NewReader(body)))
	if rrWP.Code != http.StatusOK || rrWP.Body.Len() < 100 {
		t.Fatalf("ARCH-005 REGRESSION: POST /api/export/widget-package failed on overlays:[] schema (status=%d body=%s)", rrWP.Code, rrWP.Body.String())
	}

	// 3. ARCH-007: GET /api/workflow/v1/runs/r1/cancel MUST return 405 Method Not Allowed
	tok, _, _ := wfState.tokens.CreateToken("exec", enginewf.AllPermissionScopes())
	reqCancel := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8088/api/workflow/v1/runs/r1/cancel", nil)
	reqCancel.Header.Set("Authorization", "Bearer "+tok)
	rrCancel := httptest.NewRecorder()
	h.ServeHTTP(rrCancel, reqCancel)
	if rrCancel.Code != http.StatusMethodNotAllowed {
		t.Fatalf("ARCH-007 REGRESSION: GET /runs/r1/cancel returned %d (want 405)", rrCancel.Code)
	}

	// 4. ARCH-017: Protocol Scene.CompileSVG and Widget.GetEligibleProperties reject malformed JSON
	if _, err := protocol.Dispatch("Scene.CompileSVG", []byte(`{bad`)); err == nil {
		t.Fatal("ARCH-017 REGRESSION: malformed Scene.CompileSVG payload was not rejected")
	}
	if _, err := protocol.Dispatch("Widget.GetEligibleProperties", []byte(`{bad`)); err == nil {
		t.Fatal("ARCH-017 REGRESSION: malformed Widget.GetEligibleProperties payload was not rejected")
	}
}
