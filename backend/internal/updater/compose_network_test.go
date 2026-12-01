package updater

import "testing"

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
