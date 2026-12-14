package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestStage25APIRateLimiterAndTokenRotationEndpoints(t *testing.T) {
	dataDir := t.TempDir()
	cfgPath := filepath.Join(dataDir, "config.json")
	h := NewHandlerWithRateLimitForTest(ServerConfig{
		DataDir:    dataDir,
		ConfigPath: cfgPath,
		Version:    "1.4.0-rc1",
	}, 4, time.Minute)

	loopbackReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:8088"+path, &buf)
		req.RemoteAddr = "127.0.0.1:54321"
		req.Header.Set("Origin", "http://127.0.0.1:8088")
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. Mint token with TTL via POST /api/workflow/v1/tokens
	createRR := loopbackReq("POST", "/api/workflow/v1/tokens", map[string]any{
		"label":      "s25-sec",
		"ttlSeconds": 3600,
	})
	if createRR.Code != http.StatusCreated {
		t.Fatalf("create token failed (%d): %s", createRR.Code, createRR.Body.String())
	}
	var createRes struct {
		Token  string `json:"token"`
		Record struct {
			TokenID   string `json:"tokenId"`
			ExpiresAt string `json:"expiresAt"`
		} `json:"record"`
	}
	_ = json.Unmarshal(createRR.Body.Bytes(), &createRes)
	if createRes.Token == "" || createRes.Record.ExpiresAt == "" {
		t.Fatalf("expected token and expiresAt: %s", createRR.Body.String())
	}

	// 2. Rotate token via POST /api/workflow/v1/tokens/rotate
	rotRR := loopbackReq("POST", "/api/workflow/v1/tokens/rotate", map[string]any{
		"tokenId":    createRes.Record.TokenID,
		"ttlSeconds": 7200,
	})
	if rotRR.Code != http.StatusOK {
		t.Fatalf("rotate token failed (%d): %s", rotRR.Code, rotRR.Body.String())
	}
	var rotRes struct {
		Token  string `json:"token"`
		Record struct {
			TokenID     string `json:"tokenId"`
			RotatedFrom string `json:"rotatedFrom"`
		} `json:"record"`
	}
	_ = json.Unmarshal(rotRR.Body.Bytes(), &rotRes)
	if rotRes.Token == "" || rotRes.Record.RotatedFrom != createRes.Record.TokenID {
		t.Fatalf("unexpected rotate response: %s", rotRR.Body.String())
	}

	// 3. Old rotated token returns 401; new token works; 5th request hits HTTP 429 Too Many Requests!
	bearerReq := func(tok string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8088/api/workflow/v1/libraries", nil)
		req.RemoteAddr = "127.0.0.1:54322"
		req.Header.Set("Authorization", "Bearer "+tok)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	if rr := bearerReq(createRes.Token); rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on revoked pre-rotation token, got %d", rr.Code)
	}
	for i := 0; i < 4; i++ {
		if rr := bearerReq(rotRes.Token); rr.Code != http.StatusOK {
			t.Fatalf("expected 200 on request %d within rate limit, got %d", i+1, rr.Code)
		}
	}
	rlRR := bearerReq(rotRes.Token)
	if rlRR.Code != http.StatusTooManyRequests || rlRR.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 Too Many Requests with Retry-After header, got %d (Retry-After=%q)", rlRR.Code, rlRR.Header().Get("Retry-After"))
	}

	// 4. Revoke via DELETE /api/workflow/v1/tokens/{id}
	delRR := loopbackReq("DELETE", "/api/workflow/v1/tokens/"+rotRes.Record.TokenID, nil)
	if delRR.Code != http.StatusOK {
		t.Fatalf("DELETE /tokens/{id} failed (%d): %s", delRR.Code, delRR.Body.String())
	}
}
