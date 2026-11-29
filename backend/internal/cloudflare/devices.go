package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"sort"
)

type SplitTunnelEntry struct {
	Address     string `json:"address,omitempty"`
	Host        string `json:"host,omitempty"`
	Description string `json:"description,omitempty"`
}

type FallbackDomain struct {
	Suffix      string   `json:"suffix"`
	Description string   `json:"description,omitempty"`
	DNSServers  []string `json:"dns_server,omitempty"`
}

type DeviceProfile struct {
	PolicyID        string                `json:"policy_id"`
	Name            string                `json:"name"`
	Default         bool                  `json:"default"`
	Enabled         bool                  `json:"enabled"`
	Precedence      int                   `json:"precedence"`
	Match           string                `json:"match"`
	Include         []SplitTunnelEntry    `json:"include"`
	Exclude         []SplitTunnelEntry    `json:"exclude"`
	FallbackDomains []FallbackDomain      `json:"fallback_domains"`
	ServiceMode     struct{ Mode string } `json:"service_mode_v2"`
}

func (c *Client) ListDeviceProfiles(ctx context.Context) ([]DeviceProfile, error) {
	if c.cfg.AccountID == "" {
		return nil, fmt.Errorf("cloudflare account ID is required")
	}
	var defaultProfile DeviceProfile
	defaultPath := fmt.Sprintf("/accounts/%s/devices/policy", c.cfg.AccountID)
	if err := c.do(ctx, http.MethodGet, defaultPath, nil, &defaultProfile); err != nil {
		return nil, err
	}
	defaultProfile.Default = true

	var custom []DeviceProfile
	customPath := fmt.Sprintf("/accounts/%s/devices/policies", c.cfg.AccountID)
	if err := c.do(ctx, http.MethodGet, customPath, nil, &custom); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	out := make([]DeviceProfile, 0, len(custom)+1)
	// Keep only non-default custom profiles; the dedicated default endpoint is authoritative.
	for _, p := range custom {
		if p.Default || p.PolicyID == defaultProfile.PolicyID || seen[p.PolicyID] {
			continue
		}
		seen[p.PolicyID] = true
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Precedence < out[j].Precedence })
	return append(out, defaultProfile), nil
}

func (c *Client) profilePath(p DeviceProfile, suffix string) string {
	if p.Default {
		return fmt.Sprintf("/accounts/%s/devices/policy%s", c.cfg.AccountID, suffix)
	}
	return fmt.Sprintf("/accounts/%s/devices/policy/%s%s", c.cfg.AccountID, p.PolicyID, suffix)
}

func (c *Client) UpdateDeviceProfileEnabled(ctx context.Context, p DeviceProfile, enabled bool) error {
	if p.Default {
		return fmt.Errorf("the default device profile cannot be disabled")
	}
	path := c.profilePath(p, "")
	return c.do(ctx, http.MethodPatch, path, map[string]any{"enabled": enabled}, nil)
}

func (c *Client) UpdateSplitTunnel(ctx context.Context, p DeviceProfile, kind string, entries []SplitTunnelEntry) error {
	if kind != "include" && kind != "exclude" {
		return fmt.Errorf("invalid split tunnel list %q", kind)
	}
	path := c.profilePath(p, "/"+kind)
	return c.do(ctx, http.MethodPut, path, entries, nil)
}

func (c *Client) UpdateFallbackDomains(ctx context.Context, p DeviceProfile, entries []FallbackDomain) error {
	path := c.profilePath(p, "/fallback_domains")
	return c.do(ctx, http.MethodPut, path, entries, nil)
}
