//go:build !windows

package runtime

import "os/exec"

// ConfigureSubprocess is a no-op on non-Windows platforms.
func ConfigureSubprocess(cmd *exec.Cmd) {}

// InitProcessJobObject is a no-op on non-Windows platforms.
func InitProcessJobObject() error { return nil }
