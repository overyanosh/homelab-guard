package tailscale

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const apiBase = "https://api.tailscale.com/api/v2"

type Config struct {
	APIKey  string
	Tailnet string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	if strings.TrimSpace(cfg.Tailnet) == "" {
		cfg.Tailnet = "-"
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: 25 * time.Second}}
}

type Device struct {
	ID                 string   `json:"id"`
	NodeID             string   `json:"nodeId"`
	Name               string   `json:"name"`
	Hostname           string   `json:"hostname"`
	OS                 string   `json:"os"`
	User               string   `json:"user"`
	Addresses          []string `json:"addresses"`
	Tags               []string `json:"tags"`
	Authorized         bool     `json:"authorized"`
	ConnectedToControl bool     `json:"connectedToControl"`
	KeyExpiryDisabled  bool     `json:"keyExpiryDisabled"`
	LastSeen           string   `json:"lastSeen"`
	Created            string   `json:"created"`
	Expires            string   `json:"expires"`
	ClientVersion      string   `json:"clientVersion"`
	AdvertisedRoutes   []string `json:"advertisedRoutes"`
	EnabledRoutes      []string `json:"enabledRoutes"`
}

type AuthKey struct {
	ID            string   `json:"id"`
	KeyType       string   `json:"keyType"`
	Description   string   `json:"description"`
	Created       string   `json:"created"`
	Expires       string   `json:"expires"`
	ExpirySeconds int      `json:"expirySeconds"`
	Scopes        []string `json:"scopes"`
	Reusable      bool     `json:"reusable"`
	Ephemeral     bool     `json:"ephemeral"`
	Preauthorized bool     `json:"preauthorized"`
	Capabilities  any      `json:"capabilities"`
}

type CreateKeyOptions struct {
	Description   string
	ExpirySeconds int
	Reusable      bool
	Ephemeral     bool
	Preauthorized bool
	Tags          []string
}

type CreatedKey struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	AuthKey
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return fmt.Errorf("tailscale API key is not configured")
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(raw))
		var envelope struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &envelope) == nil && envelope.Message != "" {
			message = envelope.Message
		}
		return fmt.Errorf("tailscale API error (HTTP %d): %s", resp.StatusCode, message)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ListDevices(ctx context.Context) ([]Device, error) {
	var result struct {
		Devices []Device `json:"devices"`
	}
	path := fmt.Sprintf("/tailnet/%s/devices?fields=all", url.PathEscape(c.cfg.Tailnet))
	if err := c.do(ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, err
	}
	return result.Devices, nil
}

func (c *Client) GetDevice(ctx context.Context, id string) (*Device, error) {
	var device Device
	if err := c.do(ctx, http.MethodGet, "/device/"+url.PathEscape(id), nil, &device); err != nil {
		return nil, err
	}
	return &device, nil
}

func (c *Client) SetDeviceRoutes(ctx context.Context, id string, routes []string) ([]string, error) {
	var result struct {
		AdvertisedRoutes []string `json:"advertisedRoutes"`
		EnabledRoutes    []string `json:"enabledRoutes"`
	}
	body := map[string][]string{"routes": routes}
	if err := c.do(ctx, http.MethodPost, "/device/"+url.PathEscape(id)+"/routes", body, &result); err != nil {
		return nil, err
	}
	return result.EnabledRoutes, nil
}

func (c *Client) ListKeys(ctx context.Context) ([]AuthKey, error) {
	var result struct {
		Keys []AuthKey `json:"keys"`
	}
	path := fmt.Sprintf("/tailnet/%s/keys", url.PathEscape(c.cfg.Tailnet))
	if err := c.do(ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, err
	}
	return result.Keys, nil
}

func (c *Client) CreateKey(ctx context.Context, opts CreateKeyOptions) (*CreatedKey, error) {
	create := map[string]any{
		"reusable":      opts.Reusable,
		"ephemeral":     opts.Ephemeral,
		"preauthorized": opts.Preauthorized,
	}
	if len(opts.Tags) > 0 {
		create["tags"] = opts.Tags
	}
	body := map[string]any{
		"capabilities": map[string]any{
			"devices": map[string]any{"create": create},
		},
		"expirySeconds": opts.ExpirySeconds,
		"description":   opts.Description,
	}
	var created CreatedKey
	path := fmt.Sprintf("/tailnet/%s/keys", url.PathEscape(c.cfg.Tailnet))
	if err := c.do(ctx, http.MethodPost, path, body, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

func (c *Client) RevokeKey(ctx context.Context, id string) error {
	path := fmt.Sprintf("/tailnet/%s/keys/%s", url.PathEscape(c.cfg.Tailnet), url.PathEscape(id))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

func (c *Client) GetACL(ctx context.Context) (string, error) {
	path := fmt.Sprintf("/tailnet/%s/acl", url.PathEscape(c.cfg.Tailnet))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+path, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("tailscale ACL error (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return string(raw), nil
}

func (c *Client) GetDNS(ctx context.Context) (map[string]any, error) {
	out := map[string]any{}
	var nameservers struct {
		DNS []string `json:"dns"`
	}
	path := fmt.Sprintf("/tailnet/%s/dns/nameservers", url.PathEscape(c.cfg.Tailnet))
	if err := c.do(ctx, http.MethodGet, path, nil, &nameservers); err == nil {
		out["nameservers"] = nameservers.DNS
	}
	var search struct {
		SearchPaths []string `json:"searchPaths"`
	}
	path = fmt.Sprintf("/tailnet/%s/dns/searchpaths", url.PathEscape(c.cfg.Tailnet))
	if err := c.do(ctx, http.MethodGet, path, nil, &search); err == nil {
		out["search_paths"] = search.SearchPaths
	}
	return out, nil
}
