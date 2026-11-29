package cloudflare

import (
	"context"
	"fmt"
	"net/http"
)

type TunnelConnection struct {
	ColoName      string `json:"colo_name"`
	ClientVersion string `json:"client_version"`
}

type Tunnel struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Status       string             `json:"status"`
	RemoteConfig bool               `json:"remote_config"`
	Connections  []TunnelConnection `json:"connections"`
}

func (c *Client) GetTunnel(ctx context.Context) (*Tunnel, error) {
	if c.cfg.AccountID == "" || c.cfg.TunnelID == "" {
		return nil, fmt.Errorf("cloudflare account ID and tunnel ID are required")
	}
	var tunnel Tunnel
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s", c.cfg.AccountID, c.cfg.TunnelID)
	if err := c.do(ctx, http.MethodGet, path, nil, &tunnel); err != nil {
		return nil, err
	}
	return &tunnel, nil
}

// GetTunnelConfig returns the raw remote configuration. The map is kept raw so
// unknown fields (warp-routing, etc.) are preserved on updates.
func (c *Client) GetTunnelConfig(ctx context.Context) (map[string]any, error) {
	var result struct {
		Config map[string]any `json:"config"`
	}
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", c.cfg.AccountID, c.cfg.TunnelID)
	if err := c.do(ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, err
	}
	if result.Config == nil {
		result.Config = map[string]any{}
	}
	return result.Config, nil
}

func (c *Client) UpdateTunnelConfig(ctx context.Context, config map[string]any) error {
	path := fmt.Sprintf("/accounts/%s/cfd_tunnel/%s/configurations", c.cfg.AccountID, c.cfg.TunnelID)
	return c.do(ctx, http.MethodPut, path, map[string]any{"config": config}, nil)
}
