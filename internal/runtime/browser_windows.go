//go:build windows

package runtime

import (
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modShell32       = windows.NewLazySystemDLL("shell32.dll")
	procShellExecute = modShell32.NewProc("ShellExecuteW")
)

const (
	swShowNormal = 1
)

// OpenBrowser launches targetURL in the user's browser on Windows 10/11.
// Uses ShellExecuteW("open", url) so the default browser opens visibly in the
// foreground without a console flash and without binding the user's browser to
// our headless-export Job Object.
func OpenBrowser(targetURL string, appWindow bool) error {
	u, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("refusing to open non-http(s) URL: %q", targetURL)
	}
	cleanURL := u.String()

	if appWindow {
		if bPath, _ := ResolveBrowserPath(); bPath != "" {
			cmd := exec.Command(bPath, "--app="+cleanURL)
			cmd.SysProcAttr = &syscall.SysProcAttr{
				CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB,
			}
			if err := cmd.Start(); err == nil {
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
	}

	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(cleanURL)
	if err != nil {
		return err
	}
	r, _, callErr := procShellExecute.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		0,
		uintptr(swShowNormal),
	)
	// ShellExecuteW returns > 32 on success.
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW failed (code %d): %v", r, callErr)
	}
	return nil
}
