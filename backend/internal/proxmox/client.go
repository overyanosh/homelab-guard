package proxmox

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	authHeader string
	httpClient *http.Client
}

type ClusterResource struct {
	ID       string  `json:"id"`
	Type     string  `json:"type"`
	Node     string  `json:"node"`
	VMID     int     `json:"vmid,omitempty"`
	Name     string  `json:"name,omitempty"`
	Status   string  `json:"status,omitempty"`
	CPU      float64 `json:"cpu,omitempty"`
	MaxCPU   int     `json:"maxcpu,omitempty"`
	Mem      int64   `json:"mem,omitempty"`
	MaxMem   int64   `json:"maxmem,omitempty"`
	Disk     int64   `json:"disk,omitempty"`
	MaxDisk  int64   `json:"maxdisk,omitempty"`
	Uptime   int64   `json:"uptime,omitempty"`
	Template int     `json:"template,omitempty"`
	Tags     string  `json:"tags,omitempty"`
}

type CloneRequest struct {
	NewID       int    `json:"newid"`
	Name        string `json:"name"`
	TargetNode  string `json:"target,omitempty"`
	FullClone   bool   `json:"full"`
	Storage     string `json:"storage,omitempty"`
	Description string `json:"description,omitempty"`
}

type pveEnvelope[T any] struct {
	Data T `json:"data"`
}

func NewClient(endpoint, tokenID, tokenSecret string, insecureTLS bool) (*Client, error) {
	return NewClientWithTransport(endpoint, tokenID, tokenSecret, insecureTLS, nil)
}

// NewClientWithTransport allows the HTTP round trips to be executed remotely
// (e.g. through an agent's outbound WebSocket). A nil transport keeps the
// default direct HTTP client.
func NewClientWithTransport(endpoint, tokenID, tokenSecret string, insecureTLS bool, transport http.RoundTripper) (*Client, error) {
	baseURL, err := ValidateEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	if transport == nil {
		transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: insecureTLS},
		}
	}
	return &Client{
		baseURL:    baseURL + "/api2/json",
		authHeader: fmt.Sprintf("PVEAPIToken=%s=%s", tokenID, tokenSecret),
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   25 * time.Second,
		},
	}, nil
}

// ValidateEndpoint normalises and validates a user-provided Proxmox endpoint.
// The endpoint is intentionally configurable (self-hosted Proxmox often uses a
// private host/port), but only http(s) URLs without credentials, query or
// fragment are accepted. Configuration is restricted to administrators.
func ValidateEndpoint(endpoint string) (string, error) {
	raw := strings.TrimSpace(endpoint)
	if raw == "" {
		return "", fmt.Errorf("Proxmox endpoint is required")
	}
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", fmt.Errorf("Proxmox endpoint must use http or https")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid Proxmox endpoint: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("Proxmox endpoint must use http or https")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("Proxmox endpoint must include a host")
	}
	if u.User != nil {
		return "", fmt.Errorf("Proxmox endpoint must not contain credentials")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", fmt.Errorf("Proxmox endpoint must not contain a query, fragment or opaque part")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func (c *Client) doRequest(method, path string, form url.Values, out any) error {
	return c.doRequestContext(context.Background(), method, path, form, out)
}

func (c *Client) doRequestContext(ctx context.Context, method, path string, form url.Values, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.authHeader)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	// The Proxmox endpoint is an intentional, administrator-configured target.
	// ValidateEndpoint restricts it to http(s) and creation is admin-only, so
	// this outbound request is the feature itself rather than an SSRF sink.
	// lgtm[go/request-forgery]
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("proxmox request failed: %w", err)
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("proxmox API error (%d): %s", resp.StatusCode, bytes.TrimSpace(rawBody))
	}

	if out != nil {
		return json.Unmarshal(rawBody, out)
	}
	return nil
}

func (c *Client) GetClusterResources(resourceType string) ([]ClusterResource, error) {
	path := "/cluster/resources"
	if resourceType != "" {
		path += "?type=" + url.QueryEscape(resourceType)
	}
	var env pveEnvelope[[]ClusterResource]
	if err := c.doRequest(http.MethodGet, path, nil, &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

// GetGuestIPs returns the addresses reported by the guest (QEMU guest agent or
// LXC interfaces). Stopped/agentless guests return an error, which callers
// should treat as "IP not reported".
func (c *Client) GetGuestIPs(ctx context.Context, node, guestType string, vmid int) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	node = url.PathEscape(node)
	switch guestType {
	case "qemu":
		var env pveEnvelope[struct {
			Result []struct {
				Name        string `json:"name"`
				IPAddresses []struct {
					Address string `json:"ip-address"`
					Type    string `json:"ip-address-type"`
				} `json:"ip-addresses"`
			} `json:"result"`
		}]
		path := fmt.Sprintf("/nodes/%s/qemu/%d/agent/network-get-interfaces", node, vmid)
		if err := c.doRequestContext(ctx, http.MethodGet, path, nil, &env); err != nil {
			return nil, err
		}
		var out []string
		for _, iface := range env.Data.Result {
			for _, ip := range iface.IPAddresses {
				if addr := cleanIPAddress(ip.Address); isUsefulIP(addr) {
					out = append(out, addr)
				}
			}
		}
		return uniqueSortedIPs(out), nil
	case "lxc":
		var env pveEnvelope[[]struct {
			Name  string `json:"name"`
			Inet  string `json:"inet"`
			Inet6 string `json:"inet6"`
		}]
		path := fmt.Sprintf("/nodes/%s/lxc/%d/interfaces", node, vmid)
		if err := c.doRequestContext(ctx, http.MethodGet, path, nil, &env); err != nil {
			return nil, err
		}
		var out []string
		for _, iface := range env.Data {
			for _, raw := range strings.Fields(strings.ReplaceAll(iface.Inet, ",", " ")) {
				if addr := cleanIPAddress(raw); isUsefulIP(addr) {
					out = append(out, addr)
				}
			}
			for _, raw := range strings.Fields(strings.ReplaceAll(iface.Inet6, ",", " ")) {
				if addr := cleanIPAddress(raw); isUsefulIP(addr) {
					out = append(out, addr)
				}
			}
		}
		return uniqueSortedIPs(out), nil
	default:
		return nil, fmt.Errorf("unsupported guest type: %s", guestType)
	}
}

// GetGuestDiskUsage returns the used and total bytes of the guest's primary
// filesystem, as reported by the QEMU guest agent.
func (c *Client) GetGuestDiskUsage(ctx context.Context, node, guestType string, vmid int) (used, total int64, err error) {
	if guestType != "qemu" {
		return 0, 0, fmt.Errorf("disk usage is only available for qemu guests")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	var env pveEnvelope[struct {
		Result []struct {
			Mountpoint string `json:"mountpoint"`
			TotalBytes int64  `json:"total-bytes"`
			UsedBytes  int64  `json:"used-bytes"`
		} `json:"result"`
	}]
	path := fmt.Sprintf("/nodes/%s/qemu/%d/agent/get-fsinfo", url.PathEscape(node), vmid)
	if err := c.doRequestContext(ctx, http.MethodGet, path, nil, &env); err != nil {
		return 0, 0, err
	}

	best := -1
	for i, fs := range env.Data.Result {
		if fs.TotalBytes <= 0 {
			continue
		}
		if fs.Mountpoint == "/" || strings.EqualFold(fs.Mountpoint, `C:\`) {
			best = i
			break
		}
		if best < 0 || fs.TotalBytes > env.Data.Result[best].TotalBytes {
			best = i
		}
	}
	if best < 0 {
		return 0, 0, fmt.Errorf("no filesystem reported by the guest agent")
	}
	return env.Data.Result[best].UsedBytes, env.Data.Result[best].TotalBytes, nil
}

func cleanIPAddress(raw string) string {
	addr := strings.TrimSpace(raw)
	if i := strings.IndexByte(addr, '/'); i >= 0 {
		addr = addr[:i]
	}
	if i := strings.IndexByte(addr, '%'); i >= 0 {
		addr = addr[:i]
	}
	return addr
}

func isUsefulIP(addr string) bool {
	ip := net.ParseIP(addr)
	if ip == nil {
		return false
	}
	return !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsUnspecified() && !ip.IsMulticast()
}

func uniqueSortedIPs(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, addr := range in {
		if addr == "" || seen[addr] {
			continue
		}
		seen[addr] = true
		out = append(out, addr)
	}
	sort.SliceStable(out, func(i, j int) bool {
		i6 := strings.Contains(out[i], ":")
		j6 := strings.Contains(out[j], ":")
		if i6 != j6 {
			return !i6
		}
		return out[i] < out[j]
	})
	return out
}

func (c *Client) GuestPowerAction(node, guestType string, vmid int, action string) (string, error) {
	switch action {
	case "start", "stop", "shutdown", "reboot", "reset":
	default:
		return "", fmt.Errorf("unsupported power action: %s", action)
	}
	if guestType != "qemu" && guestType != "lxc" {
		return "", fmt.Errorf("invalid guest type: %s", guestType)
	}

	path := fmt.Sprintf("/nodes/%s/%s/%d/status/%s", node, guestType, vmid, action)
	var env pveEnvelope[string]
	if err := c.doRequest(http.MethodPost, path, nil, &env); err != nil {
		return "", err
	}
	return env.Data, nil
}

func (c *Client) CreateSnapshot(node, guestType string, vmid int, snapName, description string, includeRAM bool) (string, error) {
	form := url.Values{}
	form.Set("snapname", snapName)
	form.Set("description", description)
	if guestType == "qemu" && includeRAM {
		form.Set("vmstate", "1")
	}

	path := fmt.Sprintf("/nodes/%s/%s/%d/snapshot", node, guestType, vmid)
	var env pveEnvelope[string]
	if err := c.doRequest(http.MethodPost, path, form, &env); err != nil {
		return "", err
	}
	return env.Data, nil
}

func (c *Client) CloneVM(node string, templateID int, req CloneRequest) (string, error) {
	form := url.Values{}
	form.Set("newid", fmt.Sprintf("%d", req.NewID))
	if req.Name != "" {
		form.Set("name", req.Name)
	}
	if req.TargetNode != "" {
		form.Set("target", req.TargetNode)
	}
	if req.FullClone {
		form.Set("full", "1")
	}
	if req.Storage != "" {
		form.Set("storage", req.Storage)
	}
	if req.Description != "" {
		form.Set("description", req.Description)
	}

	path := fmt.Sprintf("/nodes/%s/qemu/%d/clone", node, templateID)
	var env pveEnvelope[string]
	if err := c.doRequest(http.MethodPost, path, form, &env); err != nil {
		return "", err
	}
	return env.Data, nil
}

func (c *Client) DeleteGuest(node, guestType string, vmid int, purge bool) (string, error) {
	path := fmt.Sprintf("/nodes/%s/%s/%d?destroy-unreferenced-disks=1", node, guestType, vmid)
	if purge {
		path += "&purge=1"
	}
	var env pveEnvelope[string]
	if err := c.doRequest(http.MethodDelete, path, nil, &env); err != nil {
		return "", err
	}
	return env.Data, nil
}
