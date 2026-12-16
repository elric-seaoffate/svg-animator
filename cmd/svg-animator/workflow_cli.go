package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func runWorkflowDiscoverCLI(topic string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "capabilities", "all":
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		diag := appruntime.DiscoverDependencies(ctx)
		_ = enc.Encode(map[string]any{
			"engine":                  appruntime.AppSlug,
			"engineVersion":           Version,
			"macroLanguage":           enginewf.EngineMacroLanguage,
			"currentSchemaVersion":    enginewf.SchemaVersion,
			"supportedSchemaVersions": enginewf.SupportedSchemaVersions,
			"authoringFormats":        []string{"json", "yaml"},
			"skillCount":              len(enginewf.ListSkills("")),
			"permissionScopes":        enginewf.AllPermissionScopes(),
			"runtimeCapabilities": map[string]any{
				"svg":              true,
				"sva":              true,
				"html":             true,
				"dtpack":           true,
				"widgetPackage":    true,
				"ffmpeg":           diag.FFmpeg.Found,
				"headless_browser": diag.Browser.Found,
				"mediaReady":       diag.MediaReady,
			},
			"mcpAdapter": map[string]any{
				"available": true,
				"transport": "stdio-jsonrpc-2.0",
				"cliFlag":   "-workflow-mcp",
				"toolCount": len(appwf.MCPToolCatalog()),
			},
		})
		return 0

	case "schemas":
		_ = enc.Encode(map[string]any{
			"schemaVersion": enginewf.SchemaVersion,
			"master":        enginewf.GenerateMasterJSONSchema(),
			"child":         enginewf.GenerateChildJSONSchema(),
		})
		return 0

	case "skills":
		skills := enginewf.ListSkills("")
		_ = enc.Encode(map[string]any{
			"schemaVersion": enginewf.SchemaVersion,
			"count":         len(skills),
			"skills":        skills,
		})
		return 0

	case "examples":
		examples := enginewf.BuiltinDiscoveryExamples()
		_ = enc.Encode(map[string]any{
			"schemaVersion": enginewf.SchemaVersion,
			"count":         len(examples),
			"examples":      examples,
		})
		return 0

	default:
		if sk, ok := enginewf.GetSkill(topic); ok {
			_ = enc.Encode(sk)
			return 0
		}
		_ = enc.Encode(map[string]any{
			"error":           "UNKNOWN_DISCOVERY_TOPIC",
			"topic":           topic,
			"supportedTopics": []string{"capabilities", "schemas", "skills", "examples", "<skillId>"},
		})
		return 1
	}
}

func runWorkflowValidateCLI(targetPath string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	info, err := os.Stat(targetPath)
	if err != nil {
		_ = enc.Encode(map[string]any{"valid": false, "error": fmt.Sprintf("stat %q: %v", targetPath, err)})
		return 1
	}

	if info.IsDir() {
		ws, err := appwf.InitWorkspace(targetPath)
		if err != nil {
			_ = enc.Encode(map[string]any{"valid": false, "error": err.Error()})
			return 1
		}
		defer ws.Close()
		loaded, err := ws.LoadAndValidate()
		if err != nil {
			_ = enc.Encode(map[string]any{"valid": false, "error": err.Error()})
			return 1
		}
		var order []string
		if loaded.Graph != nil {
			order = loaded.Graph.Order
		}
		_ = enc.Encode(map[string]any{
			"workspace":     loaded.RootDir,
			"masterSha256":  loaded.MasterSHA256,
			"validation":    loaded.Validation,
			"executionPlan": order,
		})
		if !loaded.Validation.Valid {
			return 1
		}
		return 0
	}

	raw, err := os.ReadFile(targetPath)
	if err != nil {
		_ = enc.Encode(map[string]any{"valid": false, "error": err.Error()})
		return 1
	}
	ms, err := enginewf.ParseMasterScript(raw)
	if err != nil {
		_ = enc.Encode(map[string]any{"valid": false, "error": err.Error()})
		return 1
	}
	val := enginewf.ValidateMasterScript(ms, nil)
	var order []string
	if val.Valid {
		if g, gErrs := enginewf.BuildGraph(ms, nil); len(gErrs) == 0 && g != nil {
			order = g.Order
		}
	}
	_ = enc.Encode(map[string]any{
		"scriptPath":    targetPath,
		"masterSha256":  enginewf.ContentSHA256(raw),
		"validation":    val,
		"executionPlan": order,
	})
	if !val.Valid {
		return 1
	}
	return 0
}

func runWorkflowInitCLI(dir string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()
	_ = enc.Encode(map[string]any{"ok": true, "workspace": ws.RootDir})
	return 0
}

func runWorkflowExecuteCLI(dir, scope string, approved, supersede bool, overridesJSON string, interruptAfter, maxRetries int) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()

	var overrides map[string]any
	if strings.TrimSpace(overridesJSON) != "" {
		if err := json.Unmarshal([]byte(overridesJSON), &overrides); err != nil {
			_ = enc.Encode(map[string]any{"ok": false, "error": "invalid overrides JSON: " + err.Error()})
			return 1
		}
	}
	opts := appwf.ExecuteOptions{
		Scope:               scope,
		Approved:            approved,
		SupersedeApproved:   supersede,
		EngineVersion:       Version,
		InterruptAfterTasks: interruptAfter,
		MaxRetries:          maxRetries,
		ParamOverrides:      overrides,
	}
	var res *appwf.ExecuteResult
	if scope != "" && scope != "full" {
		res, err = appwf.ReviseAndRerun(context.Background(), ws, opts)
	} else {
		res, err = appwf.ExecuteWorkspace(context.Background(), ws, opts)
	}
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error(), "result": res})
		return 1
	}
	_ = enc.Encode(res)
	if res.Run.Status != enginewf.StatusCompleted && res.Run.Status != enginewf.StatusPaused {
		return 1
	}
	return 0
}

func runWorkflowImpactCLI(dir, scope, overridesJSON string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()
	var overrides map[string]any
	if strings.TrimSpace(overridesJSON) != "" {
		if err := json.Unmarshal([]byte(overridesJSON), &overrides); err != nil {
			_ = enc.Encode(map[string]any{"ok": false, "error": "invalid overrides JSON: " + err.Error()})
			return 1
		}
	}
	rep, err := appwf.PlanImpact(ws, appwf.ImpactOptions{Scope: scope, ParamOverrides: overrides})
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(rep)
	return 0
}

func runWorkflowRecoverCLI(dir string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()
	pid := filepath.Base(ws.RootDir)
	if loaded, lErr := ws.LoadAndValidate(); lErr == nil && loaded != nil && loaded.Master.Project.ID != "" {
		pid = loaded.Master.Project.ID
	}
	rep, err := ws.RecoverAndReconcileRuns(pid)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(rep)
	return 0
}

func runWorkflowResumeCLI(dir, runID string, approved, supersede bool, maxRetries int) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()
	res, err := appwf.ResumeRun(context.Background(), ws, runID, appwf.ExecuteOptions{
		Approved:          approved,
		SupersedeApproved: supersede,
		MaxRetries:        maxRetries,
		EngineVersion:     Version,
	})
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error(), "result": res})
		return 1
	}
	_ = enc.Encode(res)
	if res.Run.Status != enginewf.StatusCompleted {
		return 1
	}
	return 0
}

func runWorkflowLibListCLI(root string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	libRoot := strings.TrimSpace(root)
	if libRoot == "" {
		paths := appruntime.ResolvePaths("desktop", "", "")
		if paths.DataDir != "" {
			libRoot = filepath.Join(paths.DataDir, "workflows", "_libraries")
		} else {
			libRoot = filepath.Join(".", "workflows", "_libraries")
		}
	} else if filepath.Base(libRoot) != "_libraries" {
		libRoot = filepath.Join(libRoot, "_libraries")
	}
	store, err := appwf.NewSharedLibraryStore(libRoot)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	libs, err := store.ListLibraries()
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(map[string]any{"libraryRoot": store.RootDir, "count": len(libs), "libraries": libs})
	return 0
}

func runWorkflowHistoryCLI(dir, taskKey string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()
	loaded, err := ws.LoadAndValidate()
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	pid := loaded.Master.Project.ID
	if taskKey != "" {
		hist, err := ws.Store.GetTaskHistory(pid, taskKey)
		if err != nil {
			_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
			return 1
		}
		_ = enc.Encode(map[string]any{"projectId": pid, "taskKey": taskKey, "versions": hist})
		return 0
	}
	active, err := ws.Store.ListAllActiveExecutions(pid)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(map[string]any{"projectId": pid, "activeTasks": active})
	return 0
}

func runWorkflowCompareCLI(dir, spec string) int {
	// spec format: "<taskKey>:<vA>:<vB>"
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	parts := strings.Split(spec, ":")
	if len(parts) != 3 {
		_ = enc.Encode(map[string]any{"ok": false, "error": "expected -workflow-compare '<taskKey>:<vA>:<vB>'"})
		return 1
	}
	vA, errA := strconv.Atoi(parts[1])
	vB, errB := strconv.Atoi(parts[2])
	if errA != nil || errB != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": "versions must be integers"})
		return 1
	}
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()
	loaded, err := ws.LoadAndValidate()
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	diff, err := appwf.CompareTaskVersions(ws, loaded.Master.Project.ID, parts[0], vA, vB)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(diff)
	return 0
}

func runWorkflowRestoreCLI(dir, spec string) int {
	// spec format: "<taskKey>:<version>"
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	parts := strings.Split(spec, ":")
	if len(parts) != 2 {
		_ = enc.Encode(map[string]any{"ok": false, "error": "expected -workflow-restore '<taskKey>:<version>'"})
		return 1
	}
	ver, err := strconv.Atoi(parts[1])
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": "version must be integer"})
		return 1
	}
	ws, err := appwf.InitWorkspace(dir)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	defer ws.Close()
	loaded, err := ws.LoadAndValidate()
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	stale, err := appwf.RestoreTaskVersion(ws, loaded.Master.Project.ID, parts[0], ver)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(map[string]any{"ok": true, "taskKey": parts[0], "restoredVersion": ver, "staleMarked": stale})
	return 0
}

func runWorkflowDTExportCLI(svgPath, outPath, sceneKey string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	svgBytes, err := os.ReadFile(svgPath)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	if sceneKey == "" {
		base := strings.TrimSuffix(filepath.Base(svgPath), filepath.Ext(svgPath))
		sceneKey = base
	}
	pack, err := appwf.BuildDTPack(sceneKey, sceneKey, sceneKey+".svg", svgBytes)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	if outPath == "" {
		outPath = sceneKey + ".dtpack"
	}
	if err := os.WriteFile(outPath, pack, 0o644); err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(map[string]any{"ok": true, "dtpackPath": outPath, "sha256": enginewf.ContentSHA256(pack), "bytes": len(pack)})
	return 0
}

func resolveWorkflowTokenStoreDir(workflowRoot, configFlag, dataDirFlag, modeFlag string) string {
	if strings.TrimSpace(workflowRoot) != "" {
		return strings.TrimSpace(workflowRoot)
	}
	if strings.TrimSpace(configFlag) != "" {
		if abs, err := filepath.Abs(strings.TrimSpace(configFlag)); err == nil {
			return filepath.Dir(abs)
		}
		return filepath.Dir(strings.TrimSpace(configFlag))
	}
	if strings.TrimSpace(dataDirFlag) != "" {
		if abs, err := filepath.Abs(strings.TrimSpace(dataDirFlag)); err == nil {
			return abs
		}
		return strings.TrimSpace(dataDirFlag)
	}
	mode := strings.ToLower(strings.TrimSpace(modeFlag))
	if mode == "" || mode == "auto" {
		// Default to server-aware resolution so legacy CWD deployments (e.g. Kiwiberry)
		// mint tokens into the exact directory containing config.json / studio_library.db.
		mode = "server"
	}
	paths := appruntime.ResolvePaths(mode, "", "")
	if paths.ConfigDir != "" {
		return paths.ConfigDir
	}
	return "."
}

func runWorkflowTokenCreateCLI(workflowRoot, configFlag, dataDirFlag, modeFlag, label, scopesCSV string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	storeDir := resolveWorkflowTokenStoreDir(workflowRoot, configFlag, dataDirFlag, modeFlag)
	tokenStorePath := filepath.Join(storeDir, "workflow_tokens.json")
	tm, err := appwf.NewTokenManager(tokenStorePath)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	var scopes []enginewf.PermissionScope
	if strings.TrimSpace(scopesCSV) == "" {
		scopes = enginewf.AllPermissionScopes()
	} else {
		for _, p := range strings.Split(scopesCSV, ",") {
			if s := strings.TrimSpace(p); s != "" {
				scopes = append(scopes, enginewf.PermissionScope(s))
			}
		}
	}
	plain, rec, err := tm.CreateToken(label, scopes)
	if err != nil {
		_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		return 1
	}
	_ = enc.Encode(map[string]any{"ok": true, "token": plain, "record": rec, "tokenStorePath": tokenStorePath})
	return 0
}

func runWorkflowMCPCLI(wsRoot string) int {
	if strings.TrimSpace(wsRoot) == "" {
		paths := appruntime.ResolvePaths("desktop", "", "")
		if paths.DataDir != "" {
			wsRoot = filepath.Join(paths.DataDir, "workflows")
		} else {
			wsRoot = filepath.Join(".", "workflows")
		}
	}
	srv := &appwf.MCPServer{
		WorkspaceRoot: wsRoot,
		EngineVersion: Version,
	}
	if err := srv.ServeStdio(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "workflow MCP error: %v\n", err)
		return 1
	}
	return 0
}
