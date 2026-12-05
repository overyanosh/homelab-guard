package store

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/agentcrypto"
)

func newAgentWithIdentity(t *testing.T, st *Store, name string) (int64, []byte, string) {
	t.Helper()
	node, err := st.CreateAgentNode(name)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	priv, pub, err := agentcrypto.GenerateKeyPair()
	if err != nil {
		t.Fatalf("keypair: %v", err)
	}
	encoded := base64.RawStdEncoding.EncodeToString(pub)
	set, err := st.SetAgentPublicKeyIfEmpty(node.ID, encoded)
	if err != nil || !set {
		t.Fatalf("set public key: set=%v err=%v", set, err)
	}
	if set, err := st.SetAgentPublicKeyIfEmpty(node.ID, encoded); err != nil || set {
		t.Fatalf("same key should be idempotent: set=%v err=%v", set, err)
	}
	return node.ID, priv, encoded
}

func TestAgentKeyRegistrationRejectsDifferentKey(t *testing.T) {
	st := newTestStore(t)
	id, _, _ := newAgentWithIdentity(t, st, "agent-a")
	_, otherPub, _ := agentcrypto.GenerateKeyPair()
	if _, err := st.SetAgentPublicKeyIfEmpty(id, base64.RawStdEncoding.EncodeToString(otherPub)); err == nil {
		t.Fatal("different agent key accepted without rotation")
	}
}

func TestLegacySSHHostMigrationCreatesAgentEnvelope(t *testing.T) {
	st := newTestStore(t)
	agentID, agentPriv, agentPub := newAgentWithIdentity(t, st, "agent-a")
	id, _, err := st.SaveSSHHost(SSHHost{Name: "db", Host: "192.0.2.10", Port: 22, Username: "root", NodeID: agentID})
	if err != nil {
		t.Fatalf("save legacy host: %v", err)
	}
	if _, err := st.GetSSHHostLegacyPrivateKey(id); err != nil {
		t.Fatalf("legacy key: %v", err)
	}

	migrated, err := st.MigrateLegacySSHHosts(agentID, agentPub)
	if err != nil || migrated != 1 {
		t.Fatalf("migrate: count=%d err=%v", migrated, err)
	}
	host, err := st.GetSSHHost(id)
	if err != nil {
		t.Fatalf("get host: %v", err)
	}
	if host.SecretEnvelope == "" || host.SecretFormat != agentcrypto.Version || host.PrivateKeyPEM != "" {
		t.Fatalf("host not migrated correctly: %+v", host)
	}
	if _, err := st.GetSSHHostLegacyPrivateKey(id); err == nil {
		t.Fatal("legacy key still present")
	}
	var env agentcrypto.Envelope
	if err := json.Unmarshal([]byte(host.SecretEnvelope), &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	plain, err := agentcrypto.Open(&env, agentPriv, agentcrypto.Context{AgentID: agentID, SSHHostID: id, Purpose: agentcrypto.PurposeSSHPrivateKey, Version: agentcrypto.Version})
	if err != nil {
		t.Fatalf("open envelope: %v", err)
	}
	if len(plain) == 0 {
		t.Fatal("empty decrypted key")
	}
	if _, err := agentcrypto.Open(&env, agentPriv, agentcrypto.Context{AgentID: agentID, SSHHostID: id + 1, Purpose: agentcrypto.PurposeSSHPrivateKey, Version: agentcrypto.Version}); err == nil {
		t.Fatal("envelope accepted for another host")
	}
}

func TestResetAgentKeyInvalidatesEnvelopes(t *testing.T) {
	st := newTestStore(t)
	agentID, _, agentPub := newAgentWithIdentity(t, st, "agent-a")
	id, _, err := st.SaveSSHHost(SSHHost{Name: "db", Host: "192.0.2.10", Port: 22, Username: "root", NodeID: agentID})
	if err != nil {
		t.Fatalf("save host: %v", err)
	}
	if _, err := st.MigrateLegacySSHHosts(agentID, agentPub); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.ResetAgentKey(agentID); err != nil {
		t.Fatalf("reset key: %v", err)
	}
	node, err := st.GetAgentNode(agentID)
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	if node.PublicKey != "" || node.HasKey {
		t.Fatal("agent key not cleared")
	}
	host, err := st.GetSSHHost(id)
	if err != nil {
		t.Fatalf("get host: %v", err)
	}
	if host.SecretEnvelope != "" {
		t.Fatal("envelope not invalidated")
	}
}

func TestDeleteAgentRevokesHostEnvelopes(t *testing.T) {
	st := newTestStore(t)
	agentID, _, agentPub := newAgentWithIdentity(t, st, "agent-a")
	id, _, err := st.SaveSSHHost(SSHHost{Name: "db", Host: "192.0.2.10", Port: 22, Username: "root", NodeID: agentID})
	if err != nil {
		t.Fatalf("save host: %v", err)
	}
	if _, err := st.MigrateLegacySSHHosts(agentID, agentPub); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := st.DeleteAgentNode(agentID); err != nil {
		t.Fatalf("delete agent: %v", err)
	}
	host, err := st.GetSSHHost(id)
	if err != nil {
		t.Fatalf("get host: %v", err)
	}
	if host.NodeID != 0 || host.SecretEnvelope != "" {
		t.Fatalf("revocation incomplete: %+v", host)
	}
}

func TestAgentAndSSHSecretsAreNotSerialized(t *testing.T) {
	nodeJSON, _ := json.Marshal(AgentNode{PublicKey: "raw-public-key", KeyFingerprint: "fp"})
	if strings.Contains(string(nodeJSON), "raw-public-key") {
		t.Fatal("agent public key leaked in JSON")
	}
	hostJSON, _ := json.Marshal(SSHHost{Name: "host", SecretEnvelope: `{"secret":"envelope"}`, PrivateKeyPEM: "PRIVATE"})
	if strings.Contains(string(hostJSON), "PRIVATE") || strings.Contains(string(hostJSON), "secret_envelope") {
		t.Fatalf("SSH secret leaked in JSON: %s", hostJSON)
	}
}
