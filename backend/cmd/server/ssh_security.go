package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/sshtarget"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"golang.org/x/crypto/ssh"
)

// normalizeSSHHostInput validates the user-supplied SSH host definition and
// writes back its canonical form before it is persisted.
func normalizeSSHHostInput(req *store.SSHHost) error {
	for _, r := range req.Name {
		if unicode.IsControl(r) {
			return errors.New("nom d'hôte SSH invalide")
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return errors.New("nom d'hôte SSH requis")
	}
	if utf8.RuneCountInString(req.Name) > 120 {
		return errors.New("nom d'hôte SSH trop long (max 120 caractères)")
	}
	host, port, username, err := sshtarget.Normalize(req.Host, req.Port, req.Username)
	if err != nil {
		return err
	}
	req.Host, req.Port, req.Username = host, port, username
	return nil
}

// validateSSHReadyHostKey checks the host key reported by the relay agent
// before Guard records first trust. It is fail-closed for a first contact:
// when no key/fingerprint is stored, the agent must report the key it actually
// authenticated against. The agent enforces the same check in its SSH
// handshake; Guard revalidates it as defense in depth.
func validateSSHReadyHostKey(host *store.SSHHost, event agenthub.SSHEvent) (ssh.PublicKey, error) {
	raw := strings.TrimSpace(event.HostKey)
	if raw == "" {
		if strings.TrimSpace(host.HostKey) != "" {
			return nil, nil
		}
		return nil, errors.New("l'agent n'a pas présenté de clé d'hôte au premier contact")
	}

	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(raw))
	if err != nil {
		return nil, fmt.Errorf("clé d'hôte présentée invalide : %w", err)
	}
	fingerprint := ssh.FingerprintSHA256(key)

	if expected := strings.TrimSpace(host.ExpectedHostKeyFingerprint); expected != "" && fingerprint != expected {
		return nil, fmt.Errorf("empreinte de clé d'hôte inattendue : attendu %s, reçu %s", expected, fingerprint)
	}
	if storedRaw := strings.TrimSpace(host.HostKey); storedRaw != "" {
		stored, _, _, _, err := ssh.ParseAuthorizedKey([]byte(storedRaw))
		if err != nil {
			return nil, fmt.Errorf("clé d'hôte mémorisée invalide : %w", err)
		}
		if !bytes.Equal(stored.Marshal(), key.Marshal()) {
			return nil, fmt.Errorf(
				"clé d'hôte différente de la clé mémorisée : mémorisée %s, reçue %s",
				ssh.FingerprintSHA256(stored), fingerprint,
			)
		}
	}
	return key, nil
}

func verifyAndTrustSSHHostKey(dbStore *store.Store, host *store.SSHHost, event agenthub.SSHEvent) error {
	key, err := validateSSHReadyHostKey(host, event)
	if err != nil {
		return err
	}
	if key == nil {
		return nil
	}
	// Conditional storage also rejects concurrent first contacts presenting a
	// different key; any error must abort the session.
	return dbStore.TrustSSHHostKey(host.ID, key)
}
