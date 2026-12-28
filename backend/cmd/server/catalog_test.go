package main

import (
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/labels"
)

func TestBuildCatalogServicesAndLinks(t *testing.T) {
	containers := []catalogContainer{
		{Node: "NAS", Name: "npm", Image: "nginx-proxy-manager", State: "running", Networks: []string{"proxy"}, Guard: labels.GuardConfig{Group: "edge", Enabled: true}},
		{Node: "NAS", Name: "sonarr", Image: "sonarr:latest", State: "running", Stack: "media", Networks: []string{"proxy", "media"}, Guard: labels.GuardConfig{Group: "media", Enabled: true, Stateful: true}},
		{Node: "NAS", Name: "radarr", Image: "radarr:latest", State: "running", Stack: "media", Networks: []string{"media"}, Guard: labels.GuardConfig{Group: "media"}},
		{Node: "Dockerbay", Name: "sonarr", Image: "sonarr:latest", State: "exited", Networks: []string{"proxy"}, Guard: labels.GuardConfig{Group: "media"}},
		{Node: "NAS", Name: "bridge-only", Image: "x", State: "running", Networks: []string{"bridge"}},
	}
	proxies := []catalogProxy{
		{Domains: []string{"sonarr.example.com"}, Scheme: "https", ForwardHost: "sonarr", ForwardPort: 8989, Enabled: true},
		{Domains: []string{"disabled.example.com"}, ForwardHost: "radarr", Enabled: false},
	}

	got := buildCatalog(containers, proxies, nil)
	if len(got.Services) != 5 {
		t.Fatalf("services = %d, want 5", len(got.Services))
	}
	byID := map[string]CatalogService{}
	for _, service := range got.Services {
		byID[service.ID] = service
	}
	// NPM resolves names on its own node, so the NAS sonarr gets the URL even
	// though Dockerbay also has a sonarr.
	if urls := byID["NAS/sonarr"].URLs; len(urls) != 1 || urls[0] != "https://sonarr.example.com" {
		t.Fatalf("NAS sonarr URLs = %+v", urls)
	}
	if urls := byID["Dockerbay/sonarr"].URLs; len(urls) != 0 {
		t.Fatalf("Dockerbay sonarr must not inherit the NPM URL: %+v", urls)
	}
	if urls := byID["NAS/radarr"].URLs; len(urls) != 0 {
		t.Fatalf("disabled proxy must not add a URL: %+v", urls)
	}

	kinds := map[string]int{}
	for _, link := range got.Links {
		kinds[link.Kind]++
	}
	if kinds["stack"] != 1 { // sonarr ↔ radarr
		t.Fatalf("stack links = %d, want 1 (%+v)", kinds["stack"], got.Links)
	}
	if kinds["network"] != 2 { // npm ↔ sonarr on proxy, sonarr ↔ radarr on media
		t.Fatalf("network links = %d, want 2 (%+v)", kinds["network"], got.Links)
	}
	if kinds["proxy"] != 1 { // npm → sonarr
		t.Fatalf("proxy links = %d, want 1 (%+v)", kinds["proxy"], got.Links)
	}
}

func TestBuildCatalogNetworkScopedToNode(t *testing.T) {
	got := buildCatalog([]catalogContainer{
		{Node: "NAS", Name: "a", Networks: []string{"shared"}},
		{Node: "Dockerbay", Name: "b", Networks: []string{"shared"}},
	}, nil, nil)
	for _, link := range got.Links {
		if link.Kind == "network" {
			t.Fatalf("cross-node network link must not be inferred: %+v", link)
		}
	}
}

func TestBuildCatalogDeduplicatesNamesPerNode(t *testing.T) {
	got := buildCatalog([]catalogContainer{
		{Node: "NAS", Name: "svc", Image: "one"},
		{Node: "NAS", Name: "svc", Image: "two"},
	}, nil, nil)
	if len(got.Services) != 1 || got.Services[0].Image != "one" {
		t.Fatalf("services = %+v", got.Services)
	}
}
