package proxmox

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fakeSender struct {
	action  string
	payload any
	reply   string
	err     error
}

func (f *fakeSender) SendCommand(_ int64, action string, payload any, _ time.Duration) (json.RawMessage, error) {
	f.action = action
	f.payload = payload
	return json.RawMessage(f.reply), f.err
}

func TestAgentTransportRoundTrip(t *testing.T) {
	sender := &fakeSender{reply: `{"status":200,"headers":{"Content-Type":["application/json"]},"body":"{\"data\":[]}"}`}
	tr := NewAgentTransport(sender, 7)
	req, err := http.NewRequest(http.MethodGet, "https://pve.example.com:8006/api2/json/cluster/resources?type=node", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "PVEAPIToken=user@pve!t=secret")
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != `{"data":[]}` {
		t.Fatalf("unexpected response: %d %s", resp.StatusCode, body)
	}
	if sender.action != "proxmox_request" {
		t.Fatalf("unexpected action %q", sender.action)
	}
	payload, ok := sender.payload.(agentProxmoxRequest)
	if !ok {
		t.Fatalf("unexpected payload type %T", sender.payload)
	}
	if !strings.Contains(payload.URL, "/api2/json/cluster/resources") {
		t.Fatalf("unexpected payload: %#v", payload)
	}
	if !strings.Contains(payload.Path, "/api2/json/cluster/resources?type=node") {
		t.Fatalf("path not forwarded: %#v", payload)
	}
	if payload.TimeoutMS != 20000 {
		t.Fatalf("unexpected agent request timeout: %d", payload.TimeoutMS)
	}
	if got := payload.Headers["Authorization"]; len(got) != 0 {
		t.Fatalf("authorization header must never be forwarded by Guard: %#v", payload.Headers)
	}
}

func TestAgentTransportError(t *testing.T) {
	sender := &fakeSender{reply: `{"error":"Proxmox URL must use http or https"}`}
	tr := NewAgentTransport(sender, 7)
	req, _ := http.NewRequest(http.MethodGet, "https://pve.example.com:8006/api2/json/cluster/resources", nil)
	if _, err := tr.RoundTrip(req); err == nil {
		t.Fatal("expected error")
	}
}
