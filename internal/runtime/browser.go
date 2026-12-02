package runtime

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
)

// OpenBrowser launches targetURL in the user's browser using safe argument arrays (never a shell string).
// If appWindow is true and a Chromium-compatible browser is available, it launches in --app=<url> mode,
// falling back to the system default browser if unavailable.
func OpenBrowser(targetURL string, appWindow bool) error {
	u, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("refusing to open non-http(s) URL: %q", targetURL)
	}
	cleanURL := u.String()

	if appWindow {
		if bPath, _ := ResolveBrowserPath(); bPath != "" {
			cmd := exec.Command(bPath, "--app="+cleanURL)
			ConfigureSubprocess(cmd)
			if err := cmd.Start(); err == nil {
				return nil
			}
		}
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", cleanURL)
	case "darwin":
		cmd = exec.Command("open", cleanURL)
	default:
		if xdg, err := exec.LookPath("xdg-open"); err == nil && xdg != "" {
			cmd = exec.Command(xdg, cleanURL)
		} else if bPath, _ := ResolveBrowserPath(); bPath != "" {
			cmd = exec.Command(bPath, cleanURL)
		} else {
			return fmt.Errorf("no browser launcher (xdg-open or Chromium) found; open %s manually", cleanURL)
		}
	}
	ConfigureSubprocess(cmd)
	return cmd.Start()
}
