// Package agentcrypto implements the hybrid encryption used to deliver SSH
// private keys to a specific enrolled agent. Guard never stores the plaintext
// key and never sends it in a WebSocket JSON payload.
package agentcrypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"
)

const (
	// Version is the current envelope format version.
	Version = 1
	// PurposeSSHPrivateKey binds envelopes to SSH private-key delivery.
	PurposeSSHPrivateKey = "ssh_private_key"
)

const hkdfInfo = "homelab-guard/agent-envelope/v1"

// Context is authenticated alongside the ciphertext. It binds an envelope to
// one agent, one SSH host and one purpose.
type Context struct {
	AgentID   int64
	SSHHostID int64
	Purpose   string
	Version   int
}

// Envelope is safe to store at rest and to send to the intended agent: the
// secret is encrypted twice, first with a random AEAD key, then that key is
// wrapped with an ephemeral X25519 key agreement.
type Envelope struct {
	Version            int    `json:"version"`
	Purpose            string `json:"purpose"`
	AgentID            int64  `json:"agent_id"`
	SSHHostID          int64  `json:"ssh_host_id"`
	EphemeralPublicKey string `json:"ephemeral_public_key"`
	Salt               string `json:"salt"`
	WrappedKeyNonce    string `json:"wrapped_key_nonce"`
	WrappedKey         string `json:"wrapped_key"`
	SecretNonce        string `json:"secret_nonce"`
	SecretCiphertext   string `json:"secret_ciphertext"`
}

// GenerateKeyPair returns a raw X25519 private/public key pair.
func GenerateKeyPair() (privateKey, publicKey []byte, err error) {
	privateKey = make([]byte, curve25519.ScalarSize)
	if _, err = io.ReadFull(rand.Reader, privateKey); err != nil {
		return nil, nil, err
	}
	publicKey, err = curve25519.X25519(privateKey, curve25519.Basepoint)
	if err != nil {
		return nil, nil, err
	}
	return privateKey, publicKey, nil
}

// PublicKeyFromPrivate derives the public key of an X25519 private key.
func PublicKeyFromPrivate(privateKey []byte) ([]byte, error) {
	if len(privateKey) != curve25519.ScalarSize {
		return nil, errors.New("invalid X25519 private key length")
	}
	return curve25519.X25519(privateKey, curve25519.Basepoint)
}

// Fingerprint returns a stable SHA-256 fingerprint of a public key.
func Fingerprint(publicKey []byte) string {
	sum := sha256.Sum256(publicKey)
	return base64.RawStdEncoding.EncodeToString(sum[:])
}

func contextAAD(ctx Context) ([]byte, error) {
	if ctx.Version != Version {
		return nil, fmt.Errorf("unsupported envelope version %d", ctx.Version)
	}
	if ctx.Purpose == "" {
		return nil, errors.New("envelope purpose is required")
	}
	if ctx.AgentID <= 0 || ctx.SSHHostID <= 0 {
		return nil, errors.New("envelope context requires agent and SSH host IDs")
	}
	return []byte(fmt.Sprintf("hg-envelope-v%d|purpose=%s|agent=%d|host=%d", ctx.Version, ctx.Purpose, ctx.AgentID, ctx.SSHHostID)), nil
}

func b64(data []byte) string { return base64.RawStdEncoding.EncodeToString(data) }

func unb64(value string) ([]byte, error) {
	// Accept padded values for interoperability with older tooling.
	if data, err := base64.RawStdEncoding.DecodeString(value); err == nil {
		return data, nil
	}
	return base64.StdEncoding.DecodeString(value)
}

// Seal encrypts plaintext for the recipient public key and the given context.
func Seal(recipientPublicKey, plaintext []byte, ctx Context) (*Envelope, error) {
	if len(recipientPublicKey) != curve25519.PointSize {
		return nil, errors.New("invalid recipient X25519 public key length")
	}
	if len(plaintext) == 0 {
		return nil, errors.New("secret is empty")
	}
	aad, err := contextAAD(ctx)
	if err != nil {
		return nil, err
	}

	ephemeralPrivate := make([]byte, curve25519.ScalarSize)
	if _, err := io.ReadFull(rand.Reader, ephemeralPrivate); err != nil {
		return nil, err
	}
	ephemeralPublic, err := curve25519.X25519(ephemeralPrivate, curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	shared, err := curve25519.X25519(ephemeralPrivate, recipientPublicKey)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	kek := make([]byte, chacha20poly1305.KeySize)
	kdf := hkdf.New(sha256.New, shared, salt, []byte(hkdfInfo))
	if _, err := io.ReadFull(kdf, kek); err != nil {
		return nil, err
	}
	wrapAEAD, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return nil, err
	}
	secretAEAD, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return nil, err
	}

	symmetricKey := make([]byte, chacha20poly1305.KeySize)
	if _, err := io.ReadFull(rand.Reader, symmetricKey); err != nil {
		return nil, err
	}
	wrapNonce := make([]byte, wrapAEAD.NonceSize())
	secretNonce := make([]byte, secretAEAD.NonceSize())
	if _, err := io.ReadFull(rand.Reader, wrapNonce); err != nil {
		return nil, err
	}
	if _, err := io.ReadFull(rand.Reader, secretNonce); err != nil {
		return nil, err
	}

	wrappedKey := wrapAEAD.Seal(nil, wrapNonce, symmetricKey, aad)
	secretBox, err := chacha20poly1305.NewX(symmetricKey)
	if err != nil {
		return nil, err
	}
	secretCiphertext := secretBox.Seal(nil, secretNonce, plaintext, aad)

	return &Envelope{
		Version:            ctx.Version,
		Purpose:            ctx.Purpose,
		AgentID:            ctx.AgentID,
		SSHHostID:          ctx.SSHHostID,
		EphemeralPublicKey: b64(ephemeralPublic),
		Salt:               b64(salt),
		WrappedKeyNonce:    b64(wrapNonce),
		WrappedKey:         b64(wrappedKey),
		SecretNonce:        b64(secretNonce),
		SecretCiphertext:   b64(secretCiphertext),
	}, nil
}

// Open decrypts an envelope after strictly checking that it is addressed to the
// expected context and that the agent holds the matching private key.
func Open(envelope *Envelope, agentPrivateKey []byte, expected Context) ([]byte, error) {
	if envelope == nil {
		return nil, errors.New("envelope is nil")
	}
	if envelope.Version != expected.Version || envelope.Purpose != expected.Purpose ||
		envelope.AgentID != expected.AgentID || envelope.SSHHostID != expected.SSHHostID {
		return nil, errors.New("envelope context mismatch")
	}
	if expected.Version != Version || expected.Purpose != PurposeSSHPrivateKey {
		return nil, errors.New("unexpected envelope purpose or version")
	}
	if len(agentPrivateKey) != curve25519.ScalarSize {
		return nil, errors.New("invalid agent private key length")
	}
	aad, err := contextAAD(expected)
	if err != nil {
		return nil, err
	}

	ephemeralPublic, err := unb64(envelope.EphemeralPublicKey)
	if err != nil || len(ephemeralPublic) != curve25519.PointSize {
		return nil, errors.New("invalid ephemeral public key")
	}
	salt, err := unb64(envelope.Salt)
	if err != nil {
		return nil, errors.New("invalid envelope salt")
	}
	wrapNonce, err := unb64(envelope.WrappedKeyNonce)
	if err != nil {
		return nil, errors.New("invalid wrapped-key nonce")
	}
	wrappedKey, err := unb64(envelope.WrappedKey)
	if err != nil {
		return nil, errors.New("invalid wrapped key")
	}
	secretNonce, err := unb64(envelope.SecretNonce)
	if err != nil {
		return nil, errors.New("invalid secret nonce")
	}
	secretCiphertext, err := unb64(envelope.SecretCiphertext)
	if err != nil {
		return nil, errors.New("invalid secret ciphertext")
	}

	shared, err := curve25519.X25519(agentPrivateKey, ephemeralPublic)
	if err != nil {
		return nil, fmt.Errorf("key agreement failed: %w", err)
	}
	kek := make([]byte, chacha20poly1305.KeySize)
	kdf := hkdf.New(sha256.New, shared, salt, []byte(hkdfInfo))
	if _, err := io.ReadFull(kdf, kek); err != nil {
		return nil, err
	}
	wrapAEAD, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return nil, err
	}
	if len(wrapNonce) != wrapAEAD.NonceSize() {
		return nil, errors.New("invalid wrapped-key nonce size")
	}
	symmetricKey, err := wrapAEAD.Open(nil, wrapNonce, wrappedKey, aad)
	if err != nil {
		return nil, errors.New("envelope key unwrap failed")
	}
	secretAEAD, err := chacha20poly1305.NewX(symmetricKey)
	if err != nil {
		return nil, err
	}
	if len(secretNonce) != secretAEAD.NonceSize() {
		return nil, errors.New("invalid secret nonce size")
	}
	plaintext, err := secretAEAD.Open(nil, secretNonce, secretCiphertext, aad)
	if err != nil {
		return nil, errors.New("envelope secret decryption failed")
	}
	return plaintext, nil
}
