package store

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/crypto"
)

func TestAgentCapabilitiesLifecycle(t *testing.T) {
	st := newTestStore(t)
	node, err := st.CreateAgentNodeKind("linux-01", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if node.InstallMode != "native" {
		t.Fatalf("unexpected install mode %q", node.InstallMode)
	}
	if strings.Join(node.Capabilities, ",") != "ssh" {
		t.Fatalf("unexpected default capabilities %+v", node.Capabilities)
	}
	validated, err := st.ValidateAgentToken(node.EnrollToken)
	if err != nil {
		t.Fatal(err)
	}
	if validated.Kind != "linux" || validated.InstallMode != "native" || strings.Join(validated.Capabilities, ",") != "ssh" {
		t.Fatalf("validated node lost capabilities: %+v", validated)
	}

	updated, err := st.UpdateAgentCapabilities(node.ID, []string{"ssh", "docker"})
	if err != nil {
		t.Fatal(err)
	}
	if !containsCapability(updated.Capabilities, "docker") || !containsCapability(updated.Capabilities, "exec") {
		t.Fatalf("docker capability should imply exec: %+v", updated.Capabilities)
	}
	if _, err := st.UpdateAgentCapabilities(node.ID, []string{"ssh", "unknown"}); err == nil {
		t.Fatal("invalid capability accepted")
	}
}

func containsCapability(caps []string, wanted string) bool {
	for _, value := range caps {
		if value == wanted {
			return true
		}
	}
	return false
}

func TestAgentCapabilitiesMigrationBackfillsKind(t *testing.T) {
	path := t.TempDir() + "/old.db"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE agent_nodes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		token_hash TEXT NOT NULL UNIQUE,
		kind TEXT NOT NULL DEFAULT 'docker',
		is_local INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO agent_nodes (name, token_hash, kind) VALUES
		('docker-node', 'hash1', 'docker'), ('proxmox-node', 'hash2', 'proxmox')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	vault, err := crypto.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	st, err := NewStore(path, vault)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := st.ListAgentNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %+v", nodes)
	}
	if strings.Join(nodes[0].Capabilities, ",") != "docker,exec,ssh" || nodes[0].InstallMode != "container" {
		t.Fatalf("unexpected docker migration: %+v", nodes[0])
	}
	if strings.Join(nodes[1].Capabilities, ",") != "proxmox,ssh" || nodes[1].InstallMode != "native" {
		t.Fatalf("unexpected proxmox migration: %+v", nodes[1])
	}
}
