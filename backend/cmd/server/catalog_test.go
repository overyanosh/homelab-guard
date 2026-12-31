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

	if availability := catalogServiceByID(t, response, "NAS/nextcloud").Availability; availability != catalogAvailabilityAvailable {
		t.Fatalf("nextcloud must be available, got %q", availability)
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

func TestCatalogIngressSelectsConfiguredProxy(t *testing.T) {
	containers := []catalogContainer{
		{Node: "NAS", Name: "nginx-proxy-manager", Service: "nginx-proxy-manager", Image: "jc21/nginx-proxy-manager:latest", State: "running"},
		{Node: "NAS", Name: "cloudflared", Service: "cloudflared", Image: "cloudflare/cloudflared:latest", State: "running"},
		{Node: "myVm", Name: "homelab-guard-npm-1", Service: "npm", Stack: "homelab-guard", Image: "jc21/nginx-proxy-manager:latest", State: "running"},
		{Node: "NAS", Name: "nextcloud", Service: "app", Stack: "cloud", Image: "nextcloud:apache", State: "running"},
	}
	proxies := []catalogProxy{
		{Domains: []string{"cloud.example.com"}, Scheme: "https", ForwardHost: "nextcloud", ForwardPort: 80, Enabled: true},
	}
	hint := catalogProxyHint{Names: []string{"nginx-proxy-manager"}, LocalNode: "NAS"}

	response := buildCatalogWithHint(containers, proxies, nil, nil, nil, hint)

	if dependency := catalogDependency(t, response, "NAS/nextcloud", "NAS/nginx-proxy-manager"); dependency.Origin != "ingress" || dependency.Note != "cloud.example.com" {
		t.Fatalf("ingress dependency = %+v", dependency)
	}
	if dependency := catalogDependency(t, response, "NAS/nginx-proxy-manager", "NAS/cloudflared"); dependency.Origin != "ingress-path" {
		t.Fatalf("ingress path dependency = %+v", dependency)
	}
	for _, dependency := range response.Dependencies {
		if dependency.Target == "myVm/homelab-guard-npm-1" && dependency.Origin == "ingress" {
			t.Fatalf("unconfigured proxy must not capture ingress: %+v", dependency)
		}
	}
}

func TestCatalogIngressPrefersProxyWithUpstreams(t *testing.T) {
	containers := []catalogContainer{
		{Node: "NAS", Name: "nginx-proxy-manager", Image: "jc21/nginx-proxy-manager:latest", State: "running"},
		{Node: "myVm", Name: "homelab-guard-npm-1", Service: "npm", Image: "jc21/nginx-proxy-manager:latest", State: "running"},
		{Node: "NAS", Name: "nextcloud", State: "running"},
	}
	proxies := []catalogProxy{
		{Domains: []string{"cloud.example.com"}, ForwardHost: "nextcloud", Enabled: true},
	}

	response := buildCatalog(containers, proxies, nil, nil, nil)

	if dependency := catalogDependency(t, response, "NAS/nextcloud", "NAS/nginx-proxy-manager"); dependency.Origin != "ingress" {
		t.Fatalf("ingress dependency = %+v", dependency)
	}
	for _, dependency := range response.Dependencies {
		if dependency.Target == "myVm/homelab-guard-npm-1" {
			t.Fatalf("empty proxy must not capture ingress: %+v", dependency)
		}
	}
}

func TestCatalogIngressFallsBackToLocalProxy(t *testing.T) {
	containers := []catalogContainer{
		{Node: "NAS", Name: "nginx-proxy-manager", Image: "jc21/nginx-proxy-manager:latest", State: "running"},
		{Node: "NAS", Name: "cloudflared", Image: "cloudflare/cloudflared:latest", State: "running"},
		{Node: "myVm", Name: "homelab-guard-npm-1", Service: "npm", Image: "jc21/nginx-proxy-manager:latest", State: "running"},
		{Node: "myVm", Name: "cloudflared", Image: "cloudflare/cloudflared:latest", State: "running"},
	}
	response := buildCatalogWithHint(containers, nil, nil, nil, nil, catalogProxyHint{LocalNode: "NAS"})
	if dependency := catalogDependency(t, response, "NAS/nginx-proxy-manager", "NAS/cloudflared"); dependency.Origin != "ingress-path" {
		t.Fatalf("local proxy tunnel dependency = %+v", dependency)
	}
	for _, dependency := range response.Dependencies {
		if dependency.Source == "myVm/homelab-guard-npm-1" {
			t.Fatalf("remote empty proxy must not be selected: %+v", dependency)
		}
	}
}

func TestProxyHintNames(t *testing.T) {
	names := proxyHintNames(integrationConfig{NPMURL: "http://192.0.2.10:81", NPMService: "https://nginx-proxy-manager"})
	want := []string{"192.0.2.10", "nginx-proxy-manager"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("proxyHintNames = %+v, want %+v", names, want)
	}
}

func TestCatalogDoesNotCrossNodesForEnvHints(t *testing.T) {
	response := buildCatalog([]catalogContainer{
		{Node: "NAS", Name: "app", EnvHosts: []string{"postgres"}},
		{Node: "node-b", Name: "postgres"},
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

func catalogServiceState(t *testing.T, services []CatalogService, id string) CatalogService {
	t.Helper()
	for _, service := range services {
		if service.ID == id {
			return service
		}
	}
	t.Fatalf("service %s not found in %+v", id, services)
	return CatalogService{}
}

func TestCatalogAvailabilityCascadesDependency(t *testing.T) {
	services := []CatalogService{
		{ID: "NAS/app", Name: "app", State: "running"},
		{ID: "NAS/db", Name: "db", State: "exited"},
		{ID: "NAS/api", Name: "api", State: "running"},
	}
	dependencies := []CatalogDependency{
		{Source: "NAS/app", Target: "NAS/db", Origin: "compose"},
		{Source: "NAS/api", Target: "NAS/app", Origin: "env"},
	}
	applyAvailability(services, dependencies)

	app := catalogServiceState(t, services, "NAS/app")
	if app.Availability != catalogAvailabilityDown || app.AvailabilityCause != "dependency" {
		t.Fatalf("app availability = %+v", app)
	}
	if len(app.AvailabilityBlockedBy) != 1 || app.AvailabilityBlockedBy[0] != "NAS/db" {
		t.Fatalf("app blocked by = %+v", app.AvailabilityBlockedBy)
	}
	api := catalogServiceState(t, services, "NAS/api")
	if api.Availability != catalogAvailabilityDown || len(api.AvailabilityBlockedBy) != 1 || api.AvailabilityBlockedBy[0] != "NAS/app" {
		t.Fatalf("api availability = %+v", api)
	}
	db := catalogServiceState(t, services, "NAS/db")
	if db.Availability != catalogAvailabilityDown || db.AvailabilityCause != "stopped" {
		t.Fatalf("db availability = %+v", db)
	}
}

func TestCatalogAvailabilityIngressChain(t *testing.T) {
	services := []CatalogService{
		{ID: "NAS/npm", Name: "npm", Role: catalogRoleProxy, State: "running"},
		{ID: "NAS/tunnel", Name: "cloudflared", Role: catalogRoleTunnel, State: "exited"},
		{ID: "NAS/app", Name: "app", State: "running", URLs: []string{"https://app.example.com"}},
	}
	dependencies := []CatalogDependency{
		{Source: "NAS/app", Target: "NAS/npm", Origin: "ingress"},
		{Source: "NAS/npm", Target: "NAS/tunnel", Origin: "ingress-path"},
	}
	applyAvailability(services, dependencies)

	app := catalogServiceState(t, services, "NAS/app")
	if app.Availability != catalogAvailabilityDegraded || app.AvailabilityCause != "ingress" {
		t.Fatalf("app availability = %+v", app)
	}
	if len(app.AvailabilityBlockedBy) != 1 || app.AvailabilityBlockedBy[0] != "NAS/tunnel" {
		t.Fatalf("app blocked by = %+v", app.AvailabilityBlockedBy)
	}
	npm := catalogServiceState(t, services, "NAS/npm")
	if npm.Availability != catalogAvailabilityDegraded || len(npm.AvailabilityBlockedBy) != 1 || npm.AvailabilityBlockedBy[0] != "NAS/tunnel" {
		t.Fatalf("npm availability = %+v", npm)
	}
	tunnel := catalogServiceState(t, services, "NAS/tunnel")
	if tunnel.Availability != catalogAvailabilityDown || tunnel.AvailabilityCause != "stopped" {
		t.Fatalf("tunnel availability = %+v", tunnel)
	}
}

func TestCatalogAvailabilityInternalDependencyIgnoresIngress(t *testing.T) {
	services := []CatalogService{
		{ID: "NAS/app", Name: "app", State: "running"},
		{ID: "NAS/svc", Name: "svc", State: "running", URLs: []string{"https://svc.example.com"}},
		{ID: "NAS/npm", Name: "npm", Role: catalogRoleProxy, State: "running"},
		{ID: "NAS/tunnel", Name: "cloudflared", Role: catalogRoleTunnel, State: "exited"},
	}
	dependencies := []CatalogDependency{
		{Source: "NAS/app", Target: "NAS/svc", Origin: "compose"},
		{Source: "NAS/svc", Target: "NAS/npm", Origin: "ingress"},
		{Source: "NAS/npm", Target: "NAS/tunnel", Origin: "ingress-path"},
	}
	applyAvailability(services, dependencies)

	if app := catalogServiceState(t, services, "NAS/app"); app.Availability != catalogAvailabilityAvailable {
		t.Fatalf("internal dependent must stay available: %+v", app)
	}
	if svc := catalogServiceState(t, services, "NAS/svc"); svc.Availability != catalogAvailabilityDegraded {
		t.Fatalf("published service must be degraded: %+v", svc)
	}
}

func TestCatalogAvailabilityUnhealthyAndStarting(t *testing.T) {
	services := []CatalogService{
		{ID: "NAS/db", Name: "db", State: "running", Status: "Up 2 minutes (unhealthy)"},
		{ID: "NAS/api", Name: "api", State: "running", Status: "Up 3 seconds (health: starting)"},
	}
	applyAvailability(services, nil)

	if db := catalogServiceState(t, services, "NAS/db"); db.Availability != catalogAvailabilityDown || db.AvailabilityCause != "unhealthy" {
		t.Fatalf("unhealthy availability = %+v", db)
	}
	if api := catalogServiceState(t, services, "NAS/api"); api.Availability != catalogAvailabilityDegraded || api.AvailabilityCause != "starting" {
		t.Fatalf("starting availability = %+v", api)
	}
}

func TestCatalogAvailabilityCycles(t *testing.T) {
	services := []CatalogService{
		{ID: "NAS/a", Name: "a", State: "running"},
		{ID: "NAS/b", Name: "b", State: "running"},
	}
	dependencies := []CatalogDependency{
		{Source: "NAS/a", Target: "NAS/b", Origin: "compose", Bidirectional: true},
	}
	applyAvailability(services, dependencies)
	if a := catalogServiceState(t, services, "NAS/a"); a.Availability != catalogAvailabilityAvailable {
		t.Fatalf("cycle of running services = %+v", a)
	}

	services[1].State = "exited"
	applyAvailability(services, dependencies)
	if a := catalogServiceState(t, services, "NAS/a"); a.Availability != catalogAvailabilityDown || a.AvailabilityCause != "dependency" {
		t.Fatalf("cycle with a stopped service = %+v", a)
	}
}

func TestCatalogOptionalLabelDependency(t *testing.T) {
	containers := []catalogContainer{
		{Node: "NAS", Name: "app", Service: "app", State: "running",
			Guard: labels.GuardConfig{DependsOn: []string{"postgres", "redis?"}}},
		{Node: "NAS", Name: "postgres", Service: "postgres", State: "running"},
		{Node: "NAS", Name: "redis", Service: "redis", State: "exited"},
		{Node: "NAS", Name: "worker", Service: "worker", State: "running",
			Guard: labels.GuardConfig{DependsOn: []string{"app"}}},
	}
	response := buildCatalog(containers, nil, nil, nil, nil)

	if dependency := catalogDependency(t, response, "NAS/app", "NAS/redis"); !dependency.Optional {
		t.Fatalf("redis? must be optional: %+v", dependency)
	}
	if dependency := catalogDependency(t, response, "NAS/app", "NAS/postgres"); dependency.Optional {
		t.Fatalf("postgres must stay blocking: %+v", dependency)
	}
	app := catalogServiceByID(t, response, "NAS/app")
	if app.Availability != catalogAvailabilityDegraded || app.AvailabilityCause != "optional" {
		t.Fatalf("optional dependency failure must degrade, not block: %+v", app)
	}
	if len(app.AvailabilityBlockedBy) != 1 || app.AvailabilityBlockedBy[0] != "NAS/redis" {
		t.Fatalf("optional blocked by = %+v", app.AvailabilityBlockedBy)
	}
	if worker := catalogServiceByID(t, response, "NAS/worker"); worker.Availability != catalogAvailabilityAvailable {
		t.Fatalf("optional failure must not propagate: %+v", worker)
	}
}

func TestCatalogBlockingLabelRemainsDefault(t *testing.T) {
	containers := []catalogContainer{
		{Node: "NAS", Name: "app", Service: "app", State: "running",
			Guard: labels.GuardConfig{DependsOn: []string{"postgres"}}},
		{Node: "NAS", Name: "postgres", Service: "postgres", State: "exited"},
	}
	response := buildCatalog(containers, nil, nil, nil, nil)
	app := catalogServiceByID(t, response, "NAS/app")
	if app.Availability != catalogAvailabilityDown || app.AvailabilityCause != "dependency" {
		t.Fatalf("blocking label must make the service unavailable: %+v", app)
	}
}

func TestSplitOptionalDependency(t *testing.T) {
	cases := []struct {
		token    string
		want     string
		optional bool
	}{
		{"redis", "redis", false},
		{"redis?", "redis", true},
		{" redis? ", "redis", true},
		{"postgres", "postgres", false},
	}
	for _, tc := range cases {
		got, optional := splitOptionalDependency(tc.token)
		if got != tc.want || optional != tc.optional {
			t.Fatalf("splitOptionalDependency(%q) = %q, %v; want %q, %v", tc.token, got, optional, tc.want, tc.optional)
		}
	}
}

func TestCollapseReciprocalKeepsMixedOptionality(t *testing.T) {
	dependencies := []CatalogDependency{
		{Source: "NAS/a", Target: "NAS/b", Origin: "label", Optional: true},
		{Source: "NAS/b", Target: "NAS/a", Origin: "label"},
	}
	out := collapseReciprocal(dependencies)
	if len(out) != 2 {
		t.Fatalf("mixed optionality must not be merged: %+v", out)
	}
}
