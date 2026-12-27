package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
)

const (
	aiConfigSetting = "ai_config"
	aiWorkerURL     = "http://127.0.0.1:8001"
)

type aiEndpoint struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	BaseURL      string   `json:"base_url"`
	ModelsPath   string   `json:"models_path,omitempty"`
	DefaultModel string   `json:"default_model"`
	Models       []string `json:"models,omitempty"`
	Enabled      bool     `json:"enabled"`
	HasAPIKey    bool     `json:"has_api_key,omitempty"`
}

type aiConfig struct {
	Endpoints         []aiEndpoint `json:"endpoints"`
	DefaultEndpointID string       `json:"default_endpoint_id"`
}

func newAIEndpointID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("ep-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func aiEndpointKeySetting(id string) string {
	return "ai_api_key_" + id
}

func (c *aiConfig) applyDefaults() {
	for i := range c.Endpoints {
		item := &c.Endpoints[i]
		item.ID = strings.TrimSpace(item.ID)
		if item.ID == "" {
			item.ID = newAIEndpointID()
		}
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" {
			item.Name = "Endpoint IA"
		}
		item.BaseURL = strings.TrimRight(strings.TrimSpace(item.BaseURL), "/")
		item.ModelsPath = strings.TrimSpace(item.ModelsPath)
		if item.ModelsPath == "" {
			item.ModelsPath = "/models"
		}
		item.DefaultModel = strings.TrimSpace(item.DefaultModel)
		if item.Models == nil {
			item.Models = []string{}
		}
	}
	validDefault := false
	for _, item := range c.Endpoints {
		if item.ID == c.DefaultEndpointID && item.Enabled {
			validDefault = true
			break
		}
	}
	if !validDefault {
		c.DefaultEndpointID = ""
		for _, item := range c.Endpoints {
			if item.Enabled {
				c.DefaultEndpointID = item.ID
				break
			}
		}
	}
}

func loadAIConfig(db *store.Store) aiConfig {
	var cfg aiConfig
	if raw, err := db.GetSetting(aiConfigSetting); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if len(cfg.Endpoints) == 0 {
		baseURL := strings.TrimSpace(os.Getenv("AI_BASE_URL"))
		model := strings.TrimSpace(os.Getenv("AI_MODEL"))
		apiKey := strings.TrimSpace(os.Getenv("AI_API_KEY"))
		if baseURL != "" || model != "" {
			endpoint := aiEndpoint{
				ID: "environment", Name: "Environment", BaseURL: baseURL,
				ModelsPath: "/models", DefaultModel: model, Enabled: true,
			}
			cfg.Endpoints = []aiEndpoint{endpoint}
			cfg.DefaultEndpointID = endpoint.ID
			if apiKey != "" {
				_ = db.SaveEncryptedSetting(aiEndpointKeySetting(endpoint.ID), apiKey)
			}
			_ = saveAIConfig(db, cfg)
		}
	}
	cfg.applyDefaults()
	return cfg
}

func saveAIConfig(db *store.Store, cfg aiConfig) error {
	cfg.applyDefaults()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return db.SaveSetting(aiConfigSetting, string(raw))
}

func aiPublicConfig(db *store.Store, cfg aiConfig) aiConfig {
	out := cfg
	out.Endpoints = make([]aiEndpoint, len(cfg.Endpoints))
	for i, endpoint := range cfg.Endpoints {
		endpoint.HasAPIKey = false
		if key, err := db.GetEncryptedSetting(aiEndpointKeySetting(endpoint.ID)); err == nil && strings.TrimSpace(key) != "" {
			endpoint.HasAPIKey = true
		}
		out.Endpoints[i] = endpoint
	}
	return out
}

func selectAIEndpoint(db *store.Store, cfg aiConfig, endpointID, model string) (aiEndpoint, string) {
	var selected *aiEndpoint
	if strings.TrimSpace(endpointID) != "" {
		for i := range cfg.Endpoints {
			if cfg.Endpoints[i].ID == endpointID {
				selected = &cfg.Endpoints[i]
				break
			}
		}
	}
	if selected == nil {
		for i := range cfg.Endpoints {
			if cfg.Endpoints[i].ID == cfg.DefaultEndpointID {
				selected = &cfg.Endpoints[i]
				break
			}
		}
	}
	if selected == nil && len(cfg.Endpoints) > 0 {
		selected = &cfg.Endpoints[0]
	}
	if selected == nil {
		return aiEndpoint{}, ""
	}
	endpoint := *selected
	if strings.TrimSpace(model) != "" {
		endpoint.DefaultModel = strings.TrimSpace(model)
	}
	if endpoint.DefaultModel == "" && len(endpoint.Models) > 0 {
		endpoint.DefaultModel = endpoint.Models[0]
	}
	key, _ := db.GetEncryptedSetting(aiEndpointKeySetting(endpoint.ID))
	return endpoint, key
}

func loadAIRequestConfig(db *store.Store) updater.AIRequestConfig {
	cfg := loadAIConfig(db)
	endpoint, key := selectAIEndpoint(db, cfg, "", "")
	return updater.AIRequestConfig{
		BaseURL: endpoint.BaseURL, APIKey: key, Model: endpoint.DefaultModel,
	}
}

func validateAIBaseURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid endpoint URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("endpoint URL must use http or https")
	}
	if parsed.Host == "" {
		return fmt.Errorf("endpoint URL must include a host")
	}
	if parsed.User != nil {
		return fmt.Errorf("endpoint URL must not contain credentials")
	}
	return nil
}

func aiModelsURL(baseURL, modelsPath string) (string, error) {
	if err := validateAIBaseURL(baseURL); err != nil {
		return "", err
	}
	path := strings.TrimSpace(modelsPath)
	if path == "" {
		path = "/models"
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path, nil
	}
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(path, "/"), nil
}

func fetchAIModels(ctx context.Context, baseURL, modelsPath, apiKey string) ([]string, error) {
	modelsURL, err := aiModelsURL(baseURL, modelsPath)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	// The AI endpoint is an intentional, administrator-configured target.
	// aiModelsURL/validateAIBaseURL restrict it to http(s) with a host, and the
	// endpoint management API is admin-only, so this outbound request is the
	// feature itself rather than an SSRF sink.
	// codeql[go/request-forgery]
	// lgtm[go/request-forgery]
	resp, err := client.Do(req) // codeql[go/request-forgery]
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 300 {
			snippet = snippet[:300] + "…"
		}
		return nil, fmt.Errorf("models endpoint returned HTTP %d: %s", resp.StatusCode, snippet)
	}

	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
		Result []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("invalid models response: %w", err)
	}
	seen := map[string]bool{}
	models := make([]string, 0)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		models = append(models, value)
	}
	for _, item := range payload.Data {
		add(item.ID)
	}
	for _, item := range payload.Models {
		add(item.ID)
		add(item.Name)
		add(item.Model)
	}
	for _, item := range payload.Result {
		add(item.ID)
		add(item.Name)
	}
	sort.Strings(models)
	return models, nil
}

func aiWorkerHealth(ctx context.Context) (bool, string, string) {
	client := &http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, aiWorkerURL+"/health", nil)
	if err != nil {
		return false, "", ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, "", ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, "", ""
	}
	var health struct {
		Model   string `json:"model"`
		BaseURL string `json:"base_url"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&health)
	return true, health.Model, health.BaseURL
}

func registerAIRoutes(mux *http.ServeMux, db *store.Store, provider *oidc.Provider) {
	admin := func(w http.ResponseWriter, r *http.Request) bool {
		if !hasPermission(provider, r, PermissionSettingsWrite) {
			http.Error(w, "administrator access required", http.StatusForbidden)
			return false
		}
		return true
	}

	mux.HandleFunc("GET /api/ai/config", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		online, workerModel, workerBaseURL := aiWorkerHealth(ctx)
		cfg := loadAIConfig(db)
		publicCfg := aiPublicConfig(db, cfg)
		defaultEndpoint, _ := selectAIEndpoint(db, cfg, "", "")
		if defaultEndpoint.ID == "" {
			defaultEndpoint.BaseURL = workerBaseURL
			defaultEndpoint.DefaultModel = workerModel
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"worker_online":       online,
			"model":               defaultEndpoint.DefaultModel,
			"base_url":            defaultEndpoint.BaseURL,
			"endpoints":           publicCfg.Endpoints,
			"default_endpoint_id": publicCfg.DefaultEndpointID,
		})
	})

	mux.HandleFunc("PUT /api/ai/config", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			DefaultEndpointID string `json:"default_endpoint_id"`
			Model             string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg := loadAIConfig(db)
		if strings.TrimSpace(req.DefaultEndpointID) != "" {
			found := false
			for i := range cfg.Endpoints {
				if cfg.Endpoints[i].ID == req.DefaultEndpointID {
					found = true
					if strings.TrimSpace(req.Model) != "" {
						cfg.Endpoints[i].DefaultModel = strings.TrimSpace(req.Model)
					}
					break
				}
			}
			if !found {
				http.Error(w, "AI endpoint not found", http.StatusNotFound)
				return
			}
			cfg.DefaultEndpointID = req.DefaultEndpointID
		}
		if err := saveAIConfig(db, cfg); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, aiPublicConfig(db, loadAIConfig(db)))
	})

	mux.HandleFunc("POST /api/ai/endpoints", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Name         string `json:"name"`
			BaseURL      string `json:"base_url"`
			ModelsPath   string `json:"models_path"`
			DefaultModel string `json:"default_model"`
			APIKey       string `json:"api_key"`
			Enabled      *bool  `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := validateAIBaseURL(req.BaseURL); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		cfg := loadAIConfig(db)
		endpoint := aiEndpoint{
			ID: newAIEndpointID(), Name: req.Name, BaseURL: req.BaseURL,
			ModelsPath: req.ModelsPath, DefaultModel: req.DefaultModel, Enabled: enabled,
		}
		cfg.Endpoints = append(cfg.Endpoints, endpoint)
		if cfg.DefaultEndpointID == "" {
			cfg.DefaultEndpointID = endpoint.ID
		}
		if strings.TrimSpace(req.APIKey) != "" {
			if err := db.SaveEncryptedSetting(aiEndpointKeySetting(endpoint.ID), req.APIKey); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		if err := saveAIConfig(db, cfg); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, aiPublicConfig(db, loadAIConfig(db)))
	})

	mux.HandleFunc("PUT /api/ai/endpoints/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Name         string `json:"name"`
			BaseURL      string `json:"base_url"`
			ModelsPath   string `json:"models_path"`
			DefaultModel string `json:"default_model"`
			APIKey       string `json:"api_key"`
			ClearAPIKey  bool   `json:"clear_api_key"`
			Enabled      *bool  `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := validateAIBaseURL(req.BaseURL); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		cfg := loadAIConfig(db)
		found := false
		for i := range cfg.Endpoints {
			if cfg.Endpoints[i].ID != r.PathValue("id") {
				continue
			}
			found = true
			cfg.Endpoints[i].Name = req.Name
			cfg.Endpoints[i].BaseURL = req.BaseURL
			cfg.Endpoints[i].ModelsPath = req.ModelsPath
			cfg.Endpoints[i].DefaultModel = req.DefaultModel
			if req.Enabled != nil {
				cfg.Endpoints[i].Enabled = *req.Enabled
			}
			break
		}
		if !found {
			http.Error(w, "AI endpoint not found", http.StatusNotFound)
			return
		}
		if req.ClearAPIKey {
			_ = db.DeleteSetting(aiEndpointKeySetting(r.PathValue("id")))
		} else if strings.TrimSpace(req.APIKey) != "" {
			if err := db.SaveEncryptedSetting(aiEndpointKeySetting(r.PathValue("id")), req.APIKey); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		if err := saveAIConfig(db, cfg); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, aiPublicConfig(db, loadAIConfig(db)))
	})

	mux.HandleFunc("DELETE /api/ai/endpoints/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg := loadAIConfig(db)
		out := make([]aiEndpoint, 0, len(cfg.Endpoints))
		removed := false
		for _, endpoint := range cfg.Endpoints {
			if endpoint.ID == r.PathValue("id") {
				removed = true
				continue
			}
			out = append(out, endpoint)
		}
		if !removed {
			http.Error(w, "AI endpoint not found", http.StatusNotFound)
			return
		}
		cfg.Endpoints = out
		_ = db.DeleteSetting(aiEndpointKeySetting(r.PathValue("id")))
		if err := saveAIConfig(db, cfg); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, aiPublicConfig(db, loadAIConfig(db)))
	})

	mux.HandleFunc("POST /api/ai/models", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			EndpointID string `json:"endpoint_id"`
			BaseURL    string `json:"base_url"`
			ModelsPath string `json:"models_path"`
			APIKey     string `json:"api_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg := loadAIConfig(db)
		baseURL := strings.TrimSpace(req.BaseURL)
		modelsPath := strings.TrimSpace(req.ModelsPath)
		apiKey := strings.TrimSpace(req.APIKey)
		var endpoint *aiEndpoint
		if strings.TrimSpace(req.EndpointID) != "" {
			for i := range cfg.Endpoints {
				if cfg.Endpoints[i].ID == req.EndpointID {
					endpoint = &cfg.Endpoints[i]
					break
				}
			}
			if endpoint == nil {
				http.Error(w, "AI endpoint not found", http.StatusNotFound)
				return
			}
			if baseURL == "" {
				baseURL = endpoint.BaseURL
			}
			if modelsPath == "" {
				modelsPath = endpoint.ModelsPath
			}
			if apiKey == "" {
				apiKey, _ = db.GetEncryptedSetting(aiEndpointKeySetting(endpoint.ID))
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		models, err := fetchAIModels(ctx, baseURL, modelsPath, apiKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if endpoint != nil {
			endpoint.Models = models
			if endpoint.DefaultModel == "" && len(models) > 0 {
				endpoint.DefaultModel = models[0]
			}
			if err := saveAIConfig(db, cfg); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": models})
	})

	mux.HandleFunc("POST /api/ai/generate-compose", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Prompt     string `json:"prompt"`
			Group      string `json:"group"`
			AutoUpdate bool   `json:"auto_update"`
			EndpointID string `json:"endpoint_id"`
			Model      string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg := loadAIConfig(db)
		endpoint, apiKey := selectAIEndpoint(db, cfg, req.EndpointID, req.Model)
		payload := map[string]any{
			"prompt":      req.Prompt,
			"group":       req.Group,
			"auto_update": req.AutoUpdate,
		}
		if endpoint.BaseURL != "" {
			payload["base_url"] = endpoint.BaseURL
			payload["model"] = endpoint.DefaultModel
			if strings.TrimSpace(apiKey) != "" {
				payload["api_key"] = apiKey
			}
		}
		raw, _ := json.Marshal(payload)
		client := &http.Client{Timeout: 120 * time.Second}
		resp, err := client.Post(aiWorkerURL+"/ai/generate-compose", "application/json", bytes.NewReader(raw))
		if err != nil {
			http.Error(w, fmt.Sprintf("ai-worker error: %v", err), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	})
}
