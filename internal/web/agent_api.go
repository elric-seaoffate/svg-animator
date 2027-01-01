package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/db"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/generator"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/rasterizer"
	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	appwf "gitea.seaoffate.net/blackgrape/svg-animator/internal/workflow"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/protocol"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/sva"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
	"gitea.seaoffate.net/blackgrape/svg-animator/skills"
)

type agentExportRequest struct {
	// Source selection (supply exactly one primary source)
	ProjectID         int64           `json:"projectId,omitempty"`
	WorkflowProjectID string          `json:"workflowProjectId,omitempty"`
	ArtifactPath      string          `json:"artifactPath,omitempty"`
	SchemaJSON        json.RawMessage `json:"schemaJson,omitempty"`
	SVGMarkup         string          `json:"svgMarkup,omitempty"`

	// Format and rendering parameters
	Format         string  `json:"format"` // svg | png | webp | apng | mp4 | sva | html | widget-package | dtpack
	Name           string  `json:"name,omitempty"`
	Width          int     `json:"width,omitempty"`
	Height         int     `json:"height,omitempty"`
	FPS            int     `json:"fps,omitempty"`
	Duration       float64 `json:"duration,omitempty"`
	WidgetIsolated bool    `json:"widgetIsolated,omitempty"`
	DTSafe         bool    `json:"dtSafe,omitempty"`
	IncludeBgRect  *bool   `json:"includeBgRect,omitempty"`

	// Output delivery mode: "stream" (default) | "temp" | "destination"
	Delivery     string `json:"delivery,omitempty"`
	TTLSeconds   int    `json:"ttlSeconds,omitempty"`
	Destination  string `json:"destination,omitempty"`
	RelativePath string `json:"relativePath,omitempty"`
}

func registerAgentRoutes(mux *http.ServeMux, cfg ServerConfig, wfState *workflowAPIState, storage *OutputStorageManager) {
	if storage == nil {
		storage = NewOutputStorageManager(cfg.OutputStorage, cfg.CacheDir)
	}

	// 1. Unified Machine-Readable Discovery Endpoint (Public, Read-Only)
	mux.HandleFunc("/api/agent/v1/discovery", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		diag := appruntime.DiscoverDependencies(r.Context())
		wfSkills := enginewf.ListSkills("")
		mcpTools := appwf.MCPToolCatalog()
		skillBundle, bundleErr := skills.BuildSkillBundle()

		skillInfo := map[string]any{
			"available": bundleErr == nil,
		}
		if bundleErr == nil {
			skillInfo = map[string]any{
				"available":                true,
				"name":                     skillBundle.Manifest.Name,
				"version":                  skillBundle.Manifest.Version,
				"compatibleEngineVersions": skillBundle.Manifest.CompatibleEngineVersions,
				"manifestUrl":              "/api/agent/v1/skill/manifest.json",
				"downloadUrl":              "/api/agent/v1/skill/bundle.zip",
				"sha256":                   skillBundle.SHA256,
				"sizeBytes":                len(skillBundle.ZipBytes),
				"fileCount":                skillBundle.FileCount,
				"installPaths":             skillBundle.Manifest.InstallPaths,
				"optionalClient":           skillBundle.Manifest.OptionalClient,
				"executesCodeOnDownload":   false,
			}
		}

		effectivePolicy := normalizeAccessPolicy(cfg.AccessPolicy)
		policyMode := effectivePolicy.Mode

		publicCaps := []string{
			"discovery", "openapi", "skill-bundle-download", "system-health-and-diagnostics",
			"workflow-schema-and-skill-catalogue", "compiled-applet-catalogue",
		}
		authCaps := []string{
			"stateless-workflow-validation",
			"workflow-workspace-crud", "workflow-execution", "selective-regeneration",
			"execution-history-and-version-restore", "dry-run-impact-planning",
			"durable-checkpoint-recovery", "shared-component-libraries",
			fmt.Sprintf("mcp-over-http-%d-tools", len(mcpTools)), "workflow-artifact-streaming-and-dtpack",
			"portable-slideshow-build", "compiled-applet-invocation",
		}
		if policyMode == "public_unauthenticated" || policyMode == "cidr_allowlist" {
			publicCaps = append(publicCaps,
				"sqlite-project-read-and-export",
				"server-side-svg-and-media-export",
				"reusable-component-read",
			)
		} else {
			authCaps = append(authCaps,
				"sqlite-project-read-and-export",
				"server-side-svg-and-media-export",
				"reusable-component-read",
			)
		}

		skillCategories := map[string]int{}
		for _, sk := range wfSkills {
			skillCategories[sk.Category]++
		}
		mcpToolNames := make([]string, 0, len(mcpTools))
		for _, t := range mcpTools {
			mcpToolNames = append(mcpToolNames, t.Name)
		}

		apSummary := map[string]any{
			"mode":                     policyMode,
			"allowedCidrsConfigured":   len(effectivePolicy.AllowedCIDRs) > 0,
			"allowLanAiConfig":         effectivePolicy.AllowLanAIConfig,
			"trustedProxiesConfigured": len(effectivePolicy.TrustedProxies) > 0,
			"trustedProxyAuthEnabled":  effectivePolicy.TrustedProxyAuth.Enabled,
			"browserSessionSupported":  true,
		}
		if isDirectLoopbackRequest(r) {
			apSummary["allowedCidrs"] = effectivePolicy.AllowedCIDRs
		}

		writeWFJSON(w, http.StatusOK, map[string]any{
			"service":       appruntime.AppSlug,
			"displayName":   appruntime.AppDisplayName,
			"engineVersion": cfg.Version,
			"gitCommit":     cfg.GitCommit,
			"buildDate":     cfg.BuildDate,
			"goVersion":     cfg.GoVersion,
			"mode":          cfg.Mode,
			"apiVersions": map[string]string{
				"agent":         "1.0.0",
				"workflow":      "1.0.0",
				"protocol":      protocol.ProtocolVersion,
				"svaFormat":     sva.CurrentFormatVersion,
				"projectSchema": "1.2.0",
				"macroSchema":   enginewf.SchemaVersion,
				"mcpProtocol":   "2024-11-05",
			},
			"endpoints": map[string]string{
				"discovery":            "/api/agent/v1/discovery",
				"openapi":              "/api/agent/v1/openapi.json",
				"skillManifest":        "/api/agent/v1/skill/manifest.json",
				"skillBundle":          "/api/agent/v1/skill/bundle.zip",
				"export":               "/api/agent/v1/export",
				"tempDownload":         "/api/agent/v1/temp/{id}",
				"storageStatus":        "/api/agent/v1/storage/status",
				"mcpHttp":              "/api/agent/v1/mcp",
				"systemHealth":         "/api/system/health",
				"systemDiagnostics":    "/api/system/diagnostics",
				"projects":             "/api/projects",
				"projectGet":           "/api/projects/get?id={id}",
				"projectSave":          "/api/projects/save",
				"projectExportSVA":     "/api/projects/export-sva?id={id}",
				"widgetPackage":        "/api/export/widget-package?id={id}",
				"components":           "/api/components",
				"workflowCapabilities": "/api/workflow/v1/capabilities",
				"workflowSkills":       "/api/workflow/v1/skills",
				"workflowSchemas":      "/api/workflow/v1/schemas",
				"workflowValidate":     "/api/workflow/v1/validate",
				"workflowProjects":     "/api/workflow/v1/projects",
				"workflowLibraries":    "/api/workflow/v1/libraries",
				"applets":              "/api/agent/v1/applets",
				"appletDetail":         "/api/agent/v1/applets/{id}",
				"appletValidate":       "/api/agent/v1/applets/{id}/validate",
				"appletPreview":        "/api/agent/v1/applets/{id}/preview",
				"appletInvoke":         "/api/agent/v1/applets/{id}/invoke",
			},
			"skill": skillInfo,
			"workflowEngine": map[string]any{
				"macroLanguage":   enginewf.EngineMacroLanguage,
				"schemaVersion":   enginewf.SchemaVersion,
				"skillCount":      len(wfSkills),
				"skillCategories": skillCategories,
				"authoringFormats": []string{"yaml", "json"},
			},
			"mcp": map[string]any{
				"protocolVersion": "2024-11-05",
				"toolCount":       len(mcpTools),
				"tools":           mcpToolNames,
				"transports": map[string]any{
					"httpJsonRpc": map[string]any{
						"enabled":      true,
						"endpoint":     "/api/agent/v1/mcp",
						"authRequired": true,
						"authScheme":   "Bearer",
					},
					"stdio": map[string]any{
						"enabled": true,
						"cliFlag": "-workflow-mcp",
					},
				},
			},
			"runtimeCapabilities": map[string]any{
				"svg":           true,
				"sva":           true,
				"html":          true,
				"widgetPackage": true,
				"dtpack":        true,
				"png":           diag.Browser.Found,
				"webp":          diag.Capabilities.AnimatedWebP.Available,
				"apng":          diag.Capabilities.APNG.Available,
				"mp4":           diag.Capabilities.MP4.Available,
				"slideshowSvg":  true,
				"slideshowMp4":  diag.FFmpeg.Found,
				"browserFound":  diag.Browser.Found,
				"ffmpegFound":   diag.FFmpeg.Found,
			},
			"renderFormats":  []string{"svg", "png", "webp", "apng", "mp4", "sva", "html", "widget-package", "dtpack"},
			"outputDelivery": storage.Status(),
			"authentication": map[string]any{
				"discoveryRequiresAuth": false,
				"workflowRequiresAuth":  true,
				"mcpHttpRequiresAuth":   true,
				"scheme":                "Bearer",
				"tokenProvisioning":     "Administrator runs 'svg-animator -workflow-token-create <label>' on server or uses loopback Studio GUI",
				"scopes":                enginewf.AllPermissionScopes(),
				"accessPolicy":          apSummary,
			},
			"capabilityMatrix": map[string][]string{
				"remotelyUsablePublic":        publicCaps,
				"remotelyUsableAuthenticated": authCaps,
				"localOrWasmOnly": {
					"interactive-canvas-drag-and-marquee",
					"interactive-bezier-handle-dragging",
					"browser-timeline-scrubber-and-draft-preview-ui",
					"desktop-native-os-credential-manager-ui",
					"loopback-workflow-token-minting-ui",
				},
			},
			"applets": map[string]any{
				"supported":       true,
				"extensionPoint":  "/api/agent/v1/applets",
				"invokeEndpoint":  "/api/agent/v1/applets/{id}/invoke",
				"schemaVersion":   applets.SchemaVersion,
				"executionModel":  "registered-compiled-go-in-process",
				"count":           len(applets.DefaultRegistry().List()),
				"installed":       applets.DefaultRegistry().List(),
				"workflowSkillId": "applet.invoke",
				"note":            "In-process compiled Go applets with typed parameter validation, scene integration, DT metric binding metadata, and workflow/REST/MCP/CLI parity.",
			},
		})
	})

	// 2. Machine-Readable OpenAPI 3.1.0 Specification (Public, Read-Only)
	mux.HandleFunc("/api/agent/v1/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeWFJSON(w, http.StatusOK, buildAgentOpenAPISpec(cfg.Version))
	})

	// 3. Embedded Portable Skill Manifest & Deterministic Bundle ZIP
	mux.HandleFunc("/api/agent/v1/skill/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		b, err := skills.BuildSkillBundle()
		if err != nil {
			writeWFError(w, http.StatusInternalServerError, "SKILL_BUNDLE_ERROR", err.Error())
			return
		}
		writeWFJSON(w, http.StatusOK, map[string]any{
			"manifest":      b.Manifest,
			"engineVersion": cfg.Version,
			"downloadUrl":   "/api/agent/v1/skill/bundle.zip",
			"sha256":        b.SHA256,
			"sizeBytes":     len(b.ZipBytes),
			"fileCount":     b.FileCount,
			"files":         b.Files,
		})
	})

	mux.HandleFunc("/api/agent/v1/skill/bundle.zip", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		b, err := skills.BuildSkillBundle()
		if err != nil {
			writeWFError(w, http.StatusInternalServerError, "SKILL_BUNDLE_ERROR", err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="svg-animator-skill-%s.zip"`, b.Manifest.Version))
		w.Header().Set("Content-Length", strconv.Itoa(len(b.ZipBytes)))
		w.Header().Set("X-Content-SHA256", b.SHA256)
		w.Header().Set("X-Skill-Name", b.Manifest.Name)
		w.Header().Set("X-Skill-Version", b.Manifest.Version)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b.ZipBytes)
	})

	// 4. Read-Only Output Storage Status
	mux.HandleFunc("/api/agent/v1/storage/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeWFJSON(w, http.StatusOK, storage.Status())
	})

	// 5. Temporary Artifact Download Endpoint (TTL-Enforced)
	mux.HandleFunc("/api/agent/v1/temp/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agent/v1/temp/"), "/")
		if id == "" || strings.Contains(id, "/") || strings.Contains(id, "..") {
			writeWFError(w, http.StatusBadRequest, "INVALID_ARTIFACT_ID", "Valid temporary artifact ID is required")
			return
		}
		rec, raw, err := storage.GetTemp(id)
		if err != nil {
			if errors.Is(err, ErrTempStorageDisabled) {
				writeWFError(w, http.StatusNotFound, "TEMP_STORAGE_DISABLED", err.Error())
				return
			}
			writeWFError(w, http.StatusGone, "TEMP_ARTIFACT_EXPIRED", err.Error())
			return
		}
		w.Header().Set("Content-Type", rec.ContentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeHeaderFilename(rec.Filename)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if isActiveMarkupContentType(rec.ContentType) {
			w.Header().Set("Content-Security-Policy", "sandbox")
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		w.Header().Set("X-Artifact-Name", rec.Filename)
		w.Header().Set("X-Artifact-Format", rec.Format)
		w.Header().Set("X-Artifact-SHA256", rec.SHA256)
		w.Header().Set("X-Artifact-Size", strconv.FormatInt(rec.SizeBytes, 10))
		w.Header().Set("X-Artifact-Expires-At", rec.ExpiresAt.Format(time.RFC3339))
		w.Header().Set("X-Delivery-Mode", "temp")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})

	// 6. Unified Server-Side Remote Export & Output Delivery Endpoint
	mux.HandleFunc("/api/agent/v1/export", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !checkSameOrigin(r) {
			writeWFError(w, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Cross-origin request blocked")
			return
		}
		if wfState != nil && wfState.rateLimiter != nil && !wfState.rateLimiter.enforceHTTP(w, r) {
			return
		}

		// D-HIGH-03: Decode request, enforce Bearer authorization, and validate destination/temp
		// configuration BEFORE acquiring an export concurrency slot so unauthenticated or slow-body
		// clients cannot starve legitimate exports.
		var req agentExportRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 50*1024*1024)).Decode(&req); err != nil {
			writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
			return
		}

		format := strings.ToLower(strings.TrimSpace(req.Format))
		if format == "" {
			format = "svg"
		}
		delivery := strings.ToLower(strings.TrimSpace(req.Delivery))
		if delivery == "" {
			delivery = "stream"
		}
		if delivery != "stream" && delivery != "temp" && delivery != "destination" {
			writeWFError(w, http.StatusBadRequest, "INVALID_DELIVERY_MODE", fmt.Sprintf("Unsupported delivery mode %q (allowed: stream, temp, destination)", delivery))
			return
		}

		// Workflow workspace artifact exports AND persistent named-destination writes require Bearer authorization (workflow:artifact)
		if strings.TrimSpace(req.WorkflowProjectID) != "" || delivery == "destination" {
			if wfState == nil || !wfState.authorize(w, r, enginewf.ScopeArtifact) {
				return
			}
		}

		// Validate named destination or temp storage availability BEFORE acquiring a render slot
		if delivery == "temp" && storage.tempDir == "" {
			writeWFError(w, http.StatusBadRequest, "TEMP_STORAGE_DISABLED", ErrTempStorageDisabled.Error())
			return
		}
		if delivery == "destination" {
			key := strings.TrimSpace(req.Destination)
			baseDir, ok := storage.namedDest[key]
			if !ok {
				writeWFError(w, http.StatusBadRequest, "INVALID_DESTINATION", fmt.Sprintf("Output destination %q is not configured", key))
				return
			}
			if _, serr := appwf.ResolveSandboxedSubpath(baseDir, req.RelativePath); serr != nil {
				writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", serr.Error())
				return
			}
			if !destinationExtMatchesFormat(req.RelativePath, format) {
				writeWFError(w, http.StatusBadRequest, "INVALID_DESTINATION_EXTENSION", fmt.Sprintf("Destination path %q extension does not match export format %q", req.RelativePath, format))
				return
			}
		}

		releaseSlot, slotErr := storage.AcquireExportSlot()
		if slotErr != nil {
			writeWFError(w, http.StatusTooManyRequests, "EXPORT_CAPACITY_FULL", slotErr.Error())
			return
		}
		defer releaseSlot()

		artBytes, artName, contentType, statusCode, errCode, errMsg := executeAgentExport(r.Context(), req, format, wfState, storage)
		if errMsg != "" {
			writeWFError(w, statusCode, errCode, errMsg)
			return
		}

		sum := sha256.Sum256(artBytes)
		shaHex := hex.EncodeToString(sum[:])

		switch delivery {
		case "stream":
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeHeaderFilename(artName)))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if isActiveMarkupContentType(contentType) {
				w.Header().Set("Content-Security-Policy", "sandbox")
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(artBytes)))
			w.Header().Set("X-Artifact-Name", artName)
			w.Header().Set("X-Artifact-Format", format)
			w.Header().Set("X-Artifact-SHA256", shaHex)
			w.Header().Set("X-Artifact-Size", strconv.Itoa(len(artBytes)))
			w.Header().Set("X-Delivery-Mode", "stream")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(artBytes)

		case "temp":
			rec, err := storage.StoreTemp(artName, format, contentType, artBytes, req.TTLSeconds)
			if err != nil {
				if errors.Is(err, ErrTempStorageFull) {
					writeWFError(w, http.StatusInsufficientStorage, "TEMP_STORAGE_FULL", err.Error())
					return
				}
				fmt.Fprintf(os.Stderr, "[agent-export] temp storage failure: %v\n", err)
				writeWFError(w, http.StatusInternalServerError, "TEMP_STORE_FAILED", "Failed to store temporary export artifact")
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{
				"status":       "completed",
				"delivery":     "temp",
				"artifactId":   rec.ID,
				"artifactName": rec.Filename,
				"format":       rec.Format,
				"contentType":  rec.ContentType,
				"sizeBytes":    rec.SizeBytes,
				"sha256":       rec.SHA256,
				"downloadUrl":  "/api/agent/v1/temp/" + rec.ID,
				"expiresAt":    rec.ExpiresAt.Format(time.RFC3339),
			})

		case "destination":
			cleanRel, destSHA, destSize, err := storage.WriteNamedDestination(req.Destination, req.RelativePath, artBytes)
			if err != nil {
				if errors.Is(err, ErrInvalidDestination) {
					writeWFError(w, http.StatusBadRequest, "INVALID_DESTINATION", err.Error())
					return
				}
				if errors.Is(err, ErrUnsafeDestination) {
					writeWFError(w, http.StatusBadRequest, "UNSAFE_PATH", err.Error())
					return
				}
				fmt.Fprintf(os.Stderr, "[agent-export] destination write failure (%s): %v\n", req.Destination, err)
				writeWFError(w, http.StatusInternalServerError, "DESTINATION_WRITE_FAILED", "Failed to write export artifact to configured destination")
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{
				"status":       "completed",
				"delivery":     "destination",
				"destination":  req.Destination,
				"relativePath": cleanRel,
				"artifactName": filepath.Base(cleanRel),
				"format":       format,
				"contentType":  contentType,
				"sizeBytes":    destSize,
				"sha256":       destSHA,
			})
		}
	})

	// 7. Authenticated JSON-RPC 2.0 MCP over HTTP Transport (reuses internal/workflow/mcp.go)
	mux.HandleFunc("/api/agent/v1/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8*1024*1024))
		if err != nil {
			if wfState != nil && wfState.rateLimiter != nil && !wfState.rateLimiter.enforceHTTP(w, r) {
				return
			}
			writeWFError(w, http.StatusBadRequest, "READ_BODY_FAILED", err.Error())
			return
		}
		_, _, requiredScope, isNotif, parseErr := appwf.ParseMCPCallMetadata(rawBody)
		if parseErr != nil {
			if wfState != nil && wfState.rateLimiter != nil && !wfState.rateLimiter.enforceHTTP(w, r) {
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","error":{"code":-32700,"message":"parse error: invalid JSON-RPC payload"}}`))
			return
		}
		if wfState == nil || !wfState.authorize(w, r, requiredScope) {
			return
		}
		if isNotif {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		mcpSrv := &appwf.MCPServer{
			WorkspaceRoot:   wfState.workspaceRoot,
			EngineVersion:   cfg.Version,
			RedactHostPaths: true,
		}
		respBytes, _, err := mcpSrv.HandleJSONRPCBytes(r.Context(), rawBody)
		if err != nil {
			writeWFError(w, http.StatusInternalServerError, "MCP_INTERNAL_ERROR", err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(respBytes)
	})

	// 8. Compiled Go Applets Catalogue (Public, Read-Only)
	mux.HandleFunc("/api/agent/v1/applets", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		list := applets.DefaultRegistry().List()
		writeWFJSON(w, http.StatusOK, map[string]any{
			"schemaVersion": applets.SchemaVersion,
			"count":         len(list),
			"applets":       list,
		})
	})

	// 9. Compiled Go Applet Manifest, Stateless Validation & Invocation
	mux.HandleFunc("/api/agent/v1/applets/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/agent/v1/applets/"), "/")
		if rel == "" {
			if r.Method == http.MethodGet {
				list := applets.DefaultRegistry().List()
				writeWFJSON(w, http.StatusOK, map[string]any{
					"schemaVersion": applets.SchemaVersion,
					"count":         len(list),
					"applets":       list,
				})
				return
			}
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		parts := strings.Split(rel, "/")
		appletID := strings.TrimSpace(parts[0])
		if appletID == "" || len(parts) > 2 {
			writeWFError(w, http.StatusNotFound, "APPLET_NOT_FOUND", "Invalid applet endpoint path")
			return
		}

		// GET /api/agent/v1/applets/{id}
		if len(parts) == 1 {
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			m, ok := applets.DefaultRegistry().Manifest(appletID)
			if !ok {
				writeWFError(w, http.StatusNotFound, applets.ErrCodeNotFound, fmt.Sprintf("Compiled applet %q not found", appletID))
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{"applet": m})
			return
		}

		action := parts[1]
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !checkSameOrigin(r) {
			writeWFError(w, http.StatusForbidden, "CROSS_ORIGIN_BLOCKED", "Cross-origin request blocked")
			return
		}
		if wfState != nil && wfState.rateLimiter != nil && !wfState.rateLimiter.enforceHTTP(w, r) {
			return
		}

		switch action {
		case "validate":
			var payload struct {
				Params map[string]any `json:"params"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1*1024*1024)).Decode(&payload); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			norm, err := applets.DefaultRegistry().Validate(appletID, payload.Params)
			if err != nil {
				var ae *applets.AppletError
				if errors.As(err, &ae) {
					status := http.StatusBadRequest
					if ae.Code == applets.ErrCodeNotFound {
						status = http.StatusNotFound
					}
					writeWFError(w, status, ae.Code, ae.Message)
					return
				}
				writeWFError(w, http.StatusBadRequest, applets.ErrCodeInvalidParam, err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, map[string]any{
				"valid":            true,
				"appletId":         appletID,
				"normalizedParams": norm,
			})

		case "preview":
			var payload struct {
				InstanceName  string                        `json:"instanceName,omitempty"`
				Mode          applets.InvokeMode            `json:"mode,omitempty"`
				Params        map[string]any                `json:"params,omitempty"`
				ResizeCanvas  bool                          `json:"resizeCanvas,omitempty"`
				DTSafe        bool                          `json:"dtSafe,omitempty"`
				SchemaJSON    json.RawMessage               `json:"schemaJson,omitempty"`
				MetricBinding *applets.RuntimeMetricBinding `json:"metricBinding,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024*1024)).Decode(&payload); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			var baseSc *scene.Scene
			if len(bytes.TrimSpace(payload.SchemaJSON)) > 0 && string(bytes.TrimSpace(payload.SchemaJSON)) != "null" {
				snap, err := parseStudioSnapshot(payload.SchemaJSON)
				if err != nil {
					writeWFError(w, http.StatusBadRequest, "INVALID_SNAPSHOT", err.Error())
					return
				}
				baseSc = scene.NewScene()
				baseSc.SetFromSnapshot(snap)
			}
			prev, err := applets.DefaultRegistry().Preview(baseSc, applets.InvokeRequest{
				AppletID:      appletID,
				Mode:          payload.Mode,
				InstanceName:  payload.InstanceName,
				Params:        payload.Params,
				ResizeCanvas:  payload.ResizeCanvas,
				DTSafe:        payload.DTSafe,
				MetricBinding: payload.MetricBinding,
			})
			if err != nil {
				var ae *applets.AppletError
				if errors.As(err, &ae) {
					status := http.StatusBadRequest
					if ae.Code == applets.ErrCodeNotFound || ae.Code == applets.ErrCodeTargetNotFound {
						status = http.StatusNotFound
					}
					writeWFError(w, status, ae.Code, ae.Message)
					return
				}
				writeWFError(w, http.StatusBadRequest, applets.ErrCodeInvalidParam, err.Error())
				return
			}
			writeWFJSON(w, http.StatusOK, prev)

		case "invoke":
			var payload struct {
				InstanceName  string                        `json:"instanceName,omitempty"`
				Mode          applets.InvokeMode            `json:"mode,omitempty"`
				Params        map[string]any                `json:"params,omitempty"`
				ResizeCanvas  *bool                         `json:"resizeCanvas,omitempty"`
				DTSafe        bool                          `json:"dtSafe,omitempty"`
				IncludeSVG    *bool                         `json:"includeSvg,omitempty"`
				SchemaJSON    json.RawMessage               `json:"schemaJson,omitempty"`
				MetricBinding *applets.RuntimeMetricBinding `json:"metricBinding,omitempty"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024*1024)).Decode(&payload); err != nil {
				writeWFError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
				return
			}
			sc := scene.NewScene()
			hasExistingScene := len(bytes.TrimSpace(payload.SchemaJSON)) > 0 && string(bytes.TrimSpace(payload.SchemaJSON)) != "null"
			if hasExistingScene {
				snap, err := parseStudioSnapshot(payload.SchemaJSON)
				if err != nil {
					writeWFError(w, http.StatusBadRequest, "INVALID_SNAPSHOT", err.Error())
					return
				}
				sc.SetFromSnapshot(snap)
			}
			resize := !hasExistingScene
			if payload.ResizeCanvas != nil {
				resize = *payload.ResizeCanvas
			}
			compileSVG := true
			if payload.IncludeSVG != nil {
				compileSVG = *payload.IncludeSVG
			}
			res, err := applets.DefaultRegistry().Invoke(sc, applets.InvokeRequest{
				AppletID:      appletID,
				Mode:          payload.Mode,
				InstanceName:  payload.InstanceName,
				Params:        payload.Params,
				ResizeCanvas:  resize,
				DTSafe:        payload.DTSafe,
				CompileSVG:    compileSVG || payload.DTSafe,
				MetricBinding: payload.MetricBinding,
			})
			if err != nil {
				var ae *applets.AppletError
				if errors.As(err, &ae) {
					status := http.StatusBadRequest
					switch ae.Code {
					case applets.ErrCodeNotFound, applets.ErrCodeTargetNotFound:
						status = http.StatusNotFound
					case applets.ErrCodeConflict:
						status = http.StatusConflict
					case applets.ErrCodeExecutionFailed:
						status = http.StatusUnprocessableEntity
					}
					writeWFError(w, status, ae.Code, ae.Message)
					return
				}
				writeWFError(w, http.StatusBadRequest, applets.ErrCodeExecutionFailed, err.Error())
				return
			}
			dtManifest, _, _ := appwf.BuildDTTelemetryManifest(sc, res.InstanceName, res.InstanceName)
			writeWFJSON(w, http.StatusOK, map[string]any{
				"result":      res,
				"snapshot":    sc.GetSnapshot(),
				"dtTelemetry": dtManifest,
			})

		default:
			writeWFError(w, http.StatusNotFound, "UNKNOWN_APPLET_ACTION", fmt.Sprintf("Unsupported applet action %q", action))
		}
	})
}

func isActiveMarkupContentType(ct string) bool {
	low := strings.ToLower(strings.TrimSpace(ct))
	return strings.HasPrefix(low, "image/svg+xml") || strings.HasPrefix(low, "text/html") || strings.HasPrefix(low, "application/xhtml")
}

func executeAgentExport(
	ctx context.Context,
	req agentExportRequest,
	format string,
	wfState *workflowAPIState,
	storage *OutputStorageManager,
) (data []byte, filename string, contentType string, errStatus int, errCode string, errMsg string) {
	// Source A: Direct artifact from an authorised workflow workspace
	if strings.TrimSpace(req.WorkflowProjectID) != "" {
		wsDir, err := appwf.ResolveSandboxedWorkspace(wfState.workspaceRoot, req.WorkflowProjectID)
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "INVALID_PROJECT_ID", err.Error()
		}
		if appwf.IsProtectedWorkflowDBPath(req.ArtifactPath) {
			return nil, "", "", http.StatusForbidden, "FORBIDDEN", "Direct download of internal workflow database is not permitted"
		}
		fullPath, err := appwf.ResolveSandboxedSubpath(wsDir, req.ArtifactPath)
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "UNSAFE_PATH", err.Error()
		}
		raw, err := appwf.ReadRegularFileSafe(wsDir, fullPath)
		if err != nil {
			return nil, "", "", http.StatusNotFound, "ARTIFACT_NOT_FOUND", err.Error()
		}
		base := filepath.Base(fullPath)
		ext := strings.ToLower(filepath.Ext(base))
		// INT-004: Always route SVG workflow artifacts through compileSVGIfNeeded() so sanitizeSVGMarkup,
		// dtSafe validation, and widget isolation cannot be bypassed by raw pass-through.
		if ext == ".svg" {
			req.SVGMarkup = string(raw)
			if req.Name == "" {
				req.Name = strings.TrimSuffix(base, ext)
			}
			if format == "raw" {
				format = "svg"
			}
		} else if format == "raw" || strings.TrimPrefix(ext, ".") == format {
			return raw, base, mimeTypeForExt(ext), 0, "", ""
		} else {
			return nil, "", "", http.StatusBadRequest, "FORMAT_CONVERSION_UNSUPPORTED", fmt.Sprintf("Cannot convert workflow artifact %q directly to format %q", base, format)
		}
	}

	// Source B/C/D: SQLite projectId, inline schemaJson, or inline svgMarkup
	var sc *scene.Scene
	var schemaBytes []byte
	projName := strings.TrimSpace(req.Name)
	projDesc := ""
	width := req.Width
	height := req.Height
	svgMarkup := strings.TrimSpace(req.SVGMarkup)
	bgColor := "#0d1117"
	bgTransparent := false

	if req.ProjectID > 0 {
		proj, err := db.GetProject(req.ProjectID)
		if err != nil {
			return nil, "", "", http.StatusNotFound, "PROJECT_NOT_FOUND", fmt.Sprintf("Project %d not found: %v", req.ProjectID, err)
		}
		if projName == "" {
			projName = proj.Name
		}
		projDesc = proj.Description
		schemaBytes = []byte(proj.SchemaJSON)
		if width <= 0 && proj.CanvasWidth > 0 {
			width = proj.CanvasWidth
		}
		if height <= 0 && proj.CanvasHeight > 0 {
			height = proj.CanvasHeight
		}
	} else if len(req.SchemaJSON) > 0 {
		schemaBytes = req.SchemaJSON
	}

	if len(schemaBytes) > 0 {
		loadedSc, loadedBg, loadedTransp, err := loadSceneFromStudioSchema(schemaBytes, width, height)
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "INVALID_SCHEMA_JSON", "Failed to parse scene schemaJson: " + err.Error()
		}
		sc = loadedSc
		bgColor = loadedBg
		bgTransparent = loadedTransp
		cv := sc.Canvas()
		if width <= 0 && cv.Width > 0 {
			width = int(cv.Width)
		}
		if height <= 0 && cv.Height > 0 {
			height = int(cv.Height)
		}
	}

	if projName == "" {
		if req.ProjectID > 0 {
			projName = fmt.Sprintf("project-%d", req.ProjectID)
		} else {
			projName = "export"
		}
	}
	safeBase := sanitizeHeaderFilename(strings.ReplaceAll(projName, " ", "_"))
	if width <= 0 {
		width = 800
	}
	if height <= 0 {
		height = 600
	}

	// Ensure SVG markup is compiled authoritatively from Scene when needed
	compileSVGIfNeeded := func() (string, error) {
		if svgMarkup != "" {
			cleaned := sanitizeSVGMarkup(svgMarkup)
			if req.DTSafe {
				if err := scene.ValidateDTSafeSceneSVG([]byte(cleaned)); err != nil {
					return "", fmt.Errorf("supplied svgMarkup failed DT-safe validation: %w", err)
				}
			}
			return cleaned, nil
		}
		if sc == nil {
			return "", fmt.Errorf("supply projectId, schemaJson, svgMarkup, or workflowProjectId+artifactPath")
		}
		includeBg := !bgTransparent
		if req.IncludeBgRect != nil {
			includeBg = *req.IncludeBgRect
		}
		compiled, err := sc.CompileSVG(scene.SVGCompileOptions{
			WidgetIsolated: req.WidgetIsolated,
			DTSafeMode:     req.DTSafe,
			IncludeBgRect:  includeBg,
		})
		if err != nil {
			return "", err
		}
		if req.WidgetIsolated {
			return sanitizeWidgetSVGMarkup(compiled), nil
		}
		return sanitizeSVGMarkup(compiled), nil
	}

	switch format {
	case "svg":
		svgStr, err := compileSVGIfNeeded()
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "SVG_COMPILE_FAILED", err.Error()
		}
		return []byte(svgStr), safeBase + ".svg", "image/svg+xml; charset=utf-8", 0, "", ""

	case "html":
		svgStr, err := compileSVGIfNeeded()
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "SVG_COMPILE_FAILED", err.Error()
		}
		htmlStr := generator.BuildStandaloneHTMLWithBackground(projName, width, height, svgStr, bgTransparent, bgColor)
		return []byte(htmlStr), safeBase + ".html", "text/html; charset=utf-8", 0, "", ""

	case "sva":
		if len(schemaBytes) == 0 {
			return nil, "", "", http.StatusBadRequest, "MISSING_SCHEMA", "SVA export requires projectId or schemaJson"
		}
		projObj, err := sva.BuildProjectFromStudioState(projName, projDesc, schemaBytes)
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "SVA_BUILD_FAILED", err.Error()
		}
		svaBytes, err := sva.Encode(projObj)
		if err != nil {
			return nil, "", "", http.StatusInternalServerError, "SVA_ENCODE_FAILED", err.Error()
		}
		return svaBytes, safeBase + ".sva", "application/vnd.svg-animator.project+zip", 0, "", ""

	case "widget-package":
		svgStr, err := compileSVGIfNeeded()
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "SVG_COMPILE_FAILED", err.Error()
		}
		var widgetJs string
		if jsBytes, rerr := staticFS.ReadFile("static/js/svg-widget.js"); rerr == nil {
			widgetJs = string(jsBytes)
		}
		zipBytes, err := scene.BuildWidgetPackageZip(sc, projName, svgStr, widgetJs)
		if err != nil {
			return nil, "", "", http.StatusInternalServerError, "WIDGET_PACKAGE_FAILED", err.Error()
		}
		return zipBytes, safeBase + "-widget.zip", "application/zip", 0, "", ""

	case "dtpack":
		req.DTSafe = true
		svgStr, err := compileSVGIfNeeded()
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "SVG_COMPILE_FAILED", err.Error()
		}
		sceneKey := normalizeDTPackSceneKey(safeBase)
		pack, err := appwf.BuildDTPack(sceneKey, projName, sceneKey+".svg", []byte(svgStr))
		if err != nil {
			return nil, "", "", http.StatusUnprocessableEntity, "DTPACK_FAILED", err.Error()
		}
		return pack, safeBase + ".dtpack", "application/vnd.dt-pack+zip", 0, "", ""

	case "png", "webp", "apng", "mp4":
		svgStr, err := compileSVGIfNeeded()
		if err != nil {
			return nil, "", "", http.StatusBadRequest, "SVG_COMPILE_FAILED", err.Error()
		}
		diag := appruntime.DiscoverDependencies(ctx)
		if ok, reason := diag.CanExport(format); !ok {
			return nil, "", "", http.StatusUnprocessableEntity, "MISSING_DEPENDENCY", reason
		}
		if width < 16 || width > 4096 || height < 16 || height > 4096 {
			return nil, "", "", http.StatusBadRequest, "INVALID_DIMENSIONS", "Raster export dimensions must be between 16 and 4096 pixels"
		}
		scratch, err := storage.NewScratchDir("agent-render-*")
		if err != nil {
			return nil, "", "", http.StatusInternalServerError, "SCRATCH_DIR_FAILED", err.Error()
		}
		defer os.RemoveAll(scratch)

		htmlStr := generator.BuildStandaloneHTMLWithBackground(projName, width, height, svgStr, bgTransparent, bgColor)
		htmlPath := filepath.Join(scratch, "scene.html")
		if err := os.WriteFile(htmlPath, []byte(htmlStr), 0o600); err != nil {
			return nil, "", "", http.StatusInternalServerError, "SCRATCH_WRITE_FAILED", err.Error()
		}

		fps := req.FPS
		dur := req.Duration
		rasterFmt := format
		ext := "." + format
		mime := "application/octet-stream"
		switch format {
		case "png":
			rasterFmt = "png"
			fps = 1
			dur = 1.0
			ext = ".png"
			mime = "image/png"
		case "apng":
			ext = ".png"
			mime = "image/png"
		case "webp":
			ext = ".webp"
			mime = "image/webp"
		case "mp4":
			ext = ".mp4"
			mime = "video/mp4"
		}
		if fps <= 0 {
			fps = 24
		}
		if fps > 60 {
			fps = 60
		}
		if dur <= 0 {
			dur = 2.0
		}
		if dur > 120 {
			dur = 120
		}

		outPath := filepath.Join(scratch, "output"+ext)
		rCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		if err := rasterizer.ExportContext(rCtx, htmlPath, outPath, rasterFmt, dur, fps, "once", "", "", nil, width, height); err != nil {
			fmt.Fprintf(os.Stderr, "[AgentExport] rasterizer error: %v\n", err)
			return nil, "", "", http.StatusInternalServerError, "RASTERIZER_ERROR", "Rasterizer export failed"
		}
		outInfo, statErr := os.Stat(outPath)
		if statErr != nil {
			return nil, "", "", http.StatusInternalServerError, "READ_OUTPUT_FAILED", statErr.Error()
		}
		const maxAgentExportReadBytes = 256 * 1024 * 1024
		if outInfo.Size() > maxAgentExportReadBytes {
			return nil, "", "", http.StatusInsufficientStorage, "OUTPUT_TOO_LARGE", fmt.Sprintf("Rendered output (%d bytes) exceeds maximum single-export buffer limit (%d bytes)", outInfo.Size(), maxAgentExportReadBytes)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			return nil, "", "", http.StatusInternalServerError, "READ_OUTPUT_FAILED", err.Error()
		}
		return raw, safeBase + ext, mime, 0, "", ""

	default:
		return nil, "", "", http.StatusBadRequest, "UNSUPPORTED_FORMAT", fmt.Sprintf("Unsupported export format %q", format)
	}
}

func parseStudioSnapshot(schemaBytes []byte) (scene.Snapshot, error) {
	return scene.ParseStudioSnapshot(schemaBytes)
}

func sanitizeHeaderFilename(name string) string {
	clean := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			return r
		}
		return '_'
	}, strings.TrimSpace(name))
	if clean == "" || clean == "." || clean == ".." {
		return "artifact"
	}
	return clean
}

func mimeTypeForExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".svg":
		return "image/svg+xml; charset=utf-8"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".mp4":
		return "video/mp4"
	case ".json":
		return "application/json; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".sva":
		return "application/vnd.svg-animator.project+zip"
	case ".dtpack":
		return "application/vnd.dt-pack+zip"
	case ".zip":
		return "application/zip"
	case ".log", ".txt", ".yaml", ".yml":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

func buildAgentOpenAPISpec(engineVersion string) map[string]any {
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "SVG Animator Studio Remote AI & Workflow API",
			"version":     engineVersion,
			"description": "Authoritative Go engine discovery, portable Agent Skill distribution, project CRUD, macro workflow execution, MCP over HTTP, and streaming/temp/named-destination export API.",
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"description":  "Scoped workflow API token minted via 'svg-animator -workflow-token-create <label>' or loopback Studio GUI.",
				},
			},
		},
		"paths": map[string]any{
			"/api/agent/v1/discovery": map[string]any{
				"get": map[string]any{"summary": "Discover live engine version, capabilities, skill bundle URL/SHA-256, output storage, and MCP metadata"},
			},
			"/api/agent/v1/openapi.json": map[string]any{
				"get": map[string]any{"summary": "Retrieve machine-readable OpenAPI 3.1.0 specification"},
			},
			"/api/agent/v1/skill/manifest.json": map[string]any{
				"get": map[string]any{"summary": "Retrieve embedded portable svg-animator skill manifest and SHA-256"},
			},
			"/api/agent/v1/skill/bundle.zip": map[string]any{
				"get": map[string]any{"summary": "Download deterministic portable svg-animator Agent Skill ZIP"},
			},
			"/api/agent/v1/storage/status": map[string]any{
				"get": map[string]any{"summary": "Read output storage limits, active temp usage, TTL, and configured named destination keys"},
			},
			"/api/agent/v1/export": map[string]any{
				"post": map[string]any{
					"summary": "Render and export svg, png, webp, apng, mp4, sva, html, widget-package, or dtpack via stream, temp, or named destination",
				},
			},
			"/api/agent/v1/temp/{id}": map[string]any{
				"get": map[string]any{"summary": "Download unexpired temporary artifact with X-Artifact-SHA256 verification header"},
			},
			"/api/agent/v1/mcp": map[string]any{
				"post": map[string]any{
					"summary":  fmt.Sprintf("Execute JSON-RPC 2.0 MCP tools over HTTP (shares the %d-tool Go workflow and applet MCP server)", len(appwf.MCPToolCatalog())),
					"security": []map[string][]string{{"bearerAuth": {}}},
				},
			},
			"/api/agent/v1/applets": map[string]any{
				"get": map[string]any{"summary": "List registered compiled Go applets and their self-describing parameter/output/metric schemas"},
			},
			"/api/agent/v1/applets/{id}": map[string]any{
				"get": map[string]any{"summary": "Retrieve manifest metadata and bounds for a specific compiled Go applet"},
			},
			"/api/agent/v1/applets/{id}/validate": map[string]any{
				"post": map[string]any{
					"summary":  "Statelessly validate and normalize compiled Go applet input parameters",
					"security": []map[string][]string{{"bearerAuth": {}}},
				},
			},
			"/api/agent/v1/applets/{id}/preview": map[string]any{
				"post": map[string]any{
					"summary":  "Generate a non-mutating isolated Go SVG preview for a compiled Go applet configuration",
					"security": []map[string][]string{{"bearerAuth": {}}},
				},
			},
			"/api/agent/v1/applets/{id}/invoke": map[string]any{
				"post": map[string]any{
					"summary":  "Invoke a compiled Go applet to create or update editable scene components, compiled SVG, and DT telemetry metadata",
					"security": []map[string][]string{{"bearerAuth": {}}},
				},
			},
			"/api/system/health":      map[string]any{"get": map[string]any{"summary": "Service health check"}},
			"/api/system/diagnostics": map[string]any{"get": map[string]any{"summary": "FFmpeg and browser availability diagnostics"}},
			"/api/auth/session":       map[string]any{"get": map[string]any{"summary": "Inspect browser Studio session state, login requirement, and active CSRF token metadata"}},
			"/api/auth/login":         map[string]any{"post": map[string]any{"summary": "Sign in as a provisioned Studio browser user (sets HttpOnly SameSite=Lax cookie; returns per-session CSRF token)"}},
			"/api/auth/logout":        map[string]any{"post": map[string]any{"summary": "Sign out of an active browser Studio session (requires X-CSRF-Token)"}},
			"/api/projects":           map[string]any{"get": map[string]any{"summary": "List SQLite Studio projects"}},
			"/api/projects/get":       map[string]any{"get": map[string]any{"summary": "Get SQLite Studio project by id query param"}},
			"/api/projects/save":      map[string]any{"post": map[string]any{"summary": "Create or update SQLite Studio project"}},
			"/api/projects/export-sva": map[string]any{"get": map[string]any{"summary": "Download native .sva archive by project id"}},
			"/api/export/widget-package": map[string]any{"get": map[string]any{"summary": "Download Stage 16C widget ZIP with server-compiled SVG"}},
			"/api/components":         map[string]any{"get": map[string]any{"summary": "List reusable Studio components"}},
			"/api/workflow/v1/capabilities": map[string]any{"get": map[string]any{"summary": "Discover workflow engine capabilities and skill count"}},
			"/api/workflow/v1/skills":       map[string]any{"get": map[string]any{"summary": "List all authoritative visual-generation skills and parameter schemas"}},
			"/api/workflow/v1/schemas":      map[string]any{"get": map[string]any{"summary": "Retrieve sva-macro master and child JSON Schemas"}},
			"/api/workflow/v1/validate": map[string]any{
				"post": map[string]any{
					"summary":  "Stateless dry-run validation of master and child scripts (Bearer workflow:validate for remote callers)",
					"security": []map[string][]string{{"bearerAuth": {}}},
				},
			},
			"/api/workflow/v1/projects": map[string]any{
				"get":  map[string]any{"summary": "List sandboxed workflow workspaces", "security": []map[string][]string{{"bearerAuth": {}}}},
				"post": map[string]any{"summary": "Initialize or update workflow workspace", "security": []map[string][]string{{"bearerAuth": {}}}},
			},
		},
	}
}

func destinationExtMatchesFormat(relPath, format string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(relPath)))
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "svg":
		return ext == ".svg"
	case "html":
		return ext == ".html" || ext == ".htm"
	case "png":
		return ext == ".png"
	case "jpeg", "jpg":
		return ext == ".jpg" || ext == ".jpeg"
	case "webp":
		return ext == ".webp"
	case "apng":
		return ext == ".apng" || ext == ".png"
	case "mp4":
		return ext == ".mp4"
	case "sva":
		return ext == ".sva"
	case "widget-package", "widget":
		return ext == ".zip"
	case "dtpack":
		return ext == ".dtpack" || ext == ".zip"
	default:
		return false
	}
}

// normalizeDTPackSceneKey maps an arbitrary sanitized filename stem into a valid
// Digital Twin sceneKey matching ^[a-z0-9][a-z0-9._-]{0,63}$ (Stage 36A C-13).
func normalizeDTPackSceneKey(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.TrimLeft(b.String(), "._-")
	if out == "" {
		out = "scene"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}
