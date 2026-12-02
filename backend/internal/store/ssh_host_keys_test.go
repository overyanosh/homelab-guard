package store

import (
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/crypto"
	"golang.org/x/crypto/ssh"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	vault, err := crypto.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	st, err := NewStore(filepath.Join(t.TempDir(), "guard.db"), vault)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() { _ = st.db.Close() })
	return st
}

func testSSHPublicKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatalf("new public key: %v", err)
	}
	return pub
}

func TestSSHHostsMigrationAddsTOFUColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open old db: %v", err)
	}
	_, err = db.Exec(`CREATE TABLE ssh_hosts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		host TEXT NOT NULL,
		port INTEGER NOT NULL DEFAULT 22,
		username TEXT NOT NULL,
		encrypted_private_key TEXT NOT NULL,
		public_key TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		t.Fatalf("create old ssh_hosts: %v", err)
	}
	_ = db.Close()

	vault, err := crypto.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	st, err := NewStore(path, vault)
	if err != nil {
		t.Fatalf("migrate old db: %v", err)
	}
	t.Cleanup(func() { _ = st.db.Close() })

	rows, err := st.db.Query(`PRAGMA table_info(ssh_hosts)`)
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			t.Fatalf("scan table_info: %v", err)
		}
		columns[name] = true
	}
	for _, name := range []string{
		"host_key", "host_key_fingerprint", "expected_host_key_fingerprint", "host_key_first_seen",
	} {
		if !columns[name] {
			t.Fatalf("migration did not add column %q: %v", name, columns)
		}
	}
}

func TestSSHHostKeyLifecycle(t *testing.T) {
	st := newTestStore(t)
	key := testSSHPublicKey(t)
	fingerprint := ssh.FingerprintSHA256(key)
	padded := "sha256:" + fingerprint[len("SHA256:"):] + "="

	id, _, err := st.SaveSSHHost(SSHHost{
		Name:                       "test-host",
		Host:                       "192.0.2.10",
		Port:                       22,
		Username:                   "root",
		ExpectedHostKeyFingerprint: padded,
	})
	if err != nil {
		t.Fatalf("save host: %v", err)
	}

	host, err := st.GetSSHHost(id)
	if err != nil {
		t.Fatalf("get host: %v", err)
	}
	if host.ExpectedHostKeyFingerprint != fingerprint {
		t.Fatalf("expected fingerprint was not normalized: %q", host.ExpectedHostKeyFingerprint)
	}
	if host.HostKey != "" || host.HostKeyFingerprint != "" {
		t.Fatalf("new host should not have a trusted key yet")
	}

	if err := st.TrustSSHHostKey(id, key); err != nil {
		t.Fatalf("trust host key: %v", err)
	}
	host, err = st.GetSSHHost(id)
	if err != nil {
		t.Fatalf("get host after trust: %v", err)
	}
	if host.HostKey == "" || host.HostKeyFingerprint != fingerprint || host.HostKeyFirstSeen == "" {
		t.Fatalf("host key was not persisted: %+v", host)
	}

	hosts, err := st.ListSSHHosts()
	if err != nil {
		t.Fatalf("list hosts: %v", err)
	}
	if len(hosts) != 1 || hosts[0].HostKeyFingerprint != fingerprint {
		t.Fatalf("list should expose the trusted fingerprint: %+v", hosts)
	}

	if err := st.ResetSSHHostKey(id); err != nil {
		t.Fatalf("reset host key: %v", err)
	}
	host, err = st.GetSSHHost(id)
	if err != nil {
		t.Fatalf("get host after reset: %v", err)
	}
	if host.HostKey != "" || host.HostKeyFingerprint != "" || host.HostKeyFirstSeen != "" || host.ExpectedHostKeyFingerprint != "" {
		t.Fatalf("reset should clear trusted and expected keys: %+v", host)
	}
}

func TestTrustSSHHostKeyRejectsConcurrentMismatch(t *testing.T) {
	st := newTestStore(t)
	id, _, err := st.SaveSSHHost(SSHHost{
		Name: "test-host", Host: "192.0.2.10", Port: 22, Username: "root",
	})
	if err != nil {
		t.Fatalf("save host: %v", err)
	}
	first := testSSHPublicKey(t)
	second := testSSHPublicKey(t)
	if err := st.TrustSSHHostKey(id, first); err != nil {
		t.Fatalf("trust first key: %v", err)
	}
	if err := st.TrustSSHHostKey(id, second); err == nil || !strings.Contains(err.Error(), "changed concurrently") {
		t.Fatalf("expected concurrent mismatch error, got %v", err)
	}
}

func TestNormalizeSSHHostKeyFingerprint(t *testing.T) {
	key := testSSHPublicKey(t)
	fingerprint := ssh.FingerprintSHA256(key)
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{fingerprint, fingerprint, false},
		{"sha256:" + fingerprint[len("SHA256:"):] + "=", fingerprint, false},
		{"MD5:aa:bb", "", true},
		{"SHA256:short", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeSSHHostKeyFingerprint(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("NormalizeSSHHostKeyFingerprint(%q) should fail", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("NormalizeSSHHostKeyFingerprint(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeSSHHostKeyFingerprint(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
