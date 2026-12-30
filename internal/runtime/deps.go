package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// BrowserStatus describes the discovered Chromium-compatible headless browser.
type BrowserStatus struct {
	Found   bool   `json:"found"`
	Status  string `json:"status"`            // "installed", "missing", "unsupported", "detection_failed"
	Path    string `json:"path,omitempty"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	Source  string `json:"source,omitempty"`  // "config", "env", "path", "standard"
	Reason  string `json:"reason,omitempty"`
	Warning string `json:"warning,omitempty"` // e.g. Snap confinement warning
}

// FFmpegStatus describes the discovered FFmpeg binary and key codecs.
type FFmpegStatus struct {
	Found       bool            `json:"found"`
	Status      string          `json:"status"` // "installed", "missing", "unsupported", "detection_failed"
	Path        string          `json:"path,omitempty"`
	Version     string          `json:"version,omitempty"`
	Source      string          `json:"source,omitempty"` // "config", "env", "side-by-side", "path", "winget", "standard"
	Reason      string          `json:"reason,omitempty"`
	Encoders    map[string]bool `json:"encoders,omitempty"`
	InstallHint string          `json:"installHint,omitempty"`
}

// ExportCapability describes whether a specific media export format is available at runtime.
type ExportCapability struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// ExportCapabilities reports per-format runtime availability derived strictly from detected dependencies.
type ExportCapabilities struct {
	MP4          ExportCapability `json:"mp4"`
	AnimatedWebP ExportCapability `json:"animatedWebp"`
	APNG         ExportCapability `json:"apng"`
	DraftPreview ExportCapability `json:"draftPreview"`
	Presentation ExportCapability `json:"presentation"`
}

// DependencyDiagnostics summarizes external media-export dependencies and derived export capabilities.
type DependencyDiagnostics struct {
	Browser      BrowserStatus      `json:"browser"`
	FFmpeg       FFmpegStatus       `json:"ffmpeg"`
	MediaReady   bool               `json:"mediaReady"`
	Capabilities ExportCapabilities `json:"capabilities"`
	InstallHint  string             `json:"installHint,omitempty"`
}

type depProbeFlight struct {
	key  string
	done chan struct{}
	res  DependencyDiagnostics
}

var (
	depMu             sync.RWMutex
	configuredBrowser string
	configuredFFmpeg  string

	depCacheMu     sync.Mutex
	depCacheVal    DependencyDiagnostics
	depCacheKey    string
	depCacheExpiry time.Time
	depInFlight    *depProbeFlight
)

// ConfigureDependencies sets explicit browser/FFmpeg executable paths (from config.json or CLI flags).
func ConfigureDependencies(browserPath, ffmpegPath string) {
	depMu.Lock()
	configuredBrowser = strings.TrimSpace(browserPath)
	configuredFFmpeg = strings.TrimSpace(ffmpegPath)
	depMu.Unlock()

	depCacheMu.Lock()
	depCacheExpiry = time.Time{}
	depCacheKey = ""
	depCacheMu.Unlock()
}

// ResolveBrowserPath returns the best available Chromium-compatible executable path (or empty string if none found).
func ResolveBrowserPath() (path string, source string) {
	depMu.RLock()
	cfgBrowser := configuredBrowser
	depMu.RUnlock()

	if cfgBrowser != "" {
		if resolved := checkExecutable(cfgBrowser); resolved != "" {
			return resolved, "config"
		}
	}
	if envBrowser := strings.TrimSpace(os.Getenv("SVG_ANIMATOR_BROWSER")); envBrowser != "" {
		if strings.EqualFold(envBrowser, "none") || strings.EqualFold(envBrowser, "disabled") {
			return "", ""
		}
		if resolved := checkExecutable(envBrowser); resolved != "" {
			return resolved, "env"
		}
	}

	var pathCandidates []string
	var stdCandidates []string

	switch runtime.GOOS {
	case "windows":
		pathCandidates = []string{"chrome.exe", "msedge.exe", "brave.exe", "chromium.exe"}
		pf := os.Getenv("ProgramFiles")
		pf86 := os.Getenv("ProgramFiles(x86)")
		localApp := os.Getenv("LOCALAPPDATA")
		for _, base := range []string{pf, pf86, localApp} {
			if base == "" {
				continue
			}
			stdCandidates = append(stdCandidates,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			)
		}
	case "darwin":
		stdCandidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
	default:
		pathCandidates = []string{
			"google-chrome-stable",
			"google-chrome",
			"chromium",
			"chromium-browser",
			"brave-browser",
			"microsoft-edge",
		}
		stdCandidates = []string{
			"/usr/bin/google-chrome-stable",
			"/usr/bin/google-chrome",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/usr/bin/brave-browser",
		}
	}

	for _, name := range pathCandidates {
		if p, err := exec.LookPath(name); err == nil && p != "" {
			return p, "path"
		}
	}
	for _, p := range stdCandidates {
		if resolved := checkExecutable(p); resolved != "" {
			return resolved, "standard"
		}
	}
	return "", ""
}

// ResolveFFmpegPath returns the best available FFmpeg executable path (or "ffmpeg" fallback if none found).
func ResolveFFmpegPath() (path string, source string, found bool) {
	depMu.RLock()
	cfgFFmpeg := configuredFFmpeg
	depMu.RUnlock()

	if cfgFFmpeg != "" {
		if resolved := checkExecutable(cfgFFmpeg); resolved != "" {
			return resolved, "config", true
		}
	}
	if envFFmpeg := strings.TrimSpace(os.Getenv("SVG_ANIMATOR_FFMPEG")); envFFmpeg != "" {
		if strings.EqualFold(envFFmpeg, "none") || strings.EqualFold(envFFmpeg, "disabled") {
			return "ffmpeg", "", false
		}
		if resolved := checkExecutable(envFFmpeg); resolved != "" {
			return resolved, "env", true
		}
	}

	// Check side-by-side <exe-dir>/bin/ffmpeg(.exe) and <exe-dir>/ffmpeg(.exe)
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		exeDir := filepath.Dir(exePath)
		binName := "ffmpeg"
		if runtime.GOOS == "windows" {
			binName = "ffmpeg.exe"
		}
		for _, candidate := range []string{
			filepath.Join(exeDir, "bin", binName),
			filepath.Join(exeDir, binName),
		} {
			if resolved := checkExecutable(candidate); resolved != "" {
				return resolved, "side-by-side", true
			}
		}
	}

	if p, err := exec.LookPath("ffmpeg"); err == nil && p != "" {
		return p, "path", true
	}

	if runtime.GOOS == "windows" {
		localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		pf := strings.TrimSpace(os.Getenv("ProgramFiles"))
		if wingetPath := findWinGetFFmpeg(localApp, pf); wingetPath != "" {
			return wingetPath, "winget", true
		}
		var winFallbacks []string
		winFallbacks = append(winFallbacks, `C:\ffmpeg\bin\ffmpeg.exe`)
		if pf != "" {
			winFallbacks = append(winFallbacks, filepath.Join(pf, "ffmpeg", "bin", "ffmpeg.exe"))
		}
		if pd := strings.TrimSpace(os.Getenv("ProgramData")); pd != "" {
			winFallbacks = append(winFallbacks, filepath.Join(pd, "chocolatey", "bin", "ffmpeg.exe"))
		}
		for _, candidate := range winFallbacks {
			if resolved := checkExecutable(candidate); resolved != "" {
				return resolved, "standard", true
			}
		}
	}

	return "ffmpeg", "", false
}

// findWinGetFFmpeg locates ffmpeg.exe installed by WinGet (Gyan.FFmpeg) in either
// per-user (%LOCALAPPDATA%\Microsoft\WinGet) or machine-scope (%ProgramFiles%\WinGet)
// locations, even before the current process's PATH has been refreshed or rebooted.
func findWinGetFFmpeg(localAppData, programFiles string) string {
	var roots []string
	if strings.TrimSpace(localAppData) != "" {
		roots = append(roots, filepath.Join(localAppData, "Microsoft", "WinGet"))
	}
	if strings.TrimSpace(programFiles) != "" {
		roots = append(roots, filepath.Join(programFiles, "WinGet"))
	}
	for _, root := range roots {
		linkPath := filepath.Join(root, "Links", "ffmpeg.exe")
		if resolved := checkExecutable(linkPath); resolved != "" {
			return resolved
		}
		pkgRoot := filepath.Join(root, "Packages")
		patterns := []string{
			filepath.Join(pkgRoot, "Gyan.FFmpeg_*", "*", "bin", "ffmpeg.exe"),
			filepath.Join(pkgRoot, "Gyan.FFmpeg_*", "bin", "ffmpeg.exe"),
			filepath.Join(pkgRoot, "Gyan.FFmpeg_*", "ffmpeg.exe"),
		}
		for _, pat := range patterns {
			matches, err := filepath.Glob(pat)
			if err != nil {
				continue
			}
			for _, m := range matches {
				if resolved := checkExecutable(m); resolved != "" {
					return resolved
				}
			}
		}
	}
	return ""
}

func cloneDependencyDiagnostics(d DependencyDiagnostics) DependencyDiagnostics {
	cp := d
	if d.FFmpeg.Encoders != nil {
		cp.FFmpeg.Encoders = make(map[string]bool, len(d.FFmpeg.Encoders))
		for k, v := range d.FFmpeg.Encoders {
			cp.FFmpeg.Encoders[k] = v
		}
	}
	return cp
}

// DiscoverDependencies probes Chromium/Edge and FFmpeg availability and versions,
// and computes per-format export capabilities strictly from verified runtime capabilities.
// Results are cached for 30 seconds (keyed by configured/env overrides and PATH) so
// unauthenticated diagnostic endpoints cannot trigger repeated subprocess storms.
func DiscoverDependencies(ctx context.Context) DependencyDiagnostics {
	depMu.RLock()
	cfgB, cfgF := configuredBrowser, configuredFFmpeg
	depMu.RUnlock()
	cacheKey := cfgB + "|" + cfgF + "|" + os.Getenv("SVG_ANIMATOR_BROWSER") + "|" + os.Getenv("SVG_ANIMATOR_FFMPEG") + "|" + os.Getenv("PATH")

	now := time.Now()
	depCacheMu.Lock()
	if now.Before(depCacheExpiry) && depCacheKey == cacheKey {
		cached := cloneDependencyDiagnostics(depCacheVal)
		depCacheMu.Unlock()
		return cached
	}
	// ADV-B-02: Detached-context singleflight so waiting callers respect ctx.Done() and
	// aborted client connections cannot repeatedly starve cache population under a global mutex.
	if depInFlight != nil && depInFlight.key == cacheKey {
		flight := depInFlight
		depCacheMu.Unlock()
		select {
		case <-ctx.Done():
			return DependencyDiagnostics{}
		case <-flight.done:
			return cloneDependencyDiagnostics(flight.res)
		}
	}
	flight := &depProbeFlight{
		key:  cacheKey,
		done: make(chan struct{}),
	}
	depInFlight = flight
	depCacheMu.Unlock()

	go func() {
		probeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		diag := runDependencyProbe(probeCtx)
		flight.res = diag

		depCacheMu.Lock()
		depCacheVal = cloneDependencyDiagnostics(diag)
		depCacheKey = cacheKey
		depCacheExpiry = time.Now().Add(30 * time.Second)
		if depInFlight == flight {
			depInFlight = nil
		}
		close(flight.done)
		depCacheMu.Unlock()
	}()

	select {
	case <-ctx.Done():
		return DependencyDiagnostics{}
	case <-flight.done:
		return cloneDependencyDiagnostics(flight.res)
	}
}

func runDependencyProbe(ctx context.Context) DependencyDiagnostics {
	var diag DependencyDiagnostics

	bPath, bSource := ResolveBrowserPath()
	if bPath != "" {
		diag.Browser = BrowserStatus{
			Found:   true,
			Status:  "installed",
			Path:    bPath,
			Name:    filepath.Base(bPath),
			Source:  bSource,
			Version: probeFirstLine(ctx, bPath, "--version"),
		}
		if strings.Contains(bPath, "/snap/") {
			diag.Browser.Warning = "Snap-confined Chromium detected; Snap sandboxing may block temporary render directories. Native Google Chrome or Debian/Ubuntu Chromium is recommended."
		}
	} else {
		diag.Browser = BrowserStatus{
			Found:  false,
			Status: "missing",
			Reason: "No compatible Chrome, Microsoft Edge, Brave, or Chromium executable was detected.",
		}
	}

	fPath, fSource, fFound := ResolveFFmpegPath()
	if fFound {
		verLine := probeFirstLine(ctx, fPath, "-version")
		if verLine != "" {
			encs := probeFFmpegEncoders(ctx, fPath)
			diag.FFmpeg = FFmpegStatus{
				Found:    true,
				Status:   "installed",
				Path:     fPath,
				Source:   fSource,
				Version:  verLine,
				Encoders: encs,
			}
			if !encs["libx264"] && !encs["libwebp"] && !encs["apng"] {
				diag.FFmpeg.Status = "unsupported"
				diag.FFmpeg.Reason = "FFmpeg was found, but none of the required encoders (libx264, libwebp, apng) are enabled in this build."
			}
		} else {
			diag.FFmpeg = FFmpegStatus{
				Found:       false,
				Status:      "detection_failed",
				Path:        fPath,
				Reason:      "An FFmpeg binary was found, but running 'ffmpeg -version' failed.",
				InstallHint: ffmpegInstallHint(),
			}
		}
	} else {
		diag.FFmpeg = FFmpegStatus{
			Found:       false,
			Status:      "missing",
			Reason:      "FFmpeg is not installed or cannot be detected.",
			InstallHint: ffmpegInstallHint(),
		}
	}

	diag.Capabilities = EvaluateExportCapabilities(diag.Browser, diag.FFmpeg)
	diag.MediaReady = diag.Capabilities.MP4.Available || diag.Capabilities.AnimatedWebP.Available || diag.Capabilities.APNG.Available
	if !diag.Browser.Found || !diag.FFmpeg.Found {
		diag.InstallHint = combinedInstallHint(!diag.Browser.Found, !diag.FFmpeg.Found)
	}
	return diag
}

// EvaluateExportCapabilities calculates per-format export availability strictly from
// actual runtime browser and FFmpeg capabilities (never from installer checkboxes).
func EvaluateExportCapabilities(browser BrowserStatus, ffmpeg FFmpegStatus) ExportCapabilities {
	check := func(encoder string, label string) ExportCapability {
		if !browser.Found && !ffmpeg.Found {
			return ExportCapability{
				Available: false,
				Reason:    "Media export is unavailable because neither a compatible rendering browser nor FFmpeg is installed.",
			}
		}
		if !browser.Found {
			return ExportCapability{
				Available: false,
				Reason:    "Media export is unavailable because a compatible rendering browser is not installed.",
			}
		}
		if !ffmpeg.Found {
			return ExportCapability{
				Available: false,
				Reason:    "Media export is unavailable because FFmpeg is not installed or cannot be detected.",
			}
		}
		if encoder != "" && (ffmpeg.Encoders == nil || !ffmpeg.Encoders[encoder]) {
			return ExportCapability{
				Available: false,
				Reason:    label + " export is unavailable because the installed FFmpeg build does not support the required '" + encoder + "' encoder.",
			}
		}
		return ExportCapability{Available: true}
	}

	mp4Cap := check("libx264", "MP4 / MPEG")
	webpCap := check("libwebp", "Animated WebP")
	apngCap := check("apng", "APNG")
	return ExportCapabilities{
		MP4:          mp4Cap,
		AnimatedWebP: webpCap,
		APNG:         apngCap,
		DraftPreview: mp4Cap,
		Presentation: mp4Cap,
	}
}

// CanExport returns whether the requested /api/export format is supported by the
// currently discovered runtime dependencies, along with an actionable reason when not.
func (d DependencyDiagnostics) CanExport(format string) (bool, string) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "mp4", "mpeg", "draft", "presentation":
		return d.Capabilities.MP4.Available, d.Capabilities.MP4.Reason
	case "webp":
		return d.Capabilities.AnimatedWebP.Available, d.Capabilities.AnimatedWebP.Reason
	case "png":
		if d.Browser.Found {
			return true, ""
		}
		return false, "Single-frame PNG rasterization requires a compatible headless Chromium/Chrome/Edge browser."
	case "apng":
		return d.Capabilities.APNG.Available, d.Capabilities.APNG.Reason
	case "both":
		if !d.Capabilities.AnimatedWebP.Available {
			return false, d.Capabilities.AnimatedWebP.Reason
		}
		if !d.Capabilities.APNG.Available {
			return false, d.Capabilities.APNG.Reason
		}
		return true, ""
	case "all":
		if !d.Capabilities.MP4.Available {
			return false, d.Capabilities.MP4.Reason
		}
		if !d.Capabilities.AnimatedWebP.Available {
			return false, d.Capabilities.AnimatedWebP.Reason
		}
		if !d.Capabilities.APNG.Available {
			return false, d.Capabilities.APNG.Reason
		}
		return true, ""
	default:
		return d.MediaReady, d.InstallHint
	}
}

func checkExecutable(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	// D-MED-05: Only os.Stat explicit paths (containing a separator), and verify the Unix execute bit
	// so bare command names never accidentally match a non-executable regular file in CWD.
	if filepath.IsAbs(p) || strings.ContainsAny(p, `/\`) {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			if runtime.GOOS == "windows" || info.Mode()&0o111 != 0 {
				return p
			}
		}
		return ""
	}
	if lp, err := exec.LookPath(p); err == nil {
		return lp
	}
	return ""
}

func probeFirstLine(parent context.Context, bin string, arg string) string {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, arg)
	ConfigureSubprocess(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0])
	}
	return ""
}

func probeFFmpegEncoders(parent context.Context, ffmpegBin string) map[string]bool {
	res := map[string]bool{
		"libx264": false,
		"libwebp": false,
		"apng":    false,
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegBin, "-hide_banner", "-encoders")
	ConfigureSubprocess(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return res
	}
	text := string(out)
	for enc := range res {
		if strings.Contains(text, " "+enc+" ") || strings.Contains(text, " "+enc+"\n") {
			res[enc] = true
		}
	}
	return res
}

func ffmpegInstallHint() string {
	switch runtime.GOOS {
	case "windows":
		return "Install FFmpeg via: winget install --exact --id Gyan.FFmpeg (or place ffmpeg.exe in the application's bin\\ folder)"
	case "darwin":
		return "Install FFmpeg via Homebrew: brew install ffmpeg"
	default:
		return "Install FFmpeg via your package manager, e.g.: sudo apt install ffmpeg"
	}
}

func combinedInstallHint(needBrowser, needFFmpeg bool) string {
	var parts []string
	if needBrowser {
		switch runtime.GOOS {
		case "windows":
			parts = append(parts, "Install Google Chrome or Microsoft Edge")
		default:
			parts = append(parts, "Install Google Chrome or native Chromium (avoid Snap Chromium)")
		}
	}
	if needFFmpeg {
		parts = append(parts, ffmpegInstallHint())
	}
	return strings.Join(parts, "; ")
}
