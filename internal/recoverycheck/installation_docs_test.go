package recoverycheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var expectedInstallDocs = []string{
	"README.md",
	"LINUX-SERVER.md",
	"LINUX-DESKTOP.md",
	"WINDOWS-INSTALLER.md",
	"WINDOWS-PORTABLE.md",
	"FIRST-RUN.md",
	"CONFIGURATION-AND-SECURITY.md",
	"UPGRADE-AND-BACKUP.md",
	"UNINSTALL.md",
	"TROUBLESHOOTING.md",
	"PACKAGE-MANIFEST.md",
	"INSTALLATION-TEST-REPORT.md",
}

var rePrivateHostLeak = regexp.MustCompile(`(?i)(blackgrape|kiwiberry|hazelnut|raisin|quince|elderberry|echo4svg\.seaoffate\.net|e3animator\.seaoffate\.net|/home/nigel|192\.168\.100\.|192\.168\.111\.)`)
var reRelativeMdLink = regexp.MustCompile(`\[[^\]]+\]\((\./[^)#]+|\.\./[^)#]+)\)`)
var reGoFlagDecl = regexp.MustCompile(`flag\.(?:String|Int|Bool|Float64)\("([a-zA-Z0-9-]+)"`)
var reDocCLIFlag = regexp.MustCompile(`(?:svg-animator(?:-console\.exe)?)\s+[^\n]*`)
var reSingleDashFlag = regexp.MustCompile(`(?:^|\s)--?([a-z][a-z0-9-]+)(?:[=\s]|$)`)

func TestStage35C_InstallationManualCompletenessLinksAndHygiene(t *testing.T) {
	root := repoRoot(t)
	installDir := filepath.Join(root, "docs", "installation")

	for _, name := range expectedInstallDocs {
		p := filepath.Join(installDir, name)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("missing required installation manual file %s: %v", p, err)
		}
		txt := string(raw)
		if len(strings.TrimSpace(txt)) < 100 {
			t.Errorf("installation manual file %s is unexpectedly short (%d bytes)", name, len(txt))
		}
		if m := rePrivateHostLeak.FindString(txt); m != "" {
			t.Errorf("public installation doc %s contains forbidden private lab reference %q", name, m)
		}
		for _, match := range reRelativeMdLink.FindAllStringSubmatch(txt, -1) {
			rel := match[1]
			target := filepath.Clean(filepath.Join(installDir, rel))
			if _, statErr := os.Stat(target); statErr != nil {
				t.Errorf("broken relative link in docs/installation/%s: %q -> %s (%v)", name, rel, target, statErr)
			}
		}
	}
}

func TestStage35C_InstallationDocsCLIFlagsMatchMainGo(t *testing.T) {
	root := repoRoot(t)
	mainSrc, err := os.ReadFile(filepath.Join(root, "cmd", "svg-animator", "main.go"))
	if err != nil {
		t.Fatalf("read cmd/svg-animator/main.go: %v", err)
	}
	knownFlags := map[string]bool{}
	for _, m := range reGoFlagDecl.FindAllStringSubmatch(string(mainSrc), -1) {
		knownFlags[m[1]] = true
	}
	if len(knownFlags) < 20 {
		t.Fatalf("expected >= 20 declared CLI flags in cmd/svg-animator/main.go, found %d", len(knownFlags))
	}

	reLineCont := regexp.MustCompile(`(?m)[\\` + "`" + `]\r?\n\s*`)
	installDir := filepath.Join(root, "docs", "installation")
	for _, name := range expectedInstallDocs {
		raw, err := os.ReadFile(filepath.Join(installDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		joined := reLineCont.ReplaceAllString(string(raw), " ")
		for _, cmdLine := range reDocCLIFlag.FindAllString(joined, -1) {
			// Stop scanning a line if it pipes/chains into another command or prose parenthesis
			if idx := strings.IndexAny(cmdLine, "|;)"); idx != -1 {
				cmdLine = cmdLine[:idx]
			}
			for _, fm := range reSingleDashFlag.FindAllStringSubmatch(cmdLine, -1) {
				flagName := fm[1]
				// Ignore common prose/placeholder words that aren't svg-animator flags (like version placeholders in filenames)
				if flagName == "version" || flagName == "mode" || knownFlags[flagName] {
					continue
				}
				// Ignore non-flag hyphenated file/path/argument tokens (e.g. "server-rack-status", "svg-animator")
				if strings.HasPrefix(cmdLine, "svg-animator-"+flagName) ||
					strings.Contains(cmdLine, "/"+flagName) ||
					strings.Contains(cmdLine, `\`+flagName) ||
					strings.Contains(cmdLine, "svg-animator_"+flagName) {
					continue
				}
				t.Errorf("docs/installation/%s references unrecognized svg-animator flag -%s in line: %q", name, flagName, strings.TrimSpace(cmdLine))
			}
		}
	}
}

func TestStage35C_PackageManifestMatchesBuildScriptsAndInstallers(t *testing.T) {
	root := repoRoot(t)
	manifestRaw, err := os.ReadFile(filepath.Join(root, "docs", "installation", "PACKAGE-MANIFEST.md"))
	if err != nil {
		t.Fatalf("read PACKAGE-MANIFEST.md: %v", err)
	}
	manifest := string(manifestRaw)

	buildShRaw, err := os.ReadFile(filepath.Join(root, "scripts", "build-release.sh"))
	if err != nil {
		t.Fatalf("read scripts/build-release.sh: %v", err)
	}
	buildSh := string(buildShRaw)

	buildPsRaw, err := os.ReadFile(filepath.Join(root, "scripts", "build-windows-installer.ps1"))
	if err != nil {
		t.Fatalf("read scripts/build-windows-installer.ps1: %v", err)
	}
	buildPs := string(buildPsRaw)

	issRaw, err := os.ReadFile(filepath.Join(root, "packaging", "windows", "svg-animator.iss"))
	if err != nil {
		t.Fatalf("read packaging/windows/svg-animator.iss: %v", err)
	}
	iss := string(issRaw)

	// Verify every documented Linux/Windows artifact pattern corresponds to real build output templates
	linuxChecks := []struct {
		docToken   string
		scriptExpr string
	}{
		{"svg-animator_<version>_linux_amd64.tar.gz", "svg-animator_${VERSION}_linux_${goarch}.tar.gz"},
		{"svg-animator_<version>_linux_desktop_amd64.tar.gz", "svg-animator_${VERSION}_linux_desktop_${goarch}.tar.gz"},
		{"svg-animator_<version>_amd64.deb", "svg-animator_${VERSION}_${debarch}.deb"},
		{"svg-animator-skill-<version>.zip", "svg-animator-skill-${VERSION}.zip"},
		{"BUILD-METADATA.json", "BUILD-METADATA.json"},
		{"SHA256SUMS.txt", "SHA256SUMS.txt"},
	}
	for _, c := range linuxChecks {
		if !strings.Contains(manifest, c.docToken) {
			t.Errorf("PACKAGE-MANIFEST.md missing documented artifact %q", c.docToken)
		}
		if !strings.Contains(buildSh, c.scriptExpr) {
			t.Errorf("scripts/build-release.sh missing output template %q for %q", c.scriptExpr, c.docToken)
		}
	}

	winChecks := []struct {
		docToken string
		psExpr   string
	}{
		{"SVG-Animator-Studio-<version>-setup-x64.exe", "SVG-Animator-Studio-$Version-setup-x64.exe"},
		{"svg-animator_<version>_windows_amd64.zip", "svg-animator_${Version}_windows_amd64.zip"},
		{"sva-remote.exe", "sva-remote.exe"},
		{"svg-animator-skill-<version>.zip", "svg-animator-skill-$Version.zip"},
	}
	for _, c := range winChecks {
		if !strings.Contains(manifest, c.docToken) {
			t.Errorf("PACKAGE-MANIFEST.md missing documented Windows artifact %q", c.docToken)
		}
		if !strings.Contains(buildPs, c.psExpr) {
			t.Errorf("scripts/build-windows-installer.ps1 missing output template %q for %q", c.psExpr, c.docToken)
		}
	}

	// Verify Inno Setup [Files] includes binaries, notices, deployment guide, and docs/installation
	for _, requiredIss := range []string{
		`{#AppExeName}`,
		`{#AppConsoleExeName}`,
		`bin\sva-remote.exe`,
		`THIRD_PARTY_NOTICES.md`,
		`Windows_Binary_Deployment_Guide.md`,
		`docs\installation\*.md`,
	} {
		if !strings.Contains(iss, requiredIss) {
			t.Errorf("packaging/windows/svg-animator.iss missing expected file entry %q", requiredIss)
		}
	}

	// Verify systemd units contain no invalid POSIX ${VAR:-default} shell expansion
	for _, unitName := range []string{"svg-animator.service", "svg-animator@.service"} {
		uRaw, err := os.ReadFile(filepath.Join(root, "packaging", "linux", unitName))
		if err != nil {
			t.Fatalf("read packaging/linux/%s: %v", unitName, err)
		}
		if strings.Contains(string(uRaw), ":-") {
			t.Errorf("packaging/linux/%s contains unsupported POSIX shell fallback syntax ':-'", unitName)
		}
	}

	// Verify desktop launchers use %f (local file path) and have valid required fields
	for _, deskName := range []string{"svg-animator.desktop", "svg-animator-desktop.desktop"} {
		dRaw, err := os.ReadFile(filepath.Join(root, "packaging", "linux", deskName))
		if err != nil {
			t.Fatalf("read packaging/linux/%s: %v", deskName, err)
		}
		dTxt := string(dRaw)
		if strings.Contains(dTxt, "%u") {
			t.Errorf("packaging/linux/%s still uses %%u instead of %%f", deskName)
		}
		for _, key := range []string{"[Desktop Entry]", "Exec=", "Icon=", "MimeType=application/x-svg-animator-sva;"} {
			if !strings.Contains(dTxt, key) {
				t.Errorf("packaging/linux/%s missing required desktop entry key %q", deskName, key)
			}
		}
	}
}
