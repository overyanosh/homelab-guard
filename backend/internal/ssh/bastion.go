package ssh

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

// ResizeMessage is sent by the browser as a TEXT frame to resize the PTY.
// Binary frames carry keyboard input.
type ResizeMessage struct {
	Type string `json:"type"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

type SessionRequest struct {
	Host          string
	Port          int
	User          string
	PrivateKeyPEM []byte
	// HostKey is the previously trusted host key for this entry. When nil, the
	// handshake uses TOFU and calls HostKeySaver after a successful
	// authentication.
	HostKey                    ssh.PublicKey
	ExpectedHostKeyFingerprint string
	HostKeySaver               func(ssh.PublicKey) error
	// Initial terminal size (0 falls back to 40x120).
	Cols int
	Rows int
}

func hostKeyVerifier(known ssh.PublicKey, expectedFingerprint string, capture *ssh.PublicKey, hostLabel string) ssh.HostKeyCallback {
	expected := normalizeHostKeyFingerprint(expectedFingerprint)
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if known != nil {
			if !bytes.Equal(known.Marshal(), key.Marshal()) {
				return fmt.Errorf(
					"host key mismatch for %s: expected %s, got %s",
					hostLabel, ssh.FingerprintSHA256(known), ssh.FingerprintSHA256(key),
				)
			}
			return nil
		}
		if expected != "" {
			got := ssh.FingerprintSHA256(key)
			if got != expected {
				return fmt.Errorf(
					"host key fingerprint mismatch for %s: expected %s, got %s",
					hostLabel, expected, got,
				)
			}
		}
		if capture != nil {
			*capture = key
		}
		return nil
	}
}

func normalizeHostKeyFingerprint(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	const prefix = "SHA256:"
	if len(raw) >= len(prefix) && strings.EqualFold(raw[:len(prefix)], prefix) {
		return prefix + strings.TrimRight(raw[len(prefix):], "=")
	}
	return raw
}

func BridgeWebSocketToSSH(ws *websocket.Conn, req SessionRequest) error {
	signer, err := ssh.ParsePrivateKey(req.PrivateKeyPEM)
	if err != nil {
		return fmt.Errorf("invalid private key: %w", err)
	}

	addr := net.JoinHostPort(req.Host, fmt.Sprintf("%d", req.Port))
	var presented ssh.PublicKey
	config := &ssh.ClientConfig{
		User:            req.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: hostKeyVerifier(req.HostKey, req.ExpectedHostKeyFingerprint, &presented, addr),
		Timeout:         10 * time.Second,
	}

	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return fmt.Errorf("ssh dial failed: %w", err)
	}
	defer client.Close()

	// First contact: only persist the key once authentication has succeeded, so
	// a failed attempt cannot poison the TOFU store.
	if req.HostKey == nil && presented != nil && req.HostKeySaver != nil {
		if err := req.HostKeySaver(presented); err != nil {
			return fmt.Errorf("host key could not be saved: %w", err)
		}
	}

	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("ssh session failed: %w", err)
	}
	defer session.Close()

	cols, rows := req.Cols, req.Rows
	if cols <= 0 {
		cols = 120
	}
	if rows <= 0 {
		rows = 40
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	// TERM is exported by sshd from this value: full-screen apps (nano, vi, htop)
	// require a real terminal type.
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		return err
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return err
	}

	if err := session.Shell(); err != nil {
		return err
	}

	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				_ = ws.WriteMessage(websocket.BinaryMessage, buf[:n])
			}
			if err != nil {
				if err != io.EOF {
					_ = ws.Close()
				}
				return
			}
		}
	}()

	for {
		msgType, msg, err := ws.ReadMessage()
		if err != nil {
			break
		}

		// Text frames are control messages (resize); binary frames are input.
		if msgType == websocket.TextMessage {
			var rm ResizeMessage
			if json.Unmarshal(msg, &rm) == nil && rm.Type == "resize" && rm.Cols > 0 && rm.Rows > 0 {
				_ = session.WindowChange(rm.Rows, rm.Cols)
				continue
			}
		}
		if _, err := stdin.Write(msg); err != nil {
			break
		}
	}
	return nil
}
