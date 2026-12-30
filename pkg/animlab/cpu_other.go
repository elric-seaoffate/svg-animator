//go:build !linux

package animlab

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
)

// BrowserOwnership records how the runner established ownership of a specific Chromium instance.
type BrowserOwnership struct {
	Mode        string `json:"mode"` // "external-cdp-isolated-tree" | "unavailable"
	RootPID     int    `json:"rootPid,omitempty"`
	UserDataDir string `json:"userDataDir,omitempty"`
	CDPPort     int    `json:"cdpPort,omitempty"`
	ClkTck      int    `json:"clkTck,omitempty"`
	Host        string `json:"host,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

func runHostCmd(sshHost, script string) (string, error) {
	return "", fmt.Errorf("process-tree host command sampling is only supported on Linux (current OS: %s)", runtime.GOOS)
}

func parseCDPPort(cdpEndpoint string) int {
	u, err := url.Parse(cdpEndpoint)
	if err != nil || u.Port() == "" {
		return 9222
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil || p <= 0 {
		return 9222
	}
	return p
}

// EstablishBrowserOwnership returns unavailable ownership on non-Linux platforms.
func EstablishBrowserOwnership(_ context.Context, _ string, sshHost string) BrowserOwnership {
	return BrowserOwnership{
		Mode:   "unavailable",
		Host:   sshHost,
		Reason: fmt.Sprintf("Linux /proc process-tree CPU sampling unavailable on %s", runtime.GOOS),
	}
}

// SampleOwnedProcessTreeCPU reports unavailable on non-Linux platforms.
func SampleOwnedProcessTreeCPU(_ BrowserOwnership, _ string) (*float64, int, error) {
	return nil, 0, fmt.Errorf("Linux /proc process-tree CPU sampling unavailable on %s", runtime.GOOS)
}

// CollectHostHardwareInfo reports basic runtime OS/CPU metadata on non-Linux platforms.
func CollectHostHardwareInfo(_ string) map[string]any {
	return map[string]any{
		"targetHostProbe": "unavailable",
		"targetOS":        runtime.GOOS + "/" + runtime.GOARCH,
		"targetCPUCores":  runtime.NumCPU(),
	}
}

func configureLocalBrowserProc(_ *exec.Cmd) {}

func terminateLocalBrowserProc(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()
}
