//go:build windows

package runtime

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	jobOnce   sync.Once
	jobHandle windows.Handle
	jobErr    error
)

// ConfigureSubprocess suppresses console window creation on Windows so child
// FFmpeg and browser probes never flash a Command Prompt window under -H=windowsgui.
func ConfigureSubprocess(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
}

// InitProcessJobObject creates a Windows Job Object with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
// and assigns the current process to it so all application-owned child processes
// (headless Chromium/Edge and FFmpeg) are guaranteed to terminate if this process exits or crashes.
func InitProcessJobObject() error {
	jobOnce.Do(func() {
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			jobErr = fmt.Errorf("CreateJobObject: %w", err)
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
			BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
				LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK,
			},
		}
		if _, err := windows.SetInformationJobObject(
			job,
			windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)),
			uint32(unsafe.Sizeof(info)),
		); err != nil {
			_ = windows.CloseHandle(job)
			jobErr = fmt.Errorf("SetInformationJobObject: %w", err)
			return
		}
		if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
			_ = windows.CloseHandle(job)
			jobErr = fmt.Errorf("AssignProcessToJobObject: %w", err)
			return
		}
		jobHandle = job
	})
	return jobErr
}
