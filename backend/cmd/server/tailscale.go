package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/tailscale"
)

const (
	tailscaleConfigSetting = "tailscale_config"
	tailscaleAPIKeySetting = "tailscale_api_key"
)

type tailscaleConfig struct {
	Tailnet       string `json:"tailnet"`
	ContainerName string `json:"container_name"`
}

func (c *tailscaleConfig) applyDefaults() {
	if strings.TrimSpace(c.Tailnet) == "" {
		c.Tailnet = "-"
	}
	if strings.TrimSpace(c.ContainerName) == "" {
		c.ContainerName = "homelab-guard-tailscale"
	}
}

func loadTailscaleConfig(db *store.Store) (tailscaleConfig, string) {
	var cfg tailscaleConfig
	if raw, err := db.GetSetting(tailscaleConfigSetting); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if cfg.Tailnet == "" {
		cfg.Tailnet = os.Getenv("TAILSCALE_TAILNET")
	}
	if cfg.ContainerName == "" {
		cfg.ContainerName = os.Getenv("TAILSCALE_CONTAINER")
	}
	cfg.applyDefaults()
	key, err := db.GetEncryptedSetting(tailscaleAPIKeySetting)
	if err != nil || key == "" {
		key = os.Getenv("TAILSCALE_API_KEY")
	}
	return cfg, key
}

func saveTailscaleConfig(db *store.Store, cfg tailscaleConfig, apiKey string) error {
	cfg.applyDefaults()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := db.SaveSetting(tailscaleConfigSetting, string(raw)); err != nil {
		return err
	}
	if strings.TrimSpace(apiKey) != "" {
		return db.SaveEncryptedSetting(tailscaleAPIKeySetting, apiKey)
	}
	return nil
}

func tailscaleClient(cfg tailscaleConfig, apiKey string) *tailscale.Client {
	return tailscale.New(tailscale.Config{APIKey: apiKey, Tailnet: cfg.Tailnet})
}

func tailscaleContainer(ctx context.Context, dockerCli *client.Client, name string) (map[string]any, error) {
	if dockerCli == nil {
		return nil, fmt.Errorf("docker client unavailable")
	}
	info, err := dockerCli.ContainerInspect(ctx, name)
	if err != nil {
		return nil, err
	}
	tsEnv := map[string]string{}
	for _, item := range info.Config.Env {
		key, value, ok := strings.Cut(item, "=")
		if !ok || !strings.HasPrefix(key, "TS_") {
			continue
		}
		if key == "TS_AUTHKEY" || key == "TS_AUTHKEY_FILE" {
			continue
		}
		tsEnv[key] = value
	}
	return map[string]any{
		"name":           info.Name,
		"image":          info.Config.Image,
		"status":         info.State.Status,
		"running":        info.State.Running,
		"started_at":     info.State.StartedAt,
		"restart_policy": info.HostConfig.RestartPolicy.Name,
		"network_mode":   string(info.HostConfig.NetworkMode),
		"ts_env":         tsEnv,
	}, nil
}

func registerTailscaleRoutes(mux *http.ServeMux, db *store.Store, dockerCli *client.Client, provider *oidc.Provider) {
	admin := func(w http.ResponseWriter, r *http.Request) bool {
		if !canManageSettings(provider, r) {
			http.Error(w, "administrator access required", http.StatusForbidden)
			return false
		}
		return true
	}

	mux.HandleFunc("GET /api/tailscale/config", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		writeJSON(w, http.StatusOK, map[string]any{
			"tailnet":        cfg.Tailnet,
			"container_name": cfg.ContainerName,
			"has_api_key":    key != "",
		})
	})

	mux.HandleFunc("PUT /api/tailscale/config", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Tailnet       string `json:"tailnet"`
			ContainerName string `json:"container_name"`
			APIKey        string `json:"api_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg := tailscaleConfig{Tailnet: req.Tailnet, ContainerName: req.ContainerName}
		if err := saveTailscaleConfig(db, cfg, req.APIKey); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		saved, key := loadTailscaleConfig(db)
		writeJSON(w, http.StatusOK, map[string]any{
			"tailnet":        saved.Tailnet,
			"container_name": saved.ContainerName,
			"has_api_key":    key != "",
		})
	})

	mux.HandleFunc("POST /api/tailscale/test", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out := map[string]any{}
		if key == "" {
			out["api"] = "not configured"
		} else if devices, err := tailscaleClient(cfg, key).ListDevices(ctx); err != nil {
			out["api"] = "error: " + err.Error()
		} else {
			out["api"] = fmt.Sprintf("%d devices", len(devices))
		}
		if info, err := tailscaleContainer(ctx, dockerCli, cfg.ContainerName); err != nil {
			out["container"] = "error: " + err.Error()
		} else {
			out["container"] = fmt.Sprintf("%s (%v)", info["status"], info["running"])
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("GET /api/tailscale/status", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		devices := []tailscale.Device{}
		apiError := ""
		if key == "" {
			apiError = "Tailscale API key is not configured"
		} else if list, err := tailscaleClient(cfg, key).ListDevices(ctx); err != nil {
			apiError = err.Error()
		} else {
			devices = list
		}
		containerInfo, err := tailscaleContainer(ctx, dockerCli, cfg.ContainerName)
		containerError := ""
		if err != nil {
			containerError = err.Error()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"config":          cfg,
			"devices":         devices,
			"container":       containerInfo,
			"container_error": containerError,
			"api_error":       apiError,
		})
	})

	mux.HandleFunc("POST /api/tailscale/devices/{id}/routes", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Routes []string `json:"routes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Routes) == 0 {
			http.Error(w, "routes are required", http.StatusBadRequest)
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		enabled, err := tailscaleClient(cfg, key).SetDeviceRoutes(ctx, r.PathValue("id"), req.Routes)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled_routes": enabled})
	})

	mux.HandleFunc("POST /api/tailscale/devices/{id}/authorized", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Authorized bool `json:"authorized"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := tailscaleClient(cfg, key).SetDeviceAuthorized(ctx, r.PathValue("id"), req.Authorized); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"authorized": req.Authorized})
	})

	mux.HandleFunc("POST /api/tailscale/devices/{id}/key", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			KeyExpiryDisabled bool `json:"key_expiry_disabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := tailscaleClient(cfg, key).SetDeviceKeyExpiry(ctx, r.PathValue("id"), req.KeyExpiryDisabled); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"key_expiry_disabled": req.KeyExpiryDisabled})
	})

	mux.HandleFunc("POST /api/tailscale/devices/{id}/name", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			http.Error(w, "name is required", http.StatusBadRequest)
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := tailscaleClient(cfg, key).RenameDevice(ctx, r.PathValue("id"), strings.TrimSpace(req.Name)); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"name": strings.TrimSpace(req.Name)})
	})

	mux.HandleFunc("DELETE /api/tailscale/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := tailscaleClient(cfg, key).DeleteDevice(ctx, r.PathValue("id")); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/tailscale/keys", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		keys, err := tailscaleClient(cfg, key).ListKeys(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, keys)
	})

	mux.HandleFunc("POST /api/tailscale/keys", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Description   string   `json:"description"`
			ExpirySeconds int      `json:"expiry_seconds"`
			Reusable      bool     `json:"reusable"`
			Ephemeral     bool     `json:"ephemeral"`
			Preauthorized bool     `json:"preauthorized"`
			Tags          []string `json:"tags"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if req.ExpirySeconds <= 0 {
			req.ExpirySeconds = 3600
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		created, err := tailscaleClient(cfg, key).CreateKey(ctx, tailscale.CreateKeyOptions{
			Description: req.Description, ExpirySeconds: req.ExpirySeconds,
			Reusable: req.Reusable, Ephemeral: req.Ephemeral,
			Preauthorized: req.Preauthorized, Tags: req.Tags,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	})

	mux.HandleFunc("DELETE /api/tailscale/keys/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := tailscaleClient(cfg, key).RevokeKey(ctx, r.PathValue("id")); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/tailscale/acl", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		acl, etag, err := tailscaleClient(cfg, key).GetACL(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if etag != "" {
			w.Header().Set("ETag", etag)
			w.Header().Set("Access-Control-Expose-Headers", "ETag")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(acl))
	})

	mux.HandleFunc("PUT /api/tailscale/acl", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			ACL  string `json:"acl"`
			ETag string `json:"etag"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ACL) == "" {
			http.Error(w, "acl is required", http.StatusBadRequest)
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		etag, err := tailscaleClient(cfg, key).SetACL(ctx, req.ACL, req.ETag)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"etag": etag})
	})

	mux.HandleFunc("GET /api/tailscale/dns", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		dns, err := tailscaleClient(cfg, key).GetDNS(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, dns)
	})

	mux.HandleFunc("PUT /api/tailscale/dns", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Nameservers      []string `json:"nameservers"`
			SearchPaths      []string `json:"search_paths"`
			MagicDNS         bool     `json:"magic_dns"`
			OverrideLocalDNS bool     `json:"override_local_dns"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		client := tailscaleClient(cfg, key)
		if err := client.SetDNSNameservers(ctx, req.Nameservers); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if err := client.SetDNSSearchPaths(ctx, req.SearchPaths); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if err := client.SetDNSPreferences(ctx, req.MagicDNS, req.OverrideLocalDNS); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		dns, _ := client.GetDNS(ctx)
		writeJSON(w, http.StatusOK, dns)
	})

	mux.HandleFunc("POST /api/tailscale/dns/split", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Domain      string   `json:"domain"`
			Nameservers []string `json:"nameservers"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Domain) == "" || len(req.Nameservers) == 0 {
			http.Error(w, "domain and nameservers are required", http.StatusBadRequest)
			return
		}
		cfg, key := loadTailscaleConfig(db)
		if key == "" {
			http.Error(w, "Tailscale API key is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := tailscaleClient(cfg, key).SetSplitDNS(ctx, strings.TrimSpace(req.Domain), req.Nameservers); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		dns, _ := tailscaleClient(cfg, key).GetDNS(ctx)
		writeJSON(w, http.StatusOK, dns)
	})

	mux.HandleFunc("POST /api/tailscale/container/{action}", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, _ := loadTailscaleConfig(db)
		if dockerCli == nil {
			http.Error(w, "docker client unavailable", http.StatusInternalServerError)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		var err error
		switch r.PathValue("action") {
		case "start":
			err = dockerCli.ContainerStart(ctx, cfg.ContainerName, container.StartOptions{})
		case "stop":
			err = dockerCli.ContainerStop(ctx, cfg.ContainerName, container.StopOptions{})
		case "restart":
			err = dockerCli.ContainerRestart(ctx, cfg.ContainerName, container.StopOptions{})
		default:
			http.Error(w, "unsupported action", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "action": r.PathValue("action")})
	})
}
