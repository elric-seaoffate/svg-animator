// Package ai implements Stage 21-M1 configurable local and OpenAI-compatible
// AI provider management, OS credential storage, privacy/consent enforcement,
// and the read-only contextual Studio guidance engine.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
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

// isDisallowedAIAddr blocks cloud metadata, link-local, multicast, and unspecified
// IP targets while continuing to permit loopback and RFC1918 LAN Ollama servers.
func isDisallowedAIAddr(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// EndpointOrigin returns the canonical scheme://host:port origin of rawURL for
// detecting endpoint host/scheme changes during configuration updates.
func EndpointOrigin(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

// NewSafeHTTPClient constructs an HTTP client for outbound AI provider requests
// that disables redirects (preventing Bearer token / SSRF redirect leaks) and
// rejects link-local / cloud-metadata / unspecified IP addresses at dial time.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = DefaultTimeoutSec * time.Second
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
				if isDisallowedAIAddr(ip) {
					return nil, fmt.Errorf("AI provider connection to disallowed link-local/metadata IP %s blocked", ip.String())
				}
				return dialer.DialContext(ctx, network, addr)
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ipAddr := range ips {
				if isDisallowedAIAddr(ipAddr.IP) {
					return nil, fmt.Errorf("AI provider host %q resolved to disallowed link-local/metadata IP %s", host, ipAddr.IP.String())
				}
			}
			var lastErr error
			for _, ipAddr := range ips {
				c, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
				if derr == nil {
					return c, nil
				}
				lastErr = derr
			}
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, fmt.Errorf("no routable address for AI provider host %q", host)
		},
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return fmt.Errorf("AI provider HTTP redirects are disabled for security")
		},
	}
}

// ValidateEndpointURL ensures only http:// or https:// URLs with a valid host are accepted
// and blocks link-local / cloud-metadata / unspecified literal IP addresses.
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
	if u.User != nil {
		return fmt.Errorf("endpoint URL must not contain embedded credentials")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return fmt.Errorf("endpoint URL must include a hostname")
	}
	if ip := net.ParseIP(host); ip != nil && isDisallowedAIAddr(ip) {
		return fmt.Errorf("endpoint URL host %q targets a disallowed link-local, metadata, or unspecified IP address", host)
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
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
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
