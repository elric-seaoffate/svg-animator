package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/web"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

type smokeCheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"` // PASS, FAIL, SKIP
	Detail string `json:"detail"`
}

type smokeTestReport struct {
	Version    string             `json:"version"`
	GitCommit  string             `json:"gitCommit"`
	Passed     bool               `json:"passed"`
	DurationMs int64              `json:"durationMs"`
	Checks     []smokeCheckResult `json:"checks"`
}

func runSmokeTestCLI(jsonOut bool) int {
	report := runSmokeTest()
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	} else {
		fmt.Printf("SVG Animator Studio v%s (%s) — Functional Smoke Test\n", report.Version, report.GitCommit)
		for _, c := range report.Checks {
			fmt.Printf("  [%-4s] %-26s %s\n", c.Status, c.Name, c.Detail)
		}
		if report.Passed {
			fmt.Printf("SMOKE TEST PASSED (%dms)\n", report.DurationMs)
		} else {
			fmt.Printf("SMOKE TEST FAILED (%dms)\n", report.DurationMs)
		}
	}
	if report.Passed {
		return 0
	}
	return 1
}

func runSmokeTest() smokeTestReport {
	start := time.Now()
	report := smokeTestReport{
		Version:   Version,
		GitCommit: GitCommit,
		Passed:    true,
	}
	addResult := func(name, status, detail string) {
		report.Checks = append(report.Checks, smokeCheckResult{Name: name, Status: status, Detail: detail})
		if status == "FAIL" {
			report.Passed = false
		}
	}

	tmpDir, err := os.MkdirTemp("", "svg-animator-smoke-*")
	if err != nil {
		addResult("setup", "FAIL", fmt.Sprintf("creating temp dir: %v", err))
		report.DurationMs = time.Since(start).Milliseconds()
		return report
	}
	defer os.RemoveAll(tmpDir)

	dataDir := filepath.Join(tmpDir, "data")
	cacheDir := filepath.Join(tmpDir, "cache")
	cfgPath := filepath.Join(tmpDir, "config.json")
	if _, err := writeFirstRunConfig(cfgPath, dataDir); err != nil {
		addResult("setup", "FAIL", fmt.Sprintf("writing temp config: %v", err))
		report.DurationMs = time.Since(start).Milliseconds()
		return report
	}

	// Mint an ephemeral scoped Bearer token in the isolated smoke config dir for HTTP MCP testing
	tm, err := appwf.NewTokenManager(filepath.Join(tmpDir, "workflow_tokens.json"))
	if err != nil {
		addResult("setup", "FAIL", fmt.Sprintf("creating temp token store: %v", err))
		report.DurationMs = time.Since(start).Milliseconds()
		return report
	}
	mcpToken, _, err := tm.CreateToken("smoke-test", []enginewf.PermissionScope{
		enginewf.ScopeDiscover, enginewf.ScopeValidate, enginewf.ScopeExecute, enginewf.ScopeModify, enginewf.ScopeArtifact,
	})
	if err != nil {
		addResult("setup", "FAIL", fmt.Sprintf("minting smoke Bearer token: %v", err))
		report.DurationMs = time.Since(start).Milliseconds()
		return report
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	readyCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- web.StartServerWithContext(ctx, web.ServerConfig{
			BindAddr:     "127.0.0.1:0",
			DataDir:      dataDir,
			CacheDir:     cacheDir,
			ConfigPath:   cfgPath,
			Mode:         "server",
			Version:      Version,
			GitCommit:    GitCommit,
			BuildDate:    BuildDate,
			GoVersion:    GoVersion,
			AccessPolicy: web.AccessPolicyConfig{Mode: "localhost_only"},
		}, readyCh)
	}()

	var baseURL string
	select {
	case baseURL = <-readyCh:
	case sErr := <-errCh:
		addResult("server_boot", "FAIL", fmt.Sprintf("server exited before ready: %v", sErr))
		report.DurationMs = time.Since(start).Milliseconds()
		return report
	case <-time.After(10 * time.Second):
		addResult("server_boot", "FAIL", "timed out waiting for ephemeral local server")
		report.DurationMs = time.Since(start).Milliseconds()
		return report
	}

	client := &http.Client{Timeout: 30 * time.Second}
	doReq := func(method, path string, body any, bearer string) (int, []byte, error) {
		var rdr io.Reader
		if body != nil {
			b, mErr := json.Marshal(body)
			if mErr != nil {
				return 0, nil, mErr
			}
			rdr = bytes.NewReader(b)
		}
		req, rErr := http.NewRequest(method, baseURL+path, rdr)
		if rErr != nil {
			return 0, nil, rErr
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Origin", baseURL)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, dErr := client.Do(req)
		if dErr != nil {
			return 0, nil, dErr
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
		return resp.StatusCode, raw, nil
	}

	// 1. Health, Studio HTML & Diagnostics
	browserFound := false
	code, raw, err := doReq(http.MethodGet, "/api/system/health", nil, "")
	if err != nil || code != http.StatusOK || !strings.Contains(string(raw), `"status":"ok"`) {
		addResult("health_and_diagnostics", "FAIL", fmt.Sprintf("health status=%d err=%v", code, err))
	} else {
		dCode, dRaw, dErr := doReq(http.MethodGet, "/api/system/diagnostics", nil, "")
		uiCode, uiRaw, uiErr := doReq(http.MethodGet, "/", nil, "")
		if dErr != nil || dCode != http.StatusOK || uiErr != nil || uiCode != http.StatusOK || !strings.Contains(string(uiRaw), "SVG Animator") {
			addResult("health_and_diagnostics", "FAIL", fmt.Sprintf("diag=%d/%v ui=%d/%v", dCode, dErr, uiCode, uiErr))
		} else {
			var diag struct {
				Browser struct {
					Found bool `json:"found"`
				} `json:"browser"`
				FFmpeg struct {
					Found bool `json:"found"`
				} `json:"ffmpeg"`
			}
			_ = json.Unmarshal(dRaw, &diag)
			browserFound = diag.Browser.Found
			addResult("health_and_diagnostics", "PASS", fmt.Sprintf("Studio UI HTTP 200; browser=%v ffmpeg=%v", diag.Browser.Found, diag.FFmpeg.Found))
		}
	}

	// 2. SQLite Project Persistence (Save -> List -> Get -> Delete)
	sampleState := map[string]any{
		"version": "1.2.0",
		"canvas":  map[string]any{"width": 320, "height": 180, "bgColor": "#0f172a"},
		"nodes": []map[string]any{
			{"id": "1", "name": "gateway", "shape": "rounded", "text": "Smoke GW", "x": 50, "y": 50, "width": 160, "height": 64, "fill": "#1e293b", "stroke": "#38bdf8", "textColor": "#f8fafc", "opacity": 1},
		},
	}
	schemaBytes, _ := json.Marshal(sampleState)
	code, raw, err = doReq(http.MethodPost, "/api/projects/save", map[string]any{
		"name":        "Smoke Test Project",
		"description": "Stage 35B automated smoke check",
		"schemaJson":  string(schemaBytes),
	}, "")
	if err != nil || code != http.StatusOK {
		addResult("sqlite_projects", "FAIL", fmt.Sprintf("save status=%d err=%v body=%s", code, err, string(raw)))
	} else {
		var saved struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(raw, &saved)
		gCode, gRaw, gErr := doReq(http.MethodGet, fmt.Sprintf("/api/projects/get?id=%d", saved.ID), nil, "")
		if gErr != nil || gCode != http.StatusOK || !strings.Contains(string(gRaw), "Smoke GW") {
			addResult("sqlite_projects", "FAIL", fmt.Sprintf("get id=%d status=%d err=%v", saved.ID, gCode, gErr))
		} else {
			_, _, _ = doReq(http.MethodPost, fmt.Sprintf("/api/projects/delete?id=%d", saved.ID), nil, "")
			addResult("sqlite_projects", "PASS", fmt.Sprintf("saved, reloaded, and cleaned SQLite project id=%d", saved.ID))
		}
	}

	// 3. Compiled Go Applets (List + Preview + Invoke across all 3 engineering applets)
	code, raw, err = doReq(http.MethodGet, "/api/agent/v1/applets", nil, "")
	if err != nil || code != http.StatusOK || !strings.Contains(string(raw), "cpu-server-status") || !strings.Contains(string(raw), "network-link-status") || !strings.Contains(string(raw), "server-rack-status") {
		addResult("compiled_applets", "FAIL", fmt.Sprintf("list applets status=%d err=%v", code, err))
	} else {
		pCode, pRaw, pErr := doReq(http.MethodPost, "/api/agent/v1/applets/cpu-server-status/preview", map[string]any{
			"mode":   "create",
			"params": map[string]any{"serverName": "SMOKE-01", "cpuPercent": 74},
		}, "")
		iCode, iRaw, iErr := doReq(http.MethodPost, "/api/agent/v1/applets/network-link-status/invoke", map[string]any{
			"mode":         "create",
			"instanceName": "smoke-link",
			"params":       map[string]any{"linkName": "WAN-01", "linkState": "online", "utilizationPercent": 62},
		}, mcpToken)
		if pErr != nil || pCode != http.StatusOK || !strings.Contains(string(pRaw), "SMOKE-01") ||
			iErr != nil || iCode != http.StatusOK || !strings.Contains(string(iRaw), "TRAFFIC: 62%") {
			addResult("compiled_applets", "FAIL", fmt.Sprintf("preview=%d/%v invoke=%d/%v", pCode, pErr, iCode, iErr))
		} else {
			addResult("compiled_applets", "PASS", "3 applets discovered; isolated preview & authenticated invoke verified")
		}
	}

	// 4. Native .sva Export & Import Round-Trip
	code, raw, err = doReq(http.MethodPost, "/api/export/sva", map[string]any{
		"name":        "SmokeSVA",
		"description": "Round-trip",
		"schemaJson":  sampleState,
	}, "")
	if err != nil || code != http.StatusOK || len(raw) < 64 {
		addResult("sva_roundtrip", "FAIL", fmt.Sprintf("export status=%d bytes=%d err=%v body=%s", code, len(raw), err, string(raw)))
	} else {
		impReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/import/sva", bytes.NewReader(raw))
		impReq.Header.Set("Content-Type", "application/octet-stream")
		impReq.Header.Set("Origin", baseURL)
		impResp, impErr := client.Do(impReq)
		var impCode int
		var impRaw []byte
		if impErr == nil && impResp != nil {
			impCode = impResp.StatusCode
			impRaw, _ = io.ReadAll(io.LimitReader(impResp.Body, 16*1024*1024))
			impResp.Body.Close()
		}
		if impErr != nil || impCode != http.StatusOK || !strings.Contains(string(impRaw), "Smoke GW") {
			addResult("sva_roundtrip", "FAIL", fmt.Sprintf("import status=%d err=%v", impCode, impErr))
		} else {
			addResult("sva_roundtrip", "PASS", fmt.Sprintf(".sva package (%d bytes) exported and re-imported intact", len(raw)))
		}
	}

	// 5. Stage 16C Widget Package Export
	code, raw, err = doReq(http.MethodPost, "/api/export/widget-package", map[string]any{
		"name":       "smoke-widget",
		"schemaJson": sampleState,
	}, "")
	if err != nil || code != http.StatusOK {
		addResult("widget_package", "FAIL", fmt.Sprintf("status=%d err=%v", code, err))
	} else if zr, zErr := zip.NewReader(bytes.NewReader(raw), int64(len(raw))); zErr != nil {
		addResult("widget_package", "FAIL", fmt.Sprintf("invalid widget zip: %v", zErr))
	} else {
		hasManifest, hasRuntime := false, false
		for _, f := range zr.File {
			if strings.HasSuffix(f.Name, "widget-manifest.json") {
				hasManifest = true
			}
			if strings.HasSuffix(f.Name, "svg-widget.js") {
				hasRuntime = true
			}
		}
		if !hasManifest || !hasRuntime {
			addResult("widget_package", "FAIL", fmt.Sprintf("zip missing manifest=%v runtime=%v", hasManifest, hasRuntime))
		} else {
			addResult("widget_package", "PASS", fmt.Sprintf("widget ZIP (%d bytes) verified with manifest + svg-widget.js", len(raw)))
		}
	}

	// 6. Reusable Component Library CRUD
	code, raw, err = doReq(http.MethodPost, "/api/components/save", map[string]any{
		"componentId":    "smoke.badge",
		"name":           "Smoke Badge",
		"category":       "general",
		"latestVersion":  "1.0.0",
		"definitionJson": `{"kind":"smoke"}`,
		"thumbnailSvg":   `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><circle cx="10" cy="10" r="8" fill="#38bdf8"/></svg>`,
	}, "")
	if err != nil || code != http.StatusOK {
		addResult("component_library", "FAIL", fmt.Sprintf("save component status=%d err=%v body=%s", code, err, string(raw)))
	} else {
		lCode, lRaw, lErr := doReq(http.MethodGet, "/api/components", nil, "")
		if lErr != nil || lCode != http.StatusOK || !strings.Contains(string(lRaw), "smoke.badge") {
			addResult("component_library", "FAIL", fmt.Sprintf("list components status=%d err=%v", lCode, lErr))
		} else {
			addResult("component_library", "PASS", "component saved and listed via SQLite component library")
		}
	}

	// 7. Discovery, Embedded Skill Bundle & Authenticated HTTP MCP Workflow Execution
	dCode, dRaw, dErr := doReq(http.MethodGet, "/api/agent/v1/discovery", nil, "")
	sCode, sRaw, sErr := doReq(http.MethodGet, "/api/agent/v1/skill/bundle.zip", nil, "")
	invalidMCPCode, _, _ := doReq(http.MethodPost, "/api/agent/v1/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, "invalid-smoke-token")
	if dErr != nil || dCode != http.StatusOK || !strings.Contains(string(dRaw), "mcp-over-http-22-tools") ||
		sErr != nil || sCode != http.StatusOK || len(sRaw) < 256 || invalidMCPCode != http.StatusUnauthorized {
		addResult("workflows_and_mcp", "FAIL", fmt.Sprintf("discovery=%d skill=%d(%dB) invalidBearerMCP=%d", dCode, sCode, len(sRaw), invalidMCPCode))
	} else {
		wfMaster := "schemaVersion: \"1.0.0\"\nproject:\n  id: \"smoke-wf\"\n  name: \"Smoke WF\"\n  version: \"1.0.0\"\nsubprojects:\n  - id: \"core\"\n    name: \"Core\"\n    stages:\n      - id: \"build\"\n        name: \"Build\"\n        tasks:\n          - id: \"t1\"\n            skill: \"canvas.configure\"\n            params:\n              width: 320\n              height: 180\n          - id: \"t2\"\n            skill: \"applet.invoke\"\n            dependsOn: [\"t1\"]\n            params:\n              applet: \"server-rack-status\"\n              instance: \"smoke-rack\"\n              mode: \"create\"\n              params:\n                rackId: \"RACK-SMK\"\n                slotCount: 3\n          - id: \"t3\"\n            skill: \"export.svg\"\n            dependsOn: [\"t2\"]\n            outputPath: \"smoke-rack.svg\"\n            params:\n              widgetIsolated: true\n"
		m1Code, m1Raw, m1Err := doReq(http.MethodPost, "/api/agent/v1/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "workflow_init_project", "arguments": map[string]any{"projectId": "smoke-wf", "masterScript": wfMaster}},
		}, mcpToken)
		m2Code, m2Raw, m2Err := doReq(http.MethodPost, "/api/agent/v1/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 2, "method": "tools/call",
			"params": map[string]any{"name": "workflow_execute_project", "arguments": map[string]any{"projectId": "smoke-wf", "approved": true}},
		}, mcpToken)
		if m1Err != nil || m1Code != http.StatusOK || strings.Contains(string(m1Raw), `"isError":true`) ||
			m2Err != nil || m2Code != http.StatusOK || strings.Contains(string(m2Raw), `"isError":true`) || !strings.Contains(string(m2Raw), "completed") {
			addResult("workflows_and_mcp", "FAIL", fmt.Sprintf("init=%d/%v(%s) exec=%d/%v(%s)", m1Code, m1Err, string(m1Raw), m2Code, m2Err, string(m2Raw)))
		} else {
			addResult("workflows_and_mcp", "PASS", fmt.Sprintf("discovery(22 MCP tools), skill ZIP(%dB), invalid Bearer 401, & 3-task workflow completed", len(sRaw)))
		}
	}

	// 8. Optional AI Offline-by-Default Check
	aiCode, aiRaw, aiErr := doReq(http.MethodGet, "/api/ai/config", nil, "")
	if aiErr != nil || aiCode != http.StatusOK || !strings.Contains(string(aiRaw), `"enabled":false`) {
		addResult("ai_offline_default", "FAIL", fmt.Sprintf("status=%d err=%v body=%s", aiCode, aiErr, string(aiRaw)))
	} else {
		addResult("ai_offline_default", "PASS", "AI assistant confirmed disabled and offline by default")
	}

	// 9. Optional Headless Browser Raster Export (120x25 PNG)
	if !browserFound {
		addResult("optional_raster_png", "SKIP", "optional headless Chrome/Edge browser not installed on this host")
	} else {
		pCode, pRaw, pErr := doReq(http.MethodPost, "/api/agent/v1/export", map[string]any{
			"svgMarkup": `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="25" viewBox="0 0 120 25"><rect x="1" y="1" width="118" height="23" rx="11" fill="#0f172a" stroke="#22d3ee" stroke-width="2"/><text x="60" y="16" text-anchor="middle" fill="#ffffff" font-size="11">SMOKE</text></svg>`,
			"format":    "png",
			"delivery":  "stream",
			"width":     120,
			"height":    25,
		}, "")
		if pErr != nil || pCode != http.StatusOK {
			addResult("optional_raster_png", "FAIL", fmt.Sprintf("120x25 PNG export status=%d err=%v", pCode, pErr))
		} else if cfgPNG, decErr := png.DecodeConfig(bytes.NewReader(pRaw)); decErr != nil || cfgPNG.Width != 120 || cfgPNG.Height != 25 {
			addResult("optional_raster_png", "FAIL", fmt.Sprintf("PNG decode=%v dims=%dx%d", decErr, cfgPNG.Width, cfgPNG.Height))
		} else {
			addResult("optional_raster_png", "PASS", fmt.Sprintf("120x25 exact PNG rasterized (%d bytes)", len(pRaw)))
		}
	}

	// Clean graceful shutdown of ephemeral smoke server
	cancel()
	select {
	case sErr := <-errCh:
		if sErr != nil {
			addResult("graceful_shutdown", "FAIL", fmt.Sprintf("server shutdown error: %v", sErr))
		} else {
			addResult("graceful_shutdown", "PASS", "ephemeral local server stopped cleanly")
		}
	case <-time.After(10 * time.Second):
		addResult("graceful_shutdown", "FAIL", "timed out waiting for server graceful shutdown")
	}

	report.DurationMs = time.Since(start).Milliseconds()
	return report
}
