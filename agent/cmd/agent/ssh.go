package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/agentcrypto"
	"github.com/overyanosh/homelab-guard/backend/internal/sshtarget"
	"github.com/overyanosh/homelab-guard/backend/internal/terminal"
	"golang.org/x/crypto/ssh"
)

const agentSSHTerminal = "xterm-256color"

func sshExitPayload(message string) json.RawMessage {
	raw, _ := json.Marshal(map[string]string{"error": message})
	return raw
}

func writeSSHExit(writeJSON func(any) error, sessionID, message string) {
	_ = writeJSON(AgentMessage{
		Type:      "ssh_exit",
		RequestID: sessionID,
		Payload:   sshExitPayload(message),
	})
}

func sshHostKeyVerifier(known ssh.PublicKey, expected string, presented *ssh.PublicKey, hostLabel string) ssh.HostKeyCallback {
	expected = strings.TrimSpace(expected)
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		*presented = key
		if known != nil {
			if !bytes.Equal(known.Marshal(), key.Marshal()) {
				return fmt.Errorf("host key mismatch for %s: expected %s, got %s",
					hostLabel, ssh.FingerprintSHA256(known), ssh.FingerprintSHA256(key))
			}
			return nil
		}
		if expected != "" {
			if got := ssh.FingerprintSHA256(key); got != expected {
				return fmt.Errorf("host key fingerprint mismatch for %s: expected %s, got %s",
					hostLabel, expected, got)
			}
		}
		return nil
	}
}

func (s *agentSSHSession) close() {
	s.closeOnce.Do(func() {
		if s.session != nil {
			_ = s.session.Close()
		}
		if s.client != nil {
			_ = s.client.Close()
		}
	})
}

func handleSSHOpen(ctx context.Context, writeJSON func(any) error, agentPrivateKey []byte, agentNodeID int64, sessions map[string]*agentSSHSession, mu *sync.Mutex, msg AgentMessage) {
	var req sshOpenRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.Envelope == nil || req.AgentID <= 0 || req.SSHHostID <= 0 {
		writeSSHExit(writeJSON, msg.RequestID, "requête SSH invalide")
		return
	}
	host, port, username, err := sshtarget.Normalize(req.Host, req.Port, req.Username)
	if err != nil {
		writeSSHExit(writeJSON, msg.RequestID, "cible SSH invalide : "+err.Error())
		return
	}
	if agentNodeID <= 0 || req.AgentID != agentNodeID {
		writeSSHExit(writeJSON, msg.RequestID, "enveloppe destinée à un autre agent")
		return
	}
	ctxInfo := agentcrypto.Context{
		AgentID: req.AgentID, SSHHostID: req.SSHHostID,
		Purpose: agentcrypto.PurposeSSHPrivateKey, Version: agentcrypto.Version,
	}
	secret, err := agentcrypto.Open(req.Envelope, agentPrivateKey, ctxInfo)
	if err != nil {
		writeSSHExit(writeJSON, msg.RequestID, "enveloppe SSH refusée : "+err.Error())
		return
	}
	signer, err := ssh.ParsePrivateKey(secret)
	secret = nil
	if err != nil {
		writeSSHExit(writeJSON, msg.RequestID, "clé privée SSH invalide dans l'enveloppe")
		return
	}

	var known ssh.PublicKey
	if strings.TrimSpace(req.HostKey) != "" {
		known, _, _, _, err = ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(req.HostKey)))
		if err != nil {
			writeSSHExit(writeJSON, msg.RequestID, "clé d'hôte mémorisée invalide : "+err.Error())
			return
		}
	}

	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	var presented ssh.PublicKey
	cfg := &ssh.ClientConfig{
		User:            username,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: sshHostKeyVerifier(known, req.ExpectedHostKeyFingerprint, &presented, addr),
		Timeout:         10 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		writeSSHExit(writeJSON, msg.RequestID, err.Error())
		return
	}

	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		writeSSHExit(writeJSON, msg.RequestID, "session SSH impossible : "+err.Error())
		return
	}
	if err := session.RequestPty(agentSSHTerminal, 40, 120, ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}); err != nil {
		_ = session.Close()
		_ = client.Close()
		writeSSHExit(writeJSON, msg.RequestID, "PTY SSH impossible : "+err.Error())
		return
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		writeSSHExit(writeJSON, msg.RequestID, "stdin SSH impossible : "+err.Error())
		return
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		writeSSHExit(writeJSON, msg.RequestID, "stdout SSH impossible : "+err.Error())
		return
	}
	if err := session.Shell(); err != nil {
		_ = session.Close()
		_ = client.Close()
		writeSSHExit(writeJSON, msg.RequestID, "shell SSH impossible : "+err.Error())
		return
	}

	readyPayload := map[string]string{}
	if known == nil && presented != nil {
		readyPayload["host_key"] = string(ssh.MarshalAuthorizedKey(presented))
		readyPayload["fingerprint"] = ssh.FingerprintSHA256(presented)
	}
	rawReady, _ := json.Marshal(readyPayload)
	if err := writeJSON(AgentMessage{
		Type:      "ssh_ready",
		RequestID: msg.RequestID,
		Payload:   rawReady,
	}); err != nil {
		_ = session.Close()
		_ = client.Close()
		return
	}

	stream := &agentSSHSession{client: client, session: session, stdin: stdin}
	mu.Lock()
	sessions[msg.RequestID] = stream
	mu.Unlock()

	go func() {
		defer func() {
			mu.Lock()
			if sessions[msg.RequestID] == stream {
				delete(sessions, msg.RequestID)
			}
			mu.Unlock()
			stream.close()
			writeSSHExit(writeJSON, msg.RequestID, "")
		}()
		buf := make([]byte, 8192)
		for {
			n, readErr := stdout.Read(buf)
			if n > 0 {
				raw, _ := json.Marshal(map[string]string{
					"data": base64.StdEncoding.EncodeToString(buf[:n]),
				})
				if err := writeJSON(AgentMessage{
					Type:      "ssh_output",
					RequestID: msg.RequestID,
					Payload:   raw,
				}); err != nil {
					return
				}
			}
			if readErr == io.EOF {
				return
			}
			if readErr != nil {
				return
			}
		}
	}()
}

func handleSSHInput(sessions map[string]*agentSSHSession, mu *sync.Mutex, msg AgentMessage) {
	var req struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil {
		return
	}
	mu.Lock()
	session := sessions[msg.RequestID]
	mu.Unlock()
	if session != nil && session.stdin != nil {
		_, _ = session.stdin.Write(data)
	}
}

func handleSSHResize(sessions map[string]*agentSSHSession, mu *sync.Mutex, msg AgentMessage) {
	var req struct {
		Cols int `json:"cols"`
		Rows int `json:"rows"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil || !terminal.ValidSize(req.Cols, req.Rows) {
		return
	}
	mu.Lock()
	session := sessions[msg.RequestID]
	mu.Unlock()
	if session != nil && session.session != nil {
		_ = session.session.WindowChange(req.Rows, req.Cols)
	}
}

func handleSSHClose(sessions map[string]*agentSSHSession, mu *sync.Mutex, msg AgentMessage) {
	mu.Lock()
	session := sessions[msg.RequestID]
	if session != nil {
		delete(sessions, msg.RequestID)
	}
	mu.Unlock()
	if session != nil {
		session.close()
	}
}

func closeAllSSHSessions(sessions map[string]*agentSSHSession, mu *sync.Mutex) {
	mu.Lock()
	list := make([]*agentSSHSession, 0, len(sessions))
	for id, session := range sessions {
		list = append(list, session)
		delete(sessions, id)
	}
	mu.Unlock()
	for _, session := range list {
		session.close()
	}
}
