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
	Path    string `json:"path,omitempty"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	Source  string `json:"source,omitempty"`  // "config", "env", "path", "standard"
	Warning string `json:"warning,omitempty"` // e.g. Snap confinement warning
}

// FFmpegStatus describes the discovered FFmpeg binary and key codecs.
type FFmpegStatus struct {
	Found       bool            `json:"found"`
	Path        string          `json:"path,omitempty"`
	Version     string          `json:"version,omitempty"`
	Source      string          `json:"source,omitempty"` // "config", "env", "side-by-side", "path", "standard"
	Encoders    map[string]bool `json:"encoders,omitempty"`
	InstallHint string          `json:"installHint,omitempty"`
}

// DependencyDiagnostics summarizes external media-export dependencies.
type DependencyDiagnostics struct {
	Browser     BrowserStatus `json:"browser"`
	FFmpeg      FFmpegStatus  `json:"ffmpeg"`
	MediaReady  bool          `json:"mediaReady"`
	InstallHint string        `json:"installHint,omitempty"`
}

var (
	depMu              sync.RWMutex
	configuredBrowser  string
	configuredFFmpeg   string
)

// ConfigureDependencies sets explicit browser/FFmpeg executable paths (from config.json or CLI flags).
func ConfigureDependencies(browserPath, ffmpegPath string) {
	depMu.Lock()
	defer depMu.Unlock()
	configuredBrowser = strings.TrimSpace(browserPath)
	configuredFFmpeg = strings.TrimSpace(ffmpegPath)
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

// DiscoverDependencies probes Chromium/Edge and FFmpeg availability and versions.
func DiscoverDependencies(ctx context.Context) DependencyDiagnostics {
	var diag DependencyDiagnostics

	bPath, bSource := ResolveBrowserPath()
	if bPath != "" {
		diag.Browser = BrowserStatus{
			Found:   true,
			Path:    bPath,
			Name:    filepath.Base(bPath),
			Source:  bSource,
			Version: probeFirstLine(ctx, bPath, "--version"),
		}
		if strings.Contains(bPath, "/snap/") {
			diag.Browser.Warning = "Snap-confined Chromium detected; Snap sandboxing may block temporary render directories. Native Google Chrome or Debian/Ubuntu Chromium is recommended."
		}
	}

	fPath, fSource, fFound := ResolveFFmpegPath()
	if fFound {
		verLine := probeFirstLine(ctx, fPath, "-version")
		if verLine != "" {
			diag.FFmpeg = FFmpegStatus{
				Found:    true,
				Path:     fPath,
				Source:   fSource,
				Version:  verLine,
				Encoders: probeFFmpegEncoders(ctx, fPath),
			}
		} else {
			diag.FFmpeg = FFmpegStatus{
				Found:       false,
				Path:        fPath,
				InstallHint: ffmpegInstallHint(),
			}
		}
	} else {
		diag.FFmpeg = FFmpegStatus{
			Found:       false,
			InstallHint: ffmpegInstallHint(),
		}
	}

	diag.MediaReady = diag.Browser.Found && diag.FFmpeg.Found
	if !diag.MediaReady {
		diag.InstallHint = combinedInstallHint(!diag.Browser.Found, !diag.FFmpeg.Found)
	}
	return diag
}

func checkExecutable(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return p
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
