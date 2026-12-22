package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStage24AtomicBatchUpdateAndRollback(t *testing.T) {
	ws, wsDir := setupStage24TestWorkspace(t)
	defer ws.Close()

	origMaster, _ := os.ReadFile(filepath.Join(wsDir, "master.yaml"))
	origBadge, _ := os.ReadFile(filepath.Join(wsDir, "scripts", "badge.yaml"))

	// 1. Invalid batch (contains unknown skill in badge.yaml + valid edit to master.yaml) -> must roll back completely!
	newMaster := strings.Replace(string(origMaster), `version: "1.0.0"`, `version: "1.1.0"`, 1)
	badBadge := strings.Replace(string(origBadge), `skill: "primitive.create"`, `skill: "os.shell_exec_evil"`, 1)
	resFail, err := ApplyAtomicScriptBatch(ws, BatchScriptUpdateRequest{
		MasterScript: &newMaster,
		ChildScripts: map[string]string{
			"scripts/badge.yaml": badBadge,
		},
	})
	if err == nil || (resFail != nil && resFail.Applied) {
		t.Fatalf("expected invalid atomic batch to fail and NOT apply, err=%v res=%+v", err, resFail)
	}
	// Confirm live workspace files are 100% byte-identical to before!
	afterFailMaster, _ := os.ReadFile(filepath.Join(wsDir, "master.yaml"))
	afterFailBadge, _ := os.ReadFile(filepath.Join(wsDir, "scripts", "badge.yaml"))
	if string(afterFailMaster) != string(origMaster) || string(afterFailBadge) != string(origBadge) {
		t.Fatalf("failed batch mutated live workspace files!")
	}

	// 2. Path traversal attempt -> rejected immediately
	if _, err := ApplyAtomicScriptBatch(ws, BatchScriptUpdateRequest{
		ChildScripts: map[string]string{"../escape.yaml": "evil"},
	}); err == nil {
		t.Fatalf("expected path traversal rejection in batch update")
	}

	// 3. Valid atomic batch -> updates both files cleanly and passes validation
	goodBadge := strings.Replace(string(origBadge), "width: 110", "width: 132", 1)
	resOK, err := ApplyAtomicScriptBatch(ws, BatchScriptUpdateRequest{
		MasterScript: &newMaster,
		ChildScripts: map[string]string{
			"scripts/badge.yaml": goodBadge,
		},
	})
	if err != nil || !resOK.Applied || len(resOK.UpdatedFiles) != 2 {
		t.Fatalf("expected valid atomic batch to apply 2 files, err=%v res=%+v", err, resOK)
	}
	afterOKMaster, _ := os.ReadFile(filepath.Join(wsDir, "master.yaml"))
	afterOKBadge, _ := os.ReadFile(filepath.Join(wsDir, "scripts", "badge.yaml"))
	if !strings.Contains(string(afterOKMaster), `version: "1.1.0"`) || !strings.Contains(string(afterOKBadge), "width: 132") {
		t.Fatalf("atomic batch did not persist expected updates")
	}
}

func TestStage24MCPResourcesAndExpandedTools(t *testing.T) {
	wsRoot := t.TempDir()
	wsDir := filepath.Join(wsRoot, "mcp-s24")
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	// Populate simple valid workspace
	masterYAML := `schemaVersion: "1.0.0"
approvalRequired: false
project:
  id: "mcp-s24"
  name: "MCP Stage 24 Project"
  version: "1.0.0"
subprojects:
  - id: "ui"
    name: "UI"
    stages:
      - id: "icon"
        name: "Icon"
        scriptRef: "scripts/icon.yaml"
`
	iconYAML := `schemaVersion: "1.0.0"
id: "icon-script"
name: "Icon"
version: "1.0.0"
tasks:
  - id: "canvas"
    name: "Canvas"
    skill: "canvas.configure"
    params:
      width: 120
      height: 120
      bgColor: "#070b14"
  - id: "shape"
    name: "Star"
    skill: "primitive.create"
    dependsOn: ["canvas"]
    params:
      slot: "star"
      name: "star"
      kind: "star"
      x: 50
      y: 50
      width: 80
      height: 80
      fill: "#38bdf8"
  - id: "out"
    name: "Export"
    skill: "export.svg"
    dependsOn: ["shape"]
    outputPath: "outputs/star.svg"
`
	_ = os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(masterYAML), 0o644)
	_ = os.WriteFile(filepath.Join(wsDir, "scripts", "icon.yaml"), []byte(iconYAML), 0o644)
	_ = ws.Close()

	srv := &MCPServer{WorkspaceRoot: wsRoot, EngineVersion: "1.3.0-stage24"}
	reqs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/list","params":{}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"workflow_plan_impact","arguments":{"projectId":"mcp-s24","scope":"full"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"workflow_execute_project","arguments":{"projectId":"mcp-s24","approved":true}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/read","params":{"uri":"workflow://projects/mcp-s24/manifest"}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"workflow_list_libraries","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"resources/read","params":{"uri":"workflow://projects/mcp-s24/artifacts/../../etc/passwd"}}`,
	}
	var outBuf bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(strings.Join(reqs, "\n")+"\n"), &outBuf); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(outBuf.String()), "\n")
	if len(lines) != len(reqs) {
		t.Fatalf("expected %d responses, got %d", len(reqs), len(lines))
	}

	var respInit, respTools, respRes, respImpact, respManifest, respEscape map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &respInit)
	_ = json.Unmarshal([]byte(lines[1]), &respTools)
	_ = json.Unmarshal([]byte(lines[2]), &respRes)
	_ = json.Unmarshal([]byte(lines[3]), &respImpact)
	_ = json.Unmarshal([]byte(lines[5]), &respManifest)
	_ = json.Unmarshal([]byte(lines[7]), &respEscape)

	// Verify initialize advertises resources
	caps := respInit["result"].(map[string]any)["capabilities"].(map[string]any)
	if caps["resources"] == nil {
		t.Fatalf("expected resources capability in MCP initialize response")
	}
	// Verify MCP tool count matches live catalog (Stage 24 base 19 + Stage 33 applet tools)
	tools := respTools["result"].(map[string]any)["tools"].([]any)
	if len(tools) != len(MCPToolCatalog()) || len(tools) < 22 {
		t.Fatalf("expected %d MCP tools (>=22), got %d", len(MCPToolCatalog()), len(tools))
	}
	// Verify resources/list returns core workflow:// URIs
	resources := respRes["result"].(map[string]any)["resources"].([]any)
	if len(resources) < 4 {
		t.Fatalf("expected >=4 MCP resources, got %d", len(resources))
	}
	// Verify impact tool returned 3 tasksToCreate
	impStruct := respImpact["result"].(map[string]any)["structuredContent"].(map[string]any)
	if len(impStruct["tasksToCreate"].([]any)) != 3 {
		t.Fatalf("expected 3 tasksToCreate from MCP workflow_plan_impact, got %+v", impStruct)
	}
	// Verify manifest resource read succeeded
	if respManifest["error"] != nil {
		t.Fatalf("expected workflow://projects/mcp-s24/manifest read to succeed, got error: %v", respManifest["error"])
	}
	// Verify path traversal resource read is rejected
	if respEscape["error"] == nil {
		t.Fatalf("expected path traversal resource URI to return JSON-RPC error")
	}
}
