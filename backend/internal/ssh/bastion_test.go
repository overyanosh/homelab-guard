package ssh

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func testHostKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate host key: %v", err)
	}
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatalf("new public key: %v", err)
	}
	return pub
}

func TestHostKeyVerifierFirstUseCaptures(t *testing.T) {
	key := testHostKey(t)
	var captured ssh.PublicKey
	cb := hostKeyVerifier(nil, "", &captured, "host:22")

	if err := cb("host:22", &net.TCPAddr{}, key); err != nil {
		t.Fatalf("first use should be accepted: %v", err)
	}
	if captured == nil || !bytes.Equal(captured.Marshal(), key.Marshal()) {
		t.Fatalf("presented key was not captured")
	}
}

func TestHostKeyVerifierKnownKey(t *testing.T) {
	key := testHostKey(t)
	other := testHostKey(t)
	cb := hostKeyVerifier(key, "", nil, "host:22")

	if err := cb("host:22", &net.TCPAddr{}, key); err != nil {
		t.Fatalf("matching key should be accepted: %v", err)
	}
	err := cb("host:22", &net.TCPAddr{}, other)
	if err == nil || !strings.Contains(err.Error(), "host key mismatch") {
		t.Fatalf("expected mismatch error, got %v", err)
	}
	if !strings.Contains(err.Error(), ssh.FingerprintSHA256(other)) {
		t.Fatalf("mismatch error should include the presented fingerprint: %v", err)
	}
}

func TestHostKeyVerifierExpectedFingerprint(t *testing.T) {
	key := testHostKey(t)
	other := testHostKey(t)
	fingerprint := ssh.FingerprintSHA256(key)
	// Accept the padded form and a lower-case prefix, as users may paste either.
	pasted := "sha256:" + fingerprint[len("SHA256:"):] + "="

	var captured ssh.PublicKey
	cb := hostKeyVerifier(nil, pasted, &captured, "host:22")
	if err := cb("host:22", &net.TCPAddr{}, key); err != nil {
		t.Fatalf("pinned fingerprint should match: %v", err)
	}
	if captured == nil {
		t.Fatalf("key should be captured after a matching pin")
	}

	var rejected ssh.PublicKey
	cb = hostKeyVerifier(nil, fingerprint, &rejected, "host:22")
	err := cb("host:22", &net.TCPAddr{}, other)
	if err == nil || !strings.Contains(err.Error(), "fingerprint mismatch") {
		t.Fatalf("expected fingerprint mismatch, got %v", err)
	}
	if rejected != nil {
		t.Fatalf("a rejected key must not be captured")
	}
}

func TestNormalizeHostKeyFingerprint(t *testing.T) {
	key := testHostKey(t)
	fingerprint := ssh.FingerprintSHA256(key)
	cases := []struct {
		in   string
		want string
	}{
		{fingerprint, fingerprint},
		{"  " + fingerprint + "  ", fingerprint},
		{"sha256:" + fingerprint[len("SHA256:"):] + "=", fingerprint},
		{"SHA256:" + fingerprint[len("SHA256:"):] + "==", fingerprint},
	}
	for _, tc := range cases {
		if got := normalizeHostKeyFingerprint(tc.in); got != tc.want {
			t.Fatalf("normalizeHostKeyFingerprint(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
