package criticallabels

import (
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/criticaltypes"
)

func cfg() criticaltypes.Config { return criticaltypes.Defaults() }

func TestAugmentNoLabels(t *testing.T) {
	doc := `services:
  adguard:
    image: adguard/adguardhome:v1.0.0
    container_name: adguard
    restart: unless-stopped
`
	out, added, err := Augment(doc, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0].Service != "adguard" || added[0].CategoryID != "dns" {
		t.Fatalf("unexpected additions: %#v", added)
	}
	want := `services:
  adguard:
    labels:
      guard.critical: "true"
    image: adguard/adguardhome:v1.0.0`
	if !strings.Contains(out, want) {
		t.Fatalf("label not inserted as expected:\n%s", out)
	}
}

func TestAugmentMapLabels(t *testing.T) {
	doc := `services:
  traefik:
    image: traefik:v3
    labels:
      guard.enable: "true"
    ports:
      - "443:443"
`
	out, added, err := Augment(doc, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0].CategoryID != "proxy" {
		t.Fatalf("unexpected additions: %#v", added)
	}
	if !strings.Contains(out, "      guard.critical: \"true\"\n    ports:") {
		t.Fatalf("label not appended in labels block:\n%s", out)
	}
}

func TestAugmentListLabels(t *testing.T) {
	doc := `services:
  cloudflared:
    image: cloudflare/cloudflared:latest
    labels:
      - "guard.enable=true"
    command: tunnel run
`
	out, added, err := Augment(doc, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0].CategoryID != "cloudflared" {
		t.Fatalf("unexpected additions: %#v", added)
	}
	if !strings.Contains(out, "      - \"guard.critical=true\"\n    command:") {
		t.Fatalf("label not appended in list block:\n%s", out)
	}
}

func TestAugmentAlreadyLabelled(t *testing.T) {
	doc := `services:
  adguard:
    image: adguard/adguardhome:v1.0.0
    labels:
      guard.critical: "true"
`
	out, added, err := Augment(doc, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 0 || out != doc {
		t.Fatalf("document should be untouched: %#v\n%s", added, out)
	}
}

func TestAugmentNonCriticalUntouched(t *testing.T) {
	doc := `services:
  web:
    image: nginx:alpine
    labels:
      guard.enable: "true"
`
	out, added, err := Augment(doc, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 0 || out != doc {
		t.Fatalf("non-critical service should be untouched: %#v\n%s", added, out)
	}
}

func TestAugmentInlineLabelsSkipped(t *testing.T) {
	doc := `services:
  adguard:
    image: adguard/adguardhome:v1.0.0
    labels: {guard.enable: "true"}
`
	out, added, err := Augment(doc, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 0 || out != doc {
		t.Fatalf("inline labels must be left alone: %#v\n%s", added, out)
	}
}

func TestAugmentCRLF(t *testing.T) {
	doc := "services:\r\n  adguard:\r\n    image: adguard/adguardhome:v1.0.0\r\n"
	out, added, err := Augment(doc, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 {
		t.Fatalf("unexpected additions: %#v", added)
	}
	if !strings.Contains(out, "    labels:\r\n      guard.critical: \"true\"\r\n") {
		t.Fatalf("CRLF not preserved:\n%q", out)
	}
}

func TestAugmentDisabledConfig(t *testing.T) {
	doc := `services:
  adguard:
    image: adguard/adguardhome:v1.0.0
`
	c := cfg()
	c.InjectLabels = false
	out, added, err := Augment(doc, c)
	if err != nil || len(added) != 0 || out != doc {
		t.Fatalf("injection must be disabled: %#v %v\n%s", added, err, out)
	}
}
