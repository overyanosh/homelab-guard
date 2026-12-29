package main

import (
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

func catalogServiceByID(t *testing.T, response CatalogResponse, id string) CatalogService {
	t.Helper()
	for _, service := range response.Services {
		if service.ID == id {
			return service
		}
	}
	t.Fatalf("service %s not found in %+v", id, response.Services)
	return CatalogService{}
}

func catalogDependency(t *testing.T, response CatalogResponse, source, target string) CatalogDependency {
	t.Helper()
	for _, dependency := range response.Dependencies {
		if dependency.Source == source && dependency.Target == target {
			return dependency
		}
	}
	t.Fatalf("dependency %s -> %s not found in %+v", source, target, response.Dependencies)
	return CatalogDependency{}
}

func TestCatalogSemanticDependencies(t *testing.T) {
	containers := []catalogContainer{
		{Node: "NAS", Name: "npm", Service: "npm", Image: "nginx-proxy-manager", State: "running", Networks: []string{"proxy"}, Guard: labels.GuardConfig{Group: "edge"}},
		{Node: "NAS", Name: "cloudflared", Service: "tunnel", Image: "cloudflare/cloudflared", State: "running", Networks: []string{"proxy"}},
		{Node: "NAS", Name: "nextcloud", Service: "app", Image: "nextcloud", State: "running", Stack: "cloud",
			Networks: []string{"proxy", "cloud"}, EnvHosts: []string{"redis", "missing-host"},
			Guard: labels.GuardConfig{Group: "cloud", DependsOn: []string{"postgres", "unknown"}}},
		{Node: "NAS", Name: "postgres", Service: "db", Image: "postgres:16", State: "running", Stack: "cloud", Networks: []string{"cloud"}},
		{Node: "NAS", Name: "redis", Service: "cache", Image: "redis:7", State: "running", Stack: "cloud", Networks: []string{"cloud"}},
		{Node: "NAS", Name: "web", Service: "web", Image: "web", State: "running", Stack: "front", Networks: []string{"proxy"}},
		{Node: "NAS", Name: "api", Service: "api", Image: "api", State: "running", Stack: "front", Networks: []string{"front"}},
	}
	proxies := []catalogProxy{
		{Domains: []string{"cloud.example.com"}, Scheme: "https", ForwardHost: "nextcloud", Enabled: true},
		{Domains: []string{"disabled.example.com"}, ForwardHost: "web", Enabled: false},
	}
	composeRules := []composeRule{
		{Node: "NAS", Stack: "front", Service: "web", Targets: []string{"api"}},
	}
	manual := []store.ServiceDependency{
		{ID: 42, Source: "NAS/web", Target: "NAS/postgres", Note: "shared auth database"},
	}

	response := buildCatalog(containers, proxies, composeRules, manual, nil)

	// Networks are connectivity, never dependencies: npm and web share "proxy"
	// but there must be no edge between them.
	for _, dependency := range response.Dependencies {
		if dependency.Source == "NAS/npm" || dependency.Target == "NAS/npm" {
			if dependency.Origin != "ingress" && dependency.Origin != "ingress-path" {
				t.Fatalf("proxy network must not create a dependency: %+v", dependency)
			}
		}
	}

	if dependency := catalogDependency(t, response, "NAS/nextcloud", "NAS/postgres"); dependency.Origin != "label" || dependency.Confidence != "high" {
		t.Fatalf("label dependency = %+v", dependency)
	}
	if dependency := catalogDependency(t, response, "NAS/nextcloud", "NAS/redis"); dependency.Origin != "env" || dependency.Confidence != "medium" {
		t.Fatalf("env dependency = %+v", dependency)
	}
	if dependency := catalogDependency(t, response, "NAS/nextcloud", "NAS/npm"); dependency.Origin != "ingress" || dependency.Note != "cloud.example.com" {
		t.Fatalf("ingress dependency = %+v", dependency)
	}
	if dependency := catalogDependency(t, response, "NAS/web", "NAS/api"); dependency.Origin != "compose" {
		t.Fatalf("compose dependency = %+v", dependency)
	}
	if dependency := catalogDependency(t, response, "NAS/web", "NAS/postgres"); dependency.Origin != "manual" || dependency.ID != 42 {
		t.Fatalf("manual dependency = %+v", dependency)
	}
	if dependency := catalogDependency(t, response, "NAS/npm", "NAS/cloudflared"); dependency.Origin != "ingress-path" {
		t.Fatalf("ingress path dependency = %+v", dependency)
	}

	if urls := catalogServiceByID(t, response, "NAS/nextcloud").URLs; len(urls) != 1 || urls[0] != "https://cloud.example.com" {
		t.Fatalf("nextcloud URLs = %+v", urls)
	}
	if urls := catalogServiceByID(t, response, "NAS/web").URLs; len(urls) != 0 {
		t.Fatalf("disabled proxy must not add a URL: %+v", urls)
	}

	// The explicit unknown dependency is reported, env noise is not.
	foundWarning := false
	for _, warning := range response.Warnings {
		if strings.Contains(warning, `"unknown"`) {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Fatalf("missing unresolved label warning: %+v", response.Warnings)
	}
}

func TestCatalogDoesNotCrossNodesForEnvHints(t *testing.T) {
	response := buildCatalog([]catalogContainer{
		{Node: "NAS", Name: "app", EnvHosts: []string{"postgres"}},
		{Node: "Dockerbay", Name: "postgres"},
	}, nil, nil, nil, nil)
	if len(response.Dependencies) != 0 {
		t.Fatalf("cross-node env hint must not create a dependency: %+v", response.Dependencies)
	}
}

func TestCatalogEnvUsesOwnStackBeforeNodeService(t *testing.T) {
	// Two stacks on the same node both run a compose service named "postgres".
	// An env hint from litellm must resolve to ai-front's postgres, and the
	// unrelated CISO backend must not fall back to it.
	response := buildCatalog([]catalogContainer{
		{Node: "NAS", Name: "ciso-assistant-backend", Service: "backend", Stack: "CISO-assistant", State: "running", EnvHosts: []string{"postgres", "backend"}},
		{Node: "NAS", Name: "ciso-assistant-db", Service: "db", Stack: "CISO-assistant", State: "running"},
		{Node: "NAS", Name: "litellm-postgres", Service: "postgres", Stack: "ai-front", State: "running"},
		{Node: "NAS", Name: "litellm", Service: "litellm", Stack: "ai-front", State: "running", EnvHosts: []string{"postgres"}},
	}, nil, nil, nil, nil)

	if dependency := catalogDependency(t, response, "NAS/litellm", "NAS/litellm-postgres"); dependency.Origin != "env" {
		t.Fatalf("stack-scoped env dependency = %+v", dependency)
	}
	for _, dependency := range response.Dependencies {
		if dependency.Source == "NAS/ciso-assistant-backend" && dependency.Target == "NAS/litellm-postgres" {
			t.Fatalf("env hint must not cross stacks: %+v", dependency)
		}
		if dependency.Source == "NAS/ciso-assistant-backend" && dependency.Target == "NAS/ciso-assistant-backend" {
			t.Fatalf("self dependency: %+v", dependency)
		}
	}
}

func TestCatalogCollapsesReciprocalEdges(t *testing.T) {
	response := buildCatalog([]catalogContainer{
		{Node: "NAS", Name: "app", Service: "app", Stack: "one", EnvHosts: []string{"db"}},
		{Node: "NAS", Name: "db", Service: "db", Stack: "one", EnvHosts: []string{"app"}},
	}, nil, nil, nil, nil)

	if len(response.Dependencies) != 1 {
		t.Fatalf("reciprocal edges must collapse to one: %+v", response.Dependencies)
	}
	dependency := response.Dependencies[0]
	if !dependency.Bidirectional {
		t.Fatalf("collapsed edge must be bidirectional: %+v", dependency)
	}
	if dependency.Source != "NAS/app" || dependency.Target != "NAS/db" {
		t.Fatalf("edge must be canonical (min -> max): %+v", dependency)
	}
}

func TestCatalogManualOverridesEnv(t *testing.T) {
	response := buildCatalog([]catalogContainer{
		{Node: "NAS", Name: "app", EnvHosts: []string{"db"}},
		{Node: "NAS", Name: "db"},
	}, nil, nil, []store.ServiceDependency{
		{ID: 7, Source: "NAS/app", Target: "NAS/db", Note: "manual"},
	}, nil)
	dependency := catalogDependency(t, response, "NAS/app", "NAS/db")
	if dependency.Origin != "manual" || dependency.ID != 7 {
		t.Fatalf("manual must override env: %+v", dependency)
	}
}

func TestDetectCatalogRoleWithoutLabels(t *testing.T) {
	cases := []struct {
		name, image, service, want string
	}{
		{"npm", "jc21/nginx-proxy-manager:latest", "", catalogRoleProxy},
		{"ingress", "traefik:v3", "", catalogRoleProxy},
		{"cloudflared", "cloudflare/cloudflared:latest", "", catalogRoleTunnel},
		{"tunnel", "alpine", "cloudflared", catalogRoleTunnel},
		{"web", "nginx:1.27", "", catalogRoleApp},
		{"nextcloud", "nextcloud:apache", "app", catalogRoleApp},
	}
	for _, tc := range cases {
		if got := detectCatalogRole(tc.name, tc.image, tc.service); got != tc.want {
			t.Fatalf("detectCatalogRole(%q, %q, %q) = %q, want %q", tc.name, tc.image, tc.service, got, tc.want)
		}
	}
}
