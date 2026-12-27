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
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/tailscale"
)

const (
	tailscaleConfigSetting = "tailscale_config"
	tailscaleAPIKeySetting = "tailscale_api_key"
)

// tailscaleContainerConfig describes one Tailscale container managed by Guard.
// NodeID 0 means the local Docker socket (the NAS); other values reference an
// agent node from the store.
type tailscaleContainerConfig struct {
	NodeID        int64  `json:"node_id"`
	Label         string `json:"label"`
	ContainerName string `json:"container_name"`
	Hostname      string `json:"hostname"`
}

type tailscaleConfig struct {
	Tailnet    string                     `json:"tailnet"`
	Containers []tailscaleContainerConfig `json:"containers,omitempty"`
	// ContainerName is kept for backward compatibility with configurations
	// written before multi-node management existed.
	ContainerName string `json:"container_name,omitempty"`
}

func tailscaleSlug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ' || r == '.':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "node"
	}
	return out
}

func (c *tailscaleConfig) applyDefaults() {
	if strings.TrimSpace(c.Tailnet) == "" {
		c.Tailnet = "-"
	}
	if len(c.Containers) == 0 {
		name := strings.TrimSpace(c.ContainerName)
		if name == "" {
			name = "homelab-guard-tailscale"
		}
		c.Containers = []tailscaleContainerConfig{{
			NodeID: 0, Label: "NAS", ContainerName: name, Hostname: "homelab-guard-node-a",
		}}
	}
	for i := range c.Containers {
		item := &c.Containers[i]
		item.ContainerName = strings.TrimSpace(item.ContainerName)
		if item.ContainerName == "" {
			item.ContainerName = "homelab-guard-tailscale"
		}
		item.Label = strings.TrimSpace(item.Label)
		if item.Label == "" {
			if item.NodeID == 0 {
				item.Label = "NAS"
			} else {
				item.Label = fmt.Sprintf("Node %d", item.NodeID)
			}
		}
		item.Hostname = strings.TrimSpace(item.Hostname)
		if item.Hostname == "" {
			item.Hostname = "homelab-guard-" + tailscaleSlug(item.Label)
		}
	}
	// Keep the legacy field useful for older clients.
	c.ContainerName = ""
	for _, item := range c.Containers {
		if item.NodeID == 0 {
			c.ContainerName = item.ContainerName
			break
		}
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

func remoteTailscaleContainer(ctx context.Context, hub *agenthub.Hub, nodeID int64, name string) (map[string]any, error) {
	if hub == nil {
		return nil, fmt.Errorf("agent hub unavailable")
	}
	raw, err := hub.SendCommand(nodeID, "list_containers", nil, 15*time.Second)
	if err != nil {
		return nil, err
	}
	if msg := commandError(raw); msg != "" {
		return nil, fmt.Errorf("%s", msg)
	}
	var list []struct {
		ID       string   `json:"id"`
		Names    []string `json:"names"`
		Image    string   `json:"image"`
		State    string   `json:"state"`
		Status   string   `json:"status"`
		Networks []string `json:"networks"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	for _, item := range list {
		for _, candidate := range item.Names {
			if strings.TrimPrefix(candidate, "/") != name {
				continue
			}
			return map[string]any{
				"name":         "/" + name,
				"image":        item.Image,
				"status":       item.Status,
				"running":      item.State == "running",
				"network_mode": strings.Join(item.Networks, ", "),
			}, nil
		}
	}
	return nil, fmt.Errorf("container %q not found on node %d", name, nodeID)
}

func tailscaleNodeNames(db *store.Store) map[int64]string {
	out := map[int64]string{0: "Local"}
	nodes, err := db.ListAgentNodes()
	if err != nil {
		return out
	}
	for _, node := range nodes {
		out[node.ID] = node.Name
	}
	return out
}

func tailscaleContainerInfo(ctx context.Context, db *store.Store, dockerCli *client.Client, hub *agenthub.Hub, item tailscaleContainerConfig) map[string]any {
	info := map[string]any{
		"config":         item,
		"node_id":        item.NodeID,
		"label":          item.Label,
		"container_name": item.ContainerName,
		"hostname":       item.Hostname,
	}
	if item.NodeID == 0 {
		status, err := tailscaleContainer(ctx, dockerCli, item.ContainerName)
		if err != nil {
			info["error"] = err.Error()
			return info
		}
		for key, value := range status {
			info[key] = value
		}
		return info
	}
	status, err := remoteTailscaleContainer(ctx, hub, item.NodeID, item.ContainerName)
	if err != nil {
		info["error"] = err.Error()
		return info
	}
	for key, value := range status {
		info[key] = value
	}
	return info
}

func validateTailscaleContainers(db *store.Store, cfg *tailscaleConfig) error {
	if len(cfg.Containers) == 0 {
		return fmt.Errorf("at least one Tailscale container is required")
	}
	cfg.applyDefaults()
	nodes := map[int64]store.AgentNode{}
	if list, err := db.ListAgentNodes(); err == nil {
		for _, node := range list {
			nodes[node.ID] = node
		}
	}
	seenTargets := map[string]bool{}
	seenHostnames := map[string]bool{}
	for _, item := range cfg.Containers {
		if item.NodeID != 0 {
			node, ok := nodes[item.NodeID]
			if !ok {
				return fmt.Errorf("node %d not found", item.NodeID)
			}
			if node.Kind == "proxmox" {
				return fmt.Errorf("node %q is a Proxmox node and cannot run a Tailscale container", node.Name)
			}
		}
		targetKey := fmt.Sprintf("%d/%s", item.NodeID, item.ContainerName)
		if seenTargets[targetKey] {
			return fmt.Errorf("container %q is already listed for this node", item.ContainerName)
		}
		seenTargets[targetKey] = true
		hostnameKey := strings.ToLower(item.Hostname)
		if seenHostnames[hostnameKey] {
			return fmt.Errorf("Tailscale hostname %q is already used by another container", item.Hostname)
		}
		seenHostnames[hostnameKey] = true
	}
	return nil
}

func tailscaleConfigResponse(cfg tailscaleConfig, key string) map[string]any {
	return map[string]any{
		"tailnet":        cfg.Tailnet,
		"containers":     cfg.Containers,
		"container_name": cfg.ContainerName,
		"has_api_key":    key != "",
	}
}

func registerTailscaleRoutes(mux *http.ServeMux, db *store.Store, dockerCli *client.Client, hub *agenthub.Hub, provider *oidc.Provider) {
	admin := func(w http.ResponseWriter, r *http.Request) bool {
		if !hasPermission(provider, r, PermissionTailscaleWrite) {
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
		writeJSON(w, http.StatusOK, tailscaleConfigResponse(cfg, key))
	})

	mux.HandleFunc("PUT /api/tailscale/config", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Tailnet       string                     `json:"tailnet"`
			Containers    []tailscaleContainerConfig `json:"containers"`
			ContainerName string                     `json:"container_name"`
			APIKey        string                     `json:"api_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg := tailscaleConfig{Tailnet: req.Tailnet, Containers: req.Containers}
		if len(cfg.Containers) == 0 && strings.TrimSpace(req.ContainerName) != "" {
			cfg.Containers = []tailscaleContainerConfig{{
				NodeID: 0, Label: "NAS", ContainerName: req.ContainerName, Hostname: "homelab-guard-node-a",
			}}
		}
		if err := validateTailscaleContainers(db, &cfg); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := saveTailscaleConfig(db, cfg, req.APIKey); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		saved, key := loadTailscaleConfig(db)
		writeJSON(w, http.StatusOK, tailscaleConfigResponse(saved, key))
	})

	mux.HandleFunc("POST /api/tailscale/test", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		out := map[string]any{}
		if key == "" {
			out["api"] = "not configured"
		} else if devices, err := tailscaleClient(cfg, key).ListDevices(ctx); err != nil {
			out["api"] = "error: " + err.Error()
		} else {
			out["api"] = fmt.Sprintf("%d devices", len(devices))
		}
		summaries := make([]string, 0, len(cfg.Containers))
		for _, item := range cfg.Containers {
			info := tailscaleContainerInfo(ctx, db, dockerCli, hub, item)
			if msg, ok := info["error"].(string); ok {
				summaries = append(summaries, fmt.Sprintf("%s: error: %s", item.Label, msg))
				continue
			}
			summaries = append(summaries, fmt.Sprintf("%s: %v (%v)", item.Label, info["status"], info["running"]))
		}
		out["containers"] = strings.Join(summaries, " · ")
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("GET /api/tailscale/status", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, key := loadTailscaleConfig(db)
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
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
		nodeNames := tailscaleNodeNames(db)
		containers := make([]map[string]any, 0, len(cfg.Containers))
		var firstLocal map[string]any
		firstError := ""
		for _, item := range cfg.Containers {
			info := tailscaleContainerInfo(ctx, db, dockerCli, hub, item)
			info["node_name"] = nodeNames[item.NodeID]
			containers = append(containers, info)
			if msg, ok := info["error"].(string); ok && firstError == "" {
				firstError = msg
			}
			if item.NodeID == 0 && firstLocal == nil {
				firstLocal = info
			}
		}
		if firstLocal == nil && len(containers) > 0 {
			firstLocal = containers[0]
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"config":          cfg,
			"devices":         devices,
			"containers":      containers,
			"container":       firstLocal,
			"container_error": firstError,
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
		var req struct {
			NodeID        *int64 `json:"node_id"`
			ContainerName string `json:"container_name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		var target *tailscaleContainerConfig
		for i := range cfg.Containers {
			item := &cfg.Containers[i]
			if req.ContainerName != "" && item.ContainerName != req.ContainerName {
				continue
			}
			if req.NodeID != nil && item.NodeID != *req.NodeID {
				continue
			}
			if req.ContainerName == "" && req.NodeID == nil && item.NodeID != 0 {
				continue
			}
			target = item
			break
		}
		if target == nil {
			http.Error(w, "managed Tailscale container not found", http.StatusNotFound)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		action := r.PathValue("action")
		if action != "start" && action != "stop" && action != "restart" {
			http.Error(w, "unsupported action", http.StatusBadRequest)
			return
		}
		if target.NodeID == 0 {
			if dockerCli == nil {
				http.Error(w, "docker client unavailable", http.StatusInternalServerError)
				return
			}
			var err error
			switch action {
			case "start":
				err = dockerCli.ContainerStart(ctx, target.ContainerName, container.StartOptions{})
			case "stop":
				err = dockerCli.ContainerStop(ctx, target.ContainerName, container.StopOptions{})
			case "restart":
				err = dockerCli.ContainerRestart(ctx, target.ContainerName, container.StopOptions{})
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		} else {
			raw, err := hub.SendCommand(target.NodeID, "container_action", map[string]any{
				"container_id":     target.ContainerName,
				"action":           action,
				"confirm_critical": true,
			}, 45*time.Second)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			if msg := commandError(raw); msg != "" {
				http.Error(w, msg, http.StatusBadGateway)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":         "ok",
			"action":         action,
			"node_id":        target.NodeID,
			"container_name": target.ContainerName,
		})
	})
}
