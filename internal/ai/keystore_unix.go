//go:build !windows

package ai

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type unixCredentialStore struct {
	configDir     string
	hasSecretTool bool
}

// NewCredentialStore prefers libsecret (secret-tool) when available on Linux desktop
// sessions and falls back to a strict 0600 per-user key file outside any project directory.
func NewCredentialStore(configDir string) CredentialStore {
	_, err := exec.LookPath("secret-tool")
	return &unixCredentialStore{
		configDir:     configDir,
		hasSecretTool: err == nil && strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")) != "",
	}
}

func (s *unixCredentialStore) BackendName() string {
	if s.hasSecretTool {
		return "linux_libsecret"
	}
	return "user_config_file_0600"
}

func (s *unixCredentialStore) fallbackPath() string {
	return filepath.Join(s.configDir, "ai_credentials.key")
}

func (s *unixCredentialStore) GetAPIKey() (string, error) {
	if s.hasSecretTool {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "secret-tool", "lookup", "service", credentialTargetName, "account", "default").Output()
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
	}
	if strings.TrimSpace(s.configDir) == "" {
		return "", nil
	}
	raw, err := os.ReadFile(s.fallbackPath())
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func (s *unixCredentialStore) SetAPIKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return s.DeleteAPIKey()
	}
	if s.hasSecretTool {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "secret-tool", "store", "--label=SVG Animator Studio AI API Key", "service", credentialTargetName, "account", "default")
		cmd.Stdin = bytes.NewBufferString(key)
		if err := cmd.Run(); err == nil {
			_ = os.Remove(s.fallbackPath())
			return nil
		}
	}
	if err := os.MkdirAll(s.configDir, 0700); err != nil {
		return err
	}
	return os.WriteFile(s.fallbackPath(), []byte(key), 0600)
}

func (s *unixCredentialStore) DeleteAPIKey() error {
	var keyringErr error
	if s.hasSecretTool {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		// C-SEC-06: Only succeed if secret-tool clear succeeds OR confirms no entry existed;
		// fail closed on D-Bus timeout/locked keyring so SEC-001 never saves a new endpoint with a stale key.
		if err := exec.CommandContext(ctx, "secret-tool", "clear", "service", credentialTargetName, "account", "default").Run(); err != nil {
			checkCtx, checkCancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer checkCancel()
			out, lookupErr := exec.CommandContext(checkCtx, "secret-tool", "lookup", "service", credentialTargetName, "account", "default").Output()
			if lookupErr == nil && strings.TrimSpace(string(out)) != "" {
				keyringErr = fmt.Errorf("failed to clear existing API key from secret-tool keyring: %w", err)
			} else if ctx.Err() != nil {
				keyringErr = fmt.Errorf("secret-tool keyring clear timed out: %w", ctx.Err())
			}
		}
	}
	if strings.TrimSpace(s.configDir) != "" {
		err := os.Remove(s.fallbackPath())
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return keyringErr
}
