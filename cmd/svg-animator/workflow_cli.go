package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// runWorkflowDiscoverCLI prints authoritative machine-readable JSON for external AI agents
// discovering Studio's macro-language capabilities, JSON Schemas, Skill Catalogue, or examples.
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
				"ffmpeg":           diag.FFmpeg.Found,
				"headless_browser": diag.Browser.Found,
				"mediaReady":       diag.MediaReady,
			},
			"mcpAdapter": map[string]any{
				"available": false,
				"status":    "planned_stage22_m3",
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

// runWorkflowValidateCLI validates either a Stage 22 workspace directory or a standalone master script file,
// emitting structured JSON errors and the deterministic dry-run execution order.
func runWorkflowValidateCLI(targetPath string) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	info, err := os.Stat(targetPath)
	if err != nil {
		_ = enc.Encode(map[string]any{
			"valid": false,
			"error": fmt.Sprintf("stat %q: %v", targetPath, err),
		})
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
