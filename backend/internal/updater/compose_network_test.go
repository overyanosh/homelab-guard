package updater

import (
	"slices"
	"testing"

	dockerTypes "github.com/docker/docker/api/types"
)

func TestParseComposeServiceNetworksExternal(t *testing.T) {
	doc := `services:
  web:
    image: nginx:1.31-alpine
    networks:
      - proxy
      - bureautique
networks:
  proxy:
    external: true
  bureautique:
    external: true
`
	svc, err := ParseComposeServiceProject(doc, "web", map[string]string{}, "mystack")
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.Networks) != 2 {
		t.Fatalf("expected 2 networks, got %+v", svc.Networks)
	}
	if svc.Networks[0].Name != "proxy" || !svc.Networks[0].External {
		t.Fatalf("unexpected first network %+v", svc.Networks[0])
	}
	if svc.Networks[1].Name != "bureautique" || !svc.Networks[1].External {
		t.Fatalf("unexpected second network %+v", svc.Networks[1])
	}
}

func TestParseComposeServiceNetworksProjectPrefix(t *testing.T) {
	doc := `services:
  db:
    image: postgres:16-alpine
    networks:
      - backend
networks:
  backend: {}
`
	svc, err := ParseComposeServiceProject(doc, "db", map[string]string{}, "mystack")
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.Networks) != 1 || svc.Networks[0].Name != "mystack_backend" {
		t.Fatalf("unexpected networks %+v", svc.Networks)
	}
	if svc.Networks[0].External {
		t.Fatalf("network should not be external: %+v", svc.Networks[0])
	}
}

func TestParseComposeServiceNetworksLongForm(t *testing.T) {
	doc := `services:
  web:
    image: nginx:1.31-alpine
    networks:
      front:
        aliases:
          - web.local
        ipv4_address: 172.28.0.10
      proxy: {}
networks:
  front:
    name: custom-front
  proxy:
    external: true
`
	svc, err := ParseComposeServiceProject(doc, "web", map[string]string{}, "mystack")
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.Networks) != 2 {
		t.Fatalf("expected 2 networks, got %+v", svc.Networks)
	}
	// Long form keys are sorted: front then proxy.
	if svc.Networks[0].Name != "custom-front" || svc.Networks[0].IPv4 != "172.28.0.10" {
		t.Fatalf("unexpected first network %+v", svc.Networks[0])
	}
	if len(svc.Networks[0].Aliases) != 1 || svc.Networks[0].Aliases[0] != "web.local" {
		t.Fatalf("unexpected aliases %+v", svc.Networks[0].Aliases)
	}
	if svc.Networks[1].Name != "proxy" || !svc.Networks[1].External {
		t.Fatalf("unexpected second network %+v", svc.Networks[1])
	}
}

func TestParseComposeServiceNetworkModeWins(t *testing.T) {
	doc := `services:
  web:
    image: nginx:1.31-alpine
    network_mode: host
    networks:
      - proxy
networks:
  proxy:
    external: true
`
	svc, err := ParseComposeServiceProject(doc, "web", map[string]string{}, "mystack")
	if err != nil {
		t.Fatal(err)
	}
	if svc.NetworkMode != "host" {
		t.Fatalf("expected host network mode, got %q", svc.NetworkMode)
	}
	if len(svc.Networks) != 0 {
		t.Fatalf("network_mode should suppress networks, got %+v", svc.Networks)
	}
}

func TestParseComposeServiceRuntimeFields(t *testing.T) {
	doc := `services:
  cron:
    image: nextcloud:latest
    entrypoint: /cron.sh
    user: "33:33"
    working_dir: /var/www/html
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost/"]
      interval: 30s
      timeout: 10s
      retries: 5
      start_period: 60s
    cap_add:
      - NET_ADMIN
    stop_grace_period: 30s
`
	svc, err := ParseComposeService(doc, "cron", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if !svc.EntrypointSet || len(svc.Entrypoint) != 1 || svc.Entrypoint[0] != "/cron.sh" {
		t.Fatalf("unexpected entrypoint %+v (set=%v)", svc.Entrypoint, svc.EntrypointSet)
	}
	if svc.User != "33:33" || svc.WorkingDir != "/var/www/html" {
		t.Fatalf("unexpected user/working dir: %q %q", svc.User, svc.WorkingDir)
	}
	if svc.Healthcheck == nil {
		t.Fatal("expected healthcheck")
	}
	if len(svc.Healthcheck.Test) != 4 || svc.Healthcheck.Test[0] != "CMD" {
		t.Fatalf("unexpected healthcheck test %+v", svc.Healthcheck.Test)
	}
	if svc.Healthcheck.Interval.Seconds() != 30 || svc.Healthcheck.Retries != 5 {
		t.Fatalf("unexpected healthcheck config %+v", svc.Healthcheck)
	}
	if len(svc.CapAdd) != 1 || svc.CapAdd[0] != "NET_ADMIN" {
		t.Fatalf("unexpected cap add %+v", svc.CapAdd)
	}
	if svc.StopTimeout == nil || *svc.StopTimeout != 30 {
		t.Fatalf("unexpected stop timeout %+v", svc.StopTimeout)
	}
}

func TestParseComposeServiceExplicitEmptyEntrypoint(t *testing.T) {
	doc := `services:
  web:
    image: nginx:1.31-alpine
    entrypoint: []
`
	svc, err := ParseComposeService(doc, "web", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if !svc.EntrypointSet || len(svc.Entrypoint) != 0 {
		t.Fatalf("expected an explicit empty entrypoint, got set=%v %+v", svc.EntrypointSet, svc.Entrypoint)
	}
}

func TestBuildConfigAddsServiceAlias(t *testing.T) {
	svc := &ComposeService{
		Service: "db",
		Image:   "postgres:16-alpine",
		Networks: []ServiceNetwork{
			{Name: "app_default"},
			{Name: "proxy", External: true, Aliases: []string{"database.local"}},
		},
	}
	_, _, netCfg, err := buildConfig(dockerTypes.ContainerJSON{}, svc, svc.Image)
	if err != nil {
		t.Fatal(err)
	}
	internal := netCfg.EndpointsConfig["app_default"]
	if internal == nil || !slices.Contains(internal.Aliases, "db") {
		t.Fatalf("service alias missing on app_default: %+v", internal)
	}
	external := netCfg.EndpointsConfig["proxy"]
	if external == nil || !slices.Contains(external.Aliases, "database.local") || !slices.Contains(external.Aliases, "db") {
		t.Fatalf("service/custom alias missing on proxy: %+v", external)
	}
}
