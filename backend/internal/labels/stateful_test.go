package labels

import "testing"

func TestIsStatefulImage(t *testing.T) {
	cases := []struct {
		image string
		want  bool
	}{
		{"postgres:16", true},
		{"docker.io/library/postgres:16-alpine", true},
		{"bitnami/postgresql:16", true},
		{"mariadb:11", true},
		{"linuxserver/mariadb:latest", true},
		{"mongo:7", true},
		{"redis:7-alpine", true},
		{"influxdb:2.7", true},
		{"ghcr.io/immich-app/immich-server:v1", true},
		{"prometheuscommunity/postgres-exporter:v0.15", false},
		{"nginx:alpine", false},
		{"traefik:v3", false},
		{"ghcr.io/overyanosh/homelab-guard:latest", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsStatefulImage(tc.image); got != tc.want {
			t.Fatalf("IsStatefulImage(%q) = %v, want %v", tc.image, got, tc.want)
		}
	}
}

func TestGuardConfigIsStateful(t *testing.T) {
	cfg := ParseDockerLabels(map[string]string{"guard.update.stateful": "true"})
	if !cfg.IsStateful("nginx:latest") {
		t.Fatal("label should mark an otherwise stateless image as stateful")
	}
	plain := ParseDockerLabels(nil)
	if plain.IsStateful("postgres:16") != true {
		t.Fatal("postgres should be detected as stateful")
	}
	if plain.IsStateful("nginx:latest") {
		t.Fatal("nginx should not be stateful")
	}
}
