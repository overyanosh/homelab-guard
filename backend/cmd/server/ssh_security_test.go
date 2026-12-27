package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"golang.org/x/crypto/ssh"
)

func testAuthorizedKey(t *testing.T) (ssh.PublicKey, string, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatalf("new public key: %v", err)
	}
	return pub, string(ssh.MarshalAuthorizedKey(pub)), ssh.FingerprintSHA256(pub)
}

func TestValidateSSHReadyHostKey(t *testing.T) {
	key, authorized, fingerprint := testAuthorizedKey(t)
	_, otherAuthorized, otherFingerprint := testAuthorizedKey(t)

	t.Run("first contact reports a key", func(t *testing.T) {
		host := &store.SSHHost{}
		got, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{HostKey: authorized})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got == nil || !strings.EqualFold(ssh.FingerprintSHA256(got), fingerprint) {
			t.Fatalf("unexpected key: %v", got)
		}
	})

	t.Run("first contact without key is rejected", func(t *testing.T) {
		host := &store.SSHHost{}
		if _, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{}); err == nil {
			t.Fatal("first contact without host key should fail closed")
		}
	})

	t.Run("known key needs no repeated report", func(t *testing.T) {
		host := &store.SSHHost{HostKey: authorized, HostKeyFingerprint: fingerprint}
		got, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{})
		if err != nil || got != nil {
			t.Fatalf("known key should accept empty report: key=%v err=%v", got, err)
		}
	})

	t.Run("pinned fingerprint match", func(t *testing.T) {
		host := &store.SSHHost{ExpectedHostKeyFingerprint: fingerprint}
		if _, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{HostKey: authorized}); err != nil {
			t.Fatalf("matching pinned fingerprint rejected: %v", err)
		}
	})

	t.Run("pinned fingerprint mismatch", func(t *testing.T) {
		host := &store.SSHHost{ExpectedHostKeyFingerprint: otherFingerprint}
		if _, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{HostKey: authorized}); err == nil {
			t.Fatal("mismatched pinned fingerprint accepted")
		}
	})

	t.Run("stored key match", func(t *testing.T) {
		host := &store.SSHHost{HostKey: authorized}
		if _, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{HostKey: authorized}); err != nil {
			t.Fatalf("matching stored key rejected: %v", err)
		}
	})

	t.Run("stored key mismatch", func(t *testing.T) {
		host := &store.SSHHost{HostKey: authorized}
		if _, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{HostKey: otherAuthorized}); err == nil {
			t.Fatal("different stored key accepted")
		}
	})

	t.Run("garbage key", func(t *testing.T) {
		host := &store.SSHHost{}
		if _, err := validateSSHReadyHostKey(host, agenthub.SSHEvent{HostKey: "not-a-key"}); err == nil {
			t.Fatal("invalid host key accepted")
		}
	})

	if !strings.EqualFold(ssh.FingerprintSHA256(key), fingerprint) {
		t.Fatal("test key fingerprint mismatch")
	}
}

func TestNormalizeSSHHostInput(t *testing.T) {
	req := &store.SSHHost{Name: " prod ", Host: " [2001:db8::10] ", Port: 0, Username: " root "}
	if err := normalizeSSHHostInput(req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Name != "prod" || req.Host != "2001:db8::10" || req.Port != 22 || req.Username != "root" {
		t.Fatalf("unexpected normalized host: %+v", req)
	}

	invalid := []store.SSHHost{
		{Name: "", Host: "host", Port: 22, Username: "root"},
		{Name: "prod", Host: "bad host", Port: 22, Username: "root"},
		{Name: "prod", Host: "host", Port: 70000, Username: "root"},
		{Name: "prod\n", Host: "host", Port: 22, Username: "root"},
	}
	for _, tc := range invalid {
		if err := normalizeSSHHostInput(&tc); err == nil {
			t.Fatalf("invalid SSH host accepted: %+v", tc)
		}
	}
}
