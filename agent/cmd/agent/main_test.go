package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/agentcrypto"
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

func TestResolveProxmoxTarget(t *testing.T) {
	cfg := &proxmoxAgentConfig{URL: "https://pve.example.com:8006"}
	cases := []struct {
		req  proxmoxProxyRequest
		want string
	}{
		{
			proxmoxProxyRequest{Path: "/api2/json/cluster/resources?type=node"},
			"https://pve.example.com:8006/api2/json/cluster/resources?type=node",
		},
		{
			// Guard may report a stale http endpoint; the agent's own
			// configuration must win.
			proxmoxProxyRequest{URL: "http://127.0.0.1:8006/api2/json/nodes/pve/status"},
			"https://pve.example.com:8006/api2/json/nodes/pve/status",
		},
		{
			proxmoxProxyRequest{Path: "/api2/json/nodes/pve/status?foo=bar"},
			"https://pve.example.com:8006/api2/json/nodes/pve/status?foo=bar",
		},
	}
	for _, tc := range cases {
		got, err := resolveProxmoxTarget(tc.req, cfg)
		if err != nil {
			t.Fatalf("resolveProxmoxTarget(%#v) failed: %v", tc.req, err)
		}
		if got.String() != tc.want {
			t.Fatalf("resolveProxmoxTarget(%#v) = %q, want %q", tc.req, got.String(), tc.want)
		}
	}

	subPathCfg := &proxmoxAgentConfig{URL: "https://pve.example.com/pve"}
	got, err := resolveProxmoxTarget(proxmoxProxyRequest{Path: "/api2/json/cluster/resources"}, subPathCfg)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "https://pve.example.com/pve/api2/json/cluster/resources" {
		t.Fatalf("unexpected subpath target: %q", got.String())
	}

	for _, req := range []proxmoxProxyRequest{
		{Path: "/other/path"},
		{Path: "/api2/json/../admin"},
		{Path: "/api2/jsonx/cluster/resources"},
		{},
	} {
		if _, err := resolveProxmoxTarget(req, cfg); err == nil {
			t.Fatalf("resolveProxmoxTarget(%#v) should have failed", req)
		}
	}
}

func TestHandleSSHOpenRejectsInvalidTarget(t *testing.T) {
	agentPriv, _, err := agentcrypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate agent key: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"host":        "bad host",
		"port":        22,
		"username":    "root",
		"agent_id":    1,
		"ssh_host_id": 1,
		"envelope":    map[string]any{},
	})
	var messages []AgentMessage
	writeJSON := func(value any) error {
		if msg, ok := value.(AgentMessage); ok {
			messages = append(messages, msg)
		}
		return nil
	}
	sessions := make(map[string]*agentSSHSession)
	handleSSHOpen(context.Background(), writeJSON, agentPriv, 1, sessions, &sync.Mutex{}, AgentMessage{
		RequestID: "ssh-invalid-target",
		Payload:   payload,
	})
	if len(sessions) != 0 {
		t.Fatalf("invalid target created a session: %d", len(sessions))
	}
	if len(messages) != 1 || messages[0].Type != "ssh_exit" || !strings.Contains(string(messages[0].Payload), "cible SSH invalide") {
		t.Fatalf("expected invalid-target ssh_exit, got %+v", messages)
	}
}

func TestExecuteProxmoxProxy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/cluster/resources" {
			http.Error(w, "bad path", http.StatusNotFound)
			return
		}
		// The agent must inject its own token and ignore whatever Guard sent.
		if r.Header.Get("Authorization") != "PVEAPIToken=user@pve!token=agent-token" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	cfg := &proxmoxAgentConfig{URL: srv.URL, TokenID: "user@pve!token", TokenSecret: "agent-token", client: &http.Client{Timeout: 5 * time.Second}}
	out := executeProxmoxProxy(context.Background(), proxmoxProxyRequest{
		URL:       "https://stale.example.com/api2/json/cluster/resources",
		Path:      "/api2/json/cluster/resources",
		Method:    http.MethodGet,
		Headers:   map[string][]string{"Authorization": {"PVEAPIToken=guard-should-not-use"}},
		TimeoutMS: 5000,
	}, cfg)
	if out.Error != "" || out.Status != http.StatusOK || out.Body != `{"data":[]}` {
		t.Fatalf("unexpected proxy result: %#v", out)
	}
}

func TestExecuteProxmoxProxyWithoutConfig(t *testing.T) {
	out := executeProxmoxProxy(context.Background(), proxmoxProxyRequest{
		Path:   "/api2/json/cluster/resources",
		Method: http.MethodGet,
	}, nil)
	if out.Error == "" {
		t.Fatal("expected an error when the agent has no Proxmox configuration")
	}
}

func TestExecuteProxmoxProxyTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	cfg := &proxmoxAgentConfig{
		URL:         srv.URL,
		TokenID:     "user@pve!token",
		TokenSecret: "agent-token",
		client:      &http.Client{Timeout: 5 * time.Second},
	}
	started := time.Now()
	out := executeProxmoxProxy(context.Background(), proxmoxProxyRequest{
		Path:      "/api2/json/cluster/resources",
		Method:    http.MethodGet,
		TimeoutMS: 50,
	}, cfg)
	if out.Error == "" {
		t.Fatal("expected a timeout error")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("request timeout was not applied: %s", elapsed)
	}
}

func TestJournalDockerAction(t *testing.T) {
	for _, action := range []string{"create", "start", "die", "destroy", "oom", "health_status: healthy"} {
		if !journalDockerAction(action) {
			t.Fatalf("%q must be journaled", action)
		}
	}
	for _, action := range []string{"exec_start: sh", "network_connect", "pull"} {
		if journalDockerAction(action) {
			t.Fatalf("%q must stay local", action)
		}
	}
}
