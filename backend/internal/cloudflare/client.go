package cloudflare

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

const apiBase = "https://api.cloudflare.com/client/v4"

type Config struct {
	AccountID string
	APIToken  string
	ZoneID    string
	ZoneName  string
	TunnelID  string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 25 * time.Second},
	}
}

func (c *Client) Config() Config { return c.cfg }

type APIError struct {
	Status   int
	Messages []string
}

func (e *APIError) Error() string {
	if len(e.Messages) == 0 {
		return fmt.Sprintf("cloudflare API returned HTTP %d", e.Status)
	}
	return strings.Join(e.Messages, "; ")
}

type apiEnvelope struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result json.RawMessage `json:"result"`
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	if strings.TrimSpace(c.cfg.APIToken) == "" {
		return fmt.Errorf("cloudflare API token is not configured")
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
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("invalid cloudflare response (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !env.Success {
		msgs := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			if e.Message != "" {
				msgs = append(msgs, e.Message)
			}
		}
		if len(msgs) == 0 {
			msgs = []string{fmt.Sprintf("HTTP %d", resp.StatusCode)}
		}
		return &APIError{Status: resp.StatusCode, Messages: msgs}
	}
	if out != nil && len(env.Result) > 0 && string(env.Result) != "null" {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) Verify(ctx context.Context) (string, error) {
	var result struct {
		Status string `json:"status"`
	}
	if err := c.do(ctx, http.MethodGet, "/user/tokens/verify", nil, &result); err != nil {
		return "", err
	}
	return result.Status, nil
}

// ResolveZone fills ZoneID from ZoneName when needed.
func (c *Client) ResolveZone(ctx context.Context) error {
	if c.cfg.ZoneID != "" {
		return nil
	}
	if c.cfg.ZoneName == "" {
		return fmt.Errorf("cloudflare zone name or zone ID is required")
	}
	var zones []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	path := "/zones?name=" + url.QueryEscape(c.cfg.ZoneName)
	if err := c.do(ctx, http.MethodGet, path, nil, &zones); err != nil {
		return err
	}
	if len(zones) == 0 {
		return fmt.Errorf("cloudflare zone %q not found", c.cfg.ZoneName)
	}
	c.cfg.ZoneID = zones[0].ID
	return nil
}
