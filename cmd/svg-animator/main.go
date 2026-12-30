package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/generator"
	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/internal/web"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/protocol"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/sva"
	"gitea.seaoffate.net/blackgrape/svg-animator/skills"
)

var (
	// Version is the application release version (overridden via -ldflags).
	Version = "1.4.1"
	// GitCommit is populated at build time via -ldflags "-X main.GitCommit=...".
	GitCommit = "dev"
	// BuildDate is populated at build time via -ldflags "-X main.BuildDate=...".
	BuildDate = "unknown"
	// GoVersion is populated at build time or defaults to runtime.Version().
	GoVersion = goruntime.Version()
)

// AppConfig defines the JSON configuration file schema.
type AppConfig struct {
	Host          string                  `json:"host"`
	Port          int                     `json:"port"`
	DataDir       string                  `json:"data_dir"`
	BrowserPath   string                  `json:"browser_path,omitempty"`
	FFmpegPath    string                  `json:"ffmpeg_path,omitempty"`
	AppWindow     bool                    `json:"app_window,omitempty"`
	OutputStorage web.OutputStorageConfig `json:"output_storage,omitempty"`
	AccessPolicy  web.AccessPolicyConfig  `json:"access_policy,omitempty"`
}

func defaultAppConfig(defaultDataDir string) AppConfig {
	if strings.TrimSpace(defaultDataDir) == "" {
		defaultDataDir = "."
	}
	return AppConfig{
		Host:    "127.0.0.1",
		Port:    8088,
		DataDir: defaultDataDir,
	}
}

// loadOrCreateConfig loads the JSON config file. If the default config.json does not
// exist yet (and neither -config nor SVG_ANIMATOR_CONFIG was explicitly supplied),
// it writes a clean default config.json inside the writable config directory.
func loadOrCreateConfig(configPath string, defaultDataDir string, explicitConfig bool) (AppConfig, error) {
	cfg := defaultAppConfig(defaultDataDir)

	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			if explicitConfig {
				return cfg, fmt.Errorf("specified config file not found at %s", configPath)
			}
			// Auto-create conservative localhost-only first-run config.json in writable config directory if possible.
			freshCfg := cfg
			freshCfg.AccessPolicy = web.AccessPolicyConfig{Mode: "localhost_only"}
			if err := os.MkdirAll(filepath.Dir(configPath), 0755); err == nil {
				if outBytes, mErr := json.MarshalIndent(freshCfg, "", "  "); mErr == nil {
					_ = os.WriteFile(configPath, append(outBytes, '\n'), 0o640)
				}
			}
			return freshCfg, nil
		}
		return cfg, fmt.Errorf("reading config file %s: %w", configPath, err)
	}

	// Strip optional UTF-8 BOM produced by Windows PowerShell 5.1 / Notepad (WIN-01).
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parsing config file %s: %w", configPath, err)
	}

	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = "127.0.0.1"
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = 8088
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = defaultDataDir
	}

	return cfg, nil
}

// resolveEffectiveDataDir resolves the final absolute data directory.
// When data_dir came from config.json as a relative path (e.g. "."), it is anchored
// to the directory containing config.json so service restarts from arbitrary CWDs
// (such as systemd with WorkingDirectory=/) still locate the intended database.
func resolveEffectiveDataDir(cfgDataDir, explicitDataDir string, paths appruntime.AppPaths) string {
	dataDir := strings.TrimSpace(cfgDataDir)
	if strings.TrimSpace(explicitDataDir) != "" {
		dataDir = strings.TrimSpace(explicitDataDir)
	} else if dataDir == "" {
		dataDir = paths.DataDir
	} else if !filepath.IsAbs(dataDir) {
		baseDir := filepath.Dir(paths.ConfigFile)
		if baseDir != "" && baseDir != "." {
			dataDir = filepath.Join(baseDir, dataDir)
		} else if paths.LegacyCWD {
			dataDir = paths.DataDir
		}
	}
	if absDir, err := filepath.Abs(dataDir); err == nil {
		dataDir = absDir
	}
	return dataDir
}

// resolveEffectiveCacheDir returns a guaranteed writable cache directory.
// Under systemd (CacheDirectory=svg-animator), CACHE_DIRECTORY is honored first.
// In server mode with a dedicated data_dir (e.g. /var/lib/svg-animator under a system user
// with HOME=/nonexistent), cache anchors inside dataDir/cache rather than an unwritable $HOME.
func resolveEffectiveCacheDir(mode, dataDir string, paths appruntime.AppPaths) string {
	if envCache := strings.TrimSpace(os.Getenv("CACHE_DIRECTORY")); envCache != "" {
		if abs, err := filepath.Abs(envCache); err == nil {
			return abs
		}
		return envCache
	}
	if mode == "server" && !paths.LegacyCWD && strings.TrimSpace(dataDir) != "" {
		return filepath.Join(dataDir, "cache")
	}
	return paths.CacheDir
}

// writeFirstRunConfig creates a clean, conservative localhost-only config.json if it does not yet exist.
func writeFirstRunConfig(configPath, dataDir string) (created bool, err error) {
	if _, statErr := os.Stat(configPath); statErr == nil {
		return false, nil
	} else if !os.IsNotExist(statErr) {
		return false, fmt.Errorf("checking config file %s: %w", configPath, statErr)
	}
	cfg := AppConfig{
		Host:    "127.0.0.1",
		Port:    8088,
		DataDir: dataDir,
		AccessPolicy: web.AccessPolicyConfig{
			Mode:             "localhost_only",
			AllowLanAIConfig: false,
		},
		OutputStorage: web.OutputStorageConfig{
			TempMaxBytes:         64 * 1024 * 1024,
			TempTTLSeconds:       600,
			MaxConcurrentExports: 2,
		},
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return false, fmt.Errorf("creating config directory for %s: %w", configPath, err)
	}
	outBytes, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(configPath, append(outBytes, '\n'), 0o640); err != nil {
		return false, fmt.Errorf("writing config file %s: %w", configPath, err)
	}
	return true, nil
}

// buildEffectiveConfigSummary returns a non-secret JSON-serializable summary of
// effective configuration and resolved paths for administrator diagnostics (-print-config).
func buildEffectiveConfigSummary(mode string, paths appruntime.AppPaths, cfg AppConfig, effPolicy web.AccessPolicyConfig, bindAddr, dataDir string, explicitConfig bool) map[string]any {
	cfgDir := filepath.Dir(paths.ConfigFile)
	if strings.TrimSpace(paths.ConfigFile) == "" || cfgDir == "." {
		cfgDir = dataDir
	}
	destNames := make([]string, 0, len(cfg.OutputStorage.NamedDestinations))
	for k := range cfg.OutputStorage.NamedDestinations {
		destNames = append(destNames, k)
	}
	renderWorkspace := filepath.Join(dataDir, "render_workspace")
	if strings.TrimSpace(paths.CacheDir) != "" {
		renderWorkspace = filepath.Join(paths.CacheDir, "render_workspace")
	}
	return map[string]any{
		"version":    Version,
		"gitCommit":  GitCommit,
		"mode":       mode,
		"listenAddr": bindAddr,
		"config": map[string]any{
			"file":           paths.ConfigFile,
			"explicit":       explicitConfig,
			"legacyCwdMode":  paths.LegacyCWD,
			"host":           cfg.Host,
			"port":           cfg.Port,
			"configuredData": cfg.DataDir,
		},
		"resolvedPaths": map[string]any{
			"dataDir":         dataDir,
			"sqliteDb":        filepath.Join(dataDir, "studio_library.db"),
			"workflowsRoot":   filepath.Join(dataDir, "workflows"),
			"renderWorkspace": renderWorkspace,
			"cacheDir":        paths.CacheDir,
			"aiConfigFile":    filepath.Join(cfgDir, "ai_config.json"),
			"tokenStoreFile":  filepath.Join(cfgDir, "workflow_tokens.json"),
			"studioUsersFile": filepath.Join(cfgDir, "studio_users.json"),
			"lockFile":        paths.LockFile,
		},
		"accessPolicy": map[string]any{
			"mode":               effPolicy.Mode,
			"allowedCidrs":       effPolicy.AllowedCIDRs,
			"allowLanAiConfig":   effPolicy.AllowLanAIConfig,
			"trustedProxies":     effPolicy.TrustedProxies,
			"externalOrigins":    effPolicy.ExternalOrigins,
			"sessionTtlHours":    effPolicy.SessionTTLHours,
			"sessionIdleMinutes": effPolicy.SessionIdleMins,
			"trustedProxyAuth": map[string]any{
				"enabled":            effPolicy.TrustedProxyAuth.Enabled,
				"userHeader":         effPolicy.TrustedProxyAuth.UserHeader,
				"allowedUsersCount":  len(effPolicy.TrustedProxyAuth.AllowedUsers),
				"sharedSecretHeader": effPolicy.TrustedProxyAuth.SharedSecretHeader,
				"sharedSecretEnv":    effPolicy.TrustedProxyAuth.SharedSecretEnv,
			},
		},
		"outputStorage": map[string]any{
			"tempDir":              cfg.OutputStorage.TempDir,
			"tempMaxBytes":         cfg.OutputStorage.TempMaxBytes,
			"tempTtlSeconds":       cfg.OutputStorage.TempTTLSeconds,
			"scratchDir":           cfg.OutputStorage.ScratchDir,
			"maxConcurrentExports": cfg.OutputStorage.MaxConcurrentExports,
			"namedDestinationKeys": destNames,
		},
	}
}

func resolveListenAddr(cfg AppConfig, explicitFlags map[string]bool, hostFlag string, portFlag int, serveFlag string) string {
	host := cfg.Host
	port := cfg.Port

	// Layer 2: Environment variable overrides
	if envHost := strings.TrimSpace(os.Getenv("SVG_ANIMATOR_HOST")); envHost != "" {
		host = envHost
	}
	if envPortStr := strings.TrimSpace(os.Getenv("SVG_ANIMATOR_PORT")); envPortStr != "" {
		if p, err := strconv.Atoi(envPortStr); err == nil && p > 0 && p <= 65535 {
			port = p
		}
	} else if envPortStr := strings.TrimSpace(os.Getenv("PORT")); envPortStr != "" {
		if p, err := strconv.Atoi(envPortStr); err == nil && p > 0 && p <= 65535 {
			port = p
		}
	}

	// Layer 3: Explicit CLI flags at service start (highest priority)
	if explicitFlags["serve"] && strings.TrimSpace(serveFlag) != "" {
		raw := strings.TrimSpace(serveFlag)
		if !strings.Contains(raw, ":") {
			// Handle bare port passed to -serve (e.g. -serve 8090)
			if p, err := strconv.Atoi(raw); err == nil && p > 0 && p <= 65535 {
				port = p
			}
		} else {
			h, pStr, err := net.SplitHostPort(raw)
			if err == nil {
				if h != "" {
					host = h
				}
				if p, convErr := strconv.Atoi(pStr); convErr == nil && p > 0 && p <= 65535 {
					port = p
				}
			} else {
				return raw
			}
		}
	}

	if explicitFlags["host"] && strings.TrimSpace(hostFlag) != "" {
		host = strings.TrimSpace(hostFlag)
	}
	if explicitFlags["port"] && portFlag > 0 && portFlag <= 65535 {
		port = portFlag
	}

	cleanHost := strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(host), "]"), "[")
	return net.JoinHostPort(cleanHost, strconv.Itoa(port))
}

func main() {
	// Server, Desktop & Config Flags
	modeFlag := flag.String("mode", "auto", "Runtime mode: auto, desktop, or server")
	openBrowserFlag := flag.Bool("open-browser", true, "Automatically open the Studio in the browser in desktop mode")
	appWindowFlag := flag.Bool("app-window", false, "Launch Chromium/Edge in --app= window mode when available (desktop mode)")
	browserPathFlag := flag.String("browser", "", "Explicit path to Chromium/Chrome/Edge executable (overrides config.json)")
	ffmpegPathFlag := flag.String("ffmpeg", "", "Explicit path to FFmpeg executable (overrides config.json)")
	configPath := flag.String("config", "", "Path to JSON configuration file")
	hostFlag := flag.String("host", "0.0.0.0", "HTTP listen host/IP (overrides config.json)")
	portFlag := flag.Int("port", 8088, "HTTP listen port (overrides config.json)")
	serveAddr := flag.String("serve", ":8088", "HTTP listen address [host]:port for server mode")
	dataDirFlag := flag.String("datadir", "", "Directory for studio_library.db and user data (overrides config.json)")

	// CLI Processing Flags
	input := flag.String("in", "", "Path to source image for headless CLI processing (optional)")
	outDir := flag.String("outdir", "./dist", "Directory to write output files in CLI mode")
	name := flag.String("name", "", "Custom base name for output files")
	format := flag.String("format", "both", "CLI target format: svg, html, webp, apng, both, or all")
	fps := flag.Int("fps", 24, "Frames per second for rasterized output (webp/apng)")
	preset := flag.String("preset", "ken-burns", "Preset: handheld-drift, film-grain, tilt-shift, chromatic-aberration, motion-blur, exposure-pull, focus-pull, liquid-ripple, perspective-tilt, ken-burns, pan")
	duration := flag.String("duration", "7s", "Animation duration (1s to 60s, e.g. 7s, 14s)")
	loopMode := flag.String("loop", "once", "Playback mode: loop, pingpong, once")

	// Camera Parameters
	cameraMotion := flag.String("motion", "ken-burns", "Camera motion: static, ken-burns, perspective-tilt, handheld-drift")
	startX := flag.Float64("start-x", 50.0, "Focal center X percent (0 to 100)")
	startY := flag.Float64("start-y", 50.0, "Focal center Y percent (0 to 100)")
	endX := flag.Float64("end-x", 60.0, "End focal center X percent")
	endY := flag.Float64("end-y", 40.0, "End focal center Y percent")
	startScale := flag.Float64("start-zoom", 1.0, "Base camera scale (1.0 to 10.0)")
	endScale := flag.Float64("end-zoom", 1.25, "Target camera scale (1.0 to 10.0)")
	startPitch := flag.Float64("start-pitch", 0.0, "Start pitch angle in degrees")
	startYaw := flag.Float64("start-yaw", 0.0, "Start yaw angle in degrees")
	endPitch := flag.Float64("end-pitch", 0.0, "End pitch angle in degrees")
	endYaw := flag.Float64("end-yaw", 0.0, "End yaw angle in degrees")

	// Optical Parameters (Default to neutral/off unless activated by -preset or explicit CLI flag)
	startWave := flag.Float64("start-wave", 0.0, "Start wave displacement strength")
	endWave := flag.Float64("end-wave", 0.0, "End wave displacement strength")
	waveFreq := flag.Float64("wave-freq", 0.02, "Wave frequency / density")
	startBlur := flag.Float64("start-blur", 0.0, "Start blur radius in pixels")
	endBlur := flag.Float64("end-blur", 0.0, "End blur radius in pixels")
	startExposure := flag.Float64("start-exp", 1.0, "Start exposure multiplier")
	endExposure := flag.Float64("end-exp", 1.0, "End exposure multiplier")
	startTemp := flag.Float64("start-temp", 0.0, "Start color temperature")
	endTemp := flag.Float64("end-temp", 0.0, "End color temperature")
	driftSway := flag.Float64("drift-sway", 1.4, "Handheld translation sway percent")
	driftBreathe := flag.Float64("drift-breathe", 1.8, "Handheld breathing scale percent")
	driftRoll := flag.Float64("drift-roll", 0.55, "Handheld micro-tilt roll degrees")

	grainIntensity := flag.Float64("grain-int", 0.0, "Film grain intensity (0.05 to 0.60)")
	grainSize := flag.Float64("grain-size", 0.75, "Film grain size (0.40 to 1.50)")
	gateWeave := flag.Float64("gate-weave", 0.0, "Film gate registration jitter in pixels")
	tiltBlur := flag.Float64("tilt-blur", 0.0, "Tilt-shift blur radius in pixels")
	tiltPos := flag.Float64("tilt-pos", 50.0, "Tilt-shift sharp focal band Y percent")
	tiltBand := flag.Float64("tilt-band", 20.0, "Tilt-shift clear focal band width percent")
	chromaOffset := flag.Float64("chroma-offset", 0.0, "Chromatic aberration fringe offset in pixels")
	chromaAngle := flag.Float64("chroma-angle", 0.0, "Chromatic aberration refraction angle in degrees")
	startMotionBlur := flag.Float64("start-motion-blur", 0.0, "Start motion blur distance in pixels")
	endMotionBlur := flag.Float64("end-motion-blur", 0.0, "End motion blur distance in pixels")
	motionAngle := flag.Float64("motion-angle", 0.0, "Directional motion blur streak angle in degrees")

	// Mitered Frame Flags
	frameStyle := flag.String("frame", "none", "Mitered frame style: none, walnut, gold, matte, obsidian, tiled")
	frameDepth := flag.Float64("frame-depth", 48.0, "Frame moulding depth in pixels (10 to 120)")
	frameShadow := flag.Float64("frame-shadow", 0.55, "Inner aperture drop shadow intensity (0.0 to 1.0)")
	frameSlice := flag.String("frame-slice", "", "Path to custom moulding cross-section slice image (JPEG/PNG)")
	frameSliceWidth := flag.Float64("frame-slice-width", 120.0, "Tiled pattern repeat width in pixels")
	versionFlag := flag.Bool("version", false, "Print application version, protocol, format specifications and exit")
	printConfigFlag := flag.Bool("print-config", false, "Print effective non-secret configuration and resolved paths as JSON, validate access_policy, and exit")
	workflowDiscoverFlag := flag.String("workflow-discover", "", "Stage 22 discovery JSON output: capabilities, schemas, skills, examples, or <skillId>")
	workflowValidateFlag := flag.String("workflow-validate", "", "Stage 22 read-only validation of a workspace directory or master YAML/JSON script")
	workflowInitFlag := flag.String("workflow-init", "", "Initialize a Stage 22 hierarchical workflow workspace directory")
	workflowRunFlag := flag.String("workflow-run", "", "Execute a validated Stage 22 workflow workspace directory")
	workflowRerunFlag := flag.String("workflow-rerun", "", "Selectively rerun a scope in a Stage 22 workflow workspace directory")
	workflowTargetFlag := flag.String("workflow-target", "full", "Target scope for -workflow-run / -workflow-rerun (full, subproject:<id>, stage:<s/t>, task:<s/t/k>, component:<name>)")
	workflowApproveFlag := flag.Bool("workflow-approve", false, "Explicitly approve workflow execution when approvalRequired is true")
	workflowSupersedeFlag := flag.Bool("workflow-supersede", false, "Explicitly authorise superseding an already approved active artifact on rerun")
	workflowOverridesFlag := flag.String("workflow-overrides", "", "Optional JSON object of parameter overrides for targeted rerun")
	workflowHistoryFlag := flag.String("workflow-history", "", "Inspect versioned task execution history for a Stage 22 workspace directory")
	workflowCompareFlag := flag.String("workflow-compare", "", "Compare two preserved task versions: '<taskKey>:<vA>:<vB>' (requires -workflow-root)")
	workflowRestoreFlag := flag.String("workflow-restore", "", "Restore a preserved task version: '<taskKey>:<version>' (requires -workflow-root)")
	workflowDTExportFlag := flag.String("workflow-dt-export", "", "Package a DT-safe SVG file into a deterministic Digital Twin .dtpack archive")
	workflowDTOutFlag := flag.String("workflow-dt-out", "", "Output path for -workflow-dt-export (.dtpack)")
	workflowTokenCreateFlag := flag.String("workflow-token-create", "", "Create a scoped Bearer token for external AI workflow API access (label)")
	workflowScopesFlag := flag.String("workflow-scopes", "", "Comma-separated permission scopes for -workflow-token-create")
	studioUserCreateFlag := flag.String("studio-user-create", "", "Provision a browser Studio user (username)")
	studioUserRoleFlag := flag.String("studio-user-role", "editor", "Role for -studio-user-create: editor or admin")
	studioPasswordEnvFlag := flag.String("studio-password-env", "", "Environment variable holding password for -studio-user-create")
	studioPasswordStdinFlag := flag.Bool("studio-password-stdin", false, "Read password from stdin for -studio-user-create")
	studioUserDeleteFlag := flag.String("studio-user-delete", "", "Delete a provisioned browser Studio user (username)")
	studioUserListFlag := flag.Bool("studio-user-list", false, "List provisioned browser Studio users (without password hashes)")
	workflowMCPFlag := flag.Bool("workflow-mcp", false, "Run the Stage 22/24 JSON-RPC 2.0 MCP stdio server")
	workflowRootFlag := flag.String("workflow-root", "", "Workspace directory or sandbox root for Stage 22/24 CLI / MCP operations")
	workflowImpactFlag := flag.String("workflow-impact", "", "Stage 24 dry-run impact analysis for a workflow workspace directory")
	workflowRecoverFlag := flag.String("workflow-recover", "", "Stage 24 crash-recovery checkpoint reconciliation for a workflow workspace directory")
	workflowResumeFlag := flag.String("workflow-resume", "", "Stage 24 resume an interrupted run by runId (requires -workflow-root)")
	workflowInterruptAfterFlag := flag.Int("workflow-interrupt-after", 0, "Stage 24 optional deterministic pause after N executed tasks (for testing recovery)")
	workflowMaxRetriesFlag := flag.Int("workflow-max-retries", 0, "Stage 24 optional per-task retry count on transient failure (0..5)")
	workflowLibListFlag := flag.Bool("workflow-lib-list", false, "Stage 24 list shared versioned component and theme libraries")
	appletListFlag := flag.Bool("applet-list", false, "List installed compiled Go applets and schemas as JSON and exit")
	appletInvokeFlag := flag.String("applet-invoke", "", "Invoke a registered compiled Go applet by ID and exit")
	appletInstanceFlag := flag.String("applet-instance", "", "Instance name for -applet-invoke (optional)")
	appletParamsFlag := flag.String("applet-params", "", "JSON parameter object for -applet-invoke (optional)")
	appletOutFlag := flag.String("applet-out", "", "Output SVG file path for -applet-invoke (optional)")
	appletSVAOutFlag := flag.String("applet-sva", "", "Output .sva project package path for -applet-invoke (optional)")
	appletDTSafeFlag := flag.Bool("applet-dt-safe", false, "Validate compiled SVG against Digital Twin 0.5.0-rc1 rules in -applet-invoke")
	exportSkillBundleFlag := flag.String("export-skill-bundle", "", "Write the embedded portable Agent Skill ZIP bundle to the given file path and exit")
	initConfigFlag := flag.Bool("init-config", false, "Generate a conservative localhost-only first-run config.json if absent, print setup guidance, and exit")
	smokeTestFlag := flag.Bool("smoke-test", false, "Run the built-in self-contained end-to-end functional smoke test against an ephemeral local instance and exit")
	smokeTestJSONFlag := flag.Bool("smoke-test-json", false, "Output -smoke-test results as JSON")

	flag.Parse()

	// Initialize OS process cleanup protections early for all CLI/Desktop/Server modes (Windows Job Object KILL_ON_JOB_CLOSE)
	_ = appruntime.InitProcessJobObject()

	if *versionFlag {
		fmt.Printf("SVG Animator Studio v%s (commit: %s, built: %s, go: %s)\n", Version, GitCommit, BuildDate, GoVersion)
		fmt.Printf("  Protocol Version:   %s\n", protocol.ProtocolVersion)
		fmt.Printf("  SVA Format Version: %s\n", sva.CurrentFormatVersion)
		fmt.Printf("  Project Schema:     1.2.0\n")
		os.Exit(0)
	}
	if *smokeTestFlag {
		os.Exit(runSmokeTestCLI(*smokeTestJSONFlag))
	}
	if strings.TrimSpace(*exportSkillBundleFlag) != "" {
		outPath := strings.TrimSpace(*exportSkillBundleFlag)
		bundle, err := skills.BuildSkillBundle()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error building embedded skill bundle: %v\n", err)
			os.Exit(1)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating output directory for skill bundle: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(outPath, bundle.ZipBytes, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing skill bundle to %s: %v\n", outPath, err)
			os.Exit(1)
		}
		fmt.Printf("%s  %s\n", bundle.SHA256, outPath)
		os.Exit(0)
	}
	if strings.TrimSpace(*workflowDiscoverFlag) != "" {
		os.Exit(runWorkflowDiscoverCLI(*workflowDiscoverFlag))
	}
	if strings.TrimSpace(*workflowValidateFlag) != "" {
		os.Exit(runWorkflowValidateCLI(*workflowValidateFlag))
	}
	if strings.TrimSpace(*workflowInitFlag) != "" {
		os.Exit(runWorkflowInitCLI(*workflowInitFlag))
	}
	if strings.TrimSpace(*workflowRunFlag) != "" {
		os.Exit(runWorkflowExecuteCLI(*workflowRunFlag, *workflowTargetFlag, *workflowApproveFlag, *workflowSupersedeFlag, *workflowOverridesFlag, *workflowInterruptAfterFlag, *workflowMaxRetriesFlag))
	}
	if strings.TrimSpace(*workflowRerunFlag) != "" {
		os.Exit(runWorkflowExecuteCLI(*workflowRerunFlag, *workflowTargetFlag, *workflowApproveFlag, *workflowSupersedeFlag, *workflowOverridesFlag, *workflowInterruptAfterFlag, *workflowMaxRetriesFlag))
	}
	if strings.TrimSpace(*workflowImpactFlag) != "" {
		os.Exit(runWorkflowImpactCLI(*workflowImpactFlag, *workflowTargetFlag, *workflowOverridesFlag))
	}
	if strings.TrimSpace(*workflowRecoverFlag) != "" {
		os.Exit(runWorkflowRecoverCLI(*workflowRecoverFlag))
	}
	if strings.TrimSpace(*workflowResumeFlag) != "" {
		os.Exit(runWorkflowResumeCLI(*workflowRootFlag, *workflowResumeFlag, *workflowApproveFlag, *workflowSupersedeFlag, *workflowMaxRetriesFlag))
	}
	if *workflowLibListFlag {
		os.Exit(runWorkflowLibListCLI(*workflowRootFlag))
	}
	if *appletListFlag {
		os.Exit(runAppletListCLI())
	}
	if strings.TrimSpace(*appletInvokeFlag) != "" {
		os.Exit(runAppletInvokeCLI(*appletInvokeFlag, *appletInstanceFlag, *appletParamsFlag, *appletOutFlag, *appletSVAOutFlag, *appletDTSafeFlag))
	}
	if strings.TrimSpace(*workflowHistoryFlag) != "" {
		tk := ""
		if *workflowTargetFlag != "full" {
			tk = *workflowTargetFlag
		}
		os.Exit(runWorkflowHistoryCLI(*workflowHistoryFlag, tk))
	}
	if strings.TrimSpace(*workflowCompareFlag) != "" {
		os.Exit(runWorkflowCompareCLI(*workflowRootFlag, *workflowCompareFlag))
	}
	if strings.TrimSpace(*workflowRestoreFlag) != "" {
		os.Exit(runWorkflowRestoreCLI(*workflowRootFlag, *workflowRestoreFlag))
	}
	if strings.TrimSpace(*workflowDTExportFlag) != "" {
		os.Exit(runWorkflowDTExportCLI(*workflowDTExportFlag, *workflowDTOutFlag, ""))
	}
	if strings.TrimSpace(*workflowTokenCreateFlag) != "" {
		os.Exit(runWorkflowTokenCreateCLI(*workflowRootFlag, *configPath, *dataDirFlag, *modeFlag, *workflowTokenCreateFlag, *workflowScopesFlag))
	}
	if strings.TrimSpace(*studioUserCreateFlag) != "" {
		os.Exit(runStudioUserCreateCLI(*workflowRootFlag, *configPath, *dataDirFlag, *modeFlag, *studioUserCreateFlag, *studioUserRoleFlag, *studioPasswordEnvFlag, *studioPasswordStdinFlag))
	}
	if strings.TrimSpace(*studioUserDeleteFlag) != "" {
		os.Exit(runStudioUserDeleteCLI(*workflowRootFlag, *configPath, *dataDirFlag, *modeFlag, *studioUserDeleteFlag))
	}
	if *studioUserListFlag {
		os.Exit(runStudioUserListCLI(*workflowRootFlag, *configPath, *dataDirFlag, *modeFlag))
	}
	if *workflowMCPFlag {
		os.Exit(runWorkflowMCPCLI(*workflowRootFlag))
	}

	// Track which flags were explicitly set by the user on the command line
	explicitFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		explicitFlags[f.Name] = true
	})

	if *input == "" {
		// Determine effective mode: desktop vs server
		mode := strings.ToLower(strings.TrimSpace(*modeFlag))
		if mode == "" || mode == "auto" {
			if envMode := strings.ToLower(strings.TrimSpace(os.Getenv("SVG_ANIMATOR_MODE"))); envMode == "desktop" || envMode == "server" {
				mode = envMode
			} else if explicitFlags["serve"] || explicitFlags["host"] || explicitFlags["port"] {
				mode = "server"
			} else {
				mode = "desktop"
			}
		}
		if mode != "desktop" && mode != "server" {
			fmt.Fprintf(os.Stderr, "Invalid -mode %q: expected auto, desktop, or server\n", *modeFlag)
			os.Exit(1)
		}

		explicitDataDir := ""
		if envDataDir := strings.TrimSpace(os.Getenv("SVG_ANIMATOR_DATA_DIR")); envDataDir != "" {
			explicitDataDir = envDataDir
		}
		if explicitFlags["datadir"] && strings.TrimSpace(*dataDirFlag) != "" {
			explicitDataDir = strings.TrimSpace(*dataDirFlag)
		}

		effectiveConfigPath := strings.TrimSpace(*configPath)
		explicitConfig := explicitFlags["config"] && effectiveConfigPath != ""
		if !explicitConfig {
			if envCfg := strings.TrimSpace(os.Getenv("SVG_ANIMATOR_CONFIG")); envCfg != "" {
				effectiveConfigPath = envCfg
				explicitConfig = true
			}
		}

		paths := appruntime.ResolvePaths(mode, explicitDataDir, effectiveConfigPath)

		if *initConfigFlag {
			targetDataDir := paths.DataDir
			if explicitDataDir != "" {
				if abs, aErr := filepath.Abs(explicitDataDir); aErr == nil {
					targetDataDir = abs
				} else {
					targetDataDir = explicitDataDir
				}
			}
			created, initErr := writeFirstRunConfig(paths.ConfigFile, targetDataDir)
			if initErr != nil {
				fmt.Fprintf(os.Stderr, "Error initializing configuration: %v\n", initErr)
				os.Exit(1)
			}
			if created {
				fmt.Printf("Created conservative first-run configuration: %s\n", paths.ConfigFile)
			} else {
				fmt.Printf("Configuration file already exists (left untouched): %s\n", paths.ConfigFile)
			}
			fmt.Printf("  Persistent Data Dir : %s\n", targetDataDir)
			fmt.Printf("  Default Studio URL  : http://127.0.0.1:8088/\n")
			fmt.Printf("  Access Policy       : localhost_only (conservative default; zero preconfigured credentials)\n")
			fmt.Printf("  Optional AI         : Disabled by default; configure inside Studio only if desired.\n")
			fmt.Printf("  Enable Remote Auth  : svg-animator -config %q -studio-user-create admin -studio-user-role admin -studio-password-stdin\n", paths.ConfigFile)
			return
		}

		cfg, err := loadOrCreateConfig(paths.ConfigFile, paths.DataDir, explicitConfig)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
			os.Exit(1)
		}

		effPolicy, policyErr := web.ValidateAccessPolicy(cfg.AccessPolicy)
		if policyErr != nil {
			fmt.Fprintf(os.Stderr, "Configuration error: %v\n", policyErr)
			os.Exit(1)
		}

		dataDir := resolveEffectiveDataDir(cfg.DataDir, explicitDataDir, paths)
		effectiveCacheDir := resolveEffectiveCacheDir(mode, dataDir, paths)
		paths.CacheDir = effectiveCacheDir
		if strings.TrimSpace(effectiveCacheDir) != "" {
			paths.LockFile = filepath.Join(effectiveCacheDir, "instance.lock")
		}

		if *printConfigFlag {
			bindAddr := "127.0.0.1:0"
			if mode == "server" {
				bindAddr = resolveListenAddr(cfg, explicitFlags, *hostFlag, *portFlag, *serveAddr)
			} else if explicitFlags["port"] && *portFlag > 0 && *portFlag <= 65535 {
				bindAddr = fmt.Sprintf("127.0.0.1:%d", *portFlag)
			}
			summary := buildEffectiveConfigSummary(mode, paths, cfg, effPolicy, bindAddr, dataDir, explicitConfig)
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(summary)
			return
		}

		// Apply browser/FFmpeg dependency overrides (CLI flags > config.json > env > discovery)
		effBrowser := cfg.BrowserPath
		if explicitFlags["browser"] {
			effBrowser = *browserPathFlag
		}
		effFFmpeg := cfg.FFmpegPath
		if explicitFlags["ffmpeg"] {
			effFFmpeg = *ffmpegPathFlag
		}
		appruntime.ConfigureDependencies(effBrowser, effFFmpeg)

		appWindow := cfg.AppWindow
		if explicitFlags["app-window"] {
			appWindow = *appWindowFlag
		}

		// Desktop mode: queue any positional .sva file argument and check single-instance reuse
		if mode == "desktop" {
			for _, arg := range flag.Args() {
				if strings.EqualFold(filepath.Ext(strings.TrimSpace(arg)), ".sva") {
					if qErr := appruntime.QueuePendingOpen(paths.CacheDir, arg); qErr != nil {
						fmt.Fprintf(os.Stderr, "Note: could not queue .sva file %q: %v\n", arg, qErr)
					}
					break
				}
			}

			if existing, alive := appruntime.CheckExistingInstance(paths.LockFile); alive && existing != nil {
				launchURL := fmt.Sprintf("http://127.0.0.1:%d/", existing.Port)
				fmt.Printf("SVG Animator Studio is already running at %s (PID %d). Opening browser...\n", launchURL, existing.PID)
				if *openBrowserFlag {
					if err := appruntime.OpenBrowser(launchURL, appWindow); err != nil {
						fmt.Fprintf(os.Stderr, "Browser launch note: %v\n", err)
					}
				}
				return
			}
		}

		bindAddr := "127.0.0.1:0"
		if mode == "server" {
			bindAddr = resolveListenAddr(cfg, explicitFlags, *hostFlag, *portFlag, *serveAddr)
		} else if explicitFlags["port"] && *portFlag > 0 && *portFlag <= 65535 {
			bindAddr = fmt.Sprintf("127.0.0.1:%d", *portFlag)
		}

		srvCfg := web.ServerConfig{
			BindAddr:      bindAddr,
			DataDir:       dataDir,
			CacheDir:      effectiveCacheDir,
			ConfigPath:    paths.ConfigFile,
			Mode:          mode,
			Version:       Version,
			GitCommit:     GitCommit,
			BuildDate:     BuildDate,
			GoVersion:     GoVersion,
			LockFile:      paths.LockFile,
			OpenBrowser:   mode == "desktop" && *openBrowserFlag,
			AppWindow:     appWindow,
			OutputStorage: cfg.OutputStorage,
			AccessPolicy:  cfg.AccessPolicy,
		}

		if err := web.StartServerWithConfig(srvCfg); err != nil {
			fmt.Fprintf(os.Stderr, "Server failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Apply preset defaults only if the corresponding flag was not explicitly passed
	switch *preset {
	case "handheld-drift":
		if !explicitFlags["motion"] {
			*cameraMotion = "handheld-drift"
		}
	case "perspective-tilt":
		if !explicitFlags["motion"] {
			*cameraMotion = "perspective-tilt"
		}
		if !explicitFlags["start-pitch"] {
			*startPitch = 20.0
		}
	case "focus-pull":
		if !explicitFlags["start-blur"] {
			*startBlur = 18.0
		}
	case "liquid-ripple":
		if !explicitFlags["start-wave"] {
			*startWave = 45.0
		}
	case "film-grain":
		if !explicitFlags["grain-int"] {
			*grainIntensity = 0.22
		}
		if !explicitFlags["gate-weave"] {
			*gateWeave = 1.2
		}
	case "tilt-shift":
		if !explicitFlags["tilt-blur"] {
			*tiltBlur = 16.0
		}
	case "chromatic-aberration":
		if !explicitFlags["chroma-offset"] {
			*chromaOffset = 4.5
		}
	case "motion-blur":
		if !explicitFlags["start-motion-blur"] {
			*startMotionBlur = 24.0
		}
	case "exposure-pull":
		if !explicitFlags["start-exp"] {
			*startExposure = 0.35
		}
		if !explicitFlags["end-exp"] {
			*endExposure = 1.05
		}
		if !explicitFlags["start-temp"] {
			*startTemp = -25.0
		}
		if !explicitFlags["end-temp"] {
			*endTemp = 15.0
		}
	}

	opts := generator.Options{
		InputPath:          *input,
		OutputDir:          *outDir,
		BaseName:           *name,
		Format:             *format,
		FPS:                *fps,
		Preset:             *preset,
		Duration:           *duration,
		LoopMode:           *loopMode,
		CameraMotion:       *cameraMotion,
		StartX:             *startX,
		StartY:             *startY,
		EndX:               *endX,
		EndY:               *endY,
		StartScale:         *startScale,
		EndScale:           *endScale,
		StartPitch:         *startPitch,
		StartYaw:           *startYaw,
		EndPitch:           *endPitch,
		EndYaw:             *endYaw,
		StartWaveScale:     *startWave,
		EndWaveScale:       *endWave,
		WaveFreq:           *waveFreq,
		StartBlur:          *startBlur,
		EndBlur:            *endBlur,
		StartExposure:      *startExposure,
		EndExposure:        *endExposure,
		StartTemp:          *startTemp,
		EndTemp:            *endTemp,
		DriftSway:          *driftSway,
		DriftBreathe:       *driftBreathe,
		DriftRoll:          *driftRoll,
		GrainIntensity:     *grainIntensity,
		GrainSize:          *grainSize,
		GateWeave:          *gateWeave,
		TiltBlur:           *tiltBlur,
		TiltPosition:       *tiltPos,
		TiltBandWidth:      *tiltBand,
		ChromaOffset:       *chromaOffset,
		ChromaAngle:        *chromaAngle,
		StartMotionBlur:    *startMotionBlur,
		EndMotionBlur:      *endMotionBlur,
		MotionAngle:        *motionAngle,
		FrameStyle:         *frameStyle,
		FrameDepth:         *frameDepth,
		FrameShadow:        *frameShadow,
		FrameSlicePath:     *frameSlice,
		FrameMouldingWidth: *frameSliceWidth,
	}

	if err := generator.Run(opts); err != nil {
		fmt.Fprintf(os.Stderr, "CLI processing error: %v\n", err)
		os.Exit(1)
	}
}