package web

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// workflowValidateRequest is the read-only dry-run validation payload accepted by POST /api/workflow/v1/validate.
type workflowValidateRequest struct {
	MasterScript string            `json:"masterScript"`
	ChildScripts map[string]string `json:"childScripts,omitempty"`
}

// workflowPlanStep represents one ordered task in a dry-run topological execution plan preview.
type workflowPlanStep struct {
	Order        int                 `json:"order"`
	TaskKey      string              `json:"taskKey"`
	SubprojectID string              `json:"subprojectId"`
	StageID      string              `json:"stageId"`
	TaskID       string              `json:"taskId"`
	Skill        string              `json:"skill"`
	SkillVersion string              `json:"skillVersion"`
	DependsOn    []string            `json:"dependsOn,omitempty"`
	OutputPath   string              `json:"outputPath,omitempty"`
	Capabilities []string            `json:"requiredCapabilities,omitempty"`
	Permissions  []enginewf.PermissionScope `json:"permissions,omitempty"`
}

func registerWorkflowRoutes(mux *http.ServeMux, cfg ServerConfig) {
	// 1. Engine & Macro-Language Capabilities Discovery (Read-Only)
	mux.HandleFunc("/api/workflow/v1/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		diag := appruntime.DiscoverDependencies(r.Context())
		skills := enginewf.ListSkills("")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"engine":                  appruntime.AppSlug,
			"engineVersion":           cfg.Version,
			"macroLanguage":           enginewf.EngineMacroLanguage,
			"currentSchemaVersion":    enginewf.SchemaVersion,
			"supportedSchemaVersions": enginewf.SupportedSchemaVersions,
			"authoringFormats":        []string{"json", "yaml"},
			"skillCount":              len(skills),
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
				"note":      "MCP adapter is not enabled in Stage 22-M1; use REST /api/workflow/v1/* or CLI -workflow-discover / -workflow-validate.",
			},
			"endpoints": map[string]string{
				"capabilities": "/api/workflow/v1/capabilities",
				"schemas":      "/api/workflow/v1/schemas",
				"skills":       "/api/workflow/v1/skills",
				"skillDetail":  "/api/workflow/v1/skills/{skillId}",
				"examples":     "/api/workflow/v1/examples",
				"validate":     "/api/workflow/v1/validate",
			},
		})
	})

	// 2. Authoritative JSON Schema Retrieval (Read-Only)
	mux.HandleFunc("/api/workflow/v1/schemas", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch kind {
		case "master":
			_ = json.NewEncoder(w).Encode(enginewf.GenerateMasterJSONSchema())
		case "child":
			_ = json.NewEncoder(w).Encode(enginewf.GenerateChildJSONSchema())
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schemaVersion": enginewf.SchemaVersion,
				"master":        enginewf.GenerateMasterJSONSchema(),
				"child":         enginewf.GenerateChildJSONSchema(),
			})
		}
	})

	// 3. Machine-Readable Skill Catalogue Listing (Read-Only)
	mux.HandleFunc("/api/workflow/v1/skills", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		category := r.URL.Query().Get("category")
		skills := enginewf.ListSkills(category)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"schemaVersion": enginewf.SchemaVersion,
			"count":         len(skills),
			"skills":        skills,
		})
	})

	// 4. Individual Skill Definition Retrieval (Read-Only)
	mux.HandleFunc("/api/workflow/v1/skills/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		skillID := strings.TrimPrefix(r.URL.Path, "/api/workflow/v1/skills/")
		skillID = strings.Trim(skillID, "/")
		if skillID == "" {
			skills := enginewf.ListSkills("")
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schemaVersion": enginewf.SchemaVersion,
				"count":         len(skills),
				"skills":        skills,
			})
			return
		}
		sk, ok := enginewf.GetSkill(skillID)
		if !ok {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":          "SKILL_NOT_FOUND",
				"skillId":        skillID,
				"availableSkills": enginewf.SkillIDs(),
			})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(sk)
	})

	// 5. Working Examples Bundle Retrieval (Read-Only)
	mux.HandleFunc("/api/workflow/v1/examples", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		examples := enginewf.BuiltinDiscoveryExamples()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"schemaVersion": enginewf.SchemaVersion,
			"count":         len(examples),
			"examples":      examples,
		})
	})

	// 6. Read-Only Script Validation & Dry-Run Execution Plan Preview
	mux.HandleFunc("/api/workflow/v1/validate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !checkSameOrigin(r) {
			http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4*1024*1024)
		rawBody, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Request body too large or unreadable", http.StatusRequestEntityTooLarge)
			return
		}
		var req workflowValidateRequest
		if err := json.Unmarshal(rawBody, &req); err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(enginewf.ValidationResult{
				SchemaVersion: enginewf.SchemaVersion,
				Valid:         false,
				Errors: []enginewf.ValidationError{{
					Field: "request", Category: "schema", Code: "INVALID_JSON",
					Message: err.Error(), Expected: "JSON { masterScript: string, childScripts?: map[string]string }",
				}},
			})
			return
		}

		ms, err := enginewf.ParseMasterScript([]byte(req.MasterScript))
		if err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"validation": enginewf.ValidationResult{
					SchemaVersion: enginewf.SchemaVersion,
					Valid:         false,
					Errors: []enginewf.ValidationError{{
						ScriptPath: "master.yaml", Field: "masterScript", Category: "schema", Code: "PARSE_ERROR",
						Message: err.Error(), Suggestion: "Check YAML indentation or JSON syntax against GET /api/workflow/v1/schemas?kind=master.",
					}},
				},
			})
			return
		}

		children := make(map[string]*enginewf.ChildScript, len(req.ChildScripts))
		var parseErrs []enginewf.ValidationError
		for path, content := range req.ChildScripts {
			cs, cErr := enginewf.ParseChildScript([]byte(content))
			if cErr != nil {
				parseErrs = append(parseErrs, enginewf.ValidationError{
					ScriptPath: path, Field: "childScript", Category: "schema", Code: "PARSE_ERROR",
					Message: cErr.Error(), Suggestion: "Check syntax against GET /api/workflow/v1/schemas?kind=child.",
				})
				continue
			}
			children[path] = cs
		}

		valRes := enginewf.ValidateMasterScript(ms, children)
		if len(parseErrs) > 0 {
			valRes.Valid = false
			valRes.Errors = append(parseErrs, valRes.Errors...)
		}

		var steps []workflowPlanStep
		if valRes.Valid {
			if g, gErrs := enginewf.BuildGraph(ms, children); len(gErrs) == 0 && g != nil {
				for i, key := range g.Order {
					gn := g.Nodes[key]
					sk, _ := enginewf.GetSkill(gn.Task.Skill)
					steps = append(steps, workflowPlanStep{
						Order:        i + 1,
						TaskKey:      gn.Key,
						SubprojectID: gn.SubprojectID,
						StageID:      gn.StageID,
						TaskID:       gn.TaskID,
						Skill:        gn.Task.Skill,
						SkillVersion: sk.Version,
						DependsOn:    gn.DependsOn,
						OutputPath:   gn.Task.OutputPath,
						Capabilities: sk.RequiredCapabilities,
						Permissions:  sk.Permissions,
					})
				}
			}
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if !valRes.Valid {
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"validation": valRes,
			"dryRunPlan": map[string]any{
				"projectId":  ms.Project.ID,
				"totalTasks": len(steps),
				"steps":      steps,
			},
		})
	})
}
