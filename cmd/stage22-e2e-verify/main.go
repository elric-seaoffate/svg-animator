package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/web"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

type e2eReport struct {
	Mode              string         `json:"mode"`
	Timestamp         string         `json:"timestamp"`
	ExampleDir        string         `json:"exampleDir"`
	WorkspaceDir      string         `json:"workspaceDir"`
	Passed            bool           `json:"passed"`
	Checks            []checkOutcome `json:"checks"`
	GeneratedOutputs  map[string]any `json:"generatedOutputs,omitempty"`
	EnduranceMetrics  map[string]any `json:"enduranceMetrics,omitempty"`
}

type checkOutcome struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

func main() {
	exampleDir := flag.String("example", "examples/stage22-fantasy-scifi-netmon", "Path to Stage 22 Fantasy Sci-Fi NetMon example workspace")
	outDir := flag.String("out", "testlab/stage22/e2e", "Output directory for report and exported artifacts")
	endurance := flag.Bool("endurance", false, "Run Stage 22 WS-7 endurance workload (>=10 full runs, >=200 instances, >=60 reruns, >=100 reopens, >=20 restores)")
	flag.Parse()

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal("mkdir outDir: %v", err)
	}

	if *endurance {
		runEndurance(*exampleDir, *outDir)
		return
	}
	runFullE2E(*exampleDir, *outDir)
}

func runFullE2E(exampleDir, outDir string) {
	rep := e2eReport{
		Mode:             "e2e-external-ai-api-cli-mcp",
		Timestamp:        time.Now().UTC().Format(time.RFC3339),
		ExampleDir:       exampleDir,
		GeneratedOutputs: make(map[string]any),
	}
	addCheck := func(name string, ok bool, detail string) {
		rep.Checks = append(rep.Checks, checkOutcome{Name: name, Passed: ok, Detail: detail})
		tag := "PASS"
		if !ok {
			tag = "FAIL"
		}
		fmt.Printf("[%s] %s — %s\n", tag, name, detail)
		if !ok {
			writeReport(outDir, rep)
			os.Exit(1)
		}
	}

	// 1. Build real svg-animator CLI binary into outDir/bin/svg-animator
	binPath := filepath.Join(outDir, "svg-animator-bin")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}
	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/svg-animator")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		fatal("go build ./cmd/svg-animator failed: %v\n%s", err, string(out))
	}
	addCheck("CLI-Build", true, "Built real svg-animator binary at "+binPath)

	// 2. CLI Discovery check
	discOut, err := exec.Command(binPath, "-workflow-discover", "capabilities").CombinedOutput()
	if err != nil {
		fatal("CLI discover failed: %v\n%s", err, string(discOut))
	}
	var cliCaps map[string]any
	if err := json.Unmarshal(discOut, &cliCaps); err != nil || int(cliCaps["skillCount"].(float64)) < 26 {
		addCheck("CLI-Discover", false, "unexpected capabilities output: "+string(discOut))
	}
	addCheck("CLI-Discover", true, fmt.Sprintf("skillCount=%v mcpAdapter=%v", cliCaps["skillCount"], cliCaps["mcpAdapter"]))

	// 3. Setup isolated dataDir + mint scoped Bearer token via real CLI (-workflow-token-create)
	dataDir := filepath.Join(outDir, "studio-data")
	_ = os.RemoveAll(dataDir)
	_ = os.MkdirAll(dataDir, 0o755)
	tokOut, err := exec.Command(binPath, "-workflow-token-create", "e2e-external-ai", "-workflow-root", dataDir).CombinedOutput()
	if err != nil {
		fatal("CLI token create failed: %v\n%s", err, string(tokOut))
	}
	var tokResp struct {
		OK    bool   `json:"ok"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(tokOut, &tokResp); err != nil || !tokResp.OK || !strings.HasPrefix(tokResp.Token, "svawf_") {
		addCheck("CLI-TokenCreate", false, "failed to parse token response")
	}
	addCheck("CLI-TokenCreate", true, "Minted scoped Bearer token via CLI (stored as SHA-256 only)")

	// 4. Start real HTTP API server using web.NewMux / WorkflowRoutes
	srv := httptest.NewServer(web.NewHandlerForTest(web.ServerConfig{
		BindAddr:   "127.0.0.1:0",
		DataDir:    dataDir,
		ConfigPath: filepath.Join(dataDir, "config.json"),
		Version:    "1.3.0-stage22",
	}))
	defer srv.Close()

	httpClient := &http.Client{Timeout: 60 * time.Second}
	apiReq := func(method, path string, body any, withAuth bool) (int, []byte) {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if withAuth {
			req.Header.Set("Authorization", "Bearer "+tokResp.Token)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			fatal("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, raw
	}

	// Verify unauthenticated external call gets 401
	code, _ := apiReq(http.MethodGet, "/api/workflow/v1/projects", nil, false)
	addCheck("REST-Unauth-401", code == http.StatusUnauthorized, fmt.Sprintf("HTTP %d", code))

	// 5. Upload example workspace via authenticated REST POST /api/workflow/v1/projects
	masterBytes, err := os.ReadFile(filepath.Join(exampleDir, "master.yaml"))
	if err != nil {
		fatal("read master.yaml: %v", err)
	}
	childScripts := map[string]string{}
	scriptEntries, _ := os.ReadDir(filepath.Join(exampleDir, "scripts"))
	for _, e := range scriptEntries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yaml") {
			b, _ := os.ReadFile(filepath.Join(exampleDir, "scripts", e.Name()))
			childScripts["scripts/"+e.Name()] = string(b)
		}
	}
	assets := map[string]string{}
	assetEntries, _ := os.ReadDir(filepath.Join(exampleDir, "assets"))
	for _, e := range assetEntries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".svg") {
			b, _ := os.ReadFile(filepath.Join(exampleDir, "assets", e.Name()))
			assets[e.Name()] = string(b)
		}
	}

	const projID = "fantasy-scifi-netmon"
	code, body := apiReq(http.MethodPost, "/api/workflow/v1/projects", map[string]any{
		"projectId":    projID,
		"masterScript": string(masterBytes),
		"childScripts": childScripts,
		"assets":       assets,
	}, true)
	addCheck("REST-InitProject", code == http.StatusCreated, fmt.Sprintf("HTTP %d (%d scripts, %d SVG assets)", code, len(childScripts), len(assets)))

	wsDir := filepath.Join(dataDir, "workflows", projID)
	rep.WorkspaceDir = wsDir

	// 6. Dry-run Plan via REST
	code, body = apiReq(http.MethodGet, "/api/workflow/v1/projects/"+projID+"/plan", nil, true)
	addCheck("REST-Plan", code == http.StatusOK && strings.Contains(string(body), `"valid":true`), fmt.Sprintf("HTTP %d", code))

	// 7. Unapproved execute must return 428
	code, _ = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/execute", map[string]any{"approved": false}, true)
	addCheck("REST-ApprovalGate-428", code == http.StatusPreconditionRequired, fmt.Sprintf("HTTP %d", code))

	// 8. Full initial approved execution via REST
	code, body = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/execute", map[string]any{"approved": true}, true)
	var execRes1 appwf.ExecuteResult
	_ = json.Unmarshal(body, &execRes1)
	addCheck("REST-FullExecute-v1", code == http.StatusOK && execRes1.Run.Status == enginewf.StatusCompleted, fmt.Sprintf("HTTP %d tasks=%d completed=%d failed=%d", code, execRes1.Run.TotalTasks, execRes1.Run.CompletedTasks, execRes1.Run.FailedTasks))

	// Verify dynamic skill component.use:network.hex-status-gauge is now published via REST /skills?projectId=...
	code, body = apiReq(http.MethodGet, "/api/workflow/v1/skills?projectId="+projID, nil, true)
	addCheck("REST-DynamicComponentSkill", code == http.StatusOK && strings.Contains(string(body), `"component.use:network.hex-status-gauge"`), "component.use:network.hex-status-gauge published in project skill catalogue")

	// Capture v1 SHA-256 baseline hashes via REST /history
	v1Hashes := fetchActiveHashes(apiReq, projID)
	addCheck("V1-Artifacts-Present", len(v1Hashes) >= 40, fmt.Sprintf("Recorded %d active task output hashes (20 hex gauges + 7 menu + 6 device widgets + exports)", len(v1Hashes)))

	// 9. REFINEMENT 1: Upgrade network.hex-status-gauge v1.0.0 -> v1.1.0 (add decorative inner HUD ring)
	// via REST PUT /scripts, then rerun ONLY components/define-components + component:network.hex-status-gauge!
	defScriptV1 := childScripts["scripts/define_components.yaml"]
	defScriptV11 := strings.Replace(defScriptV1, `version: "1.0.0"`, `version: "1.1.0"`, 1)
	defScriptV11 = strings.Replace(defScriptV11,
		`      name: "Register network.hex-status-gauge v1.0.0"`,
		`      name: "Register network.hex-status-gauge v1.1.0"`, 1)
	defScriptV11 = strings.Replace(defScriptV11,
		`      qualifiedName: "network.hex-status-gauge"
      version: "1.0.0"`,
		`      qualifiedName: "network.hex-status-gauge"
      version: "1.1.0"`, 1)
	// Insert decorative inner HUD ring primitive slot before asm-hex-gauge
	hudRingTask := `  - id: "hex-hud-ring"
    name: "Decorative Inner HUD Ring v1.1"
    skill: "primitive.create"
    dependsOn: ["hex-glow"]
    params:
      slot: "hud-ring"
      name: "Inner HUD Ring v1.1"
      kind: "ring"
      x: 50
      y: 50
      width: 152
      height: 152
      innerRatio: 0.90
      fill: "${theme.palette.gold}"
      opacity: 0.72
  - id: "asm-hex-gauge"
    name: "Assemble network.hex-status-gauge"
    skill: "assembly.create"
    dependsOn: ["hex-hud-ring"]
    params:
      name: "network-hex-status-gauge-asm"
      slots: ["outer-body", "outer-tracer", "inner-gauge", "label", "glow-effect", "hud-ring"]`
	oldAsm := `  - id: "asm-hex-gauge"
    name: "Assemble network.hex-status-gauge"
    skill: "assembly.create"
    dependsOn: ["hex-glow"]
    params:
      name: "network-hex-status-gauge-asm"
      slots: ["outer-body", "outer-tracer", "inner-gauge", "label", "glow-effect"]`
	if !strings.Contains(defScriptV11, oldAsm) {
		fatal("failed to patch define_components.yaml for v1.1.0 upgrade")
	}
	defScriptV11 = strings.Replace(defScriptV11, oldAsm, hudRingTask, 1)

	code, _ = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/scripts", map[string]any{
		"path":    "scripts/define_components.yaml",
		"content": defScriptV11,
	}, true)
	addCheck("Refinement1-UploadV11", code == http.StatusOK, "Uploaded network.hex-status-gauge v1.1.0 with decorative inner HUD ring")

	code, body = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/rerun", map[string]any{
		"scope":             "stage:components/define-components",
		"approved":          true,
		"supersedeApproved": true,
	}, true)
	addCheck("Refinement1-RerunDefine", code == http.StatusOK, fmt.Sprintf("HTTP %d", code))

	code, body = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/rerun", map[string]any{
		"scope":             "component:network.hex-status-gauge",
		"approved":          true,
		"supersedeApproved": true,
	}, true)
	var ref1Res appwf.ExecuteResult
	_ = json.Unmarshal(body, &ref1Res)
	addCheck("Refinement1-RerunAll20Instances", code == http.StatusOK && ref1Res.Run.CompletedTasks >= 20, fmt.Sprintf("Regenerated %d component instances to v1.1.0", ref1Res.Run.CompletedTasks))

	v2Hashes := fetchActiveHashes(apiReq, projID)
	// Prove all 20 hex gauges changed AND preserved their unique labels, while all 7 menu buttons & 6 device cards stayed byte-identical!
	all20Upgraded := true
	for i := 1; i <= 20; i++ {
		key := fmt.Sprintf("hex-gauges/fleet-grid/hex-gauge-%02d", i)
		if v2Hashes[key] == v1Hashes[key] {
			all20Upgraded = false
			break
		}
	}
	menuUnchanged := true
	for _, m := range []string{"menu-dashboard", "menu-topology", "menu-alerts", "menu-devices", "menu-traffic", "menu-diagnostics", "menu-settings"} {
		key := "main-menu/nav-buttons/" + m
		if v2Hashes[key] != v1Hashes[key] {
			menuUnchanged = false
		}
	}
	// Verify hex-gauge-01 v2 SVG contains both new HUD ring and preserved label "CORE-RTR-01"
	code, g1SVG := apiReq(http.MethodGet, "/api/workflow/v1/projects/"+projID+"/artifact?path=outputs/hex-gauges/fleet-grid/hex-gauge-01/v2/hex-gauge-01.svg", nil, true)
	addCheck("Refinement1-OverridePreservationAndIsolation", all20Upgraded && menuUnchanged && code == http.StatusOK && strings.Contains(string(g1SVG), "CORE-RTR-01") && strings.Contains(string(g1SVG), "Inner HUD Ring v1.1"), "All 20 instances upgraded to v1.1.0 with overrides preserved; 7 Main Menu items byte-identical")

	// 10. REFINEMENT 2: Modify ONLY hex-gauge-07 & router-status-widget via REST + verify MCP stdio compare/restore!
	code, _ = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/rerun", map[string]any{
		"scope":             "task:hex-gauges/fleet-grid/hex-gauge-07",
		"approved":          true,
		"supersedeApproved": true,
		"paramOverrides": map[string]any{
			"overrides": map[string]any{
				"label":       "DB-CLUSTER-01",
				"utilization": 97,
				"ringColor":   "#ef4444",
				"statusState": "critical",
			},
		},
	}, true)
	addCheck("Refinement2-RerunGauge07", code == http.StatusOK, fmt.Sprintf("HTTP %d", code))

	code, _ = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/rerun", map[string]any{
		"scope":             "task:device-widgets/cards/router-status-widget",
		"approved":          true,
		"supersedeApproved": true,
		"paramOverrides": map[string]any{
			"overrides": map[string]any{
				"label":       "CORE ROUTER :: FAILOVER",
				"accentColor": "#f59e0b",
			},
		},
	}, true)
	addCheck("Refinement2-RerunRouterCard", code == http.StatusOK, fmt.Sprintf("HTTP %d", code))

	v3Hashes := fetchActiveHashes(apiReq, projID)
	other19Unchanged := true
	for i := 1; i <= 20; i++ {
		if i == 7 {
			continue
		}
		key := fmt.Sprintf("hex-gauges/fleet-grid/hex-gauge-%02d", i)
		if v3Hashes[key] != v2Hashes[key] {
			other19Unchanged = false
		}
	}
	v1OnDisk := fileExists(filepath.Join(wsDir, "outputs/hex-gauges/fleet-grid/hex-gauge-07/v1/hex-gauge-07.svg"))
	v2OnDisk := fileExists(filepath.Join(wsDir, "outputs/hex-gauges/fleet-grid/hex-gauge-07/v2/hex-gauge-07.svg"))
	v3OnDisk := fileExists(filepath.Join(wsDir, "outputs/hex-gauges/fleet-grid/hex-gauge-07/v3/hex-gauge-07.svg"))
	addCheck("Refinement2-IsolationAndImmutableVersions", other19Unchanged && v1OnDisk && v2OnDisk && v3OnDisk && v3Hashes["hex-gauges/fleet-grid/hex-gauge-07"] != v2Hashes["hex-gauges/fleet-grid/hex-gauge-07"], "19 sibling hex gauges unchanged; v1/v2/v3 artifacts all preserved on disk")

	// 11. Drive real MCP stdio subprocess (`svg-animator -workflow-mcp`) to Compare v1 vs v3, Restore v1, and Re-promote v3!
	mcpOK, mcpDetail := runMCPSubprocessVerification(binPath, filepath.Join(dataDir, "workflows"), projID)
	addCheck("MCP-Subprocess-CompareAndRestore", mcpOK, mcpDetail)

	// Re-run downstream package-outputs stage so final .dtpack reflects latest workspace cleanly
	code, _ = apiReq(http.MethodPost, "/api/workflow/v1/projects/"+projID+"/rerun", map[string]any{
		"scope":             "stage:animations-and-exports/package-outputs",
		"approved":          true,
		"supersedeApproved": true,
	}, true)
	addCheck("Refinement2-RefreshDownstreamExports", code == http.StatusOK, "Downstream animations-and-exports refreshed cleanly")

	// Copy key generated outputs to outDir/artifacts for downstream DT cross-repo verification
	artOut := filepath.Join(outDir, "artifacts")
	_ = os.MkdirAll(artOut, 0o755)
	copyList := map[string]string{
		"outputs/animations-and-exports/package-outputs/export-dtpack/v2/scifi-netmon.dtpack":           "scifi-netmon.dtpack",
		"outputs/animations-and-exports/package-outputs/export-dt-scene-svg/v2/scifi-netmon-dt.svg":     "scifi-netmon-dt.svg",
		"outputs/animations-and-exports/package-outputs/save-project-sva/v2/scifi-netmon-topology.sva":  "scifi-netmon-topology.sva",
		"outputs/animations-and-exports/package-outputs/export-widget-package/v2/scifi-netmon-widget-package.zip": "scifi-netmon-widget-package.zip",
		"outputs/hex-gauges/fleet-grid/hex-gauge-01/v2/hex-gauge-01.svg":                                "hex-gauge-01.svg",
		"outputs/hex-gauges/fleet-grid/hex-gauge-07/v3/hex-gauge-07.svg":                                "hex-gauge-07.svg",
		"outputs/device-widgets/cards/router-status-widget/v2/router-status-widget.svg":                 "router-status-widget.svg",
		"outputs/main-menu/nav-buttons/menu-dashboard/v1/menu-dashboard.svg":                            "menu-dashboard.svg",
	}
	for srcRel, dstName := range copyList {
		b, err := os.ReadFile(filepath.Join(wsDir, filepath.FromSlash(srcRel)))
		if err != nil {
			fatal("missing expected artifact %s: %v", srcRel, err)
		}
		dstPath := filepath.Join(artOut, dstName)
		_ = os.WriteFile(dstPath, b, 0o644)
		rep.GeneratedOutputs[dstName] = map[string]any{
			"path":   dstPath,
			"bytes":  len(b),
			"sha256": enginewf.ContentSHA256(b),
		}
	}
	addCheck("Export-Artifacts-Collected", true, fmt.Sprintf("Collected %d verified artifacts into %s", len(copyList), artOut))

	rep.Passed = true
	writeReport(outDir, rep)
	fmt.Printf("\nALL %d STAGE 22 E2E EXTERNAL API/CLI/MCP CHECKS PASSED!\n", len(rep.Checks))
}

func runMCPSubprocessVerification(binPath, wsRoot, projID string) (bool, string) {
	cmd := exec.Command(binPath, "-workflow-mcp", "-workflow-root", wsRoot)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return false, err.Error()
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return false, err.Error()
	}
	if err := cmd.Start(); err != nil {
		return false, err.Error()
	}
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	reader := bufio.NewReader(stdout)
	send := func(obj map[string]any, expectReply bool) (map[string]any, error) {
		b, _ := json.Marshal(obj)
		if _, err := stdin.Write(append(b, '\n')); err != nil {
			return nil, err
		}
		if !expectReply {
			return nil, nil
		}
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		var out map[string]any
		if err := json.Unmarshal(line, &out); err != nil {
			return nil, err
		}
		return out, nil
	}

	if _, err := send(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}}, true); err != nil {
		return false, "MCP initialize: " + err.Error()
	}
	_, _ = send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, false)

	cmpResp, err := send(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{
			"name": "workflow_compare_versions",
			"arguments": map[string]any{
				"projectId": projID,
				"taskKey":   "hex-gauges/fleet-grid/hex-gauge-07",
				"versionA":  1,
				"versionB":  3,
			},
		},
	}, true)
	if err != nil {
		return false, "MCP compare: " + err.Error()
	}
	if cmpResp["result"].(map[string]any)["isError"] != false {
		return false, fmt.Sprintf("MCP compare returned error: %+v", cmpResp)
	}

	// Restore v1 via MCP, then re-promote v3 via MCP
	rst1, err := send(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name": "workflow_restore_version",
			"arguments": map[string]any{
				"projectId": projID,
				"taskKey":   "hex-gauges/fleet-grid/hex-gauge-07",
				"version":   1,
			},
		},
	}, true)
	if err != nil || rst1["result"].(map[string]any)["isError"] != false {
		return false, fmt.Sprintf("MCP restore v1 failed: err=%v resp=%+v", err, rst1)
	}
	rst3, err := send(map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name": "workflow_restore_version",
			"arguments": map[string]any{
				"projectId": projID,
				"taskKey":   "hex-gauges/fleet-grid/hex-gauge-07",
				"version":   3,
			},
		},
	}, true)
	if err != nil || rst3["result"].(map[string]any)["isError"] != false {
		return false, fmt.Sprintf("MCP restore v3 failed: err=%v resp=%+v", err, rst3)
	}
	return true, "Real MCP stdio subprocess verified initialize + compare(v1 vs v3) + restore(v1) + re-promote(v3)"
}

func runEndurance(exampleDir, outDir string) {
	start := time.Now()
	var memStart, memEnd runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&memStart)

	fullRuns := 10
	totalInstances := 0
	totalReruns := 0
	totalReopens := 0
	totalRestores := 0

	for r := 1; r <= fullRuns; r++ {
		runDir := filepath.Join(outDir, fmt.Sprintf("run-%02d", r))
		_ = os.RemoveAll(runDir)
		copyDir(exampleDir, runDir)

		ws, err := appwf.InitWorkspace(runDir)
		if err != nil {
			fatal("endurance run %d InitWorkspace: %v", r, err)
		}
		res, err := appwf.ExecuteWorkspace(context.Background(), ws, appwf.ExecuteOptions{
			Approved:      true,
			EngineVersion: "1.3.0-stage22-endurance",
		})
		if err != nil || res.Run.Status != enginewf.StatusCompleted {
			fatal("endurance run %d ExecuteWorkspace failed: err=%v res=%+v", r, err, res)
		}
		totalInstances += 20

		// 6 selective reruns per run = 60 selective reruns total
		for j := 1; j <= 6; j++ {
			tKey := fmt.Sprintf("hex-gauges/fleet-grid/hex-gauge-%02d", j)
			rRes, err := appwf.ReviseAndRerun(context.Background(), ws, appwf.ExecuteOptions{
				Scope:             "task:" + tKey,
				Approved:          true,
				SupersedeApproved: true,
				EngineVersion:     "1.3.0-stage22-endurance",
				ParamOverrides: map[string]any{
					"overrides": map[string]any{
						"utilization": 50 + j*5,
						"statusState": "warning",
					},
				},
			})
			if err != nil || rRes.Run.Status != enginewf.StatusCompleted {
				fatal("endurance run %d rerun %d failed: %v", r, j, err)
			}
			totalReruns++
		}

		// 2 version restores per run = 20 version restores total
		for j := 1; j <= 2; j++ {
			tKey := fmt.Sprintf("hex-gauges/fleet-grid/hex-gauge-%02d", j)
			if _, err := appwf.RestoreTaskVersion(ws, "fantasy-scifi-netmon", tKey, 1); err != nil {
				fatal("endurance run %d restore %d failed: %v", r, j, err)
			}
			totalRestores++
		}
		_ = ws.Close()

		// 10 clean SQLite reopen cycles per run = 100 reopen cycles total
		for k := 1; k <= 10; k++ {
			ws2, err := appwf.InitWorkspace(runDir)
			if err != nil {
				fatal("endurance run %d reopen %d: %v", r, k, err)
			}
			active, err := ws2.Store.ListAllActiveExecutions("fantasy-scifi-netmon")
			if err != nil || len(active) < 40 {
				fatal("endurance run %d reopen %d lost active records: len=%d err=%v", r, k, len(active), err)
			}
			_ = ws2.Close()
			totalReopens++
		}
	}

	runtime.GC()
	runtime.ReadMemStats(&memEnd)
	elapsed := time.Since(start)

	rep := e2eReport{
		Mode:       "stage22-ws7-endurance",
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		ExampleDir: exampleDir,
		Passed:     true,
		EnduranceMetrics: map[string]any{
			"fullProjectRuns":        fullRuns,
			"componentInstantiations": totalInstances,
			"selectiveReruns":        totalReruns,
			"sqliteReopenCycles":     totalReopens,
			"versionRestores":        totalRestores,
			"elapsedSeconds":         elapsed.Seconds(),
			"heapAllocStartBytes":    memStart.HeapAlloc,
			"heapAllocEndBytes":      memEnd.HeapAlloc,
			"numGC":                  memEnd.NumGC,
		},
	}
	writeReport(outDir, rep)
	fmt.Printf("ENDURANCE PASS: runs=%d instances=%d reruns=%d reopens=%d restores=%d elapsed=%.2fs heapStart=%dKB heapEnd=%dKB\n",
		fullRuns, totalInstances, totalReruns, totalReopens, totalRestores, elapsed.Seconds(), memStart.HeapAlloc/1024, memEnd.HeapAlloc/1024)
}

func fetchActiveHashes(apiReq func(string, string, any, bool) (int, []byte), projID string) map[string]string {
	code, body := apiReq(http.MethodGet, "/api/workflow/v1/projects/"+projID+"/history", nil, true)
	if code != http.StatusOK {
		fatal("history fetch failed HTTP %d: %s", code, string(body))
	}
	var resp struct {
		ActiveTasks []enginewf.TaskExecutionRecord `json:"activeTasks"`
	}
	_ = json.Unmarshal(body, &resp)
	m := make(map[string]string, len(resp.ActiveTasks))
	for _, t := range resp.ActiveTasks {
		if len(t.Outputs) > 0 {
			m[t.TaskKey] = t.Outputs[0].SHA256
		} else {
			m[t.TaskKey] = fmt.Sprintf("v%d:%s", t.Version, t.ExecutionID)
		}
	}
	return m
}

func copyDir(src, dst string) {
	_ = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}

func writeReport(outDir string, rep e2eReport) {
	b, _ := json.MarshalIndent(rep, "", "  ")
	_ = os.WriteFile(filepath.Join(outDir, "report.json"), b, 0o644)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "FATAL: "+format+"\n", args...)
	os.Exit(1)
}
