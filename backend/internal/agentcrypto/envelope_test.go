package agentcrypto

import (
	"bytes"
	"testing"
)

func ctxFor(agentID, hostID int64) Context {
	return Context{AgentID: agentID, SSHHostID: hostID, Purpose: PurposeSSHPrivateKey, Version: Version}
}

func TestSealOpenRoundTrip(t *testing.T) {
	priv, pub, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nsecret\n-----END OPENSSH PRIVATE KEY-----\n")
	ctx := ctxFor(6, 7)
	env, err := Seal(pub, secret, ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(env, priv, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, secret) {
		t.Fatalf("round trip mismatch")
	}
}

func TestOpenRejectsWrongAgentKey(t *testing.T) {
	_, pub, _ := GenerateKeyPair()
	otherPriv, _, _ := GenerateKeyPair()
	env, err := Seal(pub, []byte("secret"), ctxFor(6, 7))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(env, otherPriv, ctxFor(6, 7)); err == nil {
		t.Fatal("wrong agent key accepted")
	}
}

func TestOpenRejectsContextMismatch(t *testing.T) {
	priv, pub, _ := GenerateKeyPair()
	env, _ := Seal(pub, []byte("secret"), ctxFor(6, 7))
	for _, ctx := range []Context{ctxFor(5, 7), ctxFor(6, 8), {AgentID: 6, SSHHostID: 7, Purpose: "other", Version: Version}, {AgentID: 6, SSHHostID: 7, Purpose: PurposeSSHPrivateKey, Version: Version + 1}} {
		if _, err := Open(env, priv, ctx); err == nil {
			t.Fatalf("context %+v accepted", ctx)
		}
	}
}

func TestOpenRejectsTamperedCiphertext(t *testing.T) {
	priv, pub, _ := GenerateKeyPair()
	env, _ := Seal(pub, []byte("secret"), ctxFor(6, 7))
	raw, _ := unb64(env.SecretCiphertext)
	raw[0] ^= 0xff
	env.SecretCiphertext = b64(raw)
	if _, err := Open(env, priv, ctxFor(6, 7)); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
}

func TestSealValidatesContext(t *testing.T) {
	_, pub, _ := GenerateKeyPair()
	if _, err := Seal(pub, []byte("secret"), Context{Version: Version, Purpose: PurposeSSHPrivateKey, AgentID: 0, SSHHostID: 7}); err == nil {
		t.Fatal("missing agent id accepted")
	}
	if _, err := Seal(pub, []byte("secret"), Context{Version: Version + 1, Purpose: PurposeSSHPrivateKey, AgentID: 6, SSHHostID: 7}); err == nil {
		t.Fatal("unsupported version accepted")
	}
}

func TestFingerprintStable(t *testing.T) {
	_, pub, _ := GenerateKeyPair()
	if Fingerprint(pub) != Fingerprint(append([]byte(nil), pub...)) {
		t.Fatal("fingerprint not stable")
	}
}
