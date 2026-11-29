package npm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Config struct {
	URL      string
	Identity string
	Secret   string
}

type Client struct {
	cfg  Config
	http *http.Client

	mu     sync.Mutex
	token  string
	expiry time.Time
}

func New(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

type ProxyHost struct {
	ID             int      `json:"id"`
	DomainNames    []string `json:"domain_names"`
	ForwardScheme  string   `json:"forward_scheme"`
	ForwardHost    string   `json:"forward_host"`
	ForwardPort    int      `json:"forward_port"`
	Enabled        bool     `json:"enabled"`
	AccessListID   int      `json:"access_list_id"`
	AllowWebsocket bool     `json:"allow_websocket_upgrade"`
	SSLForced      bool     `json:"ssl_forced"`
}

type AccessListClient struct {
	ID        int    `json:"id"`
	Address   string `json:"address"`
	Directive string `json:"directive"`
}

type AccessList struct {
	ID         int                `json:"id"`
	Name       string             `json:"name"`
	SatisfyAny bool               `json:"satisfy_any"`
	PassAuth   bool               `json:"pass_auth"`
	Clients    []AccessListClient `json:"clients"`
}

func (c *Client) login(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expiry.Add(-2*time.Minute)) {
		return nil
	}
	payload, _ := json.Marshal(map[string]string{
		"identity": c.cfg.Identity,
		"secret":   c.cfg.Secret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.URL, "/")+"/api/tokens", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("npm login failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Token   string `json:"token"`
		Expires string `json:"expires"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if out.Token == "" {
		return fmt.Errorf("npm login returned an empty token")
	}
	c.token = out.Token
	c.expiry = time.Now().Add(23 * time.Hour)
	if out.Expires != "" {
		if t, err := time.Parse(time.RFC3339, out.Expires); err == nil {
			c.expiry = t
		}
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	if err := c.login(ctx); err != nil {
		return err
	}
	rawBody, err := json.Marshal(body)
	if err != nil && body != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(rawBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.cfg.URL, "/")+path, reader)
	if err != nil {
		return err
	}
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		// Token expired: force one re-login and retry.
		c.mu.Lock()
		c.token = ""
		c.mu.Unlock()
		if err := c.login(ctx); err != nil {
			return err
		}
		c.mu.Lock()
		token = c.token
		c.mu.Unlock()
		req2, _ := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.cfg.URL, "/")+path, bytes.NewReader(rawBody))
		req2.Header.Set("Authorization", "Bearer "+token)
		req2.Header.Set("Content-Type", "application/json")
		resp, err = c.http.Do(req2)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		raw, _ = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("npm API error (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ListProxyHosts(ctx context.Context) ([]ProxyHost, error) {
	var hosts []ProxyHost
	if err := c.do(ctx, http.MethodGet, "/api/nginx/proxy-hosts", nil, &hosts); err != nil {
		return nil, err
	}
	return hosts, nil
}

func (c *Client) GetAccessList(ctx context.Context, id int) (*AccessList, error) {
	var list AccessList
	path := fmt.Sprintf("/api/nginx/access-lists/%d?expand=clients", id)
	if err := c.do(ctx, http.MethodGet, path, nil, &list); err != nil {
		return nil, err
	}
	return &list, nil
}

func (c *Client) UpdateAccessList(ctx context.Context, list *AccessList) error {
	path := fmt.Sprintf("/api/nginx/access-lists/%d", list.ID)
	clients := make([]map[string]string, 0, len(list.Clients))
	for _, client := range list.Clients {
		clients = append(clients, map[string]string{
			"address":   client.Address,
			"directive": client.Directive,
		})
	}
	body := map[string]any{
		"name":        list.Name,
		"satisfy_any": list.SatisfyAny,
		"pass_auth":   list.PassAuth,
		"clients":     clients,
	}
	return c.do(ctx, http.MethodPut, path, body, nil)
}

type ProxyHostDetail struct {
	ID                    int            `json:"id"`
	DomainNames           []string       `json:"domain_names"`
	ForwardScheme         string         `json:"forward_scheme"`
	ForwardHost           string         `json:"forward_host"`
	ForwardPort           int            `json:"forward_port"`
	AccessListID          int            `json:"access_list_id"`
	CertificateID         int            `json:"certificate_id"`
	SSLForced             bool           `json:"ssl_forced"`
	HSTSEnabled           bool           `json:"hsts_enabled"`
	HSTSSubdomains        bool           `json:"hsts_subdomains"`
	TrustForwardedProto   bool           `json:"trust_forwarded_proto"`
	HTTP2Support          bool           `json:"http2_support"`
	BlockExploits         bool           `json:"block_exploits"`
	CachingEnabled        bool           `json:"caching_enabled"`
	AllowWebsocketUpgrade bool           `json:"allow_websocket_upgrade"`
	AdvancedConfig        string         `json:"advanced_config"`
	Enabled               bool           `json:"enabled"`
	Locations             []any          `json:"locations"`
	Meta                  map[string]any `json:"meta"`
}

type Certificate struct {
	ID          int      `json:"id"`
	NiceName    string   `json:"nice_name"`
	DomainNames []string `json:"domain_names"`
	ExpiresOn   string   `json:"expires_on"`
}

type AccessListSummary struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func (c *Client) ListCertificates(ctx context.Context) ([]Certificate, error) {
	var certs []Certificate
	if err := c.do(ctx, http.MethodGet, "/api/nginx/certificates", nil, &certs); err != nil {
		return nil, err
	}
	return certs, nil
}

func (c *Client) ListAccessLists(ctx context.Context) ([]AccessListSummary, error) {
	var lists []AccessListSummary
	if err := c.do(ctx, http.MethodGet, "/api/nginx/access-lists", nil, &lists); err != nil {
		return nil, err
	}
	return lists, nil
}

func (c *Client) CreateProxyHost(ctx context.Context, host ProxyHostDetail) (*ProxyHostDetail, error) {
	body := map[string]any{
		"domain_names":            host.DomainNames,
		"forward_scheme":          host.ForwardScheme,
		"forward_host":            host.ForwardHost,
		"forward_port":            host.ForwardPort,
		"access_list_id":          host.AccessListID,
		"certificate_id":          host.CertificateID,
		"ssl_forced":              host.SSLForced,
		"hsts_enabled":            host.HSTSEnabled,
		"hsts_subdomains":         host.HSTSSubdomains,
		"trust_forwarded_proto":   host.TrustForwardedProto,
		"http2_support":           host.HTTP2Support,
		"block_exploits":          host.BlockExploits,
		"caching_enabled":         host.CachingEnabled,
		"allow_websocket_upgrade": host.AllowWebsocketUpgrade,
		"advanced_config":         host.AdvancedConfig,
		"enabled":                 host.Enabled,
		"locations":               host.Locations,
		"meta":                    host.Meta,
	}
	var created ProxyHostDetail
	if err := c.do(ctx, http.MethodPost, "/api/nginx/proxy-hosts", body, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

func (c *Client) UpdateProxyHostAccessList(ctx context.Context, id, accessListID int) error {
	path := fmt.Sprintf("/api/nginx/proxy-hosts/%d", id)
	return c.do(ctx, http.MethodPut, path, map[string]any{"access_list_id": accessListID}, nil)
}
