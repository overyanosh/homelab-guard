package main

import (
	"reflect"
	"testing"
)

func TestIntersectAgentCapabilities(t *testing.T) {
	got := intersectAgentCapabilities([]string{"docker", "exec", "ssh", "proxmox"}, []string{"ssh", "proxmox"})
	want := []string{"ssh", "proxmox"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected intersection %+v, want %+v", got, want)
	}
	if !hasAgentCapability(got, "ssh") || hasAgentCapability(got, "docker") {
		t.Fatalf("unexpected capability checks for %+v", got)
	}
}
