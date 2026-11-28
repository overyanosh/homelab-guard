package criticaltypes

import "testing"

func TestDefaultsMatch(t *testing.T) {
	cfg := Defaults()
	cases := []struct {
		image, name, id string
		ok              bool
	}{
		{"adguard/adguardhome:v1.0.0", "adguard-master", "dns", true},
		{"pihole/pihole:latest", "pihole", "dns", true},
		{"ghcr.io/goauthentik/server:2026.5", "authentik-server", "auth", true},
		{"authelia/authelia:latest", "authelia", "auth", true},
		{"traefik:v3", "traefik", "proxy", true},
		{"cloudflare/cloudflared:latest", "cloudflared", "cloudflared", true},
		{"localhost/homelab-guard:latest", "homelab-guard", "homelab-guard", true},
		{"nginx:alpine", "web", "", false},
		{"postgres:16", "db", "", false},
	}
	for _, tc := range cases {
		cat, ok := cfg.Match(tc.image, tc.name)
		if ok != tc.ok {
			t.Fatalf("%s/%s: got ok=%v want %v", tc.image, tc.name, ok, tc.ok)
		}
		if ok && cat.ID != tc.id {
			t.Fatalf("%s/%s: got category %q want %q", tc.image, tc.name, cat.ID, tc.id)
		}
	}
}

func TestDisabled(t *testing.T) {
	cfg := Defaults()
	cfg.Enabled = false
	if _, ok := cfg.Match("adguard/adguardhome"); ok {
		t.Fatal("disabled config must not match")
	}
	cfg = Defaults()
	cfg.Categories[0].Enabled = false
	if _, ok := cfg.Match("adguard/adguardhome"); ok {
		t.Fatal("disabled category must not match")
	}
}

func TestGlobPattern(t *testing.T) {
	if !MatchPatterns([]string{"*dns*"}, "my-dns-server") {
		t.Fatal("glob should match")
	}
	if MatchPatterns([]string{"dns*"}, "my-dns-server") {
		t.Fatal("glob without leading star should not match mid-string")
	}
}

func TestNormalizeRejectsDuplicateIDs(t *testing.T) {
	cfg := Config{Categories: []Category{{ID: "dns"}, {ID: "dns"}}}
	if err := cfg.Normalize(); err == nil {
		t.Fatal("duplicate id must be rejected")
	}
}

func TestNormalizeDeduplicatesPatterns(t *testing.T) {
	cfg := Config{Categories: []Category{{ID: "dns", Patterns: []string{"adguard", " AdGuard ", ""}}}}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Categories[0].Patterns; len(got) != 1 || got[0] != "adguard" {
		t.Fatalf("unexpected patterns: %#v", got)
	}
}
