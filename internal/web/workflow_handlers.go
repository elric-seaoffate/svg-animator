package web

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

type workflowValidateRequest struct {
	MasterScript string            `json:"masterScript"`
	ChildScripts map[string]string `json:"childScripts,omitempty"`
}

type workflowPlanStep struct {
	Order        int                        `json:"order"`
	TaskKey      string                     `json:"taskKey"`
	SubprojectID string                     `json:"subprojectId"`
	StageID      string                     `json:"stageId"`
	TaskID       string                     `json:"taskId"`
	Skill        string                     `json:"skill"`
	SkillVersion string                     `json:"skillVersion"`
	DependsOn    []string                   `json:"dependsOn,omitempty"`
	OutputPath   string                     `json:"outputPath,omitempty"`
	Capabilities []string                   `json:"requiredCapabilities,omitempty"`
	Permissions  []enginewf.PermissionScope `json:"permissions,omitempty"`
}

type workflowRunTrack struct {
	RunID      string
	ProjectID  string
	Controller *appwf.RunController
	cancelCtx  context.CancelFunc
	Result     *appwf.ExecuteResult
	Err        string
	Done       bool
	mu         sync.RWMutex
}

const maxConcurrentWorkflowRuns = 4

type workflowAPIState struct {
	cfg           ServerConfig
	workspaceRoot string
	tokens        *appwf.TokenManager
	studioAuth    *studioSessionManager
	rateLimiter   *APIRateLimiter
	desktopToken  string
	runsMu        sync.RWMutex
	runs          map[string]*workflowRunTrack
	asyncSem      chan struct{}
	asyncWG       sync.WaitGroup
	baseCtx       context.Context
	cancelBase    context.CancelFunc
}

func newWorkflowAPIState(cfg ServerConfig) *workflowAPIState {
	return newWorkflowAPIStateWithRateLimit(cfg, 600, time.Minute)
}

func newWorkflowAPIStateWithRateLimit(cfg ServerConfig, maxReq int, window time.Duration) *workflowAPIState {
	dataDir := strings.TrimSpace(cfg.DataDir)
	if dataDir == "" {
		dataDir = "."
	}
	wsRoot := filepath.Join(dataDir, "workflows")
	_ = os.MkdirAll(wsRoot, 0o755)

	cfgDir := filepath.Dir(cfg.ConfigPath)
	if strings.TrimSpace(cfg.ConfigPath) == "" || cfgDir == "." {
		cfgDir = dataDir
	}
	tm, tmErr := appwf.NewTokenManager(filepath.Join(cfgDir, "workflow_tokens.json"))
	if tmErr != nil {
		fmt.Fprintf(os.Stderr, "[workflow] WARNING: failed to initialize workflow token manager: %v\n", tmErr)
	}
	baseCtx, cancelBase := context.WithCancel(context.Background())
	return &workflowAPIState{
		cfg:           cfg,
		workspaceRoot: wsRoot,
		tokens:        tm,
		rateLimiter:   NewAPIRateLimiter(maxReq, window),
		runs:          make(map[string]*workflowRunTrack),
		asyncSem:      make(chan struct{}, maxConcurrentWorkflowRuns),
		baseCtx:       baseCtx,
		cancelBase:    cancelBase,
	}
}

func (s *workflowAPIState) shutdownAsyncRuns(ctx context.Context) {
	if s == nil {
		return
	}
	if s.cancelBase != nil {
		s.cancelBase()
	}
	s.runsMu.RLock()
	for _, trk := range s.runs {
		if trk != nil && trk.cancelCtx != nil {
			trk.cancelCtx()
		}
	}
	s.runsMu.RUnlock()

	done := make(chan struct{})
	go func() {
		s.asyncWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (s *workflowAPIState) pruneCompletedRunsLocked(maxEntries int) {
	if len(s.runs) < maxEntries {
		return
	}
	for id, trk := range s.runs {
		if trk == nil {
			delete(s.runs, id)
			continue
		}
		trk.mu.RLock()
		done := trk.Done
		trk.mu.RUnlock()
		if done {
			delete(s.runs, id)
			if len(s.runs) < maxEntries {
				break
			}
		}
	}
}

func (s *workflowAPIState) isAuthorizedDesktopLoopback(r *http.Request) bool {
	if !isDirectLoopbackRequest(r) || !checkSameOrigin(r) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(s.cfg.Mode), "desktop") && s.desktopToken != "" {
		cookie, err := r.Cookie("sva_desktop_session")
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.desktopToken)) != 1 {
			return false
		}
	}
	return true
}

func (s *workflowAPIState) authorize(w http.ResponseWriter, r *http.Request, requiredScope enginewf.PermissionScope) bool {
	authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if authHdr != "" {
		if !strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
			if s.rateLimiter != nil && !s.rateLimiter.enforceHTTP(w, r) {
				return false
			}
			writeWFError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authorization header must use Bearer token")
			return false
		}
		rawTok := strings.TrimSpace(authHdr[7:])
		if s.tokens == nil {
			if s.rateLimiter != nil && !s.rateLimiter.enforceHTTP(w, r) {
				return false
			}
			writeWFError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Token manager unavailable")
			return false
		}
		rec, err := s.tokens.Verify(rawTok, requiredScope)
		if err != nil {
			// Invalid/revoked/insufficient tokens always share the peer IP bucket so random fake headers cannot bypass rate limiting
			if s.rateLimiter != nil && !s.rateLimiter.enforceHTTP(w, r) {
				return false
			}
			if strings.Contains(err.Error(), "INSUFFICIENT_SCOPE") {
				writeWFError(w, http.StatusForbidden, "INSUFFICIENT_SCOPE", err.Error())
				return false
			}
			writeWFError(w, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
			return false
		}
		// Valid tokens are rate-limited by opaque TokenID (never raw token characters)
		if s.rateLimiter != nil && !s.rateLimiter.enforceKey(w, "tokid:"+rec.TokenID) {
			return false
		}
		return true
	}

	if s.rateLimiter != nil && !s.rateLimiter.enforceHTTP(w, r) {
		return false
	}

	// Browser Studio GUI direct same-origin loopback exemption (no proxy forwarding headers, loopback Host + RemoteAddr)
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	referer := strings.TrimSpace(r.Header.Get("Referer"))
	if (origin != "" || referer != "") && s.isAuthorizedDesktopLoopback(r) {
		return true
	}

	writeWFError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Bearer token required for external workflow API calls (create one with -workflow-token-create)")
	return false
}

func writeWFJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeWFError(w http.ResponseWriter, status int, code, msg string) {
	writeWFJSON(w, status, map[string]any{
		"error":   code,
		"message": msg,
	})
}

func registerWorkflowRoutes(mux *http.ServeMux, cfg ServerConfig) {
	registerWorkflowRoutesWithState(mux, cfg, newWorkflowAPIState(cfg))
}

func registerWorkflowRoutesWithState(mux *http.ServeMux, cfg ServerConfig, st *workflowAPIState) {

	// 1. Capabilities Discovery
	mux.HandleFunc("/api/workflow/v1/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		diag := appruntime.DiscoverDependencies(r.Context())
		skills := enginewf.ListSkills("")
		writeWFJSON(w, http.StatusOK, map[string]any{
			"engine":                  appruntime.AppSlug,
			"engineVersion":           cfg.Version,
			"macroLanguage":           enginewf.EngineMacroLanguage,
			"currentSchemaVersion":    enginewf.SchemaVersion,
			"supportedSchemaVersions": enginewf.SupportedSchemaVersions,
			"authoringFormats":        []string{"json", "yaml"},
			"skillCount":              len(skills),
			"appletCount":             len(applets.DefaultRegistry().List()),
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
				"available":          true,
				"transport":          "stdio-jsonrpc-2.0",
				"cliFlag":            "-workflow-mcp",
				"toolCount":          len(appwf.MCPToolCatalog()),
				"resourcesSupported": true,
			},
			"endpoints": map[string]string{
				"capabilities": "/api/workflow/v1/capabilities",
				"schemas":      "/api/workflow/v1/schemas",
				"skills":       "/api/workflow/v1/skills",
				"skillDetail":  "/api/workflow/v1/skills/{skillId}",
				"components":   "/api/workflow/v1/components",
				"libraries":    "/api/workflow/v1/libraries",
				"examples":     "/api/workflow/v1/examples",
				"validate":     "/api/workflow/v1/validate",
				"projects":     "/api/workflow/v1/projects",
				"runs":         "/api/workflow/v1/runs/{runId}",
				"tokens":       "/api/workflow/v1/tokens",
			},
			"restRequestSchemas": map[string]any{
				"POST /api/workflow/v1/projects":                      map[string]string{"projectId": "string (required)", "masterScript": "YAML/JSON string", "childScripts": "map[relPath]string", "assets": "map[filename]svgString"},
				"POST /api/workflow/v1/projects/{id}/scripts":         map[string]string{"path": "relative script path (e.g. scripts/comp.yaml)", "content": "YAML/JSON string"},
				"POST /api/workflow/v1/projects/{id}/scripts/batch":   map[string]string{"masterScript": "optional YAML/JSON string", "childScripts": "map[relPath]string", "assets": "map[filename]svgString (atomic validate-before-swap)"},
				"POST /api/workflow/v1/projects/{id}/assets":          map[string]string{"path": "relative asset path under assets/ (e.g. router.svg)", "content": "SVG string"},
				"POST /api/workflow/v1/projects/{id}/impact":          map[string]string{"scope": "full|subproject:...|stage:...|task:...|component:...", "paramOverrides": "object"},
				"POST /api/workflow/v1/projects/{id}/execute":         map[string]string{"scope": "full|subproject:...|stage:...|task:...|component:...", "approved": "bool", "supersedeApproved": "bool", "async": "bool", "maxRetries": "int (0..5)", "retryBackoffMs": "int", "paramOverrides": "object"},
				"POST /api/workflow/v1/projects/{id}/recover":         map[string]string{"note": "Reconciles interrupted runs and in-flight task checkpoints against artifact SHA-256 hashes"},
				"POST /api/workflow/v1/projects/{id}/resume":          map[string]string{"runId": "string (required)", "approved": "bool", "supersedeApproved": "bool", "maxRetries": "int", "async": "bool"},
				"GET  /api/workflow/v1/projects/{id}/checkpoints":     map[string]string{"query": "?runId=<optional>"},
				"POST /api/workflow/v1/projects/{id}/rerun":           map[string]string{"scope": "task:...|stage:...|subproject:...|component:...", "approved": "bool", "supersedeApproved": "bool", "paramOverrides": "object"},
				"GET  /api/workflow/v1/projects/{id}/compare":         map[string]string{"query": "?taskKey=<key>&versionA=<int>&versionB=<int> (aliases vA, vB also accepted)"},
				"POST /api/workflow/v1/projects/{id}/restore":         map[string]string{"taskKey": "subproject/stage/task", "version": "int"},
				"GET  /api/workflow/v1/projects/{id}/artifacts/{path}": map[string]string{"note": "Reads a sandboxed artifact file for closed-loop inspection"},
				"POST /api/workflow/v1/projects/{id}/dt-export":       map[string]string{"svgArtifactPath": "outputs/.../scene.svg", "sceneKey": "string", "sceneTitle": "string", "svgFilename": "scene.svg"},
				"GET  /api/workflow/v1/libraries":                     map[string]string{"note": "Lists shared versioned component and theme libraries"},
				"POST /api/workflow/v1/libraries/components":          map[string]string{"library": "string", "projectId": "string", "component": "qualifiedName", "version": "optional semver", "force": "bool"},
				"POST /api/workflow/v1/libraries/components/restore":  map[string]string{"library": "string", "component": "qualifiedName", "version": "semver"},
				"POST /api/workflow/v1/libraries/themes":              map[string]string{"library": "string", "projectId": "optional string", "theme": "ThemeConfig object"},
			},
		})
	})

	// 2. JSON Schemas
	mux.HandleFunc("/api/workflow/v1/schemas", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
		switch kind {
		case "master":
			writeWFJSON(w, http.StatusOK, enginewf.GenerateMasterJSONSchema())
		case "child":
			writeWFJSON(w, http.StatusOK, enginewf.GenerateChildJSONSchema())
		default:
			writeWFJSON(w, http.StatusOK, map[string]any{
				"schemaVersion": enginewf.SchemaVersion,
				"master":        enginewf.GenerateMasterJSONSchema(),
				"child":         enginewf.GenerateChildJSONSchema(),
			})
		}
	})

	// 3. Skills Catalogue (built-in + optional workspace dynamic component skills)
	mux.HandleFunc("/api/workflow/v1/skills", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		projID := strings.TrimSpace(r.URL.Query().Get("projectId"))
		if projID != "" {
			if !st.authorize(w, r, enginewf.ScopeDiscover) {
				return
			}
			wsDir, err := appwf.ResolveSandboxedWorkspace(st.workspaceRoot, projID)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", err.Error())
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			skills := ws.ListEffectiveSkills()
			if category := strings.TrimSpace(r.URL.Query().Get("category")); category != "" {
				filtered := make([]enginewf.SkillSpec, 0, len(skills))
				for _, sk := range skills {
					if strings.EqualFold(sk.Category, category) {
						filtered = append(filtered, sk)
					}
				}
				skills = filtered
			}
			writeWFJSON(w, http.StatusOK, map[string]any{
				"schemaVersion": enginewf.SchemaVersion,
				"projectId":     projID,
				"count":         len(skills),
				"skills":        skills,
			})
			return
		}
		category := r.URL.Query().Get("category")
		skills := enginewf.ListSkills(category)
		writeWFJSON(w, http.StatusOK, map[string]any{
			"schemaVersion": enginewf.SchemaVersion,
			"count":         len(skills),
			"skills":        skills,
		})
	})

	// 4. Individual Skill Detail
	mux.HandleFunc("/api/workflow/v1/skills/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		skillID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/workflow/v1/skills/"), "/")
		if skillID == "" {
			skills := enginewf.ListSkills("")
			writeWFJSON(w, http.StatusOK, map[string]any{"schemaVersion": enginewf.SchemaVersion, "count": len(skills), "skills": skills})
			return
		}
		if sk, ok := enginewf.GetSkill(skillID); ok {
			writeWFJSON(w, http.StatusOK, sk)
			return
		}
		writeWFJSON(w, http.StatusNotFound, map[string]any{
			"error":           "SKILL_NOT_FOUND",
			"skillId":         skillID,
			"availableSkills": enginewf.SkillIDs(),
		})
	})

	// 5. Components Library Listing
	mux.HandleFunc("/api/workflow/v1/components", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !st.authorize(w, r, enginewf.ScopeDiscover) {
			return
		}
		projID := strings.TrimSpace(r.URL.Query().Get("projectId"))
		if projID == "" {
			writeWFJSON(w, http.StatusOK, map[string]any{"components": []any{}, "count": 0})
			return
		}
		wsDir, err := appwf.ResolveSandboxedWorkspace(st.workspaceRoot, projID)
		if err != nil {
			writeWFError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", err.Error())
			return
		}
		ws, err := appwf.OpenExistingWorkspace(wsDir)
		if err != nil {
			if os.IsNotExist(err) {
				writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
				return
			}
			writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
			return
		}
		defer ws.Close()
		comps := ws.ListWorkspaceComponents()
		writeWFJSON(w, http.StatusOK, map[string]any{"projectId": projID, "count": len(comps), "components": comps})
	})

	// 6. Builtin Examples
	mux.HandleFunc("/api/workflow/v1/examples", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		examples := enginewf.BuiltinDiscoveryExamples()
		writeWFJSON(w, http.StatusOK, map[string]any{
			"schemaVersion": enginewf.SchemaVersion,
			"count":         len(examples),
			"examples":      examples,
		})
	})

	// 7. Token Management (Direct loopback same-origin Studio GUI only; desktop session cookie enforced in desktop mode)
	mux.HandleFunc("/api/workflow/v1/tokens", func(w http.ResponseWriter, r *http.Request) {
		if st.rateLimiter != nil && !st.rateLimiter.enforceKey(w, "tokmgmt:"+rateLimitClientKey(r)) {
			return
		}
		if !st.isAuthorizedDesktopLoopback(r) {
			writeWFError(w, http.StatusForbidden, "FORBIDDEN", "Token management requires direct loopback same-origin Studio GUI")
			return
		}
		if st.tokens == nil {
			writeWFError(w, http.StatusInternalServerError, "TOKEN_STORE_ERROR", "Token manager not initialized")
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeWFJSON(w, http.StatusOK, map[string]any{"tokens": st.tokens.List()})
		case http.MethodPost:
			var body struct {
				Label      string                     `json:"label"`
				Scopes     []enginewf.PermissionScope `json:"scopes"`
				TTLSeconds int64                      `json:"ttlSeconds,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&body); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			if len(body.Scopes) == 0 {
				body.Scopes = enginewf.AllPermissionScopes()
			}
			if body.TTLSeconds < 0 {
				writeWFError(w, http.StatusBadRequest, "INVALID_TTL", "ttlSeconds must be >= 0")
				return
			}
			var ttl time.Duration
			if body.TTLSeconds > 0 {
				ttl = time.Duration(body.TTLSeconds) * time.Second
			}
			plain, rec, err := st.tokens.CreateTokenWithTTL(body.Label, body.Scopes, ttl)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "CREATE_TOKEN_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusCreated, map[string]any{
				"token":  plain,
				"record": rec,
				"note":   "Store this token securely now; plaintext is never persisted or shown again.",
			})
		case http.MethodDelete:
			tokID := strings.TrimSpace(r.URL.Query().Get("tokenId"))
			if err := st.tokens.Revoke(tokID); err != nil {
				writeWFError(w, http.StatusNotFound, "TOKEN_NOT_FOUND", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"revoked": tokID})
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// 7b. Token Rotation & Path-Based Revocation (/api/workflow/v1/tokens/rotate, DELETE /api/workflow/v1/tokens/{id})
	mux.HandleFunc("/api/workflow/v1/tokens/", func(w http.ResponseWriter, r *http.Request) {
		if st.rateLimiter != nil && !st.rateLimiter.enforceKey(w, "tokmgmt:"+rateLimitClientKey(r)) {
			return
		}
		if !st.isAuthorizedDesktopLoopback(r) {
			writeWFError(w, http.StatusForbidden, "FORBIDDEN", "Token management requires direct loopback same-origin Studio GUI")
			return
		}
		if st.tokens == nil {
			writeWFError(w, http.StatusInternalServerError, "TOKEN_STORE_ERROR", "Token manager not initialized")
			return
		}
		sub := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/workflow/v1/tokens/"), "/")
		if sub == "rotate" && r.Method == http.MethodPost {
			var body struct {
				TokenID    string `json:"tokenId"`
				TTLSeconds int64  `json:"ttlSeconds,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&body); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			if body.TTLSeconds < 0 {
				writeWFError(w, http.StatusBadRequest, "INVALID_TTL", "ttlSeconds must be >= 0")
				return
			}
			var ttl time.Duration
			if body.TTLSeconds > 0 {
				ttl = time.Duration(body.TTLSeconds) * time.Second
			}
			plain, rec, err := st.tokens.RotateToken(strings.TrimSpace(body.TokenID), ttl)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "ROTATE_TOKEN_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{
				"token":       plain,
				"record":      rec,
				"rotatedFrom": body.TokenID,
			})
			return
		}
		if r.Method == http.MethodDelete && sub != "" {
			if err := st.tokens.Revoke(sub); err != nil {
				writeWFError(w, http.StatusNotFound, "TOKEN_NOT_FOUND", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"revoked": sub})
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})

	// 8. Stateless Dry-Run Validation
	mux.HandleFunc("/api/workflow/v1/validate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Authorization") != "" || !isDirectLoopbackRequest(r) {
			if !st.authorize(w, r, enginewf.ScopeValidate) {
				return
			}
		} else {
			if st.rateLimiter != nil && !st.rateLimiter.enforceHTTP(w, r) {
				return
			}
			if !checkSameOrigin(r) {
				http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4*1024*1024)
		rawBody, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Request body too large or unreadable", http.StatusRequestEntityTooLarge)
			return
		}
		var req workflowValidateRequest
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeWFJSON(w, http.StatusBadRequest, enginewf.ValidationResult{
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
			writeWFJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"validation": enginewf.ValidationResult{
					SchemaVersion: enginewf.SchemaVersion,
					Valid:         false,
					Errors: []enginewf.ValidationError{{
						ScriptPath: "master.yaml", Field: "masterScript", Category: "schema", Code: "PARSE_ERROR",
						Message: err.Error(), Suggestion: "Check YAML/JSON syntax against GET /api/workflow/v1/schemas?kind=master.",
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
		status := http.StatusOK
		if !valRes.Valid {
			status = http.StatusUnprocessableEntity
		}
		writeWFJSON(w, status, map[string]any{
			"validation":    valRes,
			"executionPlan": steps,
		})
	})

	// 9. Sandboxed Projects Root (GET list / POST init)
	mux.HandleFunc("/api/workflow/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if !st.authorize(w, r, enginewf.ScopeDiscover) {
				return
			}
			entries, err := os.ReadDir(st.workspaceRoot)
			if err != nil {
				writeWFError(w, http.StatusInternalServerError, "READ_DIR_FAILED", err.Error())
				return
			}
			projects := make([]map[string]any, 0, len(entries))
			for _, e := range entries {
				if e.IsDir() && appwf.ValidateProjectSlug(e.Name()) == nil {
					pDir := filepath.Join(st.workspaceRoot, e.Name())
					hasMaster := fileExists(filepath.Join(pDir, "master.yaml")) ||
						fileExists(filepath.Join(pDir, "master.yml")) ||
						fileExists(filepath.Join(pDir, "master.json"))
					projects = append(projects, map[string]any{
						"projectId": e.Name(),
						"hasMaster": hasMaster,
					})
				}
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"count": len(projects), "projects": projects})

		case http.MethodPost:
			if !st.authorize(w, r, enginewf.ScopeModify) {
				return
			}
			var req struct {
				ProjectID    string            `json:"projectId"`
				MasterScript string            `json:"masterScript,omitempty"`
				ChildScripts map[string]string `json:"childScripts,omitempty"`
				Assets       map[string]string `json:"assets,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			wsDir, err := appwf.ResolveSandboxedWorkspace(st.workspaceRoot, req.ProjectID)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", err.Error())
				return
			}
			ws, err := appwf.InitWorkspace(wsDir)
			if err != nil {
				writeWFError(w, http.StatusInternalServerError, "INIT_FAILED", err.Error())
				return
			}
			defer ws.Close()
			if req.MasterScript != "" {
				if _, err := appwf.AtomicWriteWorkspaceFile(r.Context(), ws.RootDir, "master.yaml", []byte(req.MasterScript), 0o644); err != nil {
					writeWFError(w, http.StatusBadRequest, "WRITE_FAILED", err.Error())
					return
				}
			}
			for rel, body := range req.ChildScripts {
				if _, err := appwf.AtomicWriteWorkspaceFile(r.Context(), ws.RootDir, rel, []byte(body), 0o644); err != nil {
					writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
					return
				}
			}
			for rel, body := range req.Assets {
				if _, err := appwf.ResolveSandboxedSubpath(filepath.Join(ws.RootDir, "assets"), rel); err != nil {
					writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
					return
				}
				assetRel := filepath.ToSlash(filepath.Join("assets", rel))
				if _, err := appwf.AtomicWriteWorkspaceFile(r.Context(), ws.RootDir, assetRel, []byte(body), 0o644); err != nil {
					writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
					return
				}
			}
			writeWFJSON(w, http.StatusCreated, map[string]any{"projectId": req.ProjectID, "initialized": true})
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// 10. Sandboxed Project Sub-Routes (/api/workflow/v1/projects/{id}/...)
	mux.HandleFunc("/api/workflow/v1/projects/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/workflow/v1/projects/")
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) == 0 || parts[0] == "" {
			writeWFError(w, http.StatusBadRequest, "MISSING_PROJECT_ID", "Project ID is required")
			return
		}
		projID := parts[0]
		action := ""
		if len(parts) > 1 {
			action = parts[1]
		}
		wsDir, err := appwf.ResolveSandboxedWorkspace(st.workspaceRoot, projID)
		if err != nil {
			writeWFError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", err.Error())
			return
		}

		switch action {
		case "":
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeDiscover) {
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			loaded, err := ws.LoadAndValidate()
			if err != nil {
				writeWFError(w, http.StatusUnprocessableEntity, "LOAD_FAILED", err.Error())
				return
			}
			active, _ := ws.Store.ListAllActiveExecutions(loaded.Master.Project.ID)
			writeWFJSON(w, http.StatusOK, map[string]any{
				"projectId":    projID,
				"master":       loaded.Master,
				"masterSha256": loaded.MasterSHA256,
				"validation":   loaded.Validation,
				"components":   ws.ListWorkspaceComponents(),
				"activeTasks":  active,
			})

		case "scripts":
			if r.Method != http.MethodPost && r.Method != http.MethodPut {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeModify) {
				return
			}
			// Stage 24: Atomic multi-script validate-before-swap batch update (POST /projects/{id}/scripts/batch)
			if len(parts) > 2 && parts[2] == "batch" {
				var batchReq appwf.BatchScriptUpdateRequest
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024*1024)).Decode(&batchReq); err != nil {
					writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
					return
				}
				ws, err := appwf.InitWorkspace(wsDir)
				if err != nil {
					writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
					return
				}
				defer ws.Close()
				res, err := appwf.ApplyAtomicScriptBatch(ws, batchReq)
				if err != nil {
					writeWFJSON(w, http.StatusUnprocessableEntity, map[string]any{
						"error":  "BATCH_VALIDATION_FAILED",
						"message": err.Error(),
						"result": res,
					})
					return
				}
				writeWFJSON(w, http.StatusOK, res)
				return
			}
			var req struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			if _, err := appwf.AtomicWriteWorkspaceFile(r.Context(), wsDir, req.Path, []byte(req.Content), 0o644); err != nil {
				writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"path": req.Path, "sha256": enginewf.ContentSHA256([]byte(req.Content))})

		case "assets":
			if r.Method != http.MethodPost && r.Method != http.MethodPut {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeModify) {
				return
			}
			var req struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			if _, err := appwf.ResolveSandboxedSubpath(filepath.Join(wsDir, "assets"), req.Path); err != nil {
				writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
				return
			}
			assetRel := filepath.ToSlash(filepath.Join("assets", req.Path))
			if _, err := appwf.AtomicWriteWorkspaceFile(r.Context(), wsDir, assetRel, []byte(req.Content), 0o644); err != nil {
				writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"path": req.Path, "sha256": enginewf.ContentSHA256([]byte(req.Content))})

		case "plan":
			if r.Method != http.MethodGet && r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeValidate) {
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			loaded, err := ws.LoadAndValidate()
			if err != nil {
				writeWFError(w, http.StatusUnprocessableEntity, "LOAD_FAILED", err.Error())
				return
			}
			var order []string
			if loaded.Graph != nil {
				order = loaded.Graph.Order
			}
			status := http.StatusOK
			if !loaded.Validation.Valid {
				status = http.StatusUnprocessableEntity
			}
			writeWFJSON(w, status, map[string]any{
				"projectId":     projID,
				"masterSha256":  loaded.MasterSHA256,
				"validation":    loaded.Validation,
				"executionPlan": order,
			})

		case "execute", "rerun":
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeExecute) {
				return
			}
			var req struct {
				Scope               string         `json:"scope"`
				Approved            bool           `json:"approved"`
				SupersedeApproved   bool           `json:"supersedeApproved"`
				Async               bool           `json:"async"`
				MaxRetries          int            `json:"maxRetries"`
				RetryBackoffMs      int            `json:"retryBackoffMs"`
				InterruptAfterTasks int            `json:"interruptAfterTasks"`
				TaskDelayMs         int            `json:"taskDelayMs"`
				ParamOverrides      map[string]any `json:"paramOverrides,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024)).Decode(&req); err != nil && err != io.EOF {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			if req.Scope == "" {
				req.Scope = "full"
			}
			runID := generateSecureID("run")
			ctrl := appwf.NewRunController()
			opts := appwf.ExecuteOptions{
				Scope:               req.Scope,
				Approved:            req.Approved,
				SupersedeApproved:   req.SupersedeApproved,
				EngineVersion:       st.cfg.Version,
				RunID:               runID,
				MaxRetries:          req.MaxRetries,
				RetryBackoffMs:      req.RetryBackoffMs,
				InterruptAfterTasks: req.InterruptAfterTasks,
				TaskDelayMs:         req.TaskDelayMs,
				ParamOverrides:      req.ParamOverrides,
				Controller:          ctrl,
			}

			if req.Async {
				select {
				case st.asyncSem <- struct{}{}:
				default:
					writeWFError(w, http.StatusTooManyRequests, "WORKFLOW_CAPACITY_FULL", "Maximum concurrent async workflow runs reached; retry shortly")
					return
				}
				parentCtx := st.baseCtx
				if parentCtx == nil {
					parentCtx = context.Background()
				}
				runCtx, cancelRun := context.WithCancel(parentCtx)
				trk := &workflowRunTrack{RunID: runID, ProjectID: projID, Controller: ctrl, cancelCtx: cancelRun}
				st.runsMu.Lock()
				st.pruneCompletedRunsLocked(128)
				st.runs[runID] = trk
				st.runsMu.Unlock()
				st.asyncWG.Add(1)
				go func() {
					defer st.asyncWG.Done()
					defer func() { <-st.asyncSem }()
					defer cancelRun()
					ws, err := appwf.OpenExistingWorkspace(wsDir)
					if err != nil {
						trk.mu.Lock()
						trk.Err = err.Error()
						trk.Done = true
						trk.mu.Unlock()
						return
					}
					defer ws.Close()
					var res *appwf.ExecuteResult
					if action == "rerun" {
						res, err = appwf.ReviseAndRerun(runCtx, ws, opts)
					} else {
						res, err = appwf.ExecuteWorkspace(runCtx, ws, opts)
					}
					trk.mu.Lock()
					trk.Result = res
					if err != nil {
						trk.Err = err.Error()
					}
					trk.Done = true
					trk.mu.Unlock()
				}()
				writeWFJSON(w, http.StatusAccepted, map[string]any{"runId": runID, "projectId": projID, "status": "running"})
				return
			}

			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			var res *appwf.ExecuteResult
			if action == "rerun" {
				res, err = appwf.ReviseAndRerun(r.Context(), ws, opts)
			} else {
				res, err = appwf.ExecuteWorkspace(r.Context(), ws, opts)
			}
			if err != nil {
				code := http.StatusUnprocessableEntity
				if strings.Contains(err.Error(), "APPROVAL_REQUIRED") {
					code = http.StatusPreconditionRequired
				}
				writeWFJSON(w, code, map[string]any{"error": err.Error(), "result": res})
				return
			}
			writeWFJSON(w, http.StatusOK, res)

		case "history":
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeArtifact) {
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			loaded, err := ws.LoadAndValidate()
			if err != nil {
				writeWFError(w, http.StatusUnprocessableEntity, "LOAD_FAILED", err.Error())
				return
			}
			pid := loaded.Master.Project.ID
			taskKey := strings.TrimSpace(r.URL.Query().Get("taskKey"))
			if taskKey != "" {
				hist, err := ws.Store.GetTaskHistory(pid, taskKey)
				if err != nil {
					writeWFError(w, http.StatusInternalServerError, "HISTORY_ERROR", err.Error())
					return
				}
				writeWFJSON(w, http.StatusOK, map[string]any{"projectId": pid, "taskKey": taskKey, "versions": hist})
				return
			}
			active, err := ws.Store.ListAllActiveExecutions(pid)
			if err != nil {
				writeWFError(w, http.StatusInternalServerError, "HISTORY_ERROR", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"projectId": pid, "activeTasks": active})

		case "compare":
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeArtifact) {
				return
			}
			taskKey := strings.TrimSpace(r.URL.Query().Get("taskKey"))
			rawA := r.URL.Query().Get("vA")
			if rawA == "" {
				rawA = r.URL.Query().Get("versionA")
			}
			rawB := r.URL.Query().Get("vB")
			if rawB == "" {
				rawB = r.URL.Query().Get("versionB")
			}
			vA, _ := strconv.Atoi(rawA)
			vB, _ := strconv.Atoi(rawB)
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			loaded, err := ws.LoadAndValidate()
			if err != nil {
				writeWFError(w, http.StatusUnprocessableEntity, "LOAD_FAILED", err.Error())
				return
			}
			diff, err := appwf.CompareTaskVersions(ws, loaded.Master.Project.ID, taskKey, vA, vB)
			if err != nil {
				writeWFError(w, http.StatusNotFound, "COMPARE_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, diff)

		case "restore":
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeRestore) {
				return
			}
			var req struct {
				TaskKey string `json:"taskKey"`
				Version int    `json:"version"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			loaded, err := ws.LoadAndValidate()
			if err != nil {
				writeWFError(w, http.StatusUnprocessableEntity, "LOAD_FAILED", err.Error())
				return
			}
			stale, err := appwf.RestoreTaskVersion(ws, loaded.Master.Project.ID, req.TaskKey, req.Version)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "RESTORE_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"restored": true, "taskKey": req.TaskKey, "version": req.Version, "staleMarked": stale})

		case "impact":
			if r.Method != http.MethodGet && r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeValidate) {
				return
			}
			var req appwf.ImpactOptions
			if r.Method == http.MethodPost {
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1*1024*1024)).Decode(&req); err != nil && err != io.EOF {
					writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
					return
				}
			} else {
				req.Scope = strings.TrimSpace(r.URL.Query().Get("scope"))
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			rep, err := appwf.PlanImpact(ws, req)
			if err != nil {
				writeWFError(w, http.StatusUnprocessableEntity, "IMPACT_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, rep)

		case "recover":
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeExecute) {
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			pid := projID
			if loaded, lErr := ws.LoadAndValidate(); lErr == nil && loaded != nil && loaded.Master.Project.ID != "" {
				pid = loaded.Master.Project.ID
			}
			recRep, err := ws.RecoverAndReconcileRuns(pid)
			if err != nil {
				writeWFError(w, http.StatusInternalServerError, "RECOVER_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, recRep)

		case "checkpoints":
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeDiscover) {
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			pid := projID
			if loaded, lErr := ws.LoadAndValidate(); lErr == nil && loaded != nil && loaded.Master.Project.ID != "" {
				pid = loaded.Master.Project.ID
			}
			runID := strings.TrimSpace(r.URL.Query().Get("runId"))
			runs, _ := ws.Store.ListLatestRuns(pid, 20)
			if runID == "" && len(runs) > 0 {
				runID = runs[0].RunID
			}
			var cps []appwf.TaskCheckpointRecord
			if runID != "" {
				cps, _ = ws.Store.ListRunCheckpoints(runID)
			}
			writeWFJSON(w, http.StatusOK, map[string]any{
				"projectId":   pid,
				"runId":       runID,
				"runs":        runs,
				"checkpoints": cps,
			})

		case "resume":
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeExecute) {
				return
			}
			var req struct {
				RunID             string `json:"runId"`
				Approved          bool   `json:"approved"`
				SupersedeApproved bool   `json:"supersedeApproved"`
				MaxRetries        int    `json:"maxRetries"`
				RetryBackoffMs    int    `json:"retryBackoffMs"`
				Async             bool   `json:"async"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			if strings.TrimSpace(req.RunID) == "" {
				writeWFError(w, http.StatusBadRequest, "MISSING_RUN_ID", "runId is required to resume")
				return
			}
			opts := appwf.ExecuteOptions{
				Approved:          req.Approved,
				SupersedeApproved: req.SupersedeApproved,
				MaxRetries:        req.MaxRetries,
				RetryBackoffMs:    req.RetryBackoffMs,
				EngineVersion:     st.cfg.Version,
			}
			if req.Async {
				select {
				case st.asyncSem <- struct{}{}:
				default:
					writeWFError(w, http.StatusTooManyRequests, "WORKFLOW_CAPACITY_FULL", "Maximum concurrent async workflow runs reached; retry shortly")
					return
				}
				st.runsMu.Lock()
				if existing, ok := st.runs[req.RunID]; ok && existing != nil {
					existing.mu.RLock()
					inFlight := !existing.Done
					existing.mu.RUnlock()
					if inFlight {
						st.runsMu.Unlock()
						<-st.asyncSem
						writeWFError(w, http.StatusConflict, "RUN_ALREADY_ACTIVE", fmt.Sprintf("Run %q is already executing asynchronously", req.RunID))
						return
					}
				}
				st.pruneCompletedRunsLocked(128)
				ctrl := appwf.NewRunController()
				opts.Controller = ctrl
				parentCtx := st.baseCtx
				if parentCtx == nil {
					parentCtx = context.Background()
				}
				runCtx, cancelRun := context.WithCancel(parentCtx)
				trk := &workflowRunTrack{RunID: req.RunID, ProjectID: projID, Controller: ctrl, cancelCtx: cancelRun}
				st.runs[req.RunID] = trk
				st.runsMu.Unlock()
				st.asyncWG.Add(1)
				go func() {
					defer st.asyncWG.Done()
					defer func() { <-st.asyncSem }()
					defer cancelRun()
					ws, err := appwf.OpenExistingWorkspace(wsDir)
					if err != nil {
						trk.mu.Lock()
						trk.Err = err.Error()
						trk.Done = true
						trk.mu.Unlock()
						return
					}
					defer ws.Close()
					res, err := appwf.ResumeRun(runCtx, ws, req.RunID, opts)
					trk.mu.Lock()
					trk.Result = res
					if err != nil {
						trk.Err = err.Error()
					}
					trk.Done = true
					trk.mu.Unlock()
				}()
				writeWFJSON(w, http.StatusAccepted, map[string]any{"runId": req.RunID, "projectId": projID, "status": "resuming"})
				return
			}
			ws, err := appwf.OpenExistingWorkspace(wsDir)
			if err != nil {
				if os.IsNotExist(err) {
					writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", projID))
					return
				}
				writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
				return
			}
			defer ws.Close()
			res, err := appwf.ResumeRun(r.Context(), ws, req.RunID, opts)
			if err != nil {
				code := http.StatusUnprocessableEntity
				if strings.Contains(err.Error(), "APPROVAL_REQUIRED") {
					code = http.StatusPreconditionRequired
				}
				writeWFJSON(w, code, map[string]any{"error": err.Error(), "result": res})
				return
			}
			writeWFJSON(w, http.StatusOK, res)

		case "artifacts":
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeArtifact) {
				return
			}
			if len(parts) > 2 {
				relPath := strings.Join(parts[2:], "/")
				if appwf.IsProtectedWorkflowDBPath(relPath) {
					writeWFError(w, http.StatusForbidden, "FORBIDDEN", "Direct download of internal workflow database is not permitted")
					return
				}
				fullPath, err := appwf.ResolveSandboxedSubpath(wsDir, relPath)
				if err != nil {
					writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
					return
				}
				raw, err := appwf.ReadRegularFileSafe(wsDir, fullPath)
				if err != nil {
					writeWFError(w, http.StatusNotFound, "ARTIFACT_NOT_FOUND", err.Error())
					return
				}
				ct := "application/octet-stream"
				switch strings.ToLower(filepath.Ext(fullPath)) {
				case ".svg":
					ct = "image/svg+xml"
				case ".json":
					ct = "application/json; charset=utf-8"
				case ".yaml", ".yml":
					ct = "application/yaml; charset=utf-8"
				case ".html":
					ct = "text/html; charset=utf-8"
				case ".zip", ".sva", ".dtpack":
					ct = "application/zip"
				}
				w.Header().Set("Content-Type", ct)
				w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeHeaderFilename(filepath.Base(fullPath))))
				w.Header().Set("X-Artifact-SHA256", enginewf.ContentSHA256(raw))
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Content-Security-Policy", "sandbox")
				_, _ = w.Write(raw)
				return
			}
			manifestFile := filepath.Join(wsDir, "outputs", "output-manifest.json")
			raw, err := appwf.ReadRegularFileSafe(filepath.Join(wsDir, "outputs"), manifestFile)
			if err != nil {
				writeWFError(w, http.StatusNotFound, "MANIFEST_NOT_FOUND", err.Error())
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(raw)

		case "artifact":
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeArtifact) {
				return
			}
			relPath := strings.TrimSpace(r.URL.Query().Get("path"))
			if appwf.IsProtectedWorkflowDBPath(relPath) {
				writeWFError(w, http.StatusForbidden, "FORBIDDEN", "Direct download of internal workflow database is not permitted")
				return
			}
			fullPath, err := appwf.ResolveSandboxedSubpath(wsDir, relPath)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
				return
			}
			raw, err := appwf.ReadRegularFileSafe(wsDir, fullPath)
			if err != nil {
				writeWFError(w, http.StatusNotFound, "ARTIFACT_NOT_FOUND", err.Error())
				return
			}
			ct := "application/octet-stream"
			switch strings.ToLower(filepath.Ext(fullPath)) {
			case ".svg":
				ct = "image/svg+xml"
			case ".json":
				ct = "application/json"
			case ".html":
				ct = "text/html"
			case ".zip", ".sva", ".dtpack":
				ct = "application/zip"
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeHeaderFilename(filepath.Base(fullPath))))
			w.Header().Set("X-Artifact-SHA256", enginewf.ContentSHA256(raw))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "sandbox")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Accel-Buffering", "no")
			_, _ = w.Write(raw)

		case "dt-export":
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeExecute) {
				return
			}
			var req struct {
				SVGArtifactPath string `json:"svgArtifactPath"`
				SceneKey        string `json:"sceneKey"`
				SceneTitle      string `json:"sceneTitle"`
				SVGFilename     string `json:"svgFilename"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			if appwf.IsProtectedWorkflowDBPath(req.SVGArtifactPath) {
				writeWFError(w, http.StatusForbidden, "PROTECTED_PATH", "Direct access to internal workflow database files is prohibited")
				return
			}
			fullSVG, err := appwf.ResolveSandboxedSubpath(wsDir, req.SVGArtifactPath)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
				return
			}
			if relAfter, rErr := filepath.Rel(wsDir, fullSVG); rErr == nil && appwf.IsProtectedWorkflowDBPath(relAfter) {
				writeWFError(w, http.StatusForbidden, "PROTECTED_PATH", "Direct access to internal workflow database files is prohibited")
				return
			}
			svgBytes, err := appwf.ReadRegularFileSafe(wsDir, fullSVG)
			if err != nil {
				writeWFError(w, http.StatusNotFound, "SVG_NOT_FOUND", err.Error())
				return
			}
			pack, err := appwf.BuildDTPack(req.SceneKey, req.SceneTitle, req.SVGFilename, svgBytes)
			if err != nil {
				writeWFError(w, http.StatusUnprocessableEntity, "DTPACK_FAILED", err.Error())
				return
			}
			safeSceneKey := sanitizeHeaderFilename(strings.TrimSpace(req.SceneKey))
			if safeSceneKey == "" {
				safeSceneKey = "scene"
			}
			w.Header().Set("Content-Type", "application/vnd.dt-pack+zip")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.dtpack"`, safeSceneKey))
			_, _ = w.Write(pack)

		default:
			writeWFError(w, http.StatusNotFound, "UNKNOWN_ACTION", fmt.Sprintf("Unknown workflow project action %q", action))
		}
	})

	// 11. Async Run Status & Pause / Resume / Cancel Controls
	mux.HandleFunc("/api/workflow/v1/runs/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/workflow/v1/runs/"), "/")
		parts := strings.Split(rest, "/")
		if len(parts) == 0 || parts[0] == "" {
			writeWFError(w, http.StatusBadRequest, "MISSING_RUN_ID", "Run ID required")
			return
		}
		runID := parts[0]
		sub := ""
		if len(parts) > 1 {
			sub = parts[1]
		}
		if sub == "" {
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeDiscover) {
				return
			}
		} else {
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeExecute) {
				return
			}
		}
		st.runsMu.RLock()
		trk, ok := st.runs[runID]
		st.runsMu.RUnlock()
		if !ok {
			// DEF-S24-001: Durable SQLite fallback for GET /runs/{runId} after process restart
			if sub == "" {
				if entries, rErr := os.ReadDir(st.workspaceRoot); rErr == nil {
					for _, ent := range entries {
						if !ent.IsDir() || appwf.ValidateProjectSlug(ent.Name()) != nil {
							continue
						}
						wsDir := filepath.Join(st.workspaceRoot, ent.Name())
						if !fileExists(filepath.Join(wsDir, "workflow.db")) {
							continue
						}
						ws, wErr := appwf.OpenExistingWorkspace(wsDir)
						if wErr != nil {
							continue
						}
						runRec, gErr := ws.Store.GetRun(runID)
						var cps []appwf.TaskCheckpointRecord
						if gErr == nil && runRec != nil {
							cps, _ = ws.Store.ListRunCheckpoints(runID)
						}
						_ = ws.Close()
						if runRec != nil {
							writeWFJSON(w, http.StatusOK, map[string]any{
								"runId":       runRec.RunID,
								"projectId":   runRec.ProjectID,
								"done":        runRec.Status == enginewf.StatusCompleted || runRec.Status == enginewf.StatusFailed || runRec.Status == enginewf.StatusCancelled,
								"durable":     true,
								"run":         runRec,
								"checkpoints": cps,
							})
							return
						}
					}
				}
			}
			writeWFError(w, http.StatusNotFound, "RUN_NOT_FOUND", fmt.Sprintf("Run %q not found", runID))
			return
		}
		switch sub {
		case "":
			trk.mu.RLock()
			defer trk.mu.RUnlock()
			writeWFJSON(w, http.StatusOK, map[string]any{
				"runId":     trk.RunID,
				"projectId": trk.ProjectID,
				"done":      trk.Done,
				"error":     trk.Err,
				"result":    trk.Result,
			})
		case "pause":
			trk.Controller.Pause()
			writeWFJSON(w, http.StatusOK, map[string]any{"runId": runID, "action": "paused"})
		case "resume":
			trk.Controller.Resume()
			writeWFJSON(w, http.StatusOK, map[string]any{"runId": runID, "action": "resumed"})
		case "cancel":
			trk.Controller.Cancel()
			if trk.cancelCtx != nil {
				trk.cancelCtx()
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"runId": runID, "action": "cancelled"})
		default:
			writeWFError(w, http.StatusNotFound, "UNKNOWN_RUN_ACTION", sub)
		}
	})

	// 12. Stage 24 Shared Versioned Component & Theme Libraries (/api/workflow/v1/libraries)
	libRoot := filepath.Join(st.workspaceRoot, "_libraries")
	mux.HandleFunc("/api/workflow/v1/libraries", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !st.authorize(w, r, enginewf.ScopeDiscover) {
			return
		}
		libStore, err := appwf.NewSharedLibraryStore(libRoot)
		if err != nil {
			writeWFError(w, http.StatusInternalServerError, "LIBRARY_STORE_ERROR", err.Error())
			return
		}
		libs, err := libStore.ListLibraries()
		if err != nil {
			writeWFError(w, http.StatusInternalServerError, "LIBRARY_LIST_ERROR", err.Error())
			return
		}
		resp := map[string]any{
			"count":     len(libs),
			"libraries": libs,
		}
		if isDirectLoopbackRequest(r) {
			resp["libraryRoot"] = libStore.RootDir
		}
		writeWFJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("/api/workflow/v1/libraries/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/workflow/v1/libraries/"), "/")
		parts := strings.Split(rest, "/")
		openLibStore := func() (*appwf.SharedLibraryStore, bool) {
			libStore, err := appwf.NewSharedLibraryStore(libRoot)
			if err != nil {
				writeWFError(w, http.StatusInternalServerError, "LIBRARY_STORE_ERROR", err.Error())
				return nil, false
			}
			return libStore, true
		}

		// POST /api/workflow/v1/libraries/components (publish) or /components/restore
		if len(parts) >= 1 && parts[0] == "components" {
			if len(parts) == 2 && parts[1] == "restore" {
				if r.Method != http.MethodPost {
					http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
					return
				}
				if !st.authorize(w, r, enginewf.ScopeRestore) {
					return
				}
				libStore, ok := openLibStore()
				if !ok {
					return
				}
				var req struct {
					Library   string `json:"library"`
					Component string `json:"component"`
					Version   string `json:"version"`
				}
				if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256*1024)).Decode(&req); err != nil {
					writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
					return
				}
				restored, err := libStore.RestoreComponentVersion(req.Library, req.Component, req.Version)
				if err != nil {
					writeWFError(w, http.StatusBadRequest, "RESTORE_FAILED", err.Error())
					return
				}
				writeWFJSON(w, http.StatusOK, map[string]any{"restored": true, "library": req.Library, "component": req.Component, "activeVersion": restored.Version, "record": restored})
				return
			}
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeModify) {
				return
			}
			libStore, ok := openLibStore()
			if !ok {
				return
			}
			var req struct {
				Library    string              `json:"library"`
				ProjectID  string              `json:"projectId"`
				Component  string              `json:"component"`
				Version    string              `json:"version"`
				Force      bool                `json:"force"`
				Definition *scene.CompositeDef `json:"definition,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			var def scene.CompositeDef
			if req.Definition != nil {
				def = *req.Definition
			} else {
				wsDir, err := appwf.ResolveSandboxedWorkspace(st.workspaceRoot, req.ProjectID)
				if err != nil {
					writeWFError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", err.Error())
					return
				}
				ws, err := appwf.OpenExistingWorkspace(wsDir)
				if err != nil {
					if os.IsNotExist(err) {
						writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", req.ProjectID))
						return
					}
					writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
					return
				}
				defer ws.Close()
				foundDef, ok := ws.LoadComponent(req.Component, "")
				if !ok {
					writeWFError(w, http.StatusNotFound, "COMPONENT_NOT_FOUND", fmt.Sprintf("Component %q not found in project %q", req.Component, req.ProjectID))
					return
				}
				def = foundDef
			}
			if req.Version != "" {
				def.Version = req.Version
			}
			pubRes, err := libStore.PublishComponent(req.Library, req.ProjectID, def, req.Force)
			if err != nil {
				status := http.StatusBadRequest
				if strings.Contains(err.Error(), "INCOMPATIBLE_UPGRADE") {
					status = http.StatusConflict
				}
				writeWFError(w, status, "PUBLISH_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusCreated, pubRes)
			return
		}

		// POST /api/workflow/v1/libraries/themes
		if len(parts) == 1 && parts[0] == "themes" {
			if r.Method != http.MethodPost {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !st.authorize(w, r, enginewf.ScopeModify) {
				return
			}
			libStore, ok := openLibStore()
			if !ok {
				return
			}
			var req struct {
				Library   string                `json:"library"`
				ProjectID string                `json:"projectId"`
				Theme     *enginewf.ThemeConfig `json:"theme,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1*1024*1024)).Decode(&req); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			var th enginewf.ThemeConfig
			if req.Theme != nil {
				th = *req.Theme
			} else if req.ProjectID != "" {
				wsDir, err := appwf.ResolveSandboxedWorkspace(st.workspaceRoot, req.ProjectID)
				if err != nil {
					writeWFError(w, http.StatusBadRequest, "INVALID_PROJECT_ID", err.Error())
					return
				}
				ws, err := appwf.OpenExistingWorkspace(wsDir)
				if err != nil {
					if os.IsNotExist(err) {
						writeWFError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %q does not exist", req.ProjectID))
						return
					}
					writeWFError(w, http.StatusInternalServerError, "WORKSPACE_ERROR", err.Error())
					return
				}
				defer ws.Close()
				loaded, err := ws.LoadAndValidate()
				if err != nil {
					writeWFError(w, http.StatusUnprocessableEntity, "LOAD_FAILED", err.Error())
					return
				}
				th = loaded.Master.Theme
			}
			pubVer, err := libStore.PublishTheme(req.Library, req.ProjectID, th)
			if err != nil {
				writeWFError(w, http.StatusBadRequest, "PUBLISH_THEME_FAILED", err.Error())
				return
			}
			writeWFJSON(w, http.StatusCreated, pubVer)
			return
		}

		// GET /api/workflow/v1/libraries/{libName}
		if r.Method == http.MethodGet && len(parts) == 1 && parts[0] != "" {
			if !st.authorize(w, r, enginewf.ScopeDiscover) {
				return
			}
			libStore, ok := openLibStore()
			if !ok {
				return
			}
			meta, err := libStore.GetLibrary(parts[0])
			if err != nil {
				writeWFError(w, http.StatusNotFound, "LIBRARY_NOT_FOUND", err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, meta)
			return
		}
		writeWFError(w, http.StatusNotFound, "UNKNOWN_LIBRARY_ROUTE", rest)
	})
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// NewHandlerForTest constructs an http.Handler with all Stage 22–25 workflow routes registered.
func NewHandlerForTest(cfg ServerConfig) http.Handler {
	mux := http.NewServeMux()
	registerWorkflowRoutes(mux, cfg)
	return mux
}

// NewHandlerWithRateLimitForTest constructs an http.Handler with an explicit sliding-window rate limit for security tests.
func NewHandlerWithRateLimitForTest(cfg ServerConfig, maxReq int, window time.Duration) http.Handler {
	mux := http.NewServeMux()
	registerWorkflowRoutesWithState(mux, cfg, newWorkflowAPIStateWithRateLimit(cfg, maxReq, window))
	return mux
}
