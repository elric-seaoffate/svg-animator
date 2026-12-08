// Package ai implements Stage 21-M1 configurable local and OpenAI-compatible
// AI provider management, OS credential storage, privacy/consent enforcement,
// and the read-only contextual Studio guidance engine.
package ai

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	ProviderDisabled         = "disabled"
	ProviderLocalOllama      = "local_ollama"
	ProviderOpenAICompatible = "openai_compatible"

	DefaultLocalEndpoint = "http://127.0.0.1:11434/v1"
	DefaultTimeoutSec    = 30
	MinTimeoutSec        = 5
	MaxTimeoutSec        = 120
)

// ProviderConfig holds user AI settings stored strictly outside .sva project files
// and SQLite databases (in the per-user OS config directory). API keys are NEVER
// stored in this struct or serialized to ai_config.json.
type ProviderConfig struct {
	Enabled              bool   `json:"enabled"`
	ProviderType         string `json:"providerType"` // "disabled", "local_ollama", "openai_compatible"
	EndpointURL          string `json:"endpointUrl"`
	Model                string `json:"model"`
	RemoteConsentGranted bool   `json:"remoteConsentGranted"`
	AllowContextSharing  bool   `json:"allowContextSharing"`
	TimeoutSeconds       int    `json:"timeoutSeconds"`
}

// DefaultConfig returns a completely offline, AI-disabled default configuration.
func DefaultConfig() ProviderConfig {
	return ProviderConfig{
		Enabled:              false,
		ProviderType:         ProviderDisabled,
		EndpointURL:          DefaultLocalEndpoint,
		Model:                "",
		RemoteConsentGranted: false,
		AllowContextSharing:  false,
		TimeoutSeconds:       DefaultTimeoutSec,
	}
}

// Normalize clamps fields to safe ranges and validates provider type.
func (c *ProviderConfig) Normalize() {
	c.ProviderType = strings.TrimSpace(strings.ToLower(c.ProviderType))
	switch c.ProviderType {
	case ProviderDisabled, ProviderLocalOllama, ProviderOpenAICompatible:
	default:
		c.ProviderType = ProviderDisabled
	}
	c.EndpointURL = strings.TrimRight(strings.TrimSpace(c.EndpointURL), "/")
	if c.EndpointURL == "" && c.ProviderType == ProviderLocalOllama {
		c.EndpointURL = DefaultLocalEndpoint
	}
	c.Model = strings.TrimSpace(c.Model)
	if c.TimeoutSeconds < MinTimeoutSec {
		c.TimeoutSeconds = DefaultTimeoutSec
	}
	if c.TimeoutSeconds > MaxTimeoutSec {
		c.TimeoutSeconds = MaxTimeoutSec
	}
	if c.ProviderType == ProviderDisabled {
		c.Enabled = false
	}
}

// ValidateEndpointURL ensures only http:// or https:// URLs with a valid host are accepted.
func ValidateEndpointURL(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return fmt.Errorf("endpoint URL is required when AI provider is enabled")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid endpoint URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported endpoint URL scheme %q (only http and https are allowed)", u.Scheme)
	}
	if strings.TrimSpace(u.Hostname()) == "" {
		return fmt.Errorf("endpoint URL must include a hostname")
	}
	return nil
}

// IsRemoteEndpoint reports true when rawURL targets a non-loopback host,
// requiring explicit user consent before transmitting project context.
func IsRemoteEndpoint(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "localhost" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return false
	}
	return true
}

// LoadConfig reads ai_config.json from configDir, returning DefaultConfig if absent.
func LoadConfig(configDir string) ProviderConfig {
	cfg := DefaultConfig()
	if strings.TrimSpace(configDir) == "" {
		return cfg
	}
	path := filepath.Join(configDir, "ai_config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	cfg.Normalize()
	return cfg
}

// SaveConfig writes ai_config.json with restrictive 0600 permissions inside configDir.
func SaveConfig(configDir string, cfg ProviderConfig) error {
	cfg.Normalize()
	if cfg.Enabled {
		if err := ValidateEndpointURL(cfg.EndpointURL); err != nil {
			return err
		}
	}
	if strings.TrimSpace(configDir) == "" {
		return fmt.Errorf("config directory is empty")
	}
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(configDir, "ai_config.json"), data, 0600)
}
