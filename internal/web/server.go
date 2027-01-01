package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/db"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/generator"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/rasterizer"
	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/sva"
)

//go:embed static/*
var staticFS embed.FS

func init() {
	_ = mime.AddExtensionType(".wasm", "application/wasm")
}

// ServerConfig holds runtime configuration for the HTTP studio server.
type ServerConfig struct {
	BindAddr      string
	DataDir       string
	CacheDir      string
	ConfigPath    string
	Mode          string // "server" or "desktop"
	Version       string
	GitCommit     string
	BuildDate     string
	GoVersion     string
	LockFile      string
	OpenBrowser   bool
	AppWindow     bool
	OutputStorage OutputStorageConfig
	AccessPolicy  AccessPolicyConfig
}

type renderJobStatus struct {
	mu           sync.RWMutex
	CurrentFrame int                `json:"currentFrame"`
	TotalFrames  int                `json:"totalFrames"`
	Percent      int                `json:"percent"`
	Phase        string             `json:"phase"`
	Done         bool               `json:"done"`
	Canceled     bool               `json:"canceled"`
	Error        string             `json:"error,omitempty"`
	cancelFunc   context.CancelFunc
}

type renderedBundle struct {
	mu       sync.RWMutex
	dirPath  string
	webpPath string
	apngPath string
	mp4Path  string
}

const maxActiveBundles = 8

var (
	activeJobs        sync.Map // map[string]*renderJobStatus
	activeBundles     sync.Map // map[string]*renderedBundle
	bundleCount       int64
	bundleMu          sync.Mutex
	renderWorkspaceMu sync.RWMutex
	renderWorkspace   string        = "./render_workspace"
	renderSemaphore   chan struct{} = make(chan struct{}, 2) // Max 2 concurrent headless render jobs
	reValidJobID      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

	allowedAudioExts = map[string]bool{
		".mp3":  true,
		".wav":  true,
		".ogg":  true,
		".m4a":  true,
		".aac":  true,
		".flac": true,
	}
)

func generateSecureID(prefix string) string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s-%s", prefix, hex.EncodeToString(b))
}

func checkSameOrigin(r *http.Request) bool {
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" && sfs != "same-origin" && sfs != "none" {
		return false
	}

	pctx, hasPctx := proxyContextFromRequest(r)

	matchesRequestOrigin := func(u *url.URL) bool {
		if u == nil {
			return false
		}
		scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
		host := strings.ToLower(strings.TrimSpace(u.Host))
		if (scheme != "http" && scheme != "https") || host == "" {
			return false
		}
		if hasPctx {
			if pctx.ForwardingConflict {
				return false
			}
			// Reject HTTP->HTTPS origin downgrade when client terminated TLS at server or trusted proxy.
			if strings.EqualFold(pctx.EffectiveScheme, "https") && scheme != "https" {
				return false
			}
			if pctx.FromTrustedProxy {
				if len(pctx.AllowedExternalOrigins) > 0 {
					return pctx.AllowedExternalOrigins[scheme+"://"+host]
				}
				if pctx.EffectiveHost != "" {
					return strings.EqualFold(host, pctx.EffectiveHost)
				}
			}
		} else if r.TLS != nil && scheme != "https" {
			return false
		}
		return strings.EqualFold(host, strings.TrimSpace(r.Host))
	}

	origin := r.Header.Get("Origin")
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return matchesRequestOrigin(u)
	}

	referer := r.Header.Get("Referer")
	if referer != "" {
		u, err := url.Parse(referer)
		if err != nil {
			return false
		}
		return matchesRequestOrigin(u)
	}

	return true
}

func validateAudioExtension(name string) (string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return ".mp3", nil
	}
	if !allowedAudioExts[ext] {
		return "", fmt.Errorf("unsupported audio file extension %q (allowed: mp3, wav, ogg, m4a, aac, flac)", ext)
	}
	return ext, nil
}

type audioInspectRequest struct {
	AudioB64  string `json:"audioB64"`
	AudioName string `json:"audioName"`
	FixHeader bool   `json:"fixHeader"`
}

type renderStatePayload struct {
	JobID     string  `json:"jobId"`
	Format    string  `json:"format"`
	Duration  float64 `json:"duration"`
	FPS       int     `json:"fps"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	SVGMarkup string  `json:"svgMarkup"`
	AudioB64  string  `json:"audioB64,omitempty"`
	AudioName string  `json:"audioName,omitempty"`
	AudioFit  string  `json:"audioFit,omitempty"`
	State     struct {
		Image struct {
			Width  int    `json:"width"`
			Height int    `json:"height"`
			Mime   string `json:"mime"`
			B64    string `json:"b64"`
		} `json:"image"`
		Duration float64 `json:"duration"`
		Loop     string  `json:"loop"`
		Camera   struct {
			Motion        string  `json:"motion"`
			CamDuration   float64 `json:"camDuration"`
			CamLoop       string  `json:"camLoop"`
			BgColor       string  `json:"bgColor"`
			BgTransparent bool    `json:"bgTransparent"`
			StartX        float64 `json:"startX"`
			StartY        float64 `json:"startY"`
			StartZoom     float64 `json:"startZoom"`
			EndX          float64 `json:"endX"`
			EndY          float64 `json:"endY"`
			EndZoom       float64 `json:"endZoom"`
			Sway          float64 `json:"sway"`
			Breathe       float64 `json:"breathe"`
			TiltX         float64 `json:"tiltX"`
			TiltY         float64 `json:"tiltY"`
		} `json:"camera"`
		Optical struct {
			Type      string  `json:"type"`
			StartBlur float64 `json:"startBlur"`
			EndBlur   float64 `json:"endBlur"`
			FocusDur  float64 `json:"focusDur"`
			TsShape   string  `json:"tsShape"`
			TsPosX    float64 `json:"tsPosX"`
			TsPos     float64 `json:"tsPos"`
			TsWidth   float64 `json:"tsWidth"`
			TsBlur    float64 `json:"tsBlur"`
			MbInt     float64 `json:"mbInt"`
			MbAng     float64 `json:"mbAng"`
		} `json:"optical"`
		Overlays struct {
			Frame         bool    `json:"frame"`
			FrameStyle    string  `json:"frameStyle"`
			FrameDepth    float64 `json:"frameDepth"`
			FrameLighting bool    `json:"frameLighting"`
			FrameLightDir string  `json:"frameLightDir"`
			FrameLightInt float64 `json:"frameLightInt"`
			FrameShadow   float64 `json:"frameShadow"`
			FrameFillet   bool    `json:"frameFillet"`
		} `json:"overlays"`
	} `json:"state"`
}

// StartServer preserves backward compatibility with simple bindAddr calls.
func StartServer(bindAddr string) error {
	return StartServerWithConfig(ServerConfig{
		BindAddr: bindAddr,
		DataDir:  ".",
	})
}

func getRenderWorkspace() string {
	renderWorkspaceMu.RLock()
	ws := renderWorkspace
	renderWorkspaceMu.RUnlock()
	return ws
}

func setRenderWorkspace(ws string) {
	renderWorkspaceMu.Lock()
	renderWorkspace = ws
	renderWorkspaceMu.Unlock()
}

func loadSceneFromStudioSchema(schemaBytes []byte, fallbackW, fallbackH int) (*scene.Scene, string, bool, error) {
	snap, err := parseStudioSnapshot(schemaBytes)
	if err != nil {
		return nil, "", false, err
	}
	sc := scene.NewScene()
	sc.SetFromSnapshot(snap)
	bgColor := "#0d1117"
	bgTransparent := sc.Canvas().Transparent || sc.Canvas().BgTransparent

	var extra struct {
		Canvas struct {
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		} `json:"canvas"`
		Background struct {
			Mode  string `json:"mode"`
			Color string `json:"color"`
		} `json:"background"`
	}
	cv := sc.Canvas()
	changed := false
	if json.Unmarshal(schemaBytes, &extra) == nil {
		if cv.Width <= 0 && extra.Canvas.Width > 0 {
			cv.Width = extra.Canvas.Width
			changed = true
		}
		if cv.Height <= 0 && extra.Canvas.Height > 0 {
			cv.Height = extra.Canvas.Height
			changed = true
		}
		if extra.Background.Color != "" {
			bgColor = extra.Background.Color
			if cv.BgColor == "" {
				cv.BgColor = extra.Background.Color
				changed = true
			}
		}
		if strings.EqualFold(extra.Background.Mode, "transparent") {
			bgTransparent = true
			cv.BgTransparent = true
			cv.Transparent = true
			changed = true
		}
	}
	// If schema lacked explicit canvas dimensions, apply SQLite project fallback dimensions
	if (extra.Canvas.Width <= 0 && snap.Canvas.Width <= 0) && fallbackW > 0 {
		cv.Width = float64(fallbackW)
		changed = true
	}
	if (extra.Canvas.Height <= 0 && snap.Canvas.Height <= 0) && fallbackH > 0 {
		cv.Height = float64(fallbackH)
		changed = true
	}
	if changed {
		sc.SetCanvas(cv)
	}
	return sc, bgColor, bgTransparent, nil
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func isLoopbackBindAddr(bindAddr string) bool {
	host, _, err := net.SplitHostPort(bindAddr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func isAddrInUseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "only one usage of each socket address")
}

// ListenWithBusyPortHandling binds cfg.BindAddr cleanly.
// In desktop mode, if a pinned local port is already used by another process, it falls back
// gracefully to an available ephemeral loopback port (127.0.0.1:0) without terminating unrelated processes.
// In server mode, it returns a clear, actionable error instructing how to resolve the port conflict.
func ListenWithBusyPortHandling(mode, bindAddr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", bindAddr)
	if err == nil {
		return ln, nil
	}
	if isAddrInUseError(err) {
		if mode == "desktop" && bindAddr != "127.0.0.1:0" {
			fmt.Fprintf(os.Stderr, ">> Notice: local address %s is already in use by another process; selecting an available loopback port instead.\n", bindAddr)
			fallbackLn, fbErr := net.Listen("tcp", "127.0.0.1:0")
			if fbErr == nil {
				return fallbackLn, nil
			}
			return nil, fmt.Errorf("listening on fallback loopback port after %s was busy: %w", bindAddr, fbErr)
		}
		return nil, fmt.Errorf("cannot listen on %s: port is already in use by another process — stop the conflicting service or choose a different port in config.json (\"port\") or with -port <number>: %w", bindAddr, err)
	}
	return nil, fmt.Errorf("listening on %s: %w", bindAddr, err)
}

// StartServerWithConfig initializes SQLite, cleans stale workspaces, and runs the HTTP server with graceful shutdown.
func StartServerWithConfig(cfg ServerConfig) error {
	return StartServerWithContext(context.Background(), cfg, nil)
}

// StartServerWithContext runs the HTTP studio server until parentCtx is canceled or a termination
// signal (SIGINT/SIGTERM) arrives. If readyCh is non-nil, it receives the bound base URL (e.g. "http://127.0.0.1:12345")
// once the listener is accepting connections.
func StartServerWithContext(parentCtx context.Context, cfg ServerConfig, readyCh chan<- string) error {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode != "desktop" {
		mode = "server"
	}

	if mode == "desktop" {
		if strings.TrimSpace(cfg.BindAddr) == "" {
			cfg.BindAddr = "127.0.0.1:0"
		}
		if !isLoopbackBindAddr(cfg.BindAddr) {
			return fmt.Errorf("desktop mode must bind to loopback (127.0.0.1 or ::1), got %q", cfg.BindAddr)
		}
	}

	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = "."
	}
	if err := os.MkdirAll(cfg.DataDir, 0755); err != nil {
		return fmt.Errorf("creating data directory %s: %w", cfg.DataDir, err)
	}

	if strings.TrimSpace(cfg.CacheDir) != "" {
		setRenderWorkspace(filepath.Join(cfg.CacheDir, "render_workspace"))
	} else {
		setRenderWorkspace(filepath.Join(cfg.DataDir, "render_workspace"))
	}
	wsDir := getRenderWorkspace()
	if err := os.MkdirAll(wsDir, 0755); err != nil {
		return fmt.Errorf("creating render workspace %s: %w", wsDir, err)
	}
	cleanupStaleWorkspaces(wsDir)

	dbPath := filepath.Join(cfg.DataDir, "studio_library.db")
	if err := db.InitDB(dbPath); err != nil {
		return fmt.Errorf("initializing sqlite project library: %w", err)
	}

	subFS, err := fs.Sub(staticFS, "static")
	if err != nil {
		return fmt.Errorf("mounting static embedded files: %w", err)
	}

	// Generate in-memory per-session token for desktop-mode privileged operations (never logged or placed in URLs/files)
	var desktopToken string
	if mode == "desktop" {
		tokBytes := make([]byte, 32)
		if _, err := rand.Read(tokBytes); err != nil {
			return fmt.Errorf("generating desktop session token: %w", err)
		}
		desktopToken = hex.EncodeToString(tokBytes)
	}

	sigCtx, stopSignals := signal.NotifyContext(parentCtx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	runCtx, requestShutdown := context.WithCancel(sigCtx)
	defer requestShutdown()

	fileServer := http.FileServer(http.FS(subFS))
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if mode == "desktop" && (r.URL.Path == "/" || r.URL.Path == "/index.html") {
			http.SetCookie(w, &http.Cookie{
				Name:     "sva_desktop_session",
				Value:    desktopToken,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
		}
		fileServer.ServeHTTP(w, r)
	})

	// System Health, Diagnostics & Desktop Lifecycle Endpoints
	mux.HandleFunc("/api/system/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		resp := map[string]any{
			"status":  "ok",
			"app":     appruntime.AppSlug,
			"mode":    mode,
			"version": cfg.Version,
		}
		if isDirectLoopbackRequest(r) {
			resp["pid"] = os.Getpid()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("/api/system/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		diag := appruntime.DiscoverDependencies(r.Context())
		if !isDirectLoopbackRequest(r) {
			diag.Browser.Path = ""
			diag.FFmpeg.Path = ""
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version":      cfg.Version,
			"gitCommit":    cfg.GitCommit,
			"buildDate":    cfg.BuildDate,
			"goVersion":    cfg.GoVersion,
			"mode":         mode,
			"browser":      diag.Browser,
			"ffmpeg":       diag.FFmpeg,
			"mediaReady":   diag.MediaReady,
			"capabilities": diag.Capabilities,
			"installHint":  diag.InstallHint,
		})
	})

	mux.HandleFunc("/api/system/notices", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		data, err := staticFS.ReadFile("static/third-party-notices.md")
		if err != nil {
			http.Error(w, "Third-party notices not available", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/system/shutdown", func(w http.ResponseWriter, r *http.Request) {
		if mode != "desktop" {
			http.Error(w, "Shutdown endpoint is only available in desktop mode", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !checkSameOrigin(r) || !isLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		cookie, err := r.Cookie("sva_desktop_session")
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(desktopToken)) != 1 {
			http.Error(w, "Unauthorized desktop session", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "shutting_down"})
		go func() {
			time.Sleep(100 * time.Millisecond)
			requestShutdown()
		}()
	})

	mux.HandleFunc("/api/system/pending-open", func(w http.ResponseWriter, r *http.Request) {
		if mode != "desktop" {
			http.Error(w, "Not available in server mode", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !checkSameOrigin(r) || !isLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		cookie, err := r.Cookie("sva_desktop_session")
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(desktopToken)) != 1 {
			http.Error(w, "Unauthorized desktop session", http.StatusUnauthorized)
			return
		}
		svaPath, err := appruntime.ConsumePendingOpen(cfg.CacheDir)
		w.Header().Set("Content-Type", "application/json")
		if err != nil || svaPath == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{"found": false})
			return
		}
		info, statErr := os.Stat(svaPath)
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > 50*1024*1024 {
			_ = json.NewEncoder(w).Encode(map[string]any{"found": false, "error": "could not read queued .sva file"})
			return
		}
		f, openErr := os.Open(svaPath)
		if openErr != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"found": false, "error": "could not read queued .sva file"})
			return
		}
		raw, readErr := io.ReadAll(io.LimitReader(f, 50*1024*1024+1))
		_ = f.Close()
		if readErr != nil || len(raw) > 50*1024*1024 {
			_ = json.NewEncoder(w).Encode(map[string]any{"found": false, "error": "could not read queued .sva file"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"found":    true,
			"filename": filepath.Base(svaPath),
			"dataB64":  base64.StdEncoding.EncodeToString(raw),
		})
	})

	// Stage 22-M1: Self-Describing Macro Language, Skill Catalogue & Read-Only Validation Discovery API
	wfState := newWorkflowAPIState(cfg)
	wfState.desktopToken = desktopToken

	// Export, Audio Inspector & Rasterizer Endpoints (/api/export rate-limited via wfState.rateLimiter)
	mux.HandleFunc("/api/export", func(w http.ResponseWriter, r *http.Request) {
		if wfState.rateLimiter != nil && !wfState.rateLimiter.enforceHTTP(w, r) {
			return
		}
		handleExport(w, r)
	})
	mux.HandleFunc("/api/export/progress", handleExportProgress)
	mux.HandleFunc("/api/export/cancel", handleExportCancel)
	mux.HandleFunc("/api/export/bundle", handleExportBundle)
	mux.HandleFunc("/api/export/audio/inspect", handleAudioInspect)

	// SQLite Project Library Endpoints
	mux.HandleFunc("/api/export/projects", handleProjectsList)
	mux.HandleFunc("/api/export/projects/get", handleProjectGet)
	mux.HandleFunc("/api/export/projects/save", handleProjectSave)
	mux.HandleFunc("/api/export/projects/delete", handleProjectDelete)

	// SVA Native Project Format Endpoints
	mux.HandleFunc("/api/export/sva", handleExportSVA)
	mux.HandleFunc("/api/projects/export-sva", handleExportSVA)
	mux.HandleFunc("/api/export/widget-package", handleExportWidgetPackage)
	mux.HandleFunc("/api/import/sva", handleImportSVA)
	mux.HandleFunc("/api/projects/import-sva", handleImportSVA)

	mux.HandleFunc("/api/projects", handleProjectsList)
	mux.HandleFunc("/api/projects/get", handleProjectGet)
	mux.HandleFunc("/api/projects/save", handleProjectSave)
	mux.HandleFunc("/api/projects/delete", handleProjectDelete)
	mux.HandleFunc("/api/recovery-draft", handleRecoveryDraft)

	// Reusable Component Library Endpoints
	mux.HandleFunc("/api/components", handleComponentsList)
	mux.HandleFunc("/api/components/get", handleComponentGet)
	mux.HandleFunc("/api/components/save", handleComponentSave)
	mux.HandleFunc("/api/components/delete", handleComponentDelete)
	mux.HandleFunc("/api/components/revisions", handleComponentRevisions)
	mux.HandleFunc("/api/components/usage", handleComponentUsage)

	registerWorkflowRoutesWithState(mux, cfg, wfState)

	// Stage 21-M1: Optional AI Provider Config, Read-Only Studio Guidance & Plan Validation (rate-limited)
	registerAIRoutesWithLimiter(mux, cfg, wfState.rateLimiter)

	// Stage 27: Remote AI Discovery, OpenAPI, Embedded Skill Bundle, Output Delivery & Authenticated HTTP MCP
	outStorage := NewOutputStorageManager(cfg.OutputStorage, cfg.CacheDir)
	outStorage.RestrictProtectedDirectories(cfg.DataDir, filepath.Dir(cfg.ConfigPath))
	registerAgentRoutes(mux, cfg, wfState, outStorage)
	effectivePolicy, policyErr := ValidateAccessPolicy(cfg.AccessPolicy)
	if policyErr != nil {
		_ = db.CloseDB()
		return fmt.Errorf("configuring access_policy: %w", policyErr)
	}
	trust, trustErr := compileProxyTrust(effectivePolicy)
	if trustErr != nil {
		_ = db.CloseDB()
		return fmt.Errorf("configuring trusted_proxies: %w", trustErr)
	}
	var allowedPrefixes []netip.Prefix
	if effectivePolicy.Mode == "cidr_allowlist" {
		allowedPrefixes, policyErr = parseCIDRorIPList(effectivePolicy.AllowedCIDRs, "allowed_cidrs")
		if policyErr != nil {
			_ = db.CloseDB()
			return fmt.Errorf("configuring allowed_cidrs: %w", policyErr)
		}
	}
	studioAuth := newStudioSessionManager(cfg, effectivePolicy, trust)
	wfState.studioAuth = studioAuth
	registerStudioAuthRoutes(mux, studioAuth, effectivePolicy, allowedPrefixes)

	rootHandler, policyErr := wrapAccessPolicyWithAuth(mux, effectivePolicy, wfState, studioAuth)
	if policyErr != nil {
		_ = db.CloseDB()
		return fmt.Errorf("configuring access_policy: %w", policyErr)
	}
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case now := <-ticker.C:
				outStorage.PurgeExpired(now.UTC())
			}
		}
	}()

	ln, err := ListenWithBusyPortHandling(mode, cfg.BindAddr)
	if err != nil {
		_ = db.CloseDB()
		return err
	}

	actualPort := 0
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		actualPort = tcpAddr.Port
	}

	if mode == "desktop" && cfg.LockFile != "" && actualPort > 0 {
		if err := appruntime.WriteInstanceLock(cfg.LockFile, actualPort, mode); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not write instance lock %s: %v\n", cfg.LockFile, err)
		} else {
			defer appruntime.RemoveInstanceLock(cfg.LockFile)
		}
	}

	displayAddr := ln.Addr().String()
	if strings.HasPrefix(cfg.BindAddr, ":") {
		displayAddr = fmt.Sprintf("0.0.0.0:%d", actualPort)
	}

	if readyCh == nil {
		fmt.Println("========================================================")
		fmt.Printf(" SVG Animator Studio v%s (%s mode)\n", cfg.Version, mode)
		fmt.Printf(" Studio URL  : http://%s/\n", displayAddr)
		if cfg.ConfigPath != "" {
			fmt.Printf(" Config File : %s\n", cfg.ConfigPath)
		}
		fmt.Printf(" Data Dir    : %s\n", cfg.DataDir)
		fmt.Printf(" SQLite DB   : %s\n", dbPath)
		fmt.Printf(" Workspace   : %s\n", getRenderWorkspace())
		fmt.Printf(" Access      : %s (AI assistant is optional and offline by default)\n", effectivePolicy.Mode)
		if mode == "server" && effectivePolicy.Mode == "authenticated" && !isLoopbackHost(displayAddr) && !studioAuth.users.HasUsers() {
			fmt.Println(" FIRST-RUN   : Browser sign-in is enabled for remote access, but no Studio user is provisioned yet.")
			fmt.Printf("               Create an admin user with: svg-animator -config %q -studio-user-create admin -studio-user-role admin -studio-password-stdin\n", cfg.ConfigPath)
		}
		if mode == "desktop" {
			fmt.Println(" Shutdown    : Click Quit in the Studio header or press Ctrl+C.")
		} else {
			fmt.Println(" Shutdown    : Send SIGTERM (systemctl stop svg-animator) or press Ctrl+C.")
		}
		fmt.Println("========================================================")
	}

	srv := &http.Server{
		Handler:           rootHandler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	if readyCh != nil && actualPort > 0 {
		select {
		case readyCh <- fmt.Sprintf("http://127.0.0.1:%d", actualPort):
		default:
		}
	}

	if mode == "desktop" && cfg.OpenBrowser && actualPort > 0 {
		launchURL := fmt.Sprintf("http://127.0.0.1:%d/", actualPort)
		go func() {
			time.Sleep(150 * time.Millisecond)
			if err := appruntime.OpenBrowser(launchURL, cfg.AppWindow); err != nil {
				fmt.Fprintf(os.Stderr, "Browser launch note: %v\n", err)
			}
		}()
	}

	select {
	case err := <-errCh:
		_ = db.CloseDB()
		return err
	case <-runCtx.Done():
		fmt.Println("\n>> Shutdown signal received. Canceling active renders and stopping HTTP server...")
		cancelAllActiveJobs()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		wfState.shutdownAsyncRuns(shutdownCtx)
		_ = db.CloseDB()
		cleanupStaleWorkspaces(getRenderWorkspace())
		fmt.Println(">> Server stopped cleanly.")
		return nil
	}
}

func cancelAllActiveJobs() {
	activeJobs.Range(func(_, val any) bool {
		if job, ok := val.(*renderJobStatus); ok {
			job.mu.Lock()
			job.Canceled = true
			if job.cancelFunc != nil {
				job.cancelFunc()
			}
			job.mu.Unlock()
		}
		return true
	})
}

func cleanupStaleWorkspaces(workspaceDir string) {
	entries, err := os.ReadDir(workspaceDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() && (strings.HasPrefix(name, "svg-") || strings.HasPrefix(name, "cli-render-")) {
			_ = os.RemoveAll(filepath.Join(workspaceDir, name))
		}
	}
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		http.Error(w, "Payload exceeds 100MB limit", http.StatusRequestEntityTooLarge)
		return
	}
	http.Error(w, fmt.Sprintf("Invalid JSON payload: %v", err), http.StatusBadRequest)
}

func handleAudioInspect(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 40*1024*1024)
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !checkSameOrigin(r) {
		http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
		return
	}

	// D-HIGH-03: Decode and validate request body BEFORE acquiring renderSemaphore so slow-drip
	// clients cannot starve media processing slots.
	var req audioInspectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}

	ext, extErr := validateAudioExtension(req.AudioName)
	if extErr != nil {
		http.Error(w, extErr.Error(), http.StatusBadRequest)
		return
	}

	rawAudio, err := base64.StdEncoding.DecodeString(req.AudioB64)
	if err != nil || len(rawAudio) == 0 {
		http.Error(w, "Invalid audio data", http.StatusBadRequest)
		return
	}
	if len(rawAudio) > 25*1024*1024 {
		http.Error(w, "Audio file exceeds 25 MiB inspection limit", http.StatusRequestEntityTooLarge)
		return
	}

	select {
	case renderSemaphore <- struct{}{}:
		defer func() { <-renderSemaphore }()
	default:
		http.Error(w, "Server is currently at maximum media processing capacity. Please try again shortly.", http.StatusTooManyRequests)
		return
	}

	ws := getRenderWorkspace()
	os.MkdirAll(ws, 0755)

	tmpDir, err := os.MkdirTemp(ws, "svg-audio-probe-*")
	if err != nil {
		http.Error(w, "Failed to create temp directory", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "input"+ext)
	if err := os.WriteFile(inPath, rawAudio, 0600); err != nil {
		http.Error(w, "Failed to write temp audio", http.StatusInternalServerError)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	probeRes, err := rasterizer.ProbeAudioFile(ctx, inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[AUDIO] ProbeAudioFile rejected/failed: %v\n", err)
		http.Error(w, "Audio inspection failed: invalid or unsupported audio container", http.StatusBadRequest)
		return
	}

	resp := map[string]any{
		"decodedDuration": probeRes.DecodedDuration,
		"headerDuration":  probeRes.HeaderDuration,
		"headerMismatch":  probeRes.HeaderMismatch,
	}

	if req.FixHeader {
		fixedPath := filepath.Join(tmpDir, "fixed"+ext)
		if err := rasterizer.FixAudioContainer(ctx, inPath, fixedPath); err != nil {
			fmt.Fprintf(os.Stderr, "[AUDIO] FixAudioContainer failed: %v\n", err)
			http.Error(w, "Audio container repair failed", http.StatusInternalServerError)
			return
		}
		// D-HIGH-02: Bound fixedPath size before reading into memory
		const maxFixedAudioBytes = 40 * 1024 * 1024
		if fi, statErr := os.Stat(fixedPath); statErr != nil || !fi.Mode().IsRegular() || fi.Size() > maxFixedAudioBytes {
			http.Error(w, "Repaired audio exceeds safe size limit", http.StatusRequestEntityTooLarge)
			return
		}
		fixedBytes, err := os.ReadFile(fixedPath)
		if err != nil {
			http.Error(w, "Failed to read fixed audio", http.StatusInternalServerError)
			return
		}
		fixedProbe, err := rasterizer.ProbeAudioFile(ctx, fixedPath)
		if err == nil && fixedProbe.DecodedDuration > 0 {
			resp["decodedDuration"] = fixedProbe.DecodedDuration
			resp["headerDuration"] = fixedProbe.HeaderDuration
			resp["headerMismatch"] = false
		}
		resp["fixedAudioB64"] = base64.StdEncoding.EncodeToString(fixedBytes)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func handleProjectsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	list, err := db.ListProjects()
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to list projects: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

func handleProjectGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "Invalid project id", http.StatusBadRequest)
		return
	}

	proj, err := db.GetProject(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Project not found", http.StatusNotFound)
			return
		}
		http.Error(w, fmt.Sprintf("Failed to load project: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(proj)
}

func handleProjectSave(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 100*1024*1024)
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !checkSameOrigin(r) {
		http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
		return
	}

	var req db.ProjectRecord
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		req.Name = "Untitled Project"
	}
	if strings.TrimSpace(req.SchemaJSON) == "" {
		http.Error(w, "Project schemaJson cannot be empty", http.StatusBadRequest)
		return
	}

	saved, err := db.SaveProject(req)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to save project: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(saved)
}

func handleProjectDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !checkSameOrigin(r) {
		http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
		return
	}

	idStr := r.URL.Query().Get("id")
	var id int64
	if idStr != "" {
		if parsed, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			id = parsed
		}
	} else if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		var req struct {
			ID int64 `json:"id"`
		}
		if decErr := json.NewDecoder(r.Body).Decode(&req); decErr == nil {
			id = req.ID
		}
	}
	if id <= 0 {
		http.Error(w, "Invalid project id", http.StatusBadRequest)
		return
	}

	if err := db.DeleteProject(id); err != nil {
		http.Error(w, fmt.Sprintf("Failed to delete project: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"deleted": true})
}

func handleExportSVA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var projectName string
	var projectDesc string
	var schemaBytes []byte

	if r.Method == http.MethodGet {
		idStr := r.URL.Query().Get("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "Invalid project id for SVA export", http.StatusBadRequest)
			return
		}
		proj, err := db.GetProject(id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, fmt.Sprintf("Project %d not found", id), http.StatusNotFound)
				return
			}
			http.Error(w, fmt.Sprintf("Failed to load project: %v", err), http.StatusInternalServerError)
			return
		}
		projectName = proj.Name
		projectDesc = proj.Description
		schemaBytes = []byte(proj.SchemaJSON)
	} else {
		if !checkSameOrigin(r) {
			http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 100*1024*1024)
		var req struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			SchemaJSON  json.RawMessage `json:"schemaJson"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		projectName = req.Name
		projectDesc = req.Description
		schemaBytes = req.SchemaJSON
	}

	if projectName == "" {
		projectName = "Untitled Project"
	}

	proj, err := sva.BuildProjectFromStudioState(projectName, projectDesc, schemaBytes)
	if err != nil {
		http.Error(w, "Failed to build SVA project: "+err.Error(), http.StatusBadRequest)
		return
	}

	svaBytes, err := sva.Encode(proj)
	if err != nil {
		http.Error(w, "Failed to encode SVA package: "+err.Error(), http.StatusInternalServerError)
		return
	}

	safeFilename := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, projectName)
	if safeFilename == "" {
		safeFilename = "project"
	}

	w.Header().Set("Content-Type", "application/vnd.svg-animator.project+zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.sva\"", safeFilename))
	w.Header().Set("Content-Length", strconv.Itoa(len(svaBytes)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(svaBytes)
}

func handleExportWidgetPackage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var widgetName string
	var rawSVG string
	var sc *scene.Scene

	if r.Method == http.MethodGet {
		idStr := r.URL.Query().Get("id")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "Invalid project id for widget package export", http.StatusBadRequest)
			return
		}
		proj, err := db.GetProject(id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, fmt.Sprintf("Project %d not found", id), http.StatusNotFound)
				return
			}
			http.Error(w, fmt.Sprintf("Failed to load project: %v", err), http.StatusInternalServerError)
			return
		}
		widgetName = proj.Name
		if loadedSc, _, _, perr := loadSceneFromStudioSchema([]byte(proj.SchemaJSON), proj.CanvasWidth, proj.CanvasHeight); perr != nil {
			http.Error(w, "Invalid project schemaJson: "+perr.Error(), http.StatusBadRequest)
			return
		} else {
			sc = loadedSc
		}
	} else {
		if !checkSameOrigin(r) {
			http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 50*1024*1024)
		var req struct {
			Name             string          `json:"name"`
			SVG              string          `json:"svg"`
			SchemaJSON       json.RawMessage `json:"schemaJson"`
			SceneState       json.RawMessage `json:"sceneState"`
			SchemaUnderscore json.RawMessage `json:"schema_json"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		widgetName = req.Name
		rawSVG = req.SVG
		rawSchema := req.SchemaJSON
		if len(rawSchema) == 0 && len(req.SceneState) > 0 {
			rawSchema = req.SceneState
		}
		if len(rawSchema) == 0 && len(req.SchemaUnderscore) > 0 {
			rawSchema = req.SchemaUnderscore
		}
		if len(rawSchema) > 0 {
			loadedSc, _, _, perr := loadSceneFromStudioSchema(rawSchema, 0, 0)
			if perr != nil {
				http.Error(w, "Invalid schemaJson: "+perr.Error(), http.StatusBadRequest)
				return
			}
			sc = loadedSc
		}
	}

	if widgetName == "" {
		widgetName = "widget"
	}

	if strings.TrimSpace(rawSVG) != "" {
		rawSVG = sanitizeSVGMarkup(rawSVG)
	}
	if strings.TrimSpace(rawSVG) == "" && sc != nil {
		if compiled, cErr := sc.CompileSVG(scene.SVGCompileOptions{
			WidgetIsolated: true,
			IncludeBgRect:  true,
		}); cErr == nil && strings.TrimSpace(compiled) != "" {
			rawSVG = sanitizeWidgetSVGMarkup(compiled)
		}
	}

	var widgetJs string
	if jsBytes, err := staticFS.ReadFile("static/js/svg-widget.js"); err == nil {
		widgetJs = string(jsBytes)
	}

	zipBytes, err := scene.BuildWidgetPackageZip(sc, widgetName, rawSVG, widgetJs)
	if err != nil {
		http.Error(w, "Failed to build widget package: "+err.Error(), http.StatusInternalServerError)
		return
	}

	safeFilename := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, widgetName)
	if safeFilename == "" {
		safeFilename = "widget"
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.zip\"", safeFilename))
	w.Header().Set("Content-Length", strconv.Itoa(len(zipBytes)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(zipBytes)
}

func handleImportSVA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !checkSameOrigin(r) {
		http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 100*1024*1024)

	var data []byte
	var err error

	contentType := r.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(16 * 1024 * 1024); err != nil {
			http.Error(w, "Failed to parse multipart form: "+err.Error(), http.StatusBadRequest)
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "Missing file parameter in form: "+err.Error(), http.StatusBadRequest)
			return
		}
		defer file.Close()
		data, err = io.ReadAll(file)
		if err != nil {
			http.Error(w, "Failed to read uploaded file: "+err.Error(), http.StatusBadRequest)
			return
		}
	} else {
		data, err = io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Failed to read request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}

	proj, err := sva.Decode(data)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	studioStateJSON, err := sva.ExtractStudioState(proj)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error":   "Failed to extract studio state: " + err.Error(),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"success":    true,
		"manifest":   proj.Manifest,
		"schemaJson": string(studioStateJSON),
	})
}

func handleExportProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	jobID := r.URL.Query().Get("jobId")
	if jobID == "" {
		http.Error(w, "Missing jobId", http.StatusBadRequest)
		return
	}

	val, ok := activeJobs.Load(jobID)
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"currentFrame": 0,
			"totalFrames":  0,
			"percent":      0,
			"phase":        "Preparing render job...",
			"done":         false,
		})
		return
	}

	job := val.(*renderJobStatus)
	job.mu.RLock()
	resp := map[string]any{
		"currentFrame": job.CurrentFrame,
		"totalFrames":  job.TotalFrames,
		"percent":      job.Percent,
		"phase":        job.Phase,
		"done":         job.Done,
		"canceled":     job.Canceled,
		"error":        job.Error,
	}
	job.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func handleExportCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !checkSameOrigin(r) {
		http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
		return
	}

	jobID := r.URL.Query().Get("jobId")
	if jobID == "" && r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		var req struct {
			JobID string `json:"jobId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			jobID = req.JobID
		}
	}
	if jobID != "" {
		if val, ok := activeJobs.Load(jobID); ok {
			job := val.(*renderJobStatus)
			job.mu.Lock()
			job.Canceled = true
			job.Phase = "Render canceled by user."
			if job.cancelFunc != nil {
				job.cancelFunc()
			}
			job.mu.Unlock()
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"canceled": true})
}

func handleExportBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	bundleID := r.URL.Query().Get("bundleId")
	format := r.URL.Query().Get("fmt")
	if bundleID == "" || (format != "webp" && format != "apng" && format != "mp4") {
		http.Error(w, "Invalid bundle request", http.StatusBadRequest)
		return
	}

	val, ok := activeBundles.Load(bundleID)
	if !ok {
		http.Error(w, "Bundle expired or not found", http.StatusNotFound)
		return
	}

	b := val.(*renderedBundle)
	b.mu.RLock()
	targetPath := b.webpPath
	contentType := "image/webp"
	ext := ".webp"
	if format == "apng" {
		targetPath = b.apngPath
		contentType = "image/png"
		ext = ".png"
	} else if format == "mp4" {
		targetPath = b.mp4Path
		contentType = "video/mp4"
		ext = ".mp4"
	}
	if strings.TrimSpace(targetPath) == "" {
		b.mu.RUnlock()
		http.Error(w, fmt.Sprintf("Format %q is not included in this export bundle", format), http.StatusNotFound)
		return
	}

	file, err := os.Open(targetPath)
	b.mu.RUnlock()
	if err != nil {
		http.Error(w, "Failed to open bundle file", http.StatusNotFound)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="export%s"`, ext))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = io.Copy(w, file)
}

func handleExport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 100*1024*1024)

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !checkSameOrigin(r) {
		http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
		return
	}

	// D-HIGH-03: Decode and validate request body BEFORE acquiring renderSemaphore so slow-drip
	// POST clients cannot starve export capacity.
	var req renderStatePayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeDecodeError(w, err)
		return
	}

	st := req.State
	exportWidth := req.Width
	exportHeight := req.Height
	if exportWidth <= 0 {
		exportWidth = st.Image.Width
	}
	if exportHeight <= 0 {
		exportHeight = st.Image.Height
	}
	if exportWidth < 16 || exportWidth > 4096 {
		http.Error(w, "Export width must be between 16 and 4096 pixels", http.StatusBadRequest)
		return
	}
	if exportHeight < 16 || exportHeight > 4096 {
		http.Error(w, "Export height must be between 16 and 4096 pixels", http.StatusBadRequest)
		return
	}

	if req.FPS <= 0 {
		req.FPS = 24
	} else if req.FPS > 60 {
		http.Error(w, "Export FPS cannot exceed 60", http.StatusBadRequest)
		return
	}

	if req.Duration <= 0 {
		req.Duration = 7.0
	} else if req.Duration > 300.0 {
		http.Error(w, "Export duration cannot exceed 300 seconds", http.StatusBadRequest)
		return
	}

	captureDuration := req.Duration
	if st.Loop == "pingpong" {
		captureDuration = req.Duration * 2.0
	}
	totalFrames := int(captureDuration * float64(req.FPS))
	if totalFrames > 18000 {
		http.Error(w, "Total export frame count exceeds 18000 frames limit", http.StatusBadRequest)
		return
	}

	// Concurrency limiter: maximum 2 simultaneous headless render jobs (acquired after decode & validation)
	select {
	case renderSemaphore <- struct{}{}:
		defer func() { <-renderSemaphore }()
	default:
		http.Error(w, "Server is currently at maximum export capacity. Please try again shortly.", http.StatusTooManyRequests)
		return
	}

	// Stage 20-M3: Verify actual runtime dependencies before creating any render job or output file
	depDiag := appruntime.DiscoverDependencies(r.Context())
	if canRun, reason := depDiag.CanExport(req.Format); !canRun {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error":          reason,
			"missingBrowser": !depDiag.Browser.Found,
			"missingFFmpeg":  !depDiag.FFmpeg.Found,
			"installHint":    depDiag.InstallHint,
		})
		return
	}

	// Sanitize SVG markup to block stored/injected scripts, foreignObjects, iframes and inline event handlers
	if req.SVGMarkup != "" {
		req.SVGMarkup = sanitizeSVGMarkup(req.SVGMarkup)
	}

	renderCtx, cancelRender := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancelRender()

	job := &renderJobStatus{
		Phase:      "Starting render pipeline...",
		cancelFunc: cancelRender,
	}
	if req.JobID == "" || !reValidJobID.MatchString(req.JobID) {
		req.JobID = generateSecureID("job")
	}
	if oldVal, loaded := activeJobs.Swap(req.JobID, job); loaded {
		if oldJob, ok := oldVal.(*renderJobStatus); ok {
			oldJob.mu.Lock()
			oldJob.Canceled = true
			if oldJob.cancelFunc != nil {
				oldJob.cancelFunc()
			}
			oldJob.mu.Unlock()
		}
	}
	defer activeJobs.CompareAndDelete(req.JobID, job)

	onProgress := func(current, total int, phase string) {
		job.mu.Lock()
		job.CurrentFrame = current
		job.TotalFrames = total
		if total > 0 {
			pct := int((float64(current) / float64(total)) * 100.0)
			if pct > 100 {
				pct = 100
			}
			job.Percent = pct
		}
		job.Phase = phase
		job.mu.Unlock()
	}

	ws := getRenderWorkspace()
	os.MkdirAll(ws, 0755)

	tmpDir, err := os.MkdirTemp(ws, "svg-api-export-*")
	if err != nil {
		http.Error(w, "Failed to create temp directory", http.StatusInternalServerError)
		return
	}

	keepTmpDir := false
	defer func() {
		if !keepTmpDir {
			os.RemoveAll(tmpDir)
		}
	}()

	audioPath := ""
	if req.AudioB64 != "" {
		ext, extErr := validateAudioExtension(req.AudioName)
		if extErr != nil {
			http.Error(w, extErr.Error(), http.StatusBadRequest)
			return
		}
		if len(req.AudioB64) > 35*1024*1024 {
			http.Error(w, "Audio payload exceeds 25MB limit", http.StatusRequestEntityTooLarge)
			return
		}
		rawAudio, decErr := base64.StdEncoding.DecodeString(req.AudioB64)
		if decErr != nil || len(rawAudio) == 0 {
			http.Error(w, "Invalid base64 audio payload", http.StatusBadRequest)
			return
		}
		if len(rawAudio) > 25*1024*1024 {
			http.Error(w, "Audio payload exceeds 25MB limit", http.StatusRequestEntityTooLarge)
			return
		}
		audioPath = filepath.Join(tmpDir, "audio_input"+ext)
		if err := os.WriteFile(audioPath, rawAudio, 0600); err != nil {
			http.Error(w, "Failed to stage audio input", http.StatusInternalServerError)
			return
		}
	}

	audioFit := req.AudioFit
	if audioFit == "" {
		audioFit = "loop"
	}

	svgText := req.SVGMarkup
	if svgText == "" {
		frameStyle := "none"
		if st.Overlays.Frame {
			frameStyle = st.Overlays.FrameStyle
		}

		opts := generator.Options{
			Duration:        fmt.Sprintf("%.1fs", req.Duration),
			LoopMode:        st.Loop,
			CameraMotion:    st.Camera.Motion,
			StartX:          st.Camera.StartX,
			StartY:          st.Camera.StartY,
			StartScale:      st.Camera.StartZoom,
			EndX:            st.Camera.EndX,
			EndY:            st.Camera.EndY,
			EndScale:        st.Camera.EndZoom,
			DriftSway:       st.Camera.Sway,
			DriftBreathe:    st.Camera.Breathe,
			StartPitch:      st.Camera.TiltX,
			StartYaw:        st.Camera.TiltY,
			StartBlur:       st.Optical.StartBlur,
			EndBlur:         st.Optical.EndBlur,
			StartExposure:   1.0,
			EndExposure:     1.0,
			TiltBlur:        st.Optical.TsBlur,
			TiltPosition:    st.Optical.TsPos,
			TiltBandWidth:   st.Optical.TsWidth,
			StartMotionBlur: st.Optical.MbInt,
			MotionAngle:     st.Optical.MbAng,
			FrameStyle:      frameStyle,
			FrameDepth:      st.Overlays.FrameDepth,
			FrameShadow:     0.55,
		}

		if st.Optical.Type != "focus-pull" {
			opts.StartBlur = 0.0
			opts.EndBlur = 0.0
		}
		if st.Optical.Type != "motion-blur" {
			opts.StartMotionBlur = 0.0
			opts.MotionAngle = 0.0
		}
		if st.Optical.Type != "tilt-shift" {
			opts.TiltBlur = 0.0
			opts.TiltBandWidth = 0.0
		}

		svgText = generator.BuildStandaloneSVG(st.Image.Width, st.Image.Height, st.Image.Mime, st.Image.B64, opts)
	}
	svgText = sanitizeSVGMarkup(svgText)

	htmlText := generator.BuildStandaloneHTMLWithBackground("export", exportWidth, exportHeight, svgText, st.Camera.BgTransparent, st.Camera.BgColor)

	htmlPath := filepath.Join(tmpDir, "index.html")
	if err := os.WriteFile(htmlPath, []byte(htmlText), 0600); err != nil {
		http.Error(w, "Failed to write temp HTML", http.StatusInternalServerError)
		return
	}

	if req.Format == "both" || req.Format == "all" {
		bundleMu.Lock()
		if bundleCount >= maxActiveBundles {
			bundleMu.Unlock()
			http.Error(w, "Server has reached maximum temporary export bundle capacity; please retry shortly", http.StatusTooManyRequests)
			return
		}
		bundleCount++
		bundleMu.Unlock()
		bundleCommitted := false
		defer func() {
			if !bundleCommitted {
				bundleMu.Lock()
				if bundleCount > 0 {
					bundleCount--
				}
				bundleMu.Unlock()
			}
		}()

		webpPath := filepath.Join(tmpDir, "output.webp")
		apngPath := filepath.Join(tmpDir, "output.png")
		mp4Path := ""
		if req.Format == "all" {
			mp4Path = filepath.Join(tmpDir, "output.mp4")
		}

		if err := rasterizer.ExportBundleContext(renderCtx, htmlPath, webpPath, apngPath, mp4Path, audioPath, audioFit, req.Duration, req.FPS, st.Loop, onProgress, exportWidth, exportHeight); err != nil {
			if errors.Is(renderCtx.Err(), context.Canceled) {
				http.Error(w, "Render canceled", http.StatusRequestTimeout)
				return
			}
			fmt.Fprintf(os.Stderr, "[ExportBundle] rasterizer error: %v\n", err)
			http.Error(w, "Rasterizer export failed", http.StatusInternalServerError)
			return
		}

		bundleCommitted = true
		keepTmpDir = true
		bundleID := generateSecureID("bundle")
		bundleRec := &renderedBundle{
			dirPath:  tmpDir,
			webpPath: webpPath,
			apngPath: apngPath,
			mp4Path:  mp4Path,
		}
		activeBundles.Store(bundleID, bundleRec)

		time.AfterFunc(3*time.Minute, func() {
			activeBundles.Delete(bundleID)
			bundleRec.mu.Lock()
			_ = os.RemoveAll(bundleRec.dirPath)
			bundleRec.webpPath, bundleRec.apngPath, bundleRec.mp4Path = "", "", ""
			bundleRec.mu.Unlock()
			bundleMu.Lock()
			if bundleCount > 0 {
				bundleCount--
			}
			bundleMu.Unlock()
		})

		job.mu.Lock()
		job.Done = true
		job.Percent = 100
		job.Phase = "Complete"
		job.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"bundleId": bundleID,
			"mode":     req.Format,
		})
		return
	}

	outExt := ".png"
	contentType := "image/png"
	if req.Format == "webp" {
		outExt = ".webp"
		contentType = "image/webp"
	} else if req.Format == "mp4" {
		outExt = ".mp4"
		contentType = "video/mp4"
	}
	outPath := filepath.Join(tmpDir, "output"+outExt)

	if err := rasterizer.ExportContext(renderCtx, htmlPath, outPath, req.Format, req.Duration, req.FPS, st.Loop, audioPath, audioFit, onProgress, exportWidth, exportHeight); err != nil {
		if errors.Is(renderCtx.Err(), context.Canceled) {
			http.Error(w, "Render canceled", http.StatusRequestTimeout)
			return
		}
		fmt.Fprintf(os.Stderr, "[Export] rasterizer error: %v\n", err)
		http.Error(w, "Rasterizer export failed", http.StatusInternalServerError)
		return
	}

	job.mu.Lock()
	job.Done = true
	job.Percent = 100
	job.Phase = "Complete"
	job.mu.Unlock()

	file, err := os.Open(outPath)
	if err != nil {
		http.Error(w, "Failed to open output file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="export%s"`, outExt))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	io.Copy(w, file)
}

var reValidDraftKey = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func handleRecoveryDraft(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	draftKey := strings.TrimSpace(r.URL.Query().Get("key"))
	if draftKey == "" {
		draftKey = "default"
	}
	if !reValidDraftKey.MatchString(draftKey) {
		http.Error(w, `{"error": "invalid recovery draft key"}`, http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		rec, err := db.GetRecoveryDraft(draftKey)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error": %q}`, err.Error()), http.StatusInternalServerError)
			return
		}
		if rec == nil {
			json.NewEncoder(w).Encode(map[string]any{"hasDraft": false, "draft": nil})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"hasDraft": true, "draft": rec})

	case http.MethodPut, http.MethodPost:
		if !checkSameOrigin(r) {
			http.Error(w, `{"error": "Cross-origin request blocked"}`, http.StatusForbidden)
			return
		}
		// Allow up to 64 MB for large background-photo drafts
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		var req struct {
			DraftKey          string          `json:"draftKey"`
			SourceProjectID   int64           `json:"sourceProjectId"`
			SourceProjectName string          `json:"sourceProjectName"`
			SourceSavedAt     string          `json:"sourceSavedAt"`
			DraftSavedAt      string          `json:"draftSavedAt"`
			SchemaJSON        json.RawMessage `json:"schemaJson"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, fmt.Sprintf(`{"error": %q}`, "invalid recovery draft payload: "+err.Error()), http.StatusBadRequest)
			return
		}
		if req.DraftKey == "" {
			req.DraftKey = draftKey
		}
		if !reValidDraftKey.MatchString(req.DraftKey) {
			http.Error(w, `{"error": "invalid recovery draft key"}`, http.StatusBadRequest)
			return
		}
		schemaStr := strings.TrimSpace(string(req.SchemaJSON))
		if len(schemaStr) >= 2 && schemaStr[0] == '"' && schemaStr[len(schemaStr)-1] == '"' {
			var unwrapped string
			if err := json.Unmarshal(req.SchemaJSON, &unwrapped); err == nil {
				schemaStr = unwrapped
			}
		}
		if schemaStr == "" {
			http.Error(w, `{"error": "schemaJson is required"}`, http.StatusBadRequest)
			return
		}
		saved, err := db.SaveRecoveryDraft(db.RecoveryDraftRecord{
			DraftKey:          req.DraftKey,
			SourceProjectID:   req.SourceProjectID,
			SourceProjectName: req.SourceProjectName,
			SourceSavedAt:     req.SourceSavedAt,
			DraftSavedAt:      req.DraftSavedAt,
			SchemaJSON:        schemaStr,
		})
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error": %q}`, err.Error()), http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"success":      true,
			"draftKey":     saved.DraftKey,
			"draftSavedAt": saved.DraftSavedAt,
		})

	case http.MethodDelete:
		if !checkSameOrigin(r) {
			http.Error(w, `{"error": "Cross-origin request blocked"}`, http.StatusForbidden)
			return
		}
		if err := db.DeleteRecoveryDraft(draftKey); err != nil {
			http.Error(w, fmt.Sprintf(`{"error": %q}`, err.Error()), http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true})

	default:
		http.Error(w, `{"error": "Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
