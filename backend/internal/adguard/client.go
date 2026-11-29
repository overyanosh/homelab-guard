package adguard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"time"
)

type Config struct {
	URL      string
	Username string
	Password string
}

type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	jar  http.CookieJar
}

func New(cfg Config) *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		cfg: cfg,
		jar: jar,
		http: &http.Client{
			Timeout: 15 * time.Second,
			Jar:     jar,
		},
	}
}

type Rewrite struct {
	Domain  string `json:"domain"`
	Answer  string `json:"answer"`
	Enabled bool   `json:"enabled"`
}

func (c *Client) login(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{
		"name":     c.cfg.Username,
		"password": c.cfg.Password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.URL, "/")+"/control/login", bytes.NewReader(body))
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
		return fmt.Errorf("adguard login failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.login(ctx); err != nil {
		return err
	}
	rawBody, _ := json.Marshal(body)
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(rawBody)
	}
	url := strings.TrimRight(c.cfg.URL, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		jar, _ := cookiejar.New(nil)
		c.jar = jar
		c.http.Jar = jar
		if err := c.login(ctx); err != nil {
			return err
		}
		req, _ = http.NewRequestWithContext(ctx, method, url, bytes.NewReader(rawBody))
		req.Header.Set("Content-Type", "application/json")
		resp, err = c.http.Do(req)
		if err != nil {
			return err
		}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("adguard API error (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ListRewrites(ctx context.Context) ([]Rewrite, error) {
	var rewrites []Rewrite
	if err := c.do(ctx, http.MethodGet, "/control/rewrite/list", nil, &rewrites); err != nil {
		return nil, err
	}
	return rewrites, nil
}

func (c *Client) AddRewrite(ctx context.Context, domain, answer string, enabled bool) error {
	return c.do(ctx, http.MethodPost, "/control/rewrite/add", map[string]any{
		"domain":  domain,
		"answer":  answer,
		"enabled": enabled,
	}, nil)
}

func (c *Client) DeleteRewrite(ctx context.Context, domain, answer string) error {
	return c.do(ctx, http.MethodPost, "/control/rewrite/delete", map[string]string{
		"domain": domain,
		"answer": answer,
	}, nil)
}

func (c *Client) Test(ctx context.Context) (int, error) {
	rewrites, err := c.ListRewrites(ctx)
	if err != nil {
		return 0, err
	}
	return len(rewrites), nil
}
