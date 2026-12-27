package updater

import (
	"testing"
)

func TestOrderComposeServicesHonoursDependsOn(t *testing.T) {
	doc := `
services:
  app:
    image: app:1
    depends_on:
      - db
  web:
    image: web:1
    depends_on:
      db:
        condition: service_healthy
  db:
    image: postgres:16
`
	services, err := ParseComposeServices(doc, map[string]string{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	order := make([]string, 0, len(services))
	for _, svc := range services {
		order = append(order, svc.Service)
	}
	if order[0] != "db" {
		t.Fatalf("database must be deployed first, got %v", order)
	}
	if order[1] != "app" || order[2] != "web" {
		t.Fatalf("unexpected order: %v", order)
	}
}

func TestDependsOnParsing(t *testing.T) {
	svc, err := ParseComposeService(`
services:
  api:
    image: api:1
    depends_on:
      - db
      - cache
`, "api", map[string]string{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(svc.DependsOn) != 2 || svc.DependsOn[0] != "db" || svc.DependsOn[1] != "cache" {
		t.Fatalf("depends_on = %v", svc.DependsOn)
	}
}

func TestOrderComposeServicesCycleFallsBack(t *testing.T) {
	services := []*ComposeService{
		{Service: "b", DependsOn: []string{"a"}},
		{Service: "a", DependsOn: []string{"b"}},
	}
	ordered := orderComposeServices(services)
	if len(ordered) != 2 || ordered[0].Service != "a" || ordered[1].Service != "b" {
		t.Fatalf("cycle fallback = %v", []string{ordered[0].Service, ordered[1].Service})
	}
}
