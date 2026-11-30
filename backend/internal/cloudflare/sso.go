package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// IdentityProvider is the subset of a Cloudflare Access IdP needed by Guard.
type IdentityProvider struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Type    string         `json:"type"`
	AuthURL string         `json:"auth_url,omitempty"`
	Config  map[string]any `json:"-"`
}

// AccessApp is the subset of a Cloudflare Access application used for WARP SSO.
type AccessApp struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	Domain          string   `json:"domain"`
	AllowedIDPs     []string `json:"allowed_idps"`
	AutoRedirect    bool     `json:"auto_redirect_to_identity"`
	SessionDuration string   `json:"session_duration"`
}

// AccessOrganization is the team-level Access configuration.
type AccessOrganization struct {
	AuthDomain               string `json:"auth_domain"`
	AllowAuthenticateViaWarp bool   `json:"allow_authenticate_via_warp"`
}

// WARPSSO describes how WARP device enrollment is authenticated.
type WARPSSO struct {
	Enabled                  bool               `json:"enabled"`
	Provider                 *IdentityProvider  `json:"provider,omitempty"`
	Providers                []IdentityProvider `json:"providers"`
	LoginURL                 string             `json:"login_url,omitempty"`
	AuthDomain               string             `json:"auth_domain,omitempty"`
	AutoRedirect             bool               `json:"auto_redirect"`
	SessionDuration          string             `json:"session_duration,omitempty"`
	AllowAuthenticateViaWarp bool               `json:"allow_authenticate_via_warp"`
}

type identityProviderResponse struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Type   string         `json:"type"`
	Config map[string]any `json:"config"`
}

// GetWARPSSO inspects the Access IdPs, the WARP login application and the
// organization-level WARP authentication flag.
func (c *Client) GetWARPSSO(ctx context.Context) (*WARPSSO, error) {
	if strings.TrimSpace(c.cfg.AccountID) == "" {
		return nil, fmt.Errorf("cloudflare account ID is required")
	}

	var rawProviders []identityProviderResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/accounts/%s/access/identity_providers", c.cfg.AccountID), nil, &rawProviders); err != nil {
		return nil, err
	}
	providers := make([]IdentityProvider, 0, len(rawProviders))
	for _, p := range rawProviders {
		authURL := ""
		if v, ok := p.Config["auth_url"].(string); ok {
			authURL = v
		}
		providers = append(providers, IdentityProvider{
			ID: p.ID, Name: p.Name, Type: p.Type, AuthURL: authURL, Config: p.Config,
		})
	}

	var apps []AccessApp
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/accounts/%s/access/apps", c.cfg.AccountID), nil, &apps); err != nil {
		return nil, err
	}

	var org AccessOrganization
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/accounts/%s/access/organizations", c.cfg.AccountID), nil, &org); err != nil {
		return nil, err
	}

	out := &WARPSSO{
		Providers:                providers,
		AuthDomain:               org.AuthDomain,
		AllowAuthenticateViaWarp: org.AllowAuthenticateViaWarp,
	}
	for i := range apps {
		if apps[i].Type != "warp" {
			continue
		}
		app := apps[i]
		out.AutoRedirect = app.AutoRedirect
		out.SessionDuration = app.SessionDuration
		out.LoginURL = app.Domain
		if out.LoginURL != "" && !strings.HasPrefix(out.LoginURL, "http") {
			out.LoginURL = "https://" + out.LoginURL
		}
		if len(app.AllowedIDPs) == 1 {
			for j := range providers {
				if providers[j].ID == app.AllowedIDPs[0] {
					provider := providers[j]
					out.Provider = &provider
					out.Enabled = true
					break
				}
			}
		}
		break
	}
	return out, nil
}
