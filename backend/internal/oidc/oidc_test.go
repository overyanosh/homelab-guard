package oidc

import (
	"encoding/base64"
	"testing"
)

func TestRandomToken(t *testing.T) {
	first, err := RandomToken(24)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	second, err := RandomToken(24)
	if err != nil {
		t.Fatalf("RandomToken: %v", err)
	}
	if first == second {
		t.Fatal("two tokens must differ")
	}
	raw, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil {
		t.Fatalf("token is not URL-safe base64: %v", err)
	}
	if len(raw) != 24 {
		t.Fatalf("decoded length = %d, want 24", len(raw))
	}
}
