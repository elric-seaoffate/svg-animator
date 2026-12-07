package runtime

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

func TestBuildFileURLAndMatching(t *testing.T) {
	cases := []struct {
		name     string
		inPath   string
		expected string
	}{
		{
			name:     "unix simple",
			inPath:   "/tmp/render/scene.html",
			expected: "file:///tmp/render/scene.html",
		},
		{
			name:     "unix spaces and unicode",
			inPath:   "/tmp/My Projects/café #1/scene.html",
			expected: "file:///tmp/My%20Projects/caf%C3%A9%20%231/scene.html",
		},
		{
			name:     "windows drive with spaces and unicode",
			inPath:   `C:\Users\Alice Smith\AppData\Local\SVG Animator Studio\café.html`,
			expected: "file:///C:/Users/Alice%20Smith/AppData/Local/SVG%20Animator%20Studio/caf%C3%A9.html",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildFileURL(tc.inPath)
			if got != tc.expected {
				t.Fatalf("BuildFileURL(%q) = %q, want %q", tc.inPath, got, tc.expected)
			}
			if !MatchesFileURL(got, tc.expected) {
				t.Fatalf("MatchesFileURL(%q, %q) = false, want true", got, tc.expected)
			}
			if MatchesFileURL("https://example.com/evil", tc.expected) {
				t.Fatalf("MatchesFileURL must reject non-file URLs")
			}
		})
	}
}

func TestBuildSQLiteDSN(t *testing.T) {
	p := filepath.Join("/tmp", "My Projects #1", "café?test", "studio_library.db")
	dsn := BuildSQLiteDSN(p)
	if !strings.HasPrefix(dsn, "file:///") {
		t.Fatalf("expected file:/// prefix for Unix path, got %q", dsn)
	}
	if !strings.Contains(dsn, "%231") || !strings.Contains(dsn, "%3Ftest") {
		t.Fatalf("expected # and ? to be percent-encoded in path, got %q", dsn)
	}
	if !strings.Contains(dsn, "journal_mode") || !strings.Contains(dsn, "busy_timeout") {
		t.Fatalf("expected pragmas in DSN, got %q", dsn)
	}

	winPath := `C:\Users\Elric\AppData\Local\Local Data (2026) #1 café\SVG Animator Studio\studio_library.db`
	winDSN := BuildSQLiteDSN(winPath)
	if !strings.HasPrefix(winDSN, "file:///C:/Users/Elric/") {
		t.Fatalf("expected RFC 8089 file:///C:/ prefix for Windows drive path, got %q", winDSN)
	}
	if !strings.Contains(winDSN, "%231") {
		t.Fatalf("expected # to be percent-encoded in Windows DSN, got %q", winDSN)
	}
}

func TestResolvePathsLegacyServerAndDesktop(t *testing.T) {
	tmp := t.TempDir()
	// Create legacy studio_library.db in tmp
	if err := os.WriteFile(filepath.Join(tmp, "studio_library.db"), []byte{}, 0644); err != nil {
		t.Fatal(err)
	}
	origWD, _ := os.Getwd()
	defer os.Chdir(origWD)
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}

	srvPaths := ResolvePaths("server", "", "")
	if !srvPaths.LegacyCWD || srvPaths.DataDir != tmp {
		t.Fatalf("expected legacy CWD preservation in server mode, got %+v", srvPaths)
	}

	// Desktop mode should use platform dirs (APPDATA/LOCALAPPDATA on Windows, XDG on Linux), not CWD
	if goruntime.GOOS == "windows" {
		winLocal := filepath.Join(tmp, "win_local")
		winRoam := filepath.Join(tmp, "win_roam")
		t.Setenv("LOCALAPPDATA", winLocal)
		t.Setenv("APPDATA", winRoam)

		deskPaths := ResolvePaths("desktop", "", "")
		if deskPaths.LegacyCWD {
			t.Fatalf("desktop mode should not use legacy CWD")
		}
		if !strings.HasPrefix(deskPaths.DataDir, winLocal) {
			t.Fatalf("expected LOCALAPPDATA in desktop mode on Windows, got %q", deskPaths.DataDir)
		}
		if !strings.HasPrefix(deskPaths.ConfigDir, winRoam) {
			t.Fatalf("expected APPDATA in desktop mode on Windows, got %q", deskPaths.ConfigDir)
		}
	} else {
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "xdg_cfg"))
		t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "xdg_data"))
		t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "xdg_cache"))
		t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "xdg_state"))

		deskPaths := ResolvePaths("desktop", "", "")
		if deskPaths.LegacyCWD {
			t.Fatalf("desktop mode should not use legacy CWD")
		}
		if !strings.HasPrefix(deskPaths.DataDir, filepath.Join(tmp, "xdg_data")) {
			t.Fatalf("expected XDG_DATA_HOME in desktop mode, got %q", deskPaths.DataDir)
		}
		if !strings.HasPrefix(deskPaths.ConfigDir, filepath.Join(tmp, "xdg_cfg")) {
			t.Fatalf("expected XDG_CONFIG_HOME in desktop mode, got %q", deskPaths.ConfigDir)
		}
	}
}

func TestInstanceLockAndStaleRecovery(t *testing.T) {
	tmp := t.TempDir()
	lockPath := filepath.Join(tmp, "instance.lock")

	// 1. Stale lock pointing to an unused port must be cleaned up safely
	if err := WriteInstanceLock(lockPath, 1, "desktop"); err != nil {
		t.Fatal(err)
	}
	if lock, alive := CheckExistingInstance(lockPath); alive || lock != nil {
		t.Fatalf("expected stale lock to be recovered, got alive=%v lock=%+v", alive, lock)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("expected stale lock file to be deleted")
	}

	// 2. Live health endpoint must be detected as active
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/api/system/health", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "app": AppSlug})
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	if err := WriteInstanceLock(lockPath, port, "desktop"); err != nil {
		t.Fatal(err)
	}
	lock, alive := CheckExistingInstance(lockPath)
	if !alive || lock == nil || lock.Port != port {
		t.Fatalf("expected active instance on port %d, got alive=%v lock=%+v", port, alive, lock)
	}

	RemoveInstanceLock(lockPath)
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("expected RemoveInstanceLock to delete own PID lock")
	}
}

func TestDiscoverDependenciesDoesNotFailWhenMissing(t *testing.T) {
	ConfigureDependencies("", "")
	t.Setenv("SVG_ANIMATOR_BROWSER", "")
	t.Setenv("SVG_ANIMATOR_FFMPEG", "")
	diag := DiscoverDependencies(context.Background())
	// Regardless of host tools, DiscoverDependencies must return structured diagnostics safely
	if !diag.MediaReady && diag.InstallHint == "" {
		t.Fatalf("expected install hint when media dependencies are absent")
	}
}

func TestPendingOpenSVAQueueAndRejectNonSVA(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "cache dir (1) café")
	projDir := filepath.Join(tmp, "Projects (2026) #1 café")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	svaFile := filepath.Join(projDir, "demo diagram.sva")
	if err := os.WriteFile(svaFile, []byte("PK\x03\x04dummy"), 0644); err != nil {
		t.Fatal(err)
	}
	txtFile := filepath.Join(projDir, "secret.txt")
	if err := os.WriteFile(txtFile, []byte("nope"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := QueuePendingOpen(cacheDir, txtFile); err == nil {
		t.Fatalf("expected QueuePendingOpen to reject non-.sva files")
	}
	if err := QueuePendingOpen(cacheDir, svaFile); err != nil {
		t.Fatalf("QueuePendingOpen failed: %v", err)
	}
	got, err := ConsumePendingOpen(cacheDir)
	if err != nil || got != svaFile {
		t.Fatalf("ConsumePendingOpen = (%q, %v), want (%q, nil)", got, err, svaFile)
	}
	// Second consume must be empty
	got2, err2 := ConsumePendingOpen(cacheDir)
	if err2 != nil || got2 != "" {
		t.Fatalf("expected second ConsumePendingOpen to return empty, got (%q, %v)", got2, err2)
	}
}

func TestFindWinGetFFmpegDiscovery(t *testing.T) {
	// 1. Per-user package-tree discovery (works immediately after WinGet install without PATH refresh/reboot)
	localApp1 := t.TempDir()
	pkgBin := filepath.Join(localApp1, "Microsoft", "WinGet", "Packages", "Gyan.FFmpeg_Microsoft.Winget.Source_8wekyb3d8bbwe", "ffmpeg-9.1-full_build", "bin")
	if err := os.MkdirAll(pkgBin, 0755); err != nil {
		t.Fatal(err)
	}
	pkgFFmpeg := filepath.Join(pkgBin, "ffmpeg.exe")
	if err := os.WriteFile(pkgFFmpeg, []byte("stub"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := findWinGetFFmpeg(localApp1, ""); got != pkgFFmpeg {
		t.Fatalf("findWinGetFFmpeg(pkg tree) = %q, want %q", got, pkgFFmpeg)
	}

	// 2. WinGet\Links shim discovery takes priority when present
	linksDir := filepath.Join(localApp1, "Microsoft", "WinGet", "Links")
	if err := os.MkdirAll(linksDir, 0755); err != nil {
		t.Fatal(err)
	}
	linkFFmpeg := filepath.Join(linksDir, "ffmpeg.exe")
	if err := os.WriteFile(linkFFmpeg, []byte("stub"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := findWinGetFFmpeg(localApp1, ""); got != linkFFmpeg {
		t.Fatalf("findWinGetFFmpeg(links) = %q, want %q", got, linkFFmpeg)
	}

	// 3. Machine-scope ProgramFiles\WinGet fallback when per-user tree is absent
	pfDir := t.TempDir()
	machineBin := filepath.Join(pfDir, "WinGet", "Packages", "Gyan.FFmpeg_Microsoft.Winget.Source_8wekyb3d8bbwe", "ffmpeg-9.1-full_build", "bin")
	if err := os.MkdirAll(machineBin, 0755); err != nil {
		t.Fatal(err)
	}
	machineFFmpeg := filepath.Join(machineBin, "ffmpeg.exe")
	if err := os.WriteFile(machineFFmpeg, []byte("stub"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := findWinGetFFmpeg(t.TempDir(), pfDir); got != machineFFmpeg {
		t.Fatalf("findWinGetFFmpeg(machine scope) = %q, want %q", got, machineFFmpeg)
	}
}

func TestEvaluateExportCapabilitiesFourCombinations(t *testing.T) {
	fullEncoders := map[string]bool{"libx264": true, "libwebp": true, "apng": true}

	// 1. Both missing
	cNone := EvaluateExportCapabilities(BrowserStatus{Found: false, Status: "missing"}, FFmpegStatus{Found: false, Status: "missing"})
	if cNone.MP4.Available || cNone.AnimatedWebP.Available || cNone.APNG.Available || cNone.DraftPreview.Available || cNone.Presentation.Available {
		t.Fatalf("expected all media exports unavailable when both deps missing: %+v", cNone)
	}
	if !strings.Contains(cNone.MP4.Reason, "neither") {
		t.Fatalf("expected combined missing reason, got %q", cNone.MP4.Reason)
	}

	// 2. FFmpeg present, browser missing
	cFFOnly := EvaluateExportCapabilities(BrowserStatus{Found: false, Status: "missing"}, FFmpegStatus{Found: true, Status: "installed", Encoders: fullEncoders})
	if cFFOnly.MP4.Available || cFFOnly.AnimatedWebP.Available || cFFOnly.APNG.Available {
		t.Fatalf("expected all browser-dependent exports unavailable when browser missing: %+v", cFFOnly)
	}
	if !strings.Contains(cFFOnly.MP4.Reason, "rendering browser") {
		t.Fatalf("expected missing browser reason, got %q", cFFOnly.MP4.Reason)
	}

	// 3. Browser present, FFmpeg missing
	cBrOnly := EvaluateExportCapabilities(BrowserStatus{Found: true, Status: "installed"}, FFmpegStatus{Found: false, Status: "missing"})
	if cBrOnly.MP4.Available || cBrOnly.AnimatedWebP.Available || cBrOnly.APNG.Available {
		t.Fatalf("expected all FFmpeg-dependent exports unavailable when FFmpeg missing: %+v", cBrOnly)
	}
	if !strings.Contains(cBrOnly.MP4.Reason, "FFmpeg") {
		t.Fatalf("expected missing FFmpeg reason, got %q", cBrOnly.MP4.Reason)
	}

	// 4. Both present with partial encoder support (only apng)
	cPartial := EvaluateExportCapabilities(BrowserStatus{Found: true, Status: "installed"}, FFmpegStatus{Found: true, Status: "installed", Encoders: map[string]bool{"libx264": false, "libwebp": false, "apng": true}})
	if cPartial.MP4.Available || cPartial.AnimatedWebP.Available || !cPartial.APNG.Available {
		t.Fatalf("expected only APNG available for partial encoder build: %+v", cPartial)
	}

	// 5. Both present with full encoder support
	cAll := EvaluateExportCapabilities(BrowserStatus{Found: true, Status: "installed"}, FFmpegStatus{Found: true, Status: "installed", Encoders: fullEncoders})
	if !cAll.MP4.Available || !cAll.AnimatedWebP.Available || !cAll.APNG.Available || !cAll.DraftPreview.Available || !cAll.Presentation.Available {
		t.Fatalf("expected all exports available when both deps present: %+v", cAll)
	}
	diag := DependencyDiagnostics{Browser: BrowserStatus{Found: true}, FFmpeg: FFmpegStatus{Found: true, Encoders: fullEncoders}, Capabilities: cAll, MediaReady: true}
	for _, fmtName := range []string{"mp4", "webp", "apng", "both", "all", "draft", "presentation"} {
		if ok, reason := diag.CanExport(fmtName); !ok {
			t.Fatalf("CanExport(%q) = false (%s), want true", fmtName, reason)
		}
	}
}

func TestDiscoverDependenciesMissingOverrides(t *testing.T) {
	ConfigureDependencies("", "")
	t.Setenv("SVG_ANIMATOR_BROWSER", "none")
	t.Setenv("SVG_ANIMATOR_FFMPEG", "none")
	diag := DiscoverDependencies(context.Background())
	if diag.Browser.Found || diag.Browser.Status != "missing" {
		t.Fatalf("expected browser missing, got %+v", diag.Browser)
	}
	if diag.FFmpeg.Found || diag.FFmpeg.Status != "missing" {
		t.Fatalf("expected ffmpeg missing, got %+v", diag.FFmpeg)
	}
	if diag.MediaReady || diag.Capabilities.MP4.Available {
		t.Fatalf("expected mediaReady=false and MP4 unavailable, got %+v", diag)
	}
	if ok, _ := diag.CanExport("mp4"); ok {
		t.Fatalf("expected CanExport(mp4)=false when deps missing")
	}
}
