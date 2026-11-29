package proxmox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidateEndpoint(t *testing.T) {
	valid := []string{
		"https://pve.example.com:8006",
		"http://192.0.2.10:8006",
		"https://pve.example.com/",
	}
	for _, endpoint := range valid {
		if _, err := ValidateEndpoint(endpoint); err != nil {
			t.Fatalf("ValidateEndpoint(%q) returned error: %v", endpoint, err)
		}
	}

	invalid := []string{
		"",
		"ftp://pve.example.com:8006",
		"pve.example.com:8006",
		"https://user:pass@pve.example.com:8006",
		"https://pve.example.com:8006/?foo=bar",
		"https://pve.example.com:8006/#fragment",
	}
	for _, endpoint := range invalid {
		if _, err := ValidateEndpoint(endpoint); err == nil {
			t.Fatalf("ValidateEndpoint(%q) should have failed", endpoint)
		}
	}
}

func TestValidateEndpointNormalisesTrailingSlash(t *testing.T) {
	got, err := ValidateEndpoint("https://pve.example.com:8006/")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://pve.example.com:8006" {
		t.Fatalf("unexpected normalisation: %q", got)
	}
}

func TestGuestIPsAndDiskUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api2/json/nodes/pve/qemu/100/agent/network-get-interfaces":
			_, _ = w.Write([]byte(`{"data":{"result":[
				{"name":"lo","ip-addresses":[{"ip-address":"127.0.0.1","ip-address-type":"ipv4"}]},
				{"name":"eth0","ip-addresses":[
					{"ip-address":"192.168.1.50","ip-address-type":"ipv4"},
					{"ip-address":"fe80::1","ip-address-type":"ipv6"}
				]}
			]}}`))
		case "/api2/json/nodes/pve/qemu/100/agent/get-fsinfo":
			_, _ = w.Write([]byte(`{"data":{"result":[
				{"mountpoint":"/boot","total-bytes":1073741824,"used-bytes":104857600},
				{"mountpoint":"/","total-bytes":483183820800,"used-bytes":107374182400}
			]}}`))
		case "/api2/json/nodes/pve/lxc/101/interfaces":
			_, _ = w.Write([]byte(`{"data":[{"name":"eth0","inet":"192.168.1.51/24","inet6":"fe80::2/64"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := NewClient(srv.URL, "user@pve!t", "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	ips, err := c.GetGuestIPs(context.Background(), "pve", "qemu", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 || ips[0] != "192.168.1.50" {
		t.Fatalf("unexpected qemu IPs: %v", ips)
	}
	used, total, err := c.GetGuestDiskUsage(context.Background(), "pve", "qemu", 100)
	if err != nil {
		t.Fatal(err)
	}
	if used != 107374182400 || total != 483183820800 {
		t.Fatalf("unexpected disk usage: %d/%d", used, total)
	}
	lxcIPs, err := c.GetGuestIPs(context.Background(), "pve", "lxc", 101)
	if err != nil {
		t.Fatal(err)
	}
	if len(lxcIPs) != 1 || lxcIPs[0] != "192.168.1.51" {
		t.Fatalf("unexpected lxc IPs: %v", lxcIPs)
	}
}
