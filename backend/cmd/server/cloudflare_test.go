package main

import (
	"reflect"
	"testing"
)

func TestDesiredIngressRulePreservesOptions(t *testing.T) {
	existing := map[string]any{
		"hostname": "stock.lebas.me",
		"service":  "https://nginx-proxy-manager",
		"originRequest": map[string]any{
			"noTLSVerify":      true,
			"originServerName": "stock.lebas.me",
			"matchSNItoHost":   false,
		},
	}
	got := desiredIngressRule(existing, "stock.lebas.me", "https://nginx-proxy-manager")
	if !reflect.DeepEqual(existing, got) {
		t.Fatalf("existing rule was not preserved:\nwant %#v\ngot  %#v", existing, got)
	}

	fresh := desiredIngressRule(nil, "new.lebas.me", "https://nginx-proxy-manager")
	if fresh["hostname"] != "new.lebas.me" || fresh["service"] != "https://nginx-proxy-manager" {
		t.Fatalf("unexpected fresh rule: %#v", fresh)
	}
	origin := fresh["originRequest"].(map[string]any)
	if origin["noTLSVerify"] != true || origin["originServerName"] != "new.lebas.me" {
		t.Fatalf("unexpected originRequest: %#v", origin)
	}
}

func TestEnsureCatchAll(t *testing.T) {
	rules := []any{map[string]any{"hostname": "a.lebas.me", "service": "https://npm"}}
	got := ensureCatchAll(rules)
	if len(got) != 2 || ingressRuleString(got[1], "service") != "http_status:404" {
		t.Fatalf("catch-all not appended: %#v", got)
	}
	again := ensureCatchAll(got)
	if !reflect.DeepEqual(got, again) {
		t.Fatalf("catch-all duplicated: %#v", again)
	}
}

func TestCIDRCovers(t *testing.T) {
	if !cidrCovers("172.20.0.0/16", "172.20.0.0/16") {
		t.Fatal("exact subnet should be covered")
	}
	if !cidrCovers("172.16.0.0/12", "172.20.0.0/16") {
		t.Fatal("broader subnet should cover")
	}
	if cidrCovers("172.20.0.0/24", "172.20.0.0/16") {
		t.Fatal("smaller subnet must not cover")
	}
}
