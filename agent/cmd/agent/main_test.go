package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStackNameOf(t *testing.T) {
	cases := []struct {
		labels map[string]string
		want   string
	}{
		{map[string]string{"guard.stack": "adguard", "com.docker.compose.project": "other"}, "adguard"},
		{map[string]string{"com.docker.compose.project": "beszel"}, "beszel"},
		{map[string]string{}, ""},
	}
	for _, tc := range cases {
		if got := stackNameOf(tc.labels); got != tc.want {
			t.Fatalf("stackNameOf(%v) = %q, want %q", tc.labels, got, tc.want)
		}
	}
}

func TestServiceNameOf(t *testing.T) {
	cases := []struct {
		labels map[string]string
		names  []string
		want   string
	}{
		{map[string]string{"guard.service": "web", "com.docker.compose.service": "other"}, []string{"/c1"}, "web"},
		{map[string]string{"com.docker.compose.service": "adguard-replica"}, []string{"/adguard-replica"}, "adguard-replica"},
		{map[string]string{}, []string{"/fallback"}, "fallback"},
		{map[string]string{}, nil, ""},
	}
	for _, tc := range cases {
		if got := serviceNameOf(tc.labels, tc.names); got != tc.want {
			t.Fatalf("serviceNameOf(%v, %v) = %q, want %q", tc.labels, tc.names, got, tc.want)
		}
	}
}

func TestValidateProxmoxProxyURL(t *testing.T) {
	valid := []string{
		"https://pve.example.com:8006/api2/json/cluster/resources?type=node",
		"http://192.0.2.20:8006/api2/json/nodes/pve/status",
	}
	for _, raw := range valid {
		if _, err := validateProxmoxProxyURL(raw); err != nil {
			t.Fatalf("validateProxmoxProxyURL(%q) failed: %v", raw, err)
		}
	}
	invalid := []string{
		"ftp://pve.example.com/api2/json/cluster/resources",
		"https://pve.example.com/other/path",
		"https://user:pass@pve.example.com/api2/json/cluster/resources",
		"https://pve.example.com/api2/json/cluster/resources#frag",
	}
	for _, raw := range invalid {
		if _, err := validateProxmoxProxyURL(raw); err == nil {
			t.Fatalf("validateProxmoxProxyURL(%q) should have failed", raw)
		}
	}
}

func TestExecuteProxmoxProxy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/cluster/resources" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "PVEAPIToken=test" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	out := executeProxmoxProxy(context.Background(), proxmoxProxyRequest{
		URL:     srv.URL + "/api2/json/cluster/resources",
		Method:  http.MethodGet,
		Headers: map[string][]string{"Authorization": {"PVEAPIToken=test"}},
	})
	if out.Error != "" || out.Status != http.StatusOK || out.Body != `{"data":[]}` {
		t.Fatalf("unexpected proxy result: %#v", out)
	}
}
