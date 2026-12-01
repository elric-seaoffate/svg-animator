package runtime

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// InstanceLock represents the active desktop instance metadata stored in instance.lock.
// No authentication tokens or secrets are ever stored in this file.
type InstanceLock struct {
	PID       int    `json:"pid"`
	Port      int    `json:"port"`
	Mode      string `json:"mode"`
	StartedAt string `json:"startedAt"`
}

// CheckExistingInstance reads lockPath and probes /api/system/health on 127.0.0.1:<port>.
// If an active desktop instance responds, it returns (lock, true).
// If the lock is missing, malformed, or unresponsive (stale after crash), it removes the stale lock and returns (nil, false).
func CheckExistingInstance(lockPath string) (*InstanceLock, bool) {
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return nil, false
	}
	var lock InstanceLock
	if err := json.Unmarshal(raw, &lock); err != nil || lock.Port <= 0 || lock.Port > 65535 {
		_ = os.Remove(lockPath)
		return nil, false
	}

	if ProbeHealth(lock.Port, 500*time.Millisecond) {
		return &lock, true
	}

	// Stale lock file from an interrupted or crashed process: clean up safely.
	_ = os.Remove(lockPath)
	return nil, false
}

// ProbeHealth checks whether a local SVG Animator Studio instance is responding on 127.0.0.1:<port>.
func ProbeHealth(port int, timeout time.Duration) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/system/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var body struct {
		Status string `json:"status"`
		App    string `json:"app"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false
	}
	return body.Status == "ok" && body.App == AppSlug
}

// WriteInstanceLock atomically writes the active instance metadata to lockPath.
func WriteInstanceLock(lockPath string, port int, mode string) error {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0755); err != nil {
		return err
	}
	lock := InstanceLock{
		PID:       os.Getpid(),
		Port:      port,
		Mode:      mode,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := fmt.Sprintf("%s.tmp.%d", lockPath, os.Getpid())
	if err := os.WriteFile(tmpPath, append(data, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(tmpPath, lockPath)
}

// RemoveInstanceLock removes lockPath only if it belongs to the current PID.
func RemoveInstanceLock(lockPath string) {
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return
	}
	var lock InstanceLock
	if err := json.Unmarshal(raw, &lock); err == nil && lock.PID == os.Getpid() {
		_ = os.Remove(lockPath)
	}
}
