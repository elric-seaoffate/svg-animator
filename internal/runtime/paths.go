package runtime

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	AppSlug        = "svg-animator"
	AppDisplayName = "SVG Animator Studio"
)

// AppPaths holds the resolved platform-appropriate directories for configuration,
// persistent user data, temporary caches/render workspaces, and logs.
type AppPaths struct {
	Mode            string `json:"mode"` // "desktop" or "server"
	ConfigDir       string `json:"configDir"`
	ConfigFile      string `json:"configFile"`
	DataDir         string `json:"dataDir"`
	CacheDir        string `json:"cacheDir"`
	RenderWorkspace string `json:"renderWorkspace"`
	LogDir          string `json:"logDir"`
	LockFile        string `json:"lockFile"`
	LegacyCWD       bool   `json:"legacyCwd"`
}

// ResolvePaths computes writable directories for the selected runtime mode.
// In server mode, if no explicit datadir is provided and studio_library.db or
// config.json already exists in the current working directory (e.g. Kiwiberry),
// it preserves legacy working-directory layout without migrating user data.
func ResolvePaths(mode, explicitDataDir, explicitConfigPath string) AppPaths {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "server" {
		mode = "desktop"
	}

	cwd, _ := os.Getwd()
	if cwd == "" {
		cwd = "."
	}

	// Preserve existing working-directory deployments in server mode (e.g. Kiwiberry)
	if mode == "server" && strings.TrimSpace(explicitDataDir) == "" {
		if hasLegacyCWDState(cwd) {
			dataDir := absOrKeep(cwd)
			cfgFile := filepath.Join(dataDir, "config.json")
			if strings.TrimSpace(explicitConfigPath) != "" {
				cfgFile = absOrKeep(explicitConfigPath)
			}
			return AppPaths{
				Mode:            mode,
				ConfigDir:       filepath.Dir(cfgFile),
				ConfigFile:      cfgFile,
				DataDir:         dataDir,
				CacheDir:        dataDir,
				RenderWorkspace: filepath.Join(dataDir, "render_workspace"),
				LogDir:          dataDir,
				LockFile:        filepath.Join(dataDir, "instance.lock"),
				LegacyCWD:       true,
			}
		}
	}

	cfgDir, dataDir, cacheDir, logDir := defaultPlatformDirs()

	if strings.TrimSpace(explicitDataDir) != "" {
		dataDir = absOrKeep(explicitDataDir)
		if mode == "server" {
			cacheDir = dataDir
			logDir = dataDir
		}
	}

	cfgFile := filepath.Join(cfgDir, "config.json")
	if strings.TrimSpace(explicitConfigPath) != "" {
		cfgFile = absOrKeep(explicitConfigPath)
		cfgDir = filepath.Dir(cfgFile)
	}

	return AppPaths{
		Mode:            mode,
		ConfigDir:       cfgDir,
		ConfigFile:      cfgFile,
		DataDir:         dataDir,
		CacheDir:        cacheDir,
		RenderWorkspace: filepath.Join(cacheDir, "render_workspace"),
		LogDir:          logDir,
		LockFile:        filepath.Join(cacheDir, "instance.lock"),
		LegacyCWD:       false,
	}
}

func hasLegacyCWDState(cwd string) bool {
	if _, err := os.Stat(filepath.Join(cwd, "studio_library.db")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(cwd, "config.json")); err == nil {
		return true
	}
	return false
}

func defaultPlatformDirs() (configDir, dataDir, cacheDir, logDir string) {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		appData := strings.TrimSpace(os.Getenv("APPDATA"))
		if appData == "" && home != "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if localAppData == "" && home != "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		configDir = filepath.Join(appData, AppDisplayName)
		dataDir = filepath.Join(localAppData, AppDisplayName)
		cacheDir = filepath.Join(dataDir, "cache")
		logDir = filepath.Join(dataDir, "logs")
		return
	}

	if runtime.GOOS == "darwin" {
		configDir = filepath.Join(home, "Library", "Application Support", AppDisplayName)
		dataDir = configDir
		cacheDir = filepath.Join(home, "Library", "Caches", AppDisplayName)
		logDir = filepath.Join(home, "Library", "Logs", AppDisplayName)
		return
	}

	// Linux / Unix XDG Base Directory Specification
	xdgConfig := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if xdgConfig == "" && home != "" {
		xdgConfig = filepath.Join(home, ".config")
	}
	xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if xdgData == "" && home != "" {
		xdgData = filepath.Join(home, ".local", "share")
	}
	xdgCache := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME"))
	if xdgCache == "" && home != "" {
		xdgCache = filepath.Join(home, ".cache")
	}
	xdgState := strings.TrimSpace(os.Getenv("XDG_STATE_HOME"))
	if xdgState == "" && home != "" {
		xdgState = filepath.Join(home, ".local", "state")
	}

	configDir = filepath.Join(xdgConfig, AppSlug)
	dataDir = filepath.Join(xdgData, AppSlug)
	cacheDir = filepath.Join(xdgCache, AppSlug)
	logDir = filepath.Join(xdgState, AppSlug)
	return
}

func absOrKeep(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// BuildFileURL converts an absolute local filesystem path (Unix or Windows,
// including spaces and Unicode characters) into an RFC 8089 file:/// URI.
func BuildFileURL(absPath string) string {
	// Normalize both backslashes and forward slashes so cross-platform tests work consistently.
	slashPath := strings.ReplaceAll(absPath, "\\", "/")
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	u := &url.URL{
		Scheme: "file",
		Path:   slashPath,
	}
	return u.String()
}

// MatchesFileURL compares a browser request URL against an expected local file:/// URL,
// tolerating percent-encoding and case differences on Windows drive letters.
func MatchesFileURL(reqURL, expectedFileURL string) bool {
	if reqURL == expectedFileURL {
		return true
	}
	uReq, err1 := url.Parse(reqURL)
	uExp, err2 := url.Parse(expectedFileURL)
	if err1 != nil || err2 != nil {
		return false
	}
	if !strings.EqualFold(uReq.Scheme, "file") || !strings.EqualFold(uExp.Scheme, "file") {
		return false
	}
	// Reject non-empty file:// hosts (prevents Windows UNC file://attacker/... bypasses)
	if uReq.Host != "" || uExp.Host != "" || uReq.RawQuery != "" || uReq.Fragment != "" {
		return false
	}
	p1 := strings.TrimPrefix(uReq.Path, "/")
	p2 := strings.TrimPrefix(uExp.Path, "/")
	if runtime.GOOS == "windows" {
		return strings.EqualFold(p1, p2)
	}
	return p1 == p2
}

func isWindowsDrivePath(p string) bool {
	return len(p) >= 2 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) && p[1] == ':'
}

// BuildSQLiteDSN constructs a properly URI-encoded SQLite DSN that handles
// spaces, Unicode, '#', '?', relative paths, and Windows drive letters/backslashes safely
// per SQLite's RFC 8089 file:/// URI specification.
func BuildSQLiteDSN(dbPath string) string {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed != "" && !filepath.IsAbs(trimmed) && !strings.HasPrefix(trimmed, "/") && !isWindowsDrivePath(trimmed) {
		if abs, err := filepath.Abs(trimmed); err == nil {
			trimmed = abs
		}
	}
	slashPath := strings.ReplaceAll(trimmed, "\\", "/")
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	u := &url.URL{
		Scheme: "file",
		Path:   slashPath,
	}
	q := u.Query()
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	u.RawQuery = q.Encode()
	return u.String()
}
