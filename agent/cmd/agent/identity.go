package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/overyanosh/homelab-guard/backend/internal/agentcrypto"
)

const defaultAgentKeyFile = "/var/lib/homelab-guard-agent/agent.key"

// loadOrCreateAgentIdentity returns the agent X25519 private key and public key.
// The private key is stored only in a 0600 file, never in an environment
// variable, an argument or the WebSocket protocol.
func loadOrCreateAgentIdentity() (privateKey, publicKey []byte, keyFile string, err error) {
	keyFile = strings.TrimSpace(os.Getenv("GUARD_AGENT_KEY_FILE"))
	if keyFile == "" {
		keyFile = defaultAgentKeyFile
	}
	if data, readErr := os.ReadFile(keyFile); readErr == nil {
		raw, decErr := base64.RawStdEncoding.DecodeString(strings.TrimSpace(string(data)))
		if decErr != nil || len(raw) != 32 {
			return nil, nil, keyFile, fmt.Errorf("invalid agent identity file %s", keyFile)
		}
		publicKey, err = agentcrypto.PublicKeyFromPrivate(raw)
		if err != nil {
			return nil, nil, keyFile, err
		}
		return raw, publicKey, keyFile, nil
	} else if !os.IsNotExist(readErr) {
		return nil, nil, keyFile, readErr
	}

	privateKey, publicKey, err = agentcrypto.GenerateKeyPair()
	if err != nil {
		return nil, nil, keyFile, err
	}
	if err := os.MkdirAll(filepath.Dir(keyFile), 0700); err != nil {
		return nil, nil, keyFile, err
	}
	encoded := base64.RawStdEncoding.EncodeToString(privateKey) + "\n"
	if err := os.WriteFile(keyFile, []byte(encoded), 0600); err != nil {
		return nil, nil, keyFile, err
	}
	return privateKey, publicKey, keyFile, nil
}
