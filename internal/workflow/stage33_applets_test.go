package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage33WorkflowAppletInvokeAndSelectiveRerun(t *testing.T) {
	wsDir := t.TempDir()
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	masterYAML := `schemaVersion: "1.0.0"
project:
  id: "s33-applet-wf"
  name: "Stage 33 Applet Workflow"
  version: "1.0.0"
subprojects:
  - id: "telemetry"
    name: "Telemetry"
    stages:
      - id: "nodes"
        name: "Server Cards"
        tasks:
          - id: "canvas"
            skill: "canvas.configure"
            params: { width: 280, height: 280, bgColor: "#0a101d" }
          - id: "kiwi-cpu"
            skill: "applet.invoke"
            dependsOn: ["canvas"]
            outputPath: "kiwi-cpu.svg"
            validations: [{ type: "dt_safe_svg" }]
            params:
              applet: "cpu-server-status"
              instance: "kiwi-srv"
              mode: "upsert"
              dtSafe: true
              metricTopic: "dt/kiwiberry/cpu/utilization"
              params:
                cpuPercent: 44
                serverName: "KIWIBERRY"
                warnThreshold: 70
                critThreshold: 90
                width: 240
                height: 240
                theme: "dark-blue-gold"
                animated: true
          - id: "export-dt"
            skill: "export.dtpack"
            dependsOn: ["kiwi-cpu"]
            outputPath: "kiwi-cpu.dtpack"
            params:
              sceneKey: "kiwi-cpu"
              sceneTitle: "Kiwiberry CPU"
`
	if err := os.WriteFile(filepath.Join(ws.RootDir, "master.yaml"), []byte(masterYAML), 0o644); err != nil {
		t.Fatalf("WriteFile master.yaml: %v", err)
	}

	res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		Scope:         "full",
		Approved:      true,
		EngineVersion: "1.4.0-stage33-test",
	})
	if err != nil {
		t.Fatalf("ExecuteWorkspace: %v\nlogs: %v", err, res)
	}
	if res.Run.CompletedTasks != 3 {
		t.Fatalf("expected 3 completed tasks, got %d", res.Run.CompletedTasks)
	}

	svgPath, err := ResolveSandboxedSubpath(ws.RootDir, "outputs/telemetry/nodes/kiwi-cpu/v1/kiwi-cpu.svg")
	if err != nil {
		t.Fatalf("ResolveSandboxedSubpath: %v", err)
	}
	svgBytes, err := ReadRegularFileSafe(ws.RootDir, svgPath)
	if err != nil {
		t.Fatalf("reading generated SVG: %v", err)
	}
	if !strings.Contains(string(svgBytes), "KIWIBERRY") || !strings.Contains(string(svgBytes), "NOMINAL") {
		t.Fatalf("expected NOMINAL card SVG, got:\n%s", string(svgBytes))
	}

	// Selective rerun overriding ONLY cpuPercent to 95% (deep-merged into params.params)
	rerunRes, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		Scope:             "task:telemetry/nodes/kiwi-cpu",
		Approved:          true,
		SupersedeApproved: true,
		EngineVersion:     "1.4.0-stage33-test",
		ParamOverrides: map[string]any{
			"params": map[string]any{
				"cpuPercent": 95.0,
			},
		},
	})
	if err != nil {
		t.Fatalf("selective rerun failed: %v", err)
	}
	if rerunRes.Run.CompletedTasks != 1 {
		t.Fatalf("expected 1 completed target task on selective rerun, got %d", rerunRes.Run.CompletedTasks)
	}
	v2Path, _ := ResolveSandboxedSubpath(ws.RootDir, "outputs/telemetry/nodes/kiwi-cpu/v2/kiwi-cpu.svg")
	v2Bytes, err := ReadRegularFileSafe(ws.RootDir, v2Path)
	if err != nil {
		t.Fatalf("reading v2 SVG: %v", err)
	}
	if !strings.Contains(string(v2Bytes), "CRITICAL") || !strings.Contains(string(v2Bytes), "95%") || !strings.Contains(string(v2Bytes), "KIWIBERRY") {
		t.Fatalf("expected CRITICAL 95%% KIWIBERRY SVG in v2, got:\n%s", string(v2Bytes))
	}

	// Static validation checks concrete applet fields even when sibling field uses ${theme.*}
	templatedMaster := strings.Replace(masterYAML, "subprojects:", "theme:\n  palette:\n    bg: \"#0a101d\"\nsubprojects:", 1)
	templatedMaster = strings.Replace(templatedMaster, `theme: "dark-blue-gold"`, `theme: "dark-blue-gold"`+"\n                bgColor: \"${theme.palette.bg}\"", 1)
	msGood, err := enginewf.ParseMasterScript([]byte(templatedMaster))
	if err != nil {
		t.Fatalf("ParseMasterScript templatedMaster: %v", err)
	}
	if vGood := enginewf.ValidateMasterScript(msGood, nil); !vGood.Valid {
		t.Fatalf("expected templated valid master to pass, got %+v", vGood.Errors)
	}
	badPartial := strings.Replace(templatedMaster, "cpuPercent: 44", "cpuPercent: 999", 1)
	msBadPartial, _ := enginewf.ParseMasterScript([]byte(badPartial))
	if vBad := enginewf.ValidateMasterScript(msBadPartial, nil); vBad.Valid {
		t.Fatalf("expected concrete cpuPercent=999 to fail static validation even with templated bgColor")
	}

	// Static validation rejects invalid nested applet parameters
	badMaster := strings.Replace(masterYAML, "critThreshold: 90", "critThreshold: 50", 1)
	ms, err := enginewf.ParseMasterScript([]byte(badMaster))
	if err != nil {
		t.Fatalf("ParseMasterScript badMaster: %v", err)
	}
	val := enginewf.ValidateMasterScript(ms, nil)
	if val.Valid {
		t.Fatalf("expected static validation failure when critThreshold <= warnThreshold")
	}
}

func TestStage33MCPAppletToolsAndScopes(t *testing.T) {
	srv := &MCPServer{
		WorkspaceRoot: t.TempDir(),
		EngineVersion: "1.4.0-stage33-test",
	}

	// Scope mapping verification
	for _, tc := range []struct {
		tool string
		want enginewf.PermissionScope
	}{
		{"applet_list", enginewf.ScopeDiscover},
		{"applet_get", enginewf.ScopeDiscover},
		{"applet_invoke", enginewf.ScopeExecute},
	} {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": tc.tool, "arguments": map[string]any{}},
		})
		_, gotTool, gotScope, _, err := ParseMCPCallMetadata(payload)
		if err != nil || gotTool != tc.tool || gotScope != tc.want {
			t.Fatalf("ParseMCPCallMetadata(%s) = (%q,%q,%v), want %q", tc.tool, gotTool, gotScope, err, tc.want)
		}
	}

	// applet_list -> applet_get -> applet_invoke via JSON-RPC handler
	reqInvoke, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/call",
		"params": map[string]any{
			"name": "applet_invoke",
			"arguments": map[string]any{
				"id":           "cpu-server-status",
				"instanceName": "mcp-srv",
				"mode":         "create",
				"resizeCanvas": true,
				"dtSafe":       true,
				"params": map[string]any{
					"cpuPercent": 82.0,
					"serverName": "MCP-NODE",
				},
			},
		},
	})
	respBytes, isNotif, err := srv.HandleJSONRPCBytes(context.Background(), reqInvoke)
	if err != nil || isNotif {
		t.Fatalf("HandleJSONRPCBytes failed: err=%v notif=%v", err, isNotif)
	}
	var rpcResp struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Result applets.InvokeResult `json:"result"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(respBytes, &rpcResp); err != nil {
		t.Fatalf("unmarshal MCP response: %v\n%s", err, respBytes)
	}
	if rpcResp.Result.IsError || rpcResp.Result.StructuredContent.Result.Outputs["statusLabel"] != "WARNING" {
		t.Fatalf("expected WARNING MCP applet result, got: %s", respBytes)
	}

	// MCP applet_invoke with legacy overlays:[] snapshot preserves canvas dimensions when resizeCanvas omitted
	reqLegacy, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 11, "method": "tools/call",
		"params": map[string]any{
			"name": "applet_invoke",
			"arguments": map[string]any{
				"id":           "cpu-server-status",
				"instanceName": "legacy-card",
				"schemaJson": map[string]any{
					"canvas":   map[string]any{"width": 1280, "height": 720, "bgColor": "#070b14"},
					"overlays": []any{},
					"frame":    map[string]any{"frame": false},
				},
				"params": map[string]any{"cpuPercent": 52, "serverName": "LEGACY-HOST"},
			},
		},
	})
	legBytes, _, err := srv.HandleJSONRPCBytes(context.Background(), reqLegacy)
	if err != nil || !strings.Contains(string(legBytes), `"width":1280`) {
		t.Fatalf("expected MCP legacy schemaJson invoke to preserve 1280px canvas, err=%v resp=%s", err, legBytes)
	}
}
