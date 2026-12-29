package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/cloudflare"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/tailscale"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
)

type aiChatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type aiChatMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	Name       string           `json:"name,omitempty"`
	ToolCalls  []aiChatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

// MarshalJSON sends an explicit null content for assistant tool-call messages.
// Several OpenAI-compatible providers reject a missing content field, while the
// OpenAI tool-result format does not use the legacy "name" field.
func (m aiChatMessage) MarshalJSON() ([]byte, error) {
	if m.Role == "assistant" && len(m.ToolCalls) > 0 && strings.TrimSpace(m.Content) == "" {
		return json.Marshal(struct {
			Role      string           `json:"role"`
			Content   any              `json:"content"`
			ToolCalls []aiChatToolCall `json:"tool_calls"`
		}{Role: m.Role, Content: nil, ToolCalls: m.ToolCalls})
	}
	type alias aiChatMessage
	return json.Marshal(alias(m))
}

type aiPendingAction struct {
	ID         string         `json:"id"`
	Tool       string         `json:"tool"`
	Summary    string         `json:"summary"`
	Arguments  map[string]any `json:"arguments"`
	ToolCallID string         `json:"-"`
	CreatedAt  time.Time      `json:"-"`
}

type aiConsole struct {
	db        *store.Store
	dockerCli *client.Client
	hub       *agenthub.Hub
	engine    *updater.Engine
	jobs      *jobStore
	critical  *criticalSettings
	localNode string

	mu      sync.Mutex
	pending map[string]aiPendingAction
}

func newAIConsole(db *store.Store, dockerCli *client.Client, hub *agenthub.Hub, engine *updater.Engine, jobs *jobStore, critical *criticalSettings, localNode string) *aiConsole {
	return &aiConsole{
		db: db, dockerCli: dockerCli, hub: hub, engine: engine, jobs: jobs,
		critical: critical, localNode: localNode, pending: map[string]aiPendingAction{},
	}
}

func (c *aiConsole) putPending(action aiPendingAction) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for id, item := range c.pending {
		if now.Sub(item.CreatedAt) > 15*time.Minute {
			delete(c.pending, id)
		}
	}
	c.pending[action.ID] = action
}

func (c *aiConsole) takePending(id string) (aiPendingAction, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	action, ok := c.pending[id]
	if ok {
		delete(c.pending, id)
	}
	if !ok || time.Since(action.CreatedAt) > 15*time.Minute {
		return aiPendingAction{}, false
	}
	return action, true
}

func (c *aiConsole) nodeList() ([]store.AgentNode, error) {
	return c.db.ListAgentNodes()
}

func (c *aiConsole) resolveNode(spec string) (int64, string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" || strings.EqualFold(spec, "local") || spec == "0" {
		return 0, "local", nil
	}
	if id, err := strconv.ParseInt(spec, 10, 64); err == nil {
		if id == 0 {
			return 0, "local", nil
		}
		nodes, err := c.nodeList()
		if err != nil {
			return 0, "", err
		}
		for _, node := range nodes {
			if node.ID == id {
				return node.ID, node.Name, nil
			}
		}
		return 0, "", fmt.Errorf("node %d not found", id)
	}
	nodes, err := c.nodeList()
	if err != nil {
		return 0, "", err
	}
	for _, node := range nodes {
		if strings.EqualFold(node.Name, spec) {
			if node.IsLocal {
				return 0, node.Name, nil
			}
			return node.ID, node.Name, nil
		}
	}
	return 0, "", fmt.Errorf("node %q not found", spec)
}

func (c *aiConsole) listContainers(ctx context.Context, nodeFilter string) ([]map[string]any, error) {
	filterID := int64(-1)
	filterLocal := false
	if strings.TrimSpace(nodeFilter) != "" {
		id, _, err := c.resolveNode(nodeFilter)
		if err != nil {
			return nil, err
		}
		filterID = id
		filterLocal = id == 0
	}

	out := []map[string]any{}
	if c.dockerCli != nil && (filterID < 0 || filterLocal) {
		list, err := c.dockerCli.ContainerList(ctx, container.ListOptions{All: true})
		if err != nil {
			return nil, err
		}
		for _, item := range list {
			names := make([]string, 0, len(item.Names))
			for _, name := range item.Names {
				names = append(names, strings.TrimPrefix(name, "/"))
			}
			out = append(out, map[string]any{
				"node": "local", "name": strings.Join(names, ", "), "image": item.Image,
				"state": item.State, "status": item.Status,
			})
		}
	}
	if filterID == 0 {
		return out, nil
	}
	nodes, err := c.nodeList()
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		if node.IsLocal || node.Kind == "proxmox" {
			continue
		}
		if filterID > 0 && node.ID != filterID {
			continue
		}
		raw, err := c.hub.SendCommand(node.ID, "list_containers", nil, 15*time.Second)
		if err != nil {
			out = append(out, map[string]any{"node": node.Name, "error": err.Error()})
			continue
		}
		if msg := commandError(raw); msg != "" {
			out = append(out, map[string]any{"node": node.Name, "error": msg})
			continue
		}
		var list []struct {
			Names  []string `json:"names"`
			Image  string   `json:"image"`
			State  string   `json:"state"`
			Status string   `json:"status"`
		}
		if json.Unmarshal(raw, &list) != nil {
			out = append(out, map[string]any{"node": node.Name, "error": "invalid agent response"})
			continue
		}
		for _, item := range list {
			names := make([]string, 0, len(item.Names))
			for _, name := range item.Names {
				names = append(names, strings.TrimPrefix(name, "/"))
			}
			out = append(out, map[string]any{
				"node": node.Name, "name": strings.Join(names, ", "), "image": item.Image,
				"state": item.State, "status": item.Status,
			})
		}
	}
	return out, nil
}

func (c *aiConsole) containerAction(ctx context.Context, args map[string]any) (any, error) {
	nodeID, nodeName, err := c.resolveNode(argString(args, "node"))
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(argString(args, "container"))
	action := strings.TrimSpace(argString(args, "action"))
	if name == "" || action == "" {
		return nil, fmt.Errorf("container and action are required")
	}
	if action != "start" && action != "stop" && action != "restart" && action != "pause" && action != "unpause" {
		return nil, fmt.Errorf("unsupported action %q", action)
	}
	if nodeID == 0 {
		if c.dockerCli == nil {
			return nil, fmt.Errorf("docker client unavailable")
		}
		switch action {
		case "start":
			err = c.dockerCli.ContainerStart(ctx, name, container.StartOptions{})
		case "stop":
			err = c.dockerCli.ContainerStop(ctx, name, container.StopOptions{})
		case "restart":
			err = c.dockerCli.ContainerRestart(ctx, name, container.StopOptions{})
		case "pause":
			err = c.dockerCli.ContainerPause(ctx, name)
		case "unpause":
			err = c.dockerCli.ContainerUnpause(ctx, name)
		}
	} else {
		raw, sendErr := c.hub.SendCommand(nodeID, "container_action", map[string]any{
			"container_id": name, "action": action, "confirm_critical": true,
		}, 45*time.Second)
		if sendErr != nil {
			return nil, sendErr
		}
		if msg := commandError(raw); msg != "" {
			return nil, fmt.Errorf("%s", msg)
		}
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"status": "ok", "action": action, "container": name, "node": nodeName}, nil
}

func (c *aiConsole) listProxmoxClusters() (any, error) {
	clusters, err := c.db.ListProxmoxClusters()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(clusters))
	for _, cluster := range clusters {
		out = append(out, map[string]any{
			"id": cluster.ID, "name": cluster.Name, "endpoint": cluster.Endpoint,
			"node_id": cluster.NodeID, "token_id": cluster.TokenID, "insecure_tls": cluster.InsecureTLS,
		})
	}
	return out, nil
}

func (c *aiConsole) cloudflareClient() (*cloudflare.Client, error) {
	cfg, token, _, _ := loadIntegration(c.db)
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("Cloudflare API token is not configured")
	}
	return cfClient(cfg, token), nil
}

func (c *aiConsole) listWARPProfiles(ctx context.Context) (any, error) {
	cf, err := c.cloudflareClient()
	if err != nil {
		return nil, err
	}
	profiles, err := cf.ListDeviceProfiles(ctx)
	if err != nil {
		return nil, err
	}
	return profiles, nil
}

func decodeSplitTunnelArg(value any) ([]cloudflare.SplitTunnelEntry, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out []cloudflare.SplitTunnelEntry
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeFallbackArg(value any) ([]cloudflare.FallbackDomain, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out []cloudflare.FallbackDomain
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *aiConsole) updateWARPProfile(ctx context.Context, args map[string]any) (any, error) {
	cf, err := c.cloudflareClient()
	if err != nil {
		return nil, err
	}
	profiles, err := cf.ListDeviceProfiles(ctx)
	if err != nil {
		return nil, err
	}
	id := argString(args, "profile_id")
	var profile *cloudflare.DeviceProfile
	for i := range profiles {
		if profiles[i].PolicyID == id {
			profile = &profiles[i]
			break
		}
	}
	if profile == nil {
		return nil, fmt.Errorf("WARP profile not found")
	}
	if value, ok := args["enabled"]; ok {
		if err := cf.UpdateDeviceProfileEnabled(ctx, *profile, argBool(value)); err != nil {
			return nil, err
		}
	}
	var include, exclude []cloudflare.SplitTunnelEntry
	includeSet := false
	excludeSet := false
	if value, ok := args["include"]; ok {
		include, err = decodeSplitTunnelArg(value)
		if err != nil {
			return nil, fmt.Errorf("invalid include list: %w", err)
		}
		includeSet = true
	}
	if value, ok := args["exclude"]; ok {
		exclude, err = decodeSplitTunnelArg(value)
		if err != nil {
			return nil, fmt.Errorf("invalid exclude list: %w", err)
		}
		excludeSet = true
	}
	if includeSet && excludeSet && len(include) > 0 && len(exclude) > 0 {
		return nil, fmt.Errorf("include and exclude cannot both be set")
	}
	if includeSet && excludeSet && len(include) > 0 {
		if err := cf.UpdateSplitTunnel(ctx, *profile, "exclude", []cloudflare.SplitTunnelEntry{}); err != nil {
			return nil, err
		}
		if err := cf.UpdateSplitTunnel(ctx, *profile, "include", include); err != nil {
			return nil, err
		}
	} else if includeSet && excludeSet && len(exclude) > 0 {
		if err := cf.UpdateSplitTunnel(ctx, *profile, "include", []cloudflare.SplitTunnelEntry{}); err != nil {
			return nil, err
		}
		if err := cf.UpdateSplitTunnel(ctx, *profile, "exclude", exclude); err != nil {
			return nil, err
		}
	} else {
		if includeSet {
			if err := cf.UpdateSplitTunnel(ctx, *profile, "include", include); err != nil {
				return nil, err
			}
		}
		if excludeSet {
			if err := cf.UpdateSplitTunnel(ctx, *profile, "exclude", exclude); err != nil {
				return nil, err
			}
		}
	}
	if value, ok := args["fallback_domains"]; ok {
		fallback, err := decodeFallbackArg(value)
		if err != nil {
			return nil, fmt.Errorf("invalid fallback list: %w", err)
		}
		if err := cf.UpdateFallbackDomains(ctx, *profile, fallback); err != nil {
			return nil, err
		}
	}
	return map[string]any{"status": "ok", "profile_id": id}, nil
}

func (c *aiConsole) tailscaleClient() (*tailscale.Client, error) {
	cfg, key := loadTailscaleConfig(c.db)
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("Tailscale API key is not configured")
	}
	return tailscaleClient(cfg, key), nil
}

func (c *aiConsole) listTailscaleDevices(ctx context.Context) (any, error) {
	client, err := c.tailscaleClient()
	if err != nil {
		return nil, err
	}
	return client.ListDevices(ctx)
}

func (c *aiConsole) listTailscaleKeys(ctx context.Context) (any, error) {
	client, err := c.tailscaleClient()
	if err != nil {
		return nil, err
	}
	keys, err := client.ListKeys(ctx)
	if err != nil {
		return nil, err
	}
	for i := range keys {
		keys[i].Capabilities = nil
	}
	return keys, nil
}

func (c *aiConsole) tailscaleWrite(ctx context.Context, args map[string]any) (any, error) {
	client, err := c.tailscaleClient()
	if err != nil {
		return nil, err
	}
	deviceID := argString(args, "device_id")
	if deviceID == "" {
		return nil, fmt.Errorf("device_id is required")
	}
	action := argString(args, "action")
	switch action {
	case "set_routes":
		routes := argStringSlice(args, "routes")
		enabled, err := client.SetDeviceRoutes(ctx, deviceID, routes)
		if err != nil {
			return nil, err
		}
		return map[string]any{"status": "ok", "enabled_routes": enabled}, nil
	case "authorize", "deauthorize":
		authorized := action == "authorize"
		if err := client.SetDeviceAuthorized(ctx, deviceID, authorized); err != nil {
			return nil, err
		}
		return map[string]any{"status": "ok", "authorized": authorized}, nil
	case "disable_key_expiry", "enable_key_expiry":
		disabled := action == "disable_key_expiry"
		if err := client.SetDeviceKeyExpiry(ctx, deviceID, disabled); err != nil {
			return nil, err
		}
		return map[string]any{"status": "ok", "key_expiry_disabled": disabled}, nil
	default:
		return nil, fmt.Errorf("unsupported Tailscale action %q", action)
	}
}

func (c *aiConsole) saveAIEndpoint(args map[string]any) (any, error) {
	cfg := loadAIConfig(c.db)
	id := strings.TrimSpace(argString(args, "id"))
	baseURL := strings.TrimSpace(argString(args, "base_url"))
	if baseURL != "" {
		if err := validateAIBaseURL(baseURL); err != nil {
			return nil, err
		}
	}
	enabled := true
	if value, ok := args["enabled"]; ok {
		enabled = argBool(value)
	}
	var endpoint *aiEndpoint
	if id == "" {
		id = newAIEndpointID()
		cfg.Endpoints = append(cfg.Endpoints, aiEndpoint{ID: id, Enabled: enabled})
	}
	for i := range cfg.Endpoints {
		if cfg.Endpoints[i].ID == id {
			endpoint = &cfg.Endpoints[i]
			break
		}
	}
	if endpoint == nil {
		return nil, fmt.Errorf("AI endpoint not found")
	}
	if value := strings.TrimSpace(argString(args, "name")); value != "" {
		endpoint.Name = value
	}
	if baseURL != "" {
		endpoint.BaseURL = baseURL
	}
	if value := strings.TrimSpace(argString(args, "models_path")); value != "" {
		endpoint.ModelsPath = value
	}
	if value := strings.TrimSpace(argString(args, "default_model")); value != "" {
		endpoint.DefaultModel = value
	}
	endpoint.Enabled = enabled
	if strings.TrimSpace(argString(args, "api_key")) != "" {
		if err := c.db.SaveEncryptedSetting(aiEndpointKeySetting(id), argString(args, "api_key")); err != nil {
			return nil, err
		}
	}
	if argBool(args["clear_api_key"]) {
		_ = c.db.DeleteSetting(aiEndpointKeySetting(id))
	}
	if cfg.DefaultEndpointID == "" {
		cfg.DefaultEndpointID = id
	}
	if err := saveAIConfig(c.db, cfg); err != nil {
		return nil, err
	}
	return aiPublicConfig(c.db, loadAIConfig(c.db)), nil
}

func (c *aiConsole) deleteAIEndpoint(args map[string]any) (any, error) {
	id := argString(args, "id")
	cfg := loadAIConfig(c.db)
	out := make([]aiEndpoint, 0, len(cfg.Endpoints))
	found := false
	for _, endpoint := range cfg.Endpoints {
		if endpoint.ID == id {
			found = true
			continue
		}
		out = append(out, endpoint)
	}
	if !found {
		return nil, fmt.Errorf("AI endpoint not found")
	}
	cfg.Endpoints = out
	_ = c.db.DeleteSetting(aiEndpointKeySetting(id))
	if err := saveAIConfig(c.db, cfg); err != nil {
		return nil, err
	}
	return aiPublicConfig(c.db, loadAIConfig(c.db)), nil
}

func (c *aiConsole) setDefaultAIEndpoint(args map[string]any) (any, error) {
	id := argString(args, "endpoint_id")
	cfg := loadAIConfig(c.db)
	found := false
	for i := range cfg.Endpoints {
		if cfg.Endpoints[i].ID == id {
			found = true
			if model := strings.TrimSpace(argString(args, "model")); model != "" {
				cfg.Endpoints[i].DefaultModel = model
			}
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("AI endpoint not found")
	}
	cfg.DefaultEndpointID = id
	if err := saveAIConfig(c.db, cfg); err != nil {
		return nil, err
	}
	return aiPublicConfig(c.db, loadAIConfig(c.db)), nil
}

func (c *aiConsole) listSSHHosts() (any, error) {
	hosts, err := c.db.ListSSHHosts()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, map[string]any{
			"id": host.ID, "name": host.Name, "host": host.Host, "port": host.Port, "username": host.Username,
		})
	}
	return out, nil
}

func (c *aiConsole) listAIEndpoints() any {
	cfg := loadAIConfig(c.db)
	return aiPublicConfig(c.db, cfg)
}

func argString(args map[string]any, key string) string {
	if value, ok := args[key]; ok {
		if text, ok := value.(string); ok {
			return text
		}
	}
	return ""
}

func argBool(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(typed, "true") || typed == "1"
	default:
		return false
	}
}

func argStringSlice(args map[string]any, key string) []string {
	value, ok := args[key]
	if !ok {
		return nil
	}
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		parts := strings.Split(typed, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	default:
		return nil
	}
}

type aiConsoleTool struct {
	Name        string
	Description string
	Parameters  map[string]any
	Write       bool
	Summary     func(map[string]any) string
	Run         func(context.Context, map[string]any) (any, error)
}

func aiObject(properties map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{
		"type": "object", "properties": properties, "required": required,
		"additionalProperties": false,
	}
}

func (c *aiConsole) tools() []aiConsoleTool {
	return []aiConsoleTool{
		{
			Name: "guard_snapshot", Description: "Read a compact snapshot of Guard: nodes, containers, Proxmox clusters, WARP profiles, Tailscale devices, SSH hosts and AI endpoints.",
			Parameters: aiObject(map[string]any{}),
			Run: func(ctx context.Context, _ map[string]any) (any, error) {
				containers, _ := c.listContainers(ctx, "")
				proxmox, _ := c.listProxmoxClusters()
				profiles, _ := c.listWARPProfiles(ctx)
				devices, _ := c.listTailscaleDevices(ctx)
				hosts, _ := c.listSSHHosts()
				nodes, _ := c.nodeList()
				return map[string]any{
					"nodes": nodes, "containers": containers, "proxmox_clusters": proxmox,
					"warp_profiles": profiles, "tailscale_devices": devices,
					"ssh_hosts": hosts, "ai": c.listAIEndpoints(),
				}, nil
			},
		},
		{
			Name: "list_nodes", Description: "List Guard nodes (local and registered agents).",
			Parameters: aiObject(map[string]any{}),
			Run:        func(_ context.Context, _ map[string]any) (any, error) { return c.nodeList() },
		},
		{
			Name: "rename_node", Description: "Rename a registered Guard agent node.",
			Parameters: aiObject(map[string]any{"node": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"}}, "node", "name"),
			Write:      true,
			Summary: func(args map[string]any) string {
				return fmt.Sprintf("Renommer le nœud %s en %s", argString(args, "node"), argString(args, "name"))
			},
			Run: func(_ context.Context, args map[string]any) (any, error) {
				nodeID, _, err := c.resolveNode(argString(args, "node"))
				if err != nil {
					return nil, err
				}
				if nodeID == 0 {
					return nil, fmt.Errorf("the local node cannot be renamed")
				}
				node, err := c.db.RenameAgentNode(nodeID, strings.TrimSpace(argString(args, "name")))
				if err != nil {
					return nil, err
				}
				return node, nil
			},
		},
		{
			Name: "list_containers", Description: "List containers on all nodes or on a specific node. node may be 'local', a node name or an id.",
			Parameters: aiObject(map[string]any{"node": map[string]any{"type": "string"}}),
			Run: func(ctx context.Context, args map[string]any) (any, error) {
				containers, err := c.listContainers(ctx, argString(args, "node"))
				if err != nil {
					return nil, err
				}
				if len(containers) > 200 {
					containers = containers[:200]
				}
				return containers, nil
			},
		},
		{
			Name: "container_action", Description: "Start, stop, restart, pause or unpause a container.",
			Parameters: aiObject(map[string]any{
				"node": map[string]any{"type": "string"}, "container": map[string]any{"type": "string"},
				"action": map[string]any{"type": "string", "enum": []string{"start", "stop", "restart", "pause", "unpause"}},
			}, "container", "action"),
			Write: true,
			Summary: func(args map[string]any) string {
				return fmt.Sprintf("%s le conteneur %s sur %s", argString(args, "action"), argString(args, "container"), argString(args, "node"))
			},
			Run: c.containerAction,
		},
		{
			Name: "list_proxmox_clusters", Description: "List configured Proxmox clusters (without secrets).",
			Parameters: aiObject(map[string]any{}),
			Run:        func(_ context.Context, _ map[string]any) (any, error) { return c.listProxmoxClusters() },
		},
		{
			Name: "list_warp_profiles", Description: "List Cloudflare Zero Trust WARP device profiles and their split tunnel configuration.",
			Parameters: aiObject(map[string]any{}),
			Run:        func(ctx context.Context, _ map[string]any) (any, error) { return c.listWARPProfiles(ctx) },
		},
		{
			Name: "update_warp_profile", Description: "Update a WARP profile. include and exclude are arrays of {address|host, description}; they are mutually exclusive. fallback_domains is an array of {suffix, description, dns_server[]}.",
			Parameters: aiObject(map[string]any{
				"profile_id": map[string]any{"type": "string"}, "enabled": map[string]any{"type": "boolean"},
				"include":          map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
				"exclude":          map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
				"fallback_domains": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			}, "profile_id"),
			Write: true,
			Summary: func(args map[string]any) string {
				return fmt.Sprintf("Modifier le profil WARP %s", argString(args, "profile_id"))
			},
			Run: c.updateWARPProfile,
		},
		{
			Name: "list_tailscale_devices", Description: "List Tailscale devices, routes, online state and key expiry.",
			Parameters: aiObject(map[string]any{}),
			Run:        func(ctx context.Context, _ map[string]any) (any, error) { return c.listTailscaleDevices(ctx) },
		},
		{
			Name: "list_tailscale_keys", Description: "List Tailscale authentication keys (without secrets).",
			Parameters: aiObject(map[string]any{}),
			Run:        func(ctx context.Context, _ map[string]any) (any, error) { return c.listTailscaleKeys(ctx) },
		},
		{
			Name: "tailscale_action", Description: "Manage a Tailscale device: set_routes (routes[]), authorize, deauthorize, disable_key_expiry, enable_key_expiry.",
			Parameters: aiObject(map[string]any{
				"device_id": map[string]any{"type": "string"},
				"action":    map[string]any{"type": "string", "enum": []string{"set_routes", "authorize", "deauthorize", "disable_key_expiry", "enable_key_expiry"}},
				"routes":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			}, "device_id", "action"),
			Write: true,
			Summary: func(args map[string]any) string {
				return fmt.Sprintf("%s sur l’appareil Tailscale %s", argString(args, "action"), argString(args, "device_id"))
			},
			Run: c.tailscaleWrite,
		},
		{
			Name: "list_ssh_hosts", Description: "List SSH bastion hosts (without private keys).",
			Parameters: aiObject(map[string]any{}),
			Run:        func(_ context.Context, _ map[string]any) (any, error) { return c.listSSHHosts() },
		},
		{
			Name:        "ssh_exec",
			Description: "Execute a non-interactive shell command on a registered SSH bastion host (through its relay agent) and return stdout/stderr plus the exit code. Requires user approval. Use this instead of asking the user to run a command manually. The command runs as the SSH host's configured user; avoid interactive commands and sudo password prompts.",
			Parameters: aiObject(map[string]any{
				"host":            map[string]any{"type": "string"},
				"command":         map[string]any{"type": "string"},
				"timeout_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": aiSSHMaxTimeout},
			}, "host", "command"),
			Write: true,
			Summary: func(args map[string]any) string {
				command := strings.ReplaceAll(strings.TrimSpace(argString(args, "command")), "\n", " ")
				return fmt.Sprintf("Exécuter sur %s : %s", argString(args, "host"), truncateEventText(command, 160))
			},
			Run: c.sshExec,
		},
		{
			Name: "list_ai_endpoints", Description: "List configured AI endpoints, models, default endpoint and whether an API key is stored.",
			Parameters: aiObject(map[string]any{}),
			Run:        func(_ context.Context, _ map[string]any) (any, error) { return c.listAIEndpoints(), nil },
		},
		{
			Name: "save_ai_endpoint", Description: "Create or update an OpenAI-compatible AI endpoint. Set id to update an existing endpoint.",
			Parameters: aiObject(map[string]any{
				"id": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"},
				"base_url": map[string]any{"type": "string"}, "models_path": map[string]any{"type": "string"},
				"default_model": map[string]any{"type": "string"}, "api_key": map[string]any{"type": "string"},
				"clear_api_key": map[string]any{"type": "boolean"}, "enabled": map[string]any{"type": "boolean"},
			}, "name", "base_url"),
			Write: true,
			Summary: func(args map[string]any) string {
				if id := argString(args, "id"); id != "" {
					return fmt.Sprintf("Modifier l’endpoint IA %s", id)
				}
				return fmt.Sprintf("Créer l’endpoint IA %s", argString(args, "name"))
			},
			Run: func(_ context.Context, args map[string]any) (any, error) { return c.saveAIEndpoint(args) },
		},
		{
			Name: "delete_ai_endpoint", Description: "Delete an AI endpoint by id.",
			Parameters: aiObject(map[string]any{"id": map[string]any{"type": "string"}}, "id"),
			Write:      true,
			Summary: func(args map[string]any) string {
				return fmt.Sprintf("Supprimer l’endpoint IA %s", argString(args, "id"))
			},
			Run: func(_ context.Context, args map[string]any) (any, error) { return c.deleteAIEndpoint(args) },
		},
		{
			Name:        "list_update_events",
			Description: "List recent container update and Compose deployment events (failures by default) with status, error message, logs and AI diagnosis. Use it before retrying a failed update.",
			Parameters: aiObject(map[string]any{
				"node":          map[string]any{"type": "string"},
				"container":     map[string]any{"type": "string"},
				"limit":         map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
				"failures_only": map[string]any{"type": "boolean"},
			}),
			Run: c.listUpdateEvents,
		},
		{
			Name:        "get_job",
			Description: "Read the status, result or error of an asynchronous job started by upgrade_container.",
			Parameters:  aiObject(map[string]any{"job_id": map[string]any{"type": "string"}}, "job_id"),
			Run:         c.getJob,
		},
		{
			Name:        "upgrade_container",
			Description: "Start an asynchronous container update (pull, sandbox test, promote, automatic rollback). force defaults to true for an explicit update. Returns a job_id to poll with get_job. Critical services require confirm_critical=true.",
			Parameters: aiObject(map[string]any{
				"node":             map[string]any{"type": "string"},
				"container":        map[string]any{"type": "string"},
				"target_image":     map[string]any{"type": "string"},
				"force":            map[string]any{"type": "boolean"},
				"confirm_critical": map[string]any{"type": "boolean"},
			}, "container"),
			Write: true,
			Summary: func(args map[string]any) string {
				return fmt.Sprintf("Mettre à jour le conteneur %s sur %s", argString(args, "container"), argString(args, "node"))
			},
			Run: c.upgradeContainer,
		},
		{
			Name: "set_default_ai_endpoint", Description: "Set the default AI endpoint and optionally its model.",
			Parameters: aiObject(map[string]any{"endpoint_id": map[string]any{"type": "string"}, "model": map[string]any{"type": "string"}}, "endpoint_id"),
			Write:      true,
			Summary: func(args map[string]any) string {
				return fmt.Sprintf("Définir l’endpoint IA %s par défaut", argString(args, "endpoint_id"))
			},
			Run: func(_ context.Context, args map[string]any) (any, error) { return c.setDefaultAIEndpoint(args) },
		},
	}
}

func argInt(args map[string]any, key string) int {
	switch value := args[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			return parsed
		}
	}
	return 0
}

func isUpdateFailureStatus(status string) bool {
	switch status {
	case "error", "failed", "test-failed", "rolled-back", "rollback-failed", "critical-hold":
		return true
	}
	return false
}

func (c *aiConsole) listUpdateEvents(ctx context.Context, args map[string]any) (any, error) {
	if c.db == nil {
		return nil, fmt.Errorf("event journal unavailable")
	}
	limit := argInt(args, "limit")
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	node := strings.TrimSpace(argString(args, "node"))
	if strings.EqualFold(node, "local") || node == "0" {
		node = c.localNode
	}
	eventsList, err := c.db.ListEvents(ctx, store.EventFilter{
		Kinds:     []string{eventContainerUpdate, eventContainerRollback, eventComposeApply, eventStackDeploy},
		Node:      node,
		Container: strings.TrimSpace(argString(args, "container")),
		Limit:     limit,
	})
	if err != nil {
		return nil, err
	}
	failuresOnly := true
	if _, ok := args["failures_only"]; ok {
		failuresOnly = argBool(args["failures_only"])
	}
	out := make([]map[string]any, 0, len(eventsList))
	for _, event := range eventsList {
		if failuresOnly && !isUpdateFailureStatus(event.Status) {
			continue
		}
		out = append(out, map[string]any{
			"id": event.ID, "created_at": event.CreatedAt, "node": event.Node,
			"container": event.Container, "image": event.Image, "image_to": event.ImageTo,
			"status":  event.Status,
			"message": truncateEventText(event.Message, 2<<10),
			"details": truncateEventText(event.Details, 12<<10),
			"actor":   event.Actor, "source": event.Source,
		})
	}
	return out, nil
}

func (c *aiConsole) getJob(_ context.Context, args map[string]any) (any, error) {
	if c.jobs == nil {
		return nil, fmt.Errorf("job store unavailable")
	}
	id := strings.TrimSpace(argString(args, "job_id"))
	if id == "" {
		return nil, fmt.Errorf("job_id is required")
	}
	record, ok := c.jobs.get(id)
	if !ok {
		return nil, fmt.Errorf("job %q not found (jobs are kept for one hour)", id)
	}
	return record, nil
}

func (c *aiConsole) inspectLocalContainer(ctx context.Context, ref string) (dockerTypes.ContainerJSON, error) {
	if c.dockerCli == nil {
		return dockerTypes.ContainerJSON{}, fmt.Errorf("docker client unavailable")
	}
	list, err := c.dockerCli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return dockerTypes.ContainerJSON{}, err
	}
	for _, item := range list {
		match := strings.HasPrefix(item.ID, ref)
		if !match {
			for _, name := range item.Names {
				if strings.TrimPrefix(name, "/") == ref {
					match = true
					break
				}
			}
		}
		if match {
			return c.dockerCli.ContainerInspect(ctx, item.ID)
		}
	}
	return dockerTypes.ContainerJSON{}, fmt.Errorf("container %q not found", ref)
}

func (c *aiConsole) upgradeContainer(ctx context.Context, args map[string]any) (any, error) {
	if c.engine == nil && c.hub == nil {
		return nil, fmt.Errorf("update engine unavailable")
	}
	if c.jobs == nil {
		return nil, fmt.Errorf("job store unavailable")
	}
	nodeID, _, err := c.resolveNode(argString(args, "node"))
	if err != nil {
		return nil, err
	}
	containerRef := strings.TrimSpace(argString(args, "container"))
	if containerRef == "" {
		return nil, fmt.Errorf("container is required")
	}
	targetImage := strings.TrimSpace(argString(args, "target_image"))
	force := true
	if _, ok := args["force"]; ok {
		force = argBool(args["force"])
	}
	confirmCritical := argBool(args["confirm_critical"])
	// Confirming a critical service is the operator's explicit go-ahead, which
	// is what `force` encodes for the update engine (critical hold / notify).
	if confirmCritical && !force {
		force = true
	}

	containerName := containerRef
	if nodeID == 0 {
		inspect, err := c.inspectLocalContainer(ctx, containerRef)
		if err != nil {
			return nil, err
		}
		containerName = strings.TrimPrefix(inspect.Name, "/")
		containerRef = inspect.ID
		if c.critical != nil && c.critical.IsCritical(inspect) && !confirmCritical {
			return nil, fmt.Errorf("container %s is critical; set confirm_critical=true after operator review", strings.TrimPrefix(inspect.Name, "/"))
		}
	} else {
		if name := remoteContainerName(c.hub, nodeID, containerRef); name != "" {
			containerName = name
		}
		if c.critical != nil && !confirmCritical {
			if name, ok := c.critical.RemoteCriticalName(c.hub, nodeID, containerRef); ok {
				return nil, fmt.Errorf("container %s is critical; set confirm_critical=true after operator review", name)
			}
		}
	}

	nodeName := nodeNameFor(c.db, nodeID, c.localNode)
	actor := "ai-console"
	record := c.jobs.start(func(jobCtx context.Context) (any, error) {
		result, runErr := runContainerUpgrade(jobCtx, c.engine, c.hub, nodeID, containerRef, targetImage, force, confirmCritical)
		recordUpdateOutcome(c.db, nodeName, actor, "ai", containerName, targetImage, result, runErr)
		if runErr != nil {
			return nil, runErr
		}
		return result, nil
	})
	return map[string]any{
		"job_id": record.ID, "status": record.Status,
		"node": nodeName, "container": containerRef,
	}, nil
}

func (c *aiConsole) findTool(name string) (aiConsoleTool, bool) {
	for _, tool := range c.tools() {
		if tool.Name == name {
			return tool, true
		}
	}
	return aiConsoleTool{}, false
}

func (c *aiConsole) toolSpecs() []map[string]any {
	tools := c.tools()
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		out = append(out, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters,
			},
		})
	}
	return out
}

// aiWorkerError turns the worker/provider JSON error into a concise message and
// never forwards an HTML error page to the browser.
func aiWorkerError(status int, body []byte) error {
	var payload struct {
		Detail any `json:"detail"`
	}
	if err := json.Unmarshal(body, &payload); err == nil && payload.Detail != nil {
		switch detail := payload.Detail.(type) {
		case string:
			return fmt.Errorf("AI worker error (HTTP %d): %s", status, detail)
		case map[string]any:
			message, _ := detail["error"].(string)
			provider, _ := detail["provider_response"].(string)
			if message == "" {
				message = "provider error"
			}
			if provider != "" {
				provider = strings.TrimSpace(provider)
				if len(provider) > 500 {
					provider = provider[:500] + "…"
				}
				return fmt.Errorf("AI worker error (HTTP %d): %s — %s", status, message, provider)
			}
			return fmt.Errorf("AI worker error (HTTP %d): %s", status, message)
		}
	}
	text := strings.TrimSpace(string(body))
	if text == "" || strings.HasPrefix(text, "<") {
		return fmt.Errorf("AI worker error (HTTP %d)", status)
	}
	if len(text) > 500 {
		text = text[:500] + "…"
	}
	return fmt.Errorf("AI worker error (HTTP %d): %s", status, text)
}

func (c *aiConsole) complete(ctx context.Context, endpoint aiEndpoint, apiKey string, messages []aiChatMessage) (aiChatMessage, error) {
	payload := map[string]any{
		"base_url": endpoint.BaseURL, "api_key": apiKey, "model": endpoint.DefaultModel,
		"messages": messages, "tools": c.toolSpecs(),
	}
	raw, _ := json.Marshal(payload)
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Post(aiWorkerURL+"/ai/chat", "application/json", bytes.NewReader(raw))
	if err != nil {
		return aiChatMessage{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return aiChatMessage{}, aiWorkerError(resp.StatusCode, body)
	}
	var result struct {
		Message aiChatMessage `json:"message"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return aiChatMessage{}, err
	}
	return result.Message, nil
}

func toolResultMessage(callID, _ string, value any) aiChatMessage {
	raw, _ := json.Marshal(value)
	return aiChatMessage{Role: "tool", Content: string(raw), ToolCallID: callID}
}

func (c *aiConsole) runChat(ctx context.Context, endpoint aiEndpoint, apiKey string, messages []aiChatMessage) ([]aiChatMessage, *aiPendingAction, error) {
	for iteration := 0; iteration < 8; iteration++ {
		assistant, err := c.complete(ctx, endpoint, apiKey, messages)
		if err != nil {
			return messages, nil, err
		}
		messages = append(messages, assistant)
		if len(assistant.ToolCalls) == 0 {
			return messages, nil, nil
		}
		pendingCreated := false
		var pendingAction *aiPendingAction
		for _, call := range assistant.ToolCalls {
			if pendingCreated {
				messages = append(messages, toolResultMessage(call.ID, call.Function.Name, map[string]string{"error": "not executed: another action is pending approval"}))
				continue
			}
			tool, ok := c.findTool(call.Function.Name)
			if !ok {
				messages = append(messages, toolResultMessage(call.ID, call.Function.Name, map[string]string{"error": "unknown tool"}))
				continue
			}
			var args map[string]any
			if strings.TrimSpace(call.Function.Arguments) != "" {
				_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
			}
			if args == nil {
				args = map[string]any{}
			}
			if tool.Write {
				pendingID := newAIEndpointID()
				summary := tool.Name
				if tool.Summary != nil {
					summary = tool.Summary(args)
				}
				action := aiPendingAction{
					ID: pendingID, Tool: tool.Name, Summary: summary, Arguments: args,
					ToolCallID: call.ID, CreatedAt: time.Now(),
				}
				c.putPending(action)
				pendingCreated = true
				pendingAction = &action
				continue
			}
			result, err := tool.Run(ctx, args)
			if err != nil {
				result = map[string]string{"error": err.Error()}
			}
			messages = append(messages, toolResultMessage(call.ID, tool.Name, result))
		}
		if pendingAction != nil {
			return messages, pendingAction, nil
		}
	}
	return messages, nil, fmt.Errorf("AI tool loop limit reached")
}

func registerAIConsoleRoutes(mux *http.ServeMux, console *aiConsole, provider *oidc.Provider) {
	admin := func(w http.ResponseWriter, r *http.Request) bool {
		if !hasPermission(provider, r, PermissionAIConsole) {
			http.Error(w, "administrator access required", http.StatusForbidden)
			return false
		}
		return true
	}

	mux.HandleFunc("POST /api/ai/chat", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Messages   []aiChatMessage `json:"messages"`
			EndpointID string          `json:"endpoint_id"`
			Model      string          `json:"model"`
			Approval   *struct {
				ActionID string `json:"action_id"`
				Approved bool   `json:"approved"`
			} `json:"approval"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg := loadAIConfig(console.db)
		endpoint, apiKey := selectAIEndpoint(console.db, cfg, req.EndpointID, req.Model)
		if endpoint.ID == "" || strings.TrimSpace(endpoint.BaseURL) == "" {
			http.Error(w, "no AI endpoint configured", http.StatusBadRequest)
			return
		}
		messages := make([]aiChatMessage, 0, len(req.Messages)+1)
		messages = append(messages, aiChatMessage{
			Role: "system",
			Content: "Tu es la console Homelab Guard. Tu peux inspecter et modifier l’infrastructure via les outils. " +
				"Utilise toujours les outils pour vérifier l’état réel avant de répondre. Les outils d’écriture ne sont pas exécutés " +
				"immédiatement : l’utilisateur doit approuver l’action dans l’interface. Pour agir sur un hôte SSH enregistré, utilise " +
				"ssh_exec (approbation requise) au lieu de demander à l’utilisateur de lancer la commande lui-même ; la commande est " +
				"non interactive et renvoie sa sortie et son code de retour. Ne prétends jamais qu’une action a réussi avant d’avoir " +
				"reçu le résultat de l’outil. Réponds dans la langue de l’utilisateur et sois concis.",
		})
		for _, message := range req.Messages {
			if message.Role != "system" {
				messages = append(messages, message)
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
		defer cancel()
		if req.Approval != nil {
			action, ok := console.takePending(req.Approval.ActionID)
			if !ok {
				http.Error(w, "pending action not found or expired", http.StatusNotFound)
				return
			}
			result := any(map[string]string{"status": "rejected", "message": "action rejected by user"})
			if req.Approval.Approved {
				tool, found := console.findTool(action.Tool)
				if !found {
					result = map[string]string{"error": "unknown tool"}
				} else if value, err := tool.Run(ctx, action.Arguments); err != nil {
					result = map[string]string{"error": err.Error()}
				} else {
					result = value
				}
			}
			callID := action.ToolCallID
			if callID == "" {
				callID = req.Approval.ActionID
			}
			messages = append(messages, toolResultMessage(callID, action.Tool, result))
		}
		next, pending, err := console.runChat(ctx, endpoint, apiKey, messages)
		if err != nil {
			requestID := newRequestID()
			log.Printf("ai chat failed: id=%s endpoint=%s model=%s: %v",
				requestID, sanitizeLogValue(endpoint.Name), sanitizeLogValue(endpoint.DefaultModel), err)
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"error":      "ai_console_error",
				"message":    truncateEventText(err.Error(), 1200),
				"request_id": requestID,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": next, "pending_action": pending})
	})
}
