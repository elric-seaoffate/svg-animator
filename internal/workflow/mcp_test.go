package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPServer_StdioProtocolAndSandboxedExecution(t *testing.T) {
	srv := &MCPServer{
		WorkspaceRoot: t.TempDir(),
		EngineVersion: "1.3.0-stage22-test",
	}

	masterYAML := `schemaVersion: "1.0.0"
project:
  id: "mcp-demo"
  name: "MCP Demo"
  version: "1.0.0"
subprojects:
  - id: "ui"
    name: "UI"
    stages:
      - id: "card"
        name: "Card"
        tasks:
          - id: "canvas"
            skill: "canvas.configure"
            params: { width: 240, height: 120, bgColor: "#0a0e1a" }
          - id: "panel"
            skill: "primitive.create"
            dependsOn: ["canvas"]
            params: { kind: "chamfered-panel", width: 180, height: 80, chamferTL: 12, chamferBR: 12 }
          - id: "export-svg"
            skill: "export.dt_svg"
            dependsOn: ["panel"]
            outputPath: "card.svg"
            validations: [{ type: "dt_safe_svg" }]
`

	reqs := []map[string]any{
		{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}},
		{"jsonrpc": "2.0", "method": "notifications/initialized"},
		{"jsonrpc": "2.0", "id": 2, "method": "ping"},
		{"jsonrpc": "2.0", "id": 3, "method": "tools/list"},
		{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": map[string]any{"name": "workflow_discover_capabilities", "arguments": map[string]any{}}},
		{"jsonrpc": "2.0", "id": 5, "method": "tools/call", "params": map[string]any{"name": "workflow_init_project", "arguments": map[string]any{"projectId": "mcp-demo", "masterScript": masterYAML}}},
		{"jsonrpc": "2.0", "id": 6, "method": "tools/call", "params": map[string]any{"name": "workflow_validate_project", "arguments": map[string]any{"projectId": "mcp-demo"}}},
		{"jsonrpc": "2.0", "id": 7, "method": "tools/call", "params": map[string]any{"name": "workflow_execute_project", "arguments": map[string]any{"projectId": "mcp-demo", "approved": true}}},
		{"jsonrpc": "2.0", "id": 8, "method": "tools/call", "params": map[string]any{"name": "workflow_get_history", "arguments": map[string]any{"projectId": "mcp-demo"}}},
		// Sandbox traversal attempt must return isError: true
		{"jsonrpc": "2.0", "id": 9, "method": "tools/call", "params": map[string]any{"name": "workflow_validate_project", "arguments": map[string]any{"projectId": "../escape"}}},
	}

	var inBuf bytes.Buffer
	for _, r := range reqs {
		b, _ := json.Marshal(r)
		inBuf.Write(b)
		inBuf.WriteByte('\n')
	}

	var outBuf bytes.Buffer
	if err := srv.ServeStdio(context.Background(), &inBuf, &outBuf); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(outBuf.String()), "\n")
	if len(lines) != 9 { // 10 requests minus 1 notification
		t.Fatalf("expected 9 JSON-RPC responses, got %d:\n%s", len(lines), outBuf.String())
	}

	// Verify tools/list returns 12 tools
	var listResp jsonRPCResponse
	if err := json.Unmarshal([]byte(lines[2]), &listResp); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	resMap := listResp.Result.(map[string]any)
	tools := resMap["tools"].([]any)
	if len(tools) != len(MCPToolCatalog()) || len(tools) < 19 {
		t.Fatalf("expected %d MCP tools (>=19), got %d", len(MCPToolCatalog()), len(tools))
	}

	// Verify execute succeeded (response index 6, id 7)
	var execResp jsonRPCResponse
	if err := json.Unmarshal([]byte(lines[6]), &execResp); err != nil {
		t.Fatalf("unmarshal execute: %v", err)
	}
	if execResp.Result.(map[string]any)["isError"] != false {
		t.Fatalf("expected MCP execute isError=false, got %+v", execResp.Result)
	}

	// Verify sandbox traversal rejected (response index 8, id 9)
	var badResp jsonRPCResponse
	if err := json.Unmarshal([]byte(lines[8]), &badResp); err != nil {
		t.Fatalf("unmarshal badResp: %v", err)
	}
	if badResp.Result.(map[string]any)["isError"] != true {
		t.Fatalf("expected MCP sandbox traversal to return isError=true, got %+v", badResp.Result)
	}
}
