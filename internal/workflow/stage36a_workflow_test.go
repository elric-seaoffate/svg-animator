package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage36A_C12_DTTelemetryDoesNotDoublePrefixGroupID(t *testing.T) {
	s := scene.NewScene()
	n1 := s.CreateNode(scene.Node{Name: "cpu-box", X: 30, Y: 50, Width: 100, Height: 60}, nil, false)
	n2 := s.CreateNode(scene.Node{Name: "cpu-lbl", X: 70, Y: 50, Width: 80, Height: 40}, nil, false)
	grp, err := s.CreateGroup("cpu-panel", []scene.GroupMember{
		{Type: scene.SelectionNode, ID: n1.ID},
		{Type: scene.SelectionNode, ID: n2.ID},
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	manifest, _, err := BuildDTTelemetryManifest(s, "cpu-panel", "CPU Panel")
	if err != nil {
		t.Fatalf("BuildDTTelemetryManifest: %v", err)
	}
	if len(manifest.Instances) != 1 {
		t.Fatalf("expected 1 DT telemetry instance, got %d", len(manifest.Instances))
	}
	inst := manifest.Instances[0]
	if strings.HasPrefix(inst.SemanticTarget, "group-group-") {
		t.Fatalf("C-12 regression: double-prefixed SemanticTarget %q", inst.SemanticTarget)
	}
	if inst.SemanticTarget != string(grp.ID) {
		t.Fatalf("expected SemanticTarget=%q, got %q", string(grp.ID), inst.SemanticTarget)
	}
}

func TestStage36A_C01_C02_GroupCreateFlowFromToOpticsAndSlideCamera(t *testing.T) {
	wsDir := t.TempDir()
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	masterYAML := `
schemaVersion: "1.0.0"
project:
  id: s36a-skills
  name: Stage 36A Skill Execution Parity
  version: "1.0.0"
theme:
  version: "1.0.0"
  palette:
    primary: "#38bdf8"
subprojects:
  - id: main
    name: Main
    stages:
      - id: build
        name: Build
        tasks:
          - id: n1
            name: Node A
            skill: node.create
            params:
              name: nodeA
              text: A
              x: 25
              y: 50
          - id: n2
            name: Node B
            skill: node.create
            dependsOn: ["n1"]
            params:
              name: nodeB
              text: B
              x: 75
              y: 50
          - id: grp
            name: Group Nodes
            skill: group.create
            dependsOn: ["n1", "n2"]
            params:
              name: pair
              members: ["node:1", "nodeB"]
              opacity: 0.85
              speed: 1.5
          - id: flw
            name: Connect A to B
            skill: flow.create
            dependsOn: ["n1", "n2"]
            params:
              name: linkAB
              from: nodeA
              to: nodeB
              color: "${theme.palette.primary}"
          - id: opt
            name: Configure Optics
            skill: optics.configure
            dependsOn: ["grp"]
            params:
              vignette: 0.45
              bloom: 0.2
          - id: pres
            name: Configure Presentation
            skill: presentation.configure
            dependsOn: ["opt"]
            params:
              enabled: true
              title: "S36A Deck"
          - id: slide1
            name: Add Slide
            skill: presentation.slide.add
            dependsOn: ["pres"]
            params:
              title: "Slide 1"
              camera:
                mode: "custom"
                x: 35
                y: 45
                zoom: 1.5
          - id: exp
            name: Export SVG
            skill: export.svg
            dependsOn: ["flw", "slide1"]
            outputPath: "out.svg"
            params:
              widgetIsolated: true
`
	if err := os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(masterYAML), 0o600); err != nil {
		t.Fatalf("write master.yaml: %v", err)
	}
	res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Scope: "full", Approved: true})
	if err != nil {
		t.Fatalf("ExecuteWorkspace failed: %v", err)
	}
	if res.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("expected completed, got %q", res.Run.Status)
	}
	// Verify per-task checkpoint files exist without clobbering (C-03)
	cpDir := filepath.Join(wsDir, "checkpoints", res.Run.RunID)
	entries, err := os.ReadDir(cpDir)
	if err != nil {
		t.Fatalf("ReadDir checkpoints: %v", err)
	}
	if len(entries) < 8 {
		t.Fatalf("C-03 regression: expected >=8 distinct per-task checkpoint files, got %d", len(entries))
	}
}

func TestStage36A_C23_TokenIDIndependentAndFailClosedExpiry(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "workflow_tokens.json")
	tm, err := NewTokenManager(tokenFile)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	raw, rec, err := tm.CreateTokenWithTTL("ci-bot", []enginewf.PermissionScope{enginewf.ScopeDiscover}, time.Hour)
	if err != nil {
		t.Fatalf("CreateTokenWithTTL: %v", err)
	}
	// TokenID must NOT be a prefix of raw secret (C-23)
	secretHex := strings.TrimPrefix(raw, "svawf_")
	idHex := strings.TrimPrefix(rec.TokenID, "tok_")
	if idHex == "" || strings.HasPrefix(secretHex, idHex) {
		t.Fatalf("C-23 regression: TokenID %q leaks prefix of raw token secret %q", rec.TokenID, raw)
	}
	// Verify malformed ExpiresAt fails closed
	rec.ExpiresAt = "not-a-timestamp"
	data, _ := json.MarshalIndent(map[string]any{"tokens": []WorkflowTokenRecord{rec}}, "", "  ")
	if err := os.WriteFile(tokenFile, data, 0o600); err != nil {
		t.Fatalf("write corrupted token file: %v", err)
	}
	if _, err := tm.Verify(raw, enginewf.ScopeDiscover); err == nil {
		t.Fatalf("C-23 regression: token with malformed ExpiresAt must fail closed")
	}
}

func TestStage36A_C22_C27_MCPCategoryFilterAndPathRedaction(t *testing.T) {
	wsRoot := t.TempDir()
	projDir := filepath.Join(wsRoot, "demo-proj")
	ws, err := InitWorkspace(projDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	ws.Close()

	srv := &MCPServer{WorkspaceRoot: wsRoot, RedactHostPaths: true}

	// C-22: workflow_list_skills must honor category even when projectId is set
	req := jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"workflow_list_skills","arguments":{"projectId":"demo-proj","category":"applets"}}`),
	}
	resp := srv.handleRequest(context.Background(), req)
	if resp.Error != nil {
		t.Fatalf("unexpected RPC error: %+v", resp.Error)
	}
	resMap := resp.Result.(map[string]any)
	sc := resMap["structuredContent"].(map[string]any)
	if cnt, ok := sc["count"].(int); !ok || cnt != 1 {
		t.Fatalf("C-22 regression: expected 1 applet skill when filtering category='applets' with projectId, got %v", sc["count"])
	}

	// C-27: resources/read error must redact WorkspaceRoot
	reqRead := jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage("2"),
		Method:  "resources/read",
		Params:  json.RawMessage(`{"uri":"workflow://projects/demo-proj/artifacts/does-not-exist.svg"}`),
	}
	respRead := srv.handleRequest(context.Background(), reqRead)
	if respRead.Error == nil {
		t.Fatalf("expected error reading missing resource")
	}
	if strings.Contains(respRead.Error.Message, wsRoot) {
		t.Fatalf("C-27 regression: resources/read leaked WorkspaceRoot %q in %q", wsRoot, respRead.Error.Message)
	}
}

func TestStage36A_C15_AppletInvokePartialUpdateValidation(t *testing.T) {
	m := &enginewf.MasterScript{
		SchemaVersion: "1.0.0",
		Project:       enginewf.ProjectMeta{ID: "p1", Name: "P1", Version: "1.0.0"},
		Subprojects: []enginewf.SubprojectSpec{{
			ID: "s1", Name: "S1",
			Stages: []enginewf.StageSpec{{
				ID: "st1", Name: "St1",
				Tasks: []enginewf.TaskSpec{{
					ID: "upd", Name: "Update Warn Only", Skill: "applet.invoke",
					Params: map[string]any{
						"applet": "cpu-server-status",
						"mode":   "update",
						"params": map[string]any{"warnThreshold": 92.0},
					},
				}},
			}},
		}},
	}
	vres := enginewf.ValidateMasterScript(m, nil)
	if !vres.Valid || len(vres.Errors) != 0 {
		t.Fatalf("C-15 regression: partial mode=update warnThreshold override should validate cleanly, got %+v", vres.Errors)
	}
}

func TestStage36A_C01_GroupCreateRejectsUnknownMember(t *testing.T) {
	wsDir := t.TempDir()
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	masterYAML := `
schemaVersion: "1.0.0"
project:
  id: s36a-bad-grp
  name: Bad Group Ref
  version: "1.0.0"
subprojects:
  - id: main
    name: Main
    stages:
      - id: build
        name: Build
        tasks:
          - id: n1
            name: Node A
            skill: node.create
            params:
              name: nodeA
          - id: n2
            name: Node B
            skill: node.create
            params:
              name: nodeB
          - id: grp
            name: Group With Typo
            skill: group.create
            dependsOn: ["n1", "n2"]
            params:
              name: pair
              members: ["nodeA", "does-not-exist"]
`
	if err := os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(masterYAML), 0o600); err != nil {
		t.Fatalf("write master.yaml: %v", err)
	}
	if _, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Scope: "full", Approved: true}); err == nil || !strings.Contains(err.Error(), "TARGET_NOT_FOUND") {
		t.Fatalf("C-01 regression: expected TARGET_NOT_FOUND on unresolved group.create member, got %v", err)
	}
}
