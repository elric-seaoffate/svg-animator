package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	appai "gitea.seaoffate.net/blackgrape/svg-animator/internal/ai"
	engineai "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
)

var aiConfigMu sync.RWMutex

func resolveAIConfigDir(cfg ServerConfig) string {
	if strings.TrimSpace(cfg.ConfigPath) != "" {
		return filepath.Dir(cfg.ConfigPath)
	}
	if strings.TrimSpace(cfg.DataDir) != "" {
		return cfg.DataDir
	}
	return "."
}

func registerAIRoutes(mux *http.ServeMux, cfg ServerConfig) {
	registerAIRoutesWithLimiter(mux, cfg, nil)
}

func registerAIRoutesWithLimiter(mux *http.ServeMux, cfg ServerConfig, rl *APIRateLimiter) {
	configDir := resolveAIConfigDir(cfg)
	credStore := appai.NewCredentialStore(configDir)

	mux.HandleFunc("/api/ai/config", func(w http.ResponseWriter, r *http.Request) {
		if rl != nil && !rl.enforceHTTP(w, r) {
			return
		}
		switch r.Method {
		case http.MethodGet:
			aiConfigMu.RLock()
			pcfg := appai.LoadConfig(configDir)
			key, _ := credStore.GetAPIKey()
			aiConfigMu.RUnlock()
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"enabled":              pcfg.Enabled,
				"providerType":         pcfg.ProviderType,
				"endpointUrl":          pcfg.EndpointURL,
				"model":                pcfg.Model,
				"remoteConsentGranted": pcfg.RemoteConsentGranted,
				"allowContextSharing":  pcfg.AllowContextSharing,
				"timeoutSeconds":       pcfg.TimeoutSeconds,
				"hasApiKey":            strings.TrimSpace(key) != "",
				"isRemoteEndpoint":     appai.IsRemoteEndpoint(pcfg.EndpointURL),
				"credentialBackend":    credStore.BackendName(),
				"offlineAvailable":     true,
				"schemaVersion":        engineai.SchemaVersion,
			})

		case http.MethodPost:
			if !checkSameOrigin(r) {
				http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
			var req struct {
				Enabled              bool   `json:"enabled"`
				ProviderType         string `json:"providerType"`
				EndpointURL          string `json:"endpointUrl"`
				Model                string `json:"model"`
				RemoteConsentGranted bool   `json:"remoteConsentGranted"`
				AllowContextSharing  bool   `json:"allowContextSharing"`
				TimeoutSeconds       int    `json:"timeoutSeconds"`
				APIKey               string `json:"apiKey,omitempty"`
				ClearAPIKey          bool   `json:"clearApiKey,omitempty"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeDecodeError(w, err)
				return
			}

			pcfg := appai.ProviderConfig{
				Enabled:              req.Enabled,
				ProviderType:         req.ProviderType,
				EndpointURL:          req.EndpointURL,
				Model:                req.Model,
				RemoteConsentGranted: req.RemoteConsentGranted,
				AllowContextSharing:  req.AllowContextSharing,
				TimeoutSeconds:       req.TimeoutSeconds,
			}

			aiConfigMu.Lock()
			prevCfg := appai.LoadConfig(configDir)

			// Validate candidate config BEFORE mutating/clearing the stored API key so an invalid URL cannot wipe a working credential (C-19)
			pcfg.Normalize()
			if pcfg.Enabled {
				if err := appai.ValidateEndpointURL(pcfg.EndpointURL); err != nil {
					aiConfigMu.Unlock()
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
					return
				}
			}

			// SEC-001: If the configured endpoint origin (scheme://host:port) changed and the caller
			// did not explicitly supply a new API key, clear any previously stored API key BEFORE saving
			// the new endpoint so an endpoint substitution cannot exfiltrate credentials to a different host.
			prevOrigin := appai.EndpointOrigin(prevCfg.EndpointURL)
			newOrigin := appai.EndpointOrigin(pcfg.EndpointURL)
			endpointChanged := prevOrigin != "" && newOrigin != prevOrigin

			if req.ClearAPIKey || (endpointChanged && strings.TrimSpace(req.APIKey) == "") {
				if err := credStore.DeleteAPIKey(); err != nil {
					aiConfigMu.Unlock()
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusInternalServerError)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to clear stored API key: " + err.Error()})
					return
				}
			}

			if err := appai.SaveConfig(configDir, pcfg); err != nil {
				aiConfigMu.Unlock()
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}

			if !req.ClearAPIKey && strings.TrimSpace(req.APIKey) != "" {
				if err := credStore.SetAPIKey(req.APIKey); err != nil {
					aiConfigMu.Unlock()
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusInternalServerError)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to store API key: " + err.Error()})
					return
				}
			}
			key, _ := credStore.GetAPIKey()
			aiConfigMu.Unlock()
			pcfg.Normalize()
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":               "saved",
				"enabled":              pcfg.Enabled,
				"providerType":         pcfg.ProviderType,
				"endpointUrl":          pcfg.EndpointURL,
				"model":                pcfg.Model,
				"remoteConsentGranted": pcfg.RemoteConsentGranted,
				"allowContextSharing":  pcfg.AllowContextSharing,
				"timeoutSeconds":       pcfg.TimeoutSeconds,
				"hasApiKey":            strings.TrimSpace(key) != "",
				"isRemoteEndpoint":     appai.IsRemoteEndpoint(pcfg.EndpointURL),
				"credentialBackend":    credStore.BackendName(),
			})

		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/ai/guidance", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if rl != nil && !rl.enforceHTTP(w, r) {
			return
		}
		if !checkSameOrigin(r) {
			http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
		var req appai.GuidanceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeDecodeError(w, err)
			return
		}
		if strings.TrimSpace(req.Question) == "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "question is required"})
			return
		}

		aiConfigMu.RLock()
		pcfg := appai.LoadConfig(configDir)
		var apiKey string
		if pcfg.Enabled && pcfg.ProviderType != appai.ProviderDisabled {
			apiKey, _ = credStore.GetAPIKey()
		}
		aiConfigMu.RUnlock()

		// Offline-first fallback when AI is disabled or unconfigured
		if !pcfg.Enabled || pcfg.ProviderType == appai.ProviderDisabled {
			resp := appai.OfflineStudioGuidance(req.Question)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		provider := &appai.OpenAICompatibleProvider{
			Config: pcfg,
			APIKey: apiKey,
		}
		resp, err := provider.AskGuidance(r.Context(), req)
		if err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			if errors.Is(err, appai.ErrRemoteConsentRequired) {
				w.WriteHeader(http.StatusPreconditionRequired)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":           err.Error(),
					"consentRequired": true,
				})
				return
			}
			w.WriteHeader(http.StatusBadGateway)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":           err.Error(),
				"offlineFallback": appai.OfflineStudioGuidance(req.Question),
			})
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
	})

	// Stage 21-M2: Generate a Go-validated AI scene proposal (read-only; never mutates canvas until approved)
	mux.HandleFunc("/api/ai/propose", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if rl != nil && !rl.enforceHTTP(w, r) {
			return
		}
		if !checkSameOrigin(r) {
			http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		var req appai.ProposalRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeDecodeError(w, err)
			return
		}
		if strings.TrimSpace(req.Prompt) == "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "prompt is required"})
			return
		}

		aiConfigMu.RLock()
		pcfg := appai.LoadConfig(configDir)
		var apiKey string
		if pcfg.Enabled && pcfg.ProviderType != appai.ProviderDisabled {
			apiKey, _ = credStore.GetAPIKey()
		}
		aiConfigMu.RUnlock()

		// Offline-first deterministic proposal when AI is disabled or unconfigured
		if !pcfg.Enabled || pcfg.ProviderType == appai.ProviderDisabled {
			resp := appai.OfflineProposePlan(req)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		provider := &appai.OpenAICompatibleProvider{
			Config: pcfg,
			APIKey: apiKey,
		}
		resp, err := provider.ProposePlan(r.Context(), req)
		if err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			if errors.Is(err, appai.ErrRemoteConsentRequired) {
				w.WriteHeader(http.StatusPreconditionRequired)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":           err.Error(),
					"consentRequired": true,
				})
				return
			}
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":      err.Error(),
				"validation": resp.Validation,
				"applied":    false,
			})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
	})

	// Stage 21-M3: Generate a Go-validated editable multi-slide Presentation Plan (read-only until approved)
	mux.HandleFunc("/api/ai/propose-presentation", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if rl != nil && !rl.enforceHTTP(w, r) {
			return
		}
		if !checkSameOrigin(r) {
			http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		var req appai.PresentationProposalRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeDecodeError(w, err)
			return
		}
		req.Normalize()
		if req.Topic == "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "presentation topic or description is required"})
			return
		}

		aiConfigMu.RLock()
		pcfg := appai.LoadConfig(configDir)
		var apiKey string
		if pcfg.Enabled && pcfg.ProviderType != appai.ProviderDisabled {
			apiKey, _ = credStore.GetAPIKey()
		}
		aiConfigMu.RUnlock()

		if !pcfg.Enabled || pcfg.ProviderType == appai.ProviderDisabled {
			resp := appai.OfflineProposePresentation(req)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		provider := &appai.OpenAICompatibleProvider{
			Config: pcfg,
			APIKey: apiKey,
		}
		resp, err := provider.ProposePresentation(r.Context(), req)
		if err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			if errors.Is(err, appai.ErrRemoteConsentRequired) {
				w.WriteHeader(http.StatusPreconditionRequired)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":           err.Error(),
					"consentRequired": true,
				})
				return
			}
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error":      err.Error(),
				"validation": resp.Validation,
				"applied":    false,
			})
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
	})

	// Stage 21-M1 Read-Only Plan Validator & Scene-Diff Preview endpoint (no canvas mutation in M1)
	mux.HandleFunc("/api/ai/validate-plan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if rl != nil && !rl.enforceHTTP(w, r) {
			return
		}
		if !checkSameOrigin(r) {
			http.Error(w, "Cross-origin request blocked", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, engineai.MaxPlanBytes+1024)
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to read plan payload"})
			return
		}
		plan, result, _ := engineai.ParseAndValidatePlan(raw)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if !result.Valid {
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"valid":       result.Valid,
			"errors":      result.Errors,
			"diffPreview": result.DiffPreview,
			"plan":        plan,
			"applied":     false,
		})
	})
}
