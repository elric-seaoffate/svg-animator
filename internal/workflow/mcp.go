package workflow

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// MCPServer implements a genuine JSON-RPC 2.0 Model Context Protocol stdio/HTTP adapter
// exposing 22 sandboxed Stage 22–33 visual-generation and compiled applet tools directly over the Go engine.
type MCPServer struct {
	WorkspaceRoot   string
	EngineVersion   string
	RedactHostPaths bool
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      any           `json:"id,omitempty"`
	Result  any           `json:"result,omitempty"`
	Error   *jsonRPCError `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// MCPToolCatalog returns the exact 22 sandboxed MCP tools exposed by SVG Animator Studio.
func MCPToolCatalog() []mcpToolDef {
	return []mcpToolDef{
		{
			Name:        "workflow_discover_capabilities",
			Description: "Discover SVG Animator Studio engine version, macro schema version, runtime export capabilities, and skill count.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "workflow_list_skills",
			Description: "List authoritative Studio visual-generation skills (optionally filtered by category or workspace dynamic component skills).",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"category":  map[string]any{"type": "string"},
				"projectId": map[string]any{"type": "string"},
			}},
		},
		{
			Name:        "workflow_get_schemas",
			Description: "Retrieve machine-readable JSON Schemas for sva-macro master and child scripts.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"kind": map[string]any{"type": "string", "enum": []string{"all", "master", "child"}},
			}},
		},
		{
			Name:        "workflow_list_projects",
			Description: "List workflow project workspaces inside the authorised sandbox root.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "workflow_init_project",
			Description: "Initialize or update a sandboxed workflow project workspace with master.yaml, child scripts, and optional clean SVG assets.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId":    map[string]any{"type": "string"},
				"masterScript": map[string]any{"type": "string"},
				"childScripts": map[string]any{"type": "object"},
				"assets":       map[string]any{"type": "object"},
			}},
		},
		{
			Name:        "workflow_validate_project",
			Description: "Validate a sandboxed workflow project workspace and return structured validation diagnostics plus topological execution plan.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId": map[string]any{"type": "string"},
			}},
		},
		{
			Name:        "workflow_plan_project",
			Description: "Return the deterministic dry-run execution plan and dependency graph for a sandboxed workflow project.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId": map[string]any{"type": "string"},
			}},
		},
		{
			Name:        "workflow_execute_project",
			Description: "Execute a validated workflow project (full, subproject:, stage:, task:, or component: scope) and persist versioned outputs.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId":         map[string]any{"type": "string"},
				"scope":             map[string]any{"type": "string"},
				"approved":          map[string]any{"type": "boolean"},
				"supersedeApproved": map[string]any{"type": "boolean"},
				"paramOverrides":    map[string]any{"type": "object"},
			}},
		},
		{
			Name:        "workflow_get_history",
			Description: "Inspect versioned task execution history, active versions, stale markers, and artifact SHA-256 hashes.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId": map[string]any{"type": "string"},
				"taskKey":   map[string]any{"type": "string"},
			}},
		},
		{
			Name:        "workflow_rerun_target",
			Description: "Selectively revise and rerun a single task, stage, subproject, or component family without regenerating unrelated outputs.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId", "scope"}, "properties": map[string]any{
				"projectId":         map[string]any{"type": "string"},
				"scope":             map[string]any{"type": "string"},
				"approved":          map[string]any{"type": "boolean"},
				"supersedeApproved": map[string]any{"type": "boolean"},
				"paramOverrides":    map[string]any{"type": "object"},
			}},
		},
		{
			Name:        "workflow_compare_versions",
			Description: "Compare two preserved historical versions of a task (script hash, parameter changes, output hash/size).",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId", "taskKey", "versionA", "versionB"}, "properties": map[string]any{
				"projectId": map[string]any{"type": "string"},
				"taskKey":   map[string]any{"type": "string"},
				"versionA":  map[string]any{"type": "integer"},
				"versionB":  map[string]any{"type": "integer"},
			}},
		},
		{
			Name:        "workflow_restore_version",
			Description: "Restore a preserved historical version of a task as active without deleting newer versions and mark downstream dependents stale.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId", "taskKey", "version"}, "properties": map[string]any{
				"projectId": map[string]any{"type": "string"},
				"taskKey":   map[string]any{"type": "string"},
				"version":   map[string]any{"type": "integer"},
			}},
		},
		// Stage 24 — Durable Recovery, Impact Planning, Atomic Multi-Script Updates, Shared Libraries & Artifact Inspection
		{
			Name:        "workflow_plan_impact",
			Description: "Compute a deterministic dry-run impact report (tasks to create/update/rerun/unchanged, affected components, downstream dependencies, superseded approved artifacts, and historical duration estimate) without mutating any state.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId":      map[string]any{"type": "string"},
				"scope":          map[string]any{"type": "string"},
				"paramOverrides": map[string]any{"type": "object"},
			}},
		},
		{
			Name:        "workflow_recover_runs",
			Description: "Reconcile interrupted runs and in-flight task checkpoints against on-disk artifact SHA-256 hashes after a crash or restart.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId": map[string]any{"type": "string"},
			}},
		},
		{
			Name:        "workflow_resume_run",
			Description: "Resume an interrupted, paused, or failed workflow run from durable checkpoints without unnecessarily regenerating already-verified tasks.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId", "runId"}, "properties": map[string]any{
				"projectId":         map[string]any{"type": "string"},
				"runId":             map[string]any{"type": "string"},
				"approved":          map[string]any{"type": "boolean"},
				"supersedeApproved": map[string]any{"type": "boolean"},
				"maxRetries":        map[string]any{"type": "integer"},
			}},
		},
		{
			Name:        "workflow_batch_update_scripts",
			Description: "Atomically validate and apply multi-file updates to master.yaml, child scripts, and/or SVG assets (rolls back completely with zero live mutations if validation fails).",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": map[string]any{
				"projectId":    map[string]any{"type": "string"},
				"masterScript": map[string]any{"type": "string"},
				"childScripts": map[string]any{"type": "object"},
				"assets":       map[string]any{"type": "object"},
			}},
		},
		{
			Name:        "workflow_list_libraries",
			Description: "List shared versioned component and theme libraries under <WorkflowsRoot>/_libraries with active versions and provenance hashes.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"library": map[string]any{"type": "string"},
			}},
		},
		{
			Name:        "workflow_publish_library_component",
			Description: "Publish a workspace component definition to a cross-project versioned shared library with upgrade compatibility checking.",
			InputSchema: map[string]any{"type": "object", "required": []string{"library", "projectId", "component"}, "properties": map[string]any{
				"library":   map[string]any{"type": "string"},
				"projectId": map[string]any{"type": "string"},
				"component": map[string]any{"type": "string"},
				"version":   map[string]any{"type": "string"},
				"force":     map[string]any{"type": "boolean"},
			}},
		},
		{
			Name:        "workflow_read_artifact",
			Description: "Safely read a sandboxed generated SVG, JSON, YAML, or text artifact from a workflow project workspace for closed-loop structural inspection.",
			InputSchema: map[string]any{"type": "object", "required": []string{"projectId", "path"}, "properties": map[string]any{
				"projectId": map[string]any{"type": "string"},
				"path":      map[string]any{"type": "string"},
			}},
		},
		// Stage 33 — Compiled Go Applets Discovery & Invocation
		{
			Name:        "applet_list",
			Description: "List all registered compiled Go applets and their self-describing parameter, output, and telemetry-binding manifests.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "applet_get",
			Description: "Retrieve the full manifest schema for a specific compiled Go applet by ID.",
			InputSchema: map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{
				"id": map[string]any{"type": "string"},
			}},
		},
		{
			Name:        "applet_invoke",
			Description: "Invoke a compiled Go applet cleanly against an authoritative Go Scene (new or supplied snapshot) and return typed outputs, updated scene snapshot, and compiled SVG.",
			InputSchema: map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{
				"id":           map[string]any{"type": "string"},
				"instanceName": map[string]any{"type": "string"},
				"mode":         map[string]any{"type": "string", "enum": []string{"upsert", "create", "update"}},
				"params":       map[string]any{"type": "object"},
				"resizeCanvas": map[string]any{"type": "boolean"},
				"dtSafe":       map[string]any{"type": "boolean"},
				"schemaJson":   map[string]any{"type": "object"},
			}},
		},
	}
}

// ServeStdio reads newline-delimited JSON-RPC 2.0 MCP messages from in and writes responses to out.
func (s *MCPServer) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req jsonRPCRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(jsonRPCResponse{
				JSONRPC: "2.0",
				Error:   &jsonRPCError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}
		// Notifications have no ID and receive no response
		if req.Method == "notifications/initialized" || (req.ID == nil && strings.HasPrefix(req.Method, "notifications/")) {
			continue
		}
		resp := s.handleRequest(ctx, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// ParseMCPCallMetadata inspects a raw JSON-RPC 2.0 MCP payload to determine its
// method, optional tool name, whether it is a notification, and the minimum
// PermissionScope required to authorize it over HTTP transport.
func ParseMCPCallMetadata(raw []byte) (method string, toolName string, requiredScope enginewf.PermissionScope, isNotification bool, err error) {
	var req jsonRPCRequest
	if err = json.Unmarshal(raw, &req); err != nil {
		return "", "", enginewf.ScopeDiscover, false, err
	}
	method = strings.TrimSpace(req.Method)
	if method == "notifications/initialized" || (req.ID == nil && strings.HasPrefix(method, "notifications/")) {
		return method, "", enginewf.ScopeDiscover, true, nil
	}
	requiredScope = enginewf.ScopeDiscover
	if method == "resources/read" {
		var rParams struct {
			URI string `json:"uri"`
		}
		if uerr := json.Unmarshal(req.Params, &rParams); uerr == nil {
			u := strings.TrimSpace(rParams.URI)
			if strings.HasPrefix(u, "workflow://projects/") {
				rest := strings.TrimPrefix(u, "workflow://projects/")
				parts := strings.SplitN(rest, "/", 3)
				if len(parts) >= 2 && (parts[1] == "artifacts" || parts[1] == "manifest") {
					requiredScope = enginewf.ScopeArtifact
				}
			}
		}
		return method, "", requiredScope, false, nil
	}
	if method == "tools/call" {
		var call struct {
			Name string `json:"name"`
		}
		if uerr := json.Unmarshal(req.Params, &call); uerr == nil {
			toolName = strings.TrimSpace(call.Name)
		}
		switch toolName {
		case "workflow_discover_capabilities", "workflow_list_skills", "workflow_get_schemas",
			"workflow_list_projects", "workflow_list_libraries",
			"applet_list", "applet_get":
			requiredScope = enginewf.ScopeDiscover
		case "workflow_validate_project", "workflow_plan_project", "workflow_plan_impact":
			requiredScope = enginewf.ScopeValidate
		case "workflow_init_project", "workflow_batch_update_scripts", "workflow_publish_library_component":
			requiredScope = enginewf.ScopeModify
		case "workflow_execute_project", "workflow_rerun_target",
			"workflow_recover_runs", "workflow_resume_run", "applet_invoke":
			requiredScope = enginewf.ScopeExecute
		case "workflow_restore_version":
			requiredScope = enginewf.ScopeRestore
		case "workflow_read_artifact", "workflow_get_history", "workflow_compare_versions":
			requiredScope = enginewf.ScopeArtifact
		default:
			requiredScope = enginewf.ScopeExecute
		}
	}
	return method, toolName, requiredScope, false, nil
}

// HandleJSONRPCBytes processes a single JSON-RPC 2.0 MCP request payload using
// the exact same authoritative Go MCP server backing ServeStdio.
func (s *MCPServer) HandleJSONRPCBytes(ctx context.Context, raw []byte) ([]byte, bool, error) {
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		b, _ := json.Marshal(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: -32700, Message: "parse error: " + err.Error()},
		})
		return b, false, nil
	}
	if req.Method == "notifications/initialized" || (req.ID == nil && strings.HasPrefix(req.Method, "notifications/")) {
		return nil, true, nil
	}
	resp := s.handleRequest(ctx, req)
	out, err := json.Marshal(resp)
	return out, false, err
}

func (s *MCPServer) handleRequest(ctx context.Context, req jsonRPCRequest) jsonRPCResponse {
	resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "svg-animator-studio-workflow",
				"version": defaultStr(s.EngineVersion, "1.3.0-stage24"),
			},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "resources/list":
		resp.Result = map[string]any{"resources": s.listMCPResources()}
	case "resources/read":
		var rReq struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &rReq); err != nil || strings.TrimSpace(rReq.URI) == "" {
			resp.Error = &jsonRPCError{Code: -32602, Message: "invalid resources/read params: uri required"}
			return resp
		}
		content, mimeType, err := s.readMCPResource(ctx, rReq.URI)
		if err != nil {
			resp.Error = &jsonRPCError{Code: -32002, Message: s.redactHostPathText(err.Error())}
			return resp
		}
		resp.Result = map[string]any{
			"contents": []map[string]any{{
				"uri":      rReq.URI,
				"mimeType": mimeType,
				"text":     content,
			}},
		}
	case "tools/list":
		resp.Result = map[string]any{"tools": MCPToolCatalog()}
	case "tools/call":
		var call struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil {
			resp.Error = &jsonRPCError{Code: -32602, Message: "invalid tools/call params: " + err.Error()}
			return resp
		}
		resultObj, err := s.dispatchTool(ctx, call.Name, call.Arguments)
		if err != nil {
			resp.Result = map[string]any{
				"isError": true,
				"content": []map[string]any{{"type": "text", "text": s.redactHostPathText(err.Error())}},
			}
			return resp
		}
		raw, _ := json.MarshalIndent(resultObj, "", "  ")
		resp.Result = map[string]any{
			"isError": false,
			"content": []map[string]any{{"type": "text", "text": string(raw)}},
			"structuredContent": resultObj,
		}
	default:
		resp.Error = &jsonRPCError{Code: -32601, Message: fmt.Sprintf("method not found: %s", req.Method)}
	}
	return resp
}

func (s *MCPServer) redactHostPathText(errMsg string) string {
	if !s.RedactHostPaths || strings.TrimSpace(s.WorkspaceRoot) == "" {
		return errMsg
	}
	cleanRoot := filepath.Clean(s.WorkspaceRoot)
	if symRoot, symErr := filepath.EvalSymlinks(cleanRoot); symErr == nil && symRoot != "" && symRoot != cleanRoot {
		errMsg = strings.ReplaceAll(errMsg, symRoot+string(filepath.Separator), "workspace/")
		errMsg = strings.ReplaceAll(errMsg, symRoot, "workspace")
	}
	errMsg = strings.ReplaceAll(errMsg, cleanRoot+string(filepath.Separator), "workspace/")
	errMsg = strings.ReplaceAll(errMsg, cleanRoot, "workspace")
	return errMsg
}

func (s *MCPServer) dispatchTool(ctx context.Context, name string, args map[string]any) (any, error) {
	if args == nil {
		args = map[string]any{}
	}
	switch name {
	case "workflow_discover_capabilities":
		dctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		diag := appruntime.DiscoverDependencies(dctx)
		return map[string]any{
			"engine":                  appruntime.AppSlug,
			"engineVersion":           defaultStr(s.EngineVersion, "1.3.0-stage22"),
			"macroLanguage":           enginewf.EngineMacroLanguage,
			"currentSchemaVersion":    enginewf.SchemaVersion,
			"supportedSchemaVersions": enginewf.SupportedSchemaVersions,
			"skillCount":              len(enginewf.ListSkills("")),
			"mcpToolCount":            len(MCPToolCatalog()),
			"appletCount":             len(applets.DefaultRegistry().List()),
			"runtimeCapabilities": map[string]any{
				"svg":              true,
				"sva":              true,
				"html":             true,
				"dtpack":           true,
				"ffmpeg":           diag.FFmpeg.Found,
				"headless_browser": diag.Browser.Found,
				"mediaReady":       diag.MediaReady,
			},
		}, nil

	case "workflow_list_skills":
		cat := pStr(args, "category", "")
		projID := pStr(args, "projectId", "")
		if projID != "" {
			wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
			if err != nil {
				return nil, err
			}
			ws, err := InitWorkspace(wsDir)
			if err != nil {
				return nil, err
			}
			defer ws.Close()
			skills := ws.ListEffectiveSkills()
			if strings.TrimSpace(cat) != "" {
				filtered := make([]enginewf.SkillSpec, 0, len(skills))
				for _, sk := range skills {
					if strings.EqualFold(sk.Category, strings.TrimSpace(cat)) {
						filtered = append(filtered, sk)
					}
				}
				skills = filtered
			}
			return map[string]any{"count": len(skills), "skills": skills}, nil
		}
		skills := enginewf.ListSkills(cat)
		return map[string]any{"count": len(skills), "skills": skills}, nil

	case "workflow_get_schemas":
		kind := strings.ToLower(pStr(args, "kind", "all"))
		switch kind {
		case "master":
			return enginewf.GenerateMasterJSONSchema(), nil
		case "child":
			return enginewf.GenerateChildJSONSchema(), nil
		default:
			return map[string]any{
				"schemaVersion": enginewf.SchemaVersion,
				"master":        enginewf.GenerateMasterJSONSchema(),
				"child":         enginewf.GenerateChildJSONSchema(),
			}, nil
		}

	case "workflow_list_projects":
		if err := os.MkdirAll(s.WorkspaceRoot, 0o755); err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(s.WorkspaceRoot)
		if err != nil {
			return nil, err
		}
		projects := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() && ValidateProjectSlug(e.Name()) == nil {
				projects = append(projects, e.Name())
			}
		}
		if s.RedactHostPaths {
			return map[string]any{"projects": projects}, nil
		}
		return map[string]any{"workspaceRoot": s.WorkspaceRoot, "projects": projects}, nil

	case "workflow_init_project":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		if master := pStr(args, "masterScript", ""); master != "" {
			if err := os.WriteFile(filepath.Join(ws.RootDir, "master.yaml"), []byte(master), 0o644); err != nil {
				return nil, err
			}
		}
		if children, ok := args["childScripts"].(map[string]any); ok {
			for rel, contentAny := range children {
				content, _ := contentAny.(string)
				target, _, err := ValidateWritableWorkspacePath(ws.RootDir, rel)
				if err != nil {
					return nil, err
				}
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
					return nil, err
				}
			}
		}
		if assets, ok := args["assets"].(map[string]any); ok {
			for rel, contentAny := range assets {
				content, _ := contentAny.(string)
				target, err := ResolveSandboxedSubpath(filepath.Join(ws.RootDir, "assets"), rel)
				if err != nil {
					return nil, err
				}
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
					return nil, err
				}
			}
		}
		if s.RedactHostPaths {
			return map[string]any{"projectId": projID, "initialized": true}, nil
		}
		return map[string]any{"projectId": projID, "workspaceDir": ws.RootDir, "initialized": true}, nil

	case "workflow_validate_project", "workflow_plan_project":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		loaded, err := ws.LoadAndValidate()
		if err != nil {
			return nil, err
		}
		var order []string
		if loaded.Graph != nil {
			order = loaded.Graph.Order
		}
		return map[string]any{
			"projectId":     projID,
			"masterSha256":  loaded.MasterSHA256,
			"validation":    loaded.Validation,
			"executionPlan": order,
		}, nil

	case "workflow_execute_project", "workflow_rerun_target":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		overrides, _ := args["paramOverrides"].(map[string]any)
		opts := ExecuteOptions{
			Scope:             pStr(args, "scope", "full"),
			Approved:          pBool(args, "approved", false),
			SupersedeApproved: pBool(args, "supersedeApproved", false),
			EngineVersion:     defaultStr(s.EngineVersion, "1.3.0-stage22"),
			ParamOverrides:    overrides,
		}
		if name == "workflow_rerun_target" {
			return ReviseAndRerun(ctx, ws, opts)
		}
		return ExecuteWorkspace(ctx, ws, opts)

	case "workflow_get_history":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		loaded, err := ws.LoadAndValidate()
		if err != nil {
			return nil, err
		}
		pid := loaded.Master.Project.ID
		taskKey := pStr(args, "taskKey", "")
		if taskKey != "" {
			hist, err := ws.Store.GetTaskHistory(pid, taskKey)
			if err != nil {
				return nil, err
			}
			return map[string]any{"projectId": pid, "taskKey": taskKey, "versions": hist}, nil
		}
		active, err := ws.Store.ListAllActiveExecutions(pid)
		if err != nil {
			return nil, err
		}
		return map[string]any{"projectId": pid, "activeTasks": active}, nil

	case "workflow_compare_versions":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		loaded, err := ws.LoadAndValidate()
		if err != nil {
			return nil, err
		}
		return CompareTaskVersions(ws, loaded.Master.Project.ID, pStr(args, "taskKey", ""), int(pFloat(args, "versionA", 1)), int(pFloat(args, "versionB", 2)))

	case "workflow_restore_version":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		loaded, err := ws.LoadAndValidate()
		if err != nil {
			return nil, err
		}
		stale, err := RestoreTaskVersion(ws, loaded.Master.Project.ID, pStr(args, "taskKey", ""), int(pFloat(args, "version", 1)))
		if err != nil {
			return nil, err
		}
		return map[string]any{"restored": true, "staleMarked": stale}, nil

	case "workflow_plan_impact":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		overrides, _ := args["paramOverrides"].(map[string]any)
		return PlanImpact(ws, ImpactOptions{
			Scope:          pStr(args, "scope", "full"),
			ParamOverrides: overrides,
		})

	case "workflow_recover_runs":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		pid := projID
		if loaded, lErr := ws.LoadAndValidate(); lErr == nil && loaded != nil && loaded.Master.Project.ID != "" {
			pid = loaded.Master.Project.ID
		}
		return ws.RecoverAndReconcileRuns(pid)

	case "workflow_resume_run":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		return ResumeRun(ctx, ws, pStr(args, "runId", ""), ExecuteOptions{
			Approved:          pBool(args, "approved", false),
			SupersedeApproved: pBool(args, "supersedeApproved", false),
			MaxRetries:        int(pFloat(args, "maxRetries", 0)),
			EngineVersion:     defaultStr(s.EngineVersion, "1.3.0-stage24"),
		})

	case "workflow_batch_update_scripts":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		var req BatchScriptUpdateRequest
		if rawMaster, ok := args["masterScript"].(string); ok {
			req.MasterScript = &rawMaster
		}
		if rawChildren, ok := args["childScripts"].(map[string]any); ok {
			req.ChildScripts = make(map[string]string, len(rawChildren))
			for k, v := range rawChildren {
				if sv, ok := v.(string); ok {
					req.ChildScripts[k] = sv
				}
			}
		}
		if rawAssets, ok := args["assets"].(map[string]any); ok {
			req.Assets = make(map[string]string, len(rawAssets))
			for k, v := range rawAssets {
				if sv, ok := v.(string); ok {
					req.Assets[k] = sv
				}
			}
		}
		return ApplyAtomicScriptBatch(ws, req)

	case "workflow_list_libraries":
		libStore, err := NewSharedLibraryStore(filepath.Join(s.WorkspaceRoot, "_libraries"))
		if err != nil {
			return nil, err
		}
		if libName := pStr(args, "library", ""); libName != "" {
			return libStore.GetLibrary(libName)
		}
		libs, err := libStore.ListLibraries()
		if err != nil {
			return nil, err
		}
		if s.RedactHostPaths {
			return map[string]any{"count": len(libs), "libraries": libs}, nil
		}
		return map[string]any{"libraryRoot": libStore.RootDir, "count": len(libs), "libraries": libs}, nil

	case "workflow_publish_library_component":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		ws, err := InitWorkspace(wsDir)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		compName := pStr(args, "component", "")
		def, ok := ws.LoadComponent(compName, "")
		if !ok {
			return nil, fmt.Errorf("COMPONENT_NOT_FOUND: %q not found in project %q", compName, projID)
		}
		if ver := pStr(args, "version", ""); ver != "" {
			def.Version = ver
		}
		libStore, err := NewSharedLibraryStore(filepath.Join(s.WorkspaceRoot, "_libraries"))
		if err != nil {
			return nil, err
		}
		return libStore.PublishComponent(pStr(args, "library", ""), projID, def, pBool(args, "force", false))

	case "workflow_read_artifact":
		projID := pStr(args, "projectId", "")
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return nil, err
		}
		relPath := pStr(args, "path", "")
		if IsProtectedWorkflowDBPath(relPath) {
			return nil, fmt.Errorf("access to internal database file %q is not permitted", relPath)
		}
		fullPath, err := ResolveSandboxedSubpath(wsDir, relPath)
		if err != nil {
			return nil, err
		}
		raw, err := ReadRegularFileSafe(wsDir, fullPath)
		if err != nil {
			return nil, err
		}
		if len(raw) > 2*1024*1024 {
			return nil, fmt.Errorf("artifact %q exceeds 2 MB inspection limit (%d bytes)", relPath, len(raw))
		}
		return map[string]any{
			"projectId": projID,
			"path":      relPath,
			"sizeBytes": len(raw),
			"sha256":    enginewf.ContentSHA256(raw),
			"content":   string(raw),
		}, nil

	case "applet_list":
		list := applets.DefaultRegistry().List()
		return map[string]any{
			"schemaVersion": applets.SchemaVersion,
			"count":         len(list),
			"applets":       list,
		}, nil

	case "applet_get":
		id := pStr(args, "id", "")
		m, ok := applets.DefaultRegistry().Manifest(id)
		if !ok {
			return nil, fmt.Errorf("APPLET_NOT_FOUND: compiled applet %q is not registered", id)
		}
		return map[string]any{"applet": m}, nil

	case "applet_invoke":
		id := pStr(args, "id", "")
		sc := scene.NewScene()
		rawSnap, hasSnap := args["schemaJson"]
		hasExisting := hasSnap && rawSnap != nil
		if hasExisting {
			b, err := json.Marshal(rawSnap)
			if err != nil {
				return nil, fmt.Errorf("encoding schemaJson: %w", err)
			}
			snap, err := scene.ParseStudioSnapshot(b)
			if err != nil {
				return nil, fmt.Errorf("decoding schemaJson snapshot: %w", err)
			}
			sc.SetFromSnapshot(snap)
		}
		appletParams, _ := args["params"].(map[string]any)
		res, err := applets.DefaultRegistry().Invoke(sc, applets.InvokeRequest{
			AppletID:     id,
			Mode:         applets.InvokeMode(strings.ToLower(pStr(args, "mode", "upsert"))),
			InstanceName: pStr(args, "instanceName", ""),
			Params:       appletParams,
			ResizeCanvas: pBool(args, "resizeCanvas", !hasExisting),
			DTSafe:       pBool(args, "dtSafe", false),
			CompileSVG:   true,
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"result":   res,
			"snapshot": sc.GetSnapshot(),
		}, nil

	default:
		return nil, fmt.Errorf("unknown MCP tool %q", name)
	}
}

func (s *MCPServer) listMCPResources() []map[string]any {
	resources := []map[string]any{
		{"uri": "workflow://capabilities", "name": "Studio Workflow Capabilities", "mimeType": "application/json"},
		{"uri": "workflow://schemas", "name": "Macro Language JSON Schemas", "mimeType": "application/json"},
		{"uri": "workflow://skills", "name": "Authoritative Skill Catalogue", "mimeType": "application/json"},
		{"uri": "workflow://libraries", "name": "Shared Component & Theme Libraries", "mimeType": "application/json"},
	}
	entries, err := os.ReadDir(s.WorkspaceRoot)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() || ValidateProjectSlug(e.Name()) != nil {
				continue
			}
			pid := e.Name()
			wsDir := filepath.Join(s.WorkspaceRoot, pid)
			if _, statErr := os.Stat(filepath.Join(wsDir, "outputs", "output-manifest.json")); statErr == nil {
				resources = append(resources, map[string]any{
					"uri":      fmt.Sprintf("workflow://projects/%s/manifest", pid),
					"name":     fmt.Sprintf("Project %s Output Manifest", pid),
					"mimeType": "application/json",
				})
			}
			if len(resources) >= 100 {
				break
			}
		}
	}
	return resources
}

func (s *MCPServer) readMCPResource(ctx context.Context, uri string) (string, string, error) {
	u := strings.TrimSpace(uri)
	switch u {
	case "workflow://capabilities":
		obj, err := s.dispatchTool(ctx, "workflow_discover_capabilities", nil)
		if err != nil {
			return "", "", err
		}
		raw, _ := json.MarshalIndent(obj, "", "  ")
		return string(raw), "application/json", nil
	case "workflow://schemas":
		obj, err := s.dispatchTool(ctx, "workflow_get_schemas", map[string]any{"kind": "all"})
		if err != nil {
			return "", "", err
		}
		raw, _ := json.MarshalIndent(obj, "", "  ")
		return string(raw), "application/json", nil
	case "workflow://skills":
		obj, err := s.dispatchTool(ctx, "workflow_list_skills", nil)
		if err != nil {
			return "", "", err
		}
		raw, _ := json.MarshalIndent(obj, "", "  ")
		return string(raw), "application/json", nil
	case "workflow://libraries":
		obj, err := s.dispatchTool(ctx, "workflow_list_libraries", nil)
		if err != nil {
			return "", "", err
		}
		raw, _ := json.MarshalIndent(obj, "", "  ")
		return string(raw), "application/json", nil
	}
	if strings.HasPrefix(u, "workflow://projects/") {
		rest := strings.TrimPrefix(u, "workflow://projects/")
		parts := strings.SplitN(rest, "/", 3)
		if len(parts) < 2 {
			return "", "", fmt.Errorf("invalid project resource URI %q", uri)
		}
		projID := parts[0]
		wsDir, err := ResolveSandboxedWorkspace(s.WorkspaceRoot, projID)
		if err != nil {
			return "", "", err
		}
		if parts[1] == "manifest" {
			full := filepath.Join(wsDir, "outputs", "output-manifest.json")
			raw, err := ReadRegularFileSafe(wsDir, full)
			if err != nil {
				return "", "", err
			}
			return string(raw), "application/json", nil
		}
		if parts[1] == "artifacts" && len(parts) == 3 {
			relPath := parts[2]
			if IsProtectedWorkflowDBPath(relPath) {
				return "", "", fmt.Errorf("access to internal database file %q is not permitted", relPath)
			}
			full, err := ResolveSandboxedSubpath(wsDir, relPath)
			if err != nil {
				return "", "", err
			}
			raw, err := ReadRegularFileSafe(wsDir, full)
			if err != nil {
				return "", "", err
			}
			const maxMCPResourceBytes = 2 * 1024 * 1024
			if len(raw) > maxMCPResourceBytes {
				return "", "", fmt.Errorf("resource %q exceeds %d byte MCP inline ceiling", relPath, maxMCPResourceBytes)
			}
			mt := "text/plain"
			switch strings.ToLower(filepath.Ext(full)) {
			case ".svg":
				mt = "image/svg+xml"
			case ".json":
				mt = "application/json"
			case ".yaml", ".yml":
				mt = "application/yaml"
			}
			return string(raw), mt, nil
		}
	}
	return "", "", fmt.Errorf("resource not found: %s", uri)
}
