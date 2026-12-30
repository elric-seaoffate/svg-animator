package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStage36A_C26_MCPCallReturnsNonZeroOnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"result":  map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": "tool failed"}}},
		})
	}))
	defer srv.Close()

	code := run([]string{"--url", srv.URL, "mcp", "call", "--tool", "workflow_list_skills"})
	if code == 0 {
		t.Fatalf("C-26 regression: mcp call returned 0 when MCP result had isError:true")
	}

	srvRPC := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"error":   map[string]any{"code": -32000, "message": "rpc boom"},
		})
	}))
	defer srvRPC.Close()

	if code2 := run([]string{"--url", srvRPC.URL, "mcp", "call", "--tool", "workflow_list_skills"}); code2 == 0 {
		t.Fatalf("C-26 regression: mcp call returned 0 when MCP response had JSON-RPC error")
	}
}

func TestStage36A_C26_ExportChecksOutPathBeforeNetwork(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Missing --out in stream delivery mode must fail BEFORE calling remote server
	code := run([]string{"--url", srv.URL, "export", "--format", "svg", "--delivery", "stream"})
	if code == 0 {
		t.Fatalf("expected non-zero exit when --out is missing for delivery=stream")
	}
	if called {
		t.Fatalf("C-26 regression: export called remote server before checking required --out flag")
	}
}

func TestStage36A_DiscoverAgainstMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/agent/v1/discovery" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"service":"svg-animator","version":"1.4.1"}`))
	}))
	defer srv.Close()

	if code := run([]string{"--url", srv.URL, "discover"}); code != 0 {
		t.Fatalf("discover returned %d, want 0", code)
	}
}
