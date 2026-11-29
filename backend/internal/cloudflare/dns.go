package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type DNSRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
}

func (c *Client) ListCNAMERecords(ctx context.Context) ([]DNSRecord, error) {
	if err := c.ResolveZone(ctx); err != nil {
		return nil, err
	}
	var records []DNSRecord
	path := fmt.Sprintf("/zones/%s/dns_records?type=CNAME&per_page=200", c.cfg.ZoneID)
	if err := c.do(ctx, http.MethodGet, path, nil, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func (c *Client) findCNAME(ctx context.Context, hostname string) (*DNSRecord, error) {
	if err := c.ResolveZone(ctx); err != nil {
		return nil, err
	}
	var records []DNSRecord
	path := fmt.Sprintf("/zones/%s/dns_records?name=%s&per_page=50", c.cfg.ZoneID, url.QueryEscape(hostname))
	if err := c.do(ctx, http.MethodGet, path, nil, &records); err != nil {
		return nil, err
	}
	for i := range records {
		if strings.EqualFold(records[i].Name, hostname) {
			return &records[i], nil
		}
	}
	return nil, nil
}

// UpsertCNAME creates or updates a proxied CNAME and returns created|updated|unchanged.
func (c *Client) UpsertCNAME(ctx context.Context, hostname, target string) (string, error) {
	if err := c.ResolveZone(ctx); err != nil {
		return "", err
	}
	record, err := c.findCNAME(ctx, hostname)
	if err != nil {
		return "", err
	}
	if record != nil && !strings.EqualFold(record.Type, "CNAME") {
		return "", fmt.Errorf("DNS conflict: an existing %s record uses %s", record.Type, hostname)
	}
	if record != nil && strings.EqualFold(record.Type, "CNAME") {
		if strings.EqualFold(record.Content, target) && record.Proxied {
			return "unchanged", nil
		}
		record.Content = target
		record.Proxied = true
		path := fmt.Sprintf("/zones/%s/dns_records/%s", c.cfg.ZoneID, record.ID)
		if err := c.do(ctx, http.MethodPut, path, record, nil); err != nil {
			return "", err
		}
		return "updated", nil
	}
	body := map[string]any{
		"type":    "CNAME",
		"name":    hostname,
		"content": target,
		"proxied": true,
	}
	path := fmt.Sprintf("/zones/%s/dns_records", c.cfg.ZoneID)
	if err := c.do(ctx, http.MethodPost, path, body, nil); err != nil {
		return "", err
	}
	return "created", nil
}

// DeleteCNAME removes only a CNAME that points to target.
func (c *Client) DeleteCNAME(ctx context.Context, hostname, target string) (bool, error) {
	record, err := c.findCNAME(ctx, hostname)
	if err != nil {
		return false, err
	}
	if record == nil || !strings.EqualFold(record.Type, "CNAME") || !strings.EqualFold(record.Content, target) {
		return false, nil
	}
	path := fmt.Sprintf("/zones/%s/dns_records/%s", c.cfg.ZoneID, record.ID)
	if err := c.do(ctx, http.MethodDelete, path, nil, nil); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Client) ListDNSRecords(ctx context.Context) ([]DNSRecord, error) {
	if err := c.ResolveZone(ctx); err != nil {
		return nil, err
	}
	var records []DNSRecord
	path := fmt.Sprintf("/zones/%s/dns_records?per_page=200", c.cfg.ZoneID)
	if err := c.do(ctx, http.MethodGet, path, nil, &records); err != nil {
		return nil, err
	}
	return records, nil
}
