package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/agentcrypto"
	"golang.org/x/crypto/ssh"
)

func startSSHServer(t *testing.T, authorized ssh.PublicKey) string {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if strings.EqualFold(base64.RawStdEncoding.EncodeToString(key.Marshal()), base64.RawStdEncoding.EncodeToString(authorized.Marshal())) {
				return nil, nil
			}
			return nil, errSSHTestAuth
		},
	}
	cfg.AddHostKey(hostSigner)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newChannel := range chans {
					if newChannel.ChannelType() != "session" {
						_ = newChannel.Reject(ssh.UnknownChannelType, "session only")
						continue
					}
					channel, requests, err := newChannel.Accept()
					if err != nil {
						return
					}
					go func() {
						for req := range requests {
							switch req.Type {
							case "pty-req":
								_ = req.Reply(true, nil)
							case "shell":
								_ = req.Reply(true, nil)
								_, _ = channel.Write([]byte("hello-from-sshd\n"))
								_ = channel.Close()
							default:
								_ = req.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()
	return listener.Addr().String()
}

var errSSHTestAuth = &sshTestAuthError{}

type sshTestAuthError struct{}

func (*sshTestAuthError) Error() string { return "unauthorized test key" }

func TestEnvelopeDeliversKeyToAgentAndSSHServer(t *testing.T) {
	// Agent identity (X25519) and target SSH key (Ed25519).
	agentPriv, agentPub, err := agentcrypto.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	clientPub, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(clientPub)
	if err != nil {
		t.Fatal(err)
	}
	privateBlock, err := ssh.MarshalPrivateKey(clientPriv, "integration")
	if err != nil {
		t.Fatal(err)
	}
	privatePEM := pem.EncodeToMemory(privateBlock)

	addr := startSSHServer(t, sshPub)
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	ctx := agentcrypto.Context{AgentID: 6, SSHHostID: 7, Purpose: agentcrypto.PurposeSSHPrivateKey, Version: agentcrypto.Version}
	envelope, err := agentcrypto.Seal(agentPub, privatePEM, ctx)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{
		"host": host, "port": port, "username": "tester",
		"agent_id": 6, "ssh_host_id": 7, "envelope": envelope,
	})

	var mu sync.Mutex
	var messages []AgentMessage
	writeJSON := func(value any) error {
		msg, ok := value.(AgentMessage)
		if !ok {
			return nil
		}
		mu.Lock()
		messages = append(messages, msg)
		mu.Unlock()
		return nil
	}
	sessions := make(map[string]*agentSSHSession)
	var sessionsMu sync.Mutex
	handleSSHOpen(context.Background(), writeJSON, agentPriv, 6, sessions, &sessionsMu, AgentMessage{RequestID: "ssh-test", Payload: payload})

	deadline := time.Now().Add(3 * time.Second)
	var output string
	var exitErr string
	for time.Now().Before(deadline) {
		mu.Lock()
		msgs := append([]AgentMessage(nil), messages...)
		mu.Unlock()
		for _, msg := range msgs {
			switch msg.Type {
			case "ssh_output":
				var data struct {
					Data string `json:"data"`
				}
				_ = json.Unmarshal(msg.Payload, &data)
				raw, _ := base64.StdEncoding.DecodeString(data.Data)
				output += string(raw)
			case "ssh_exit":
				var data struct {
					Error string `json:"error"`
				}
				_ = json.Unmarshal(msg.Payload, &data)
				exitErr = data.Error
			}
		}
		if exitErr != "" || strings.Contains(output, "hello-from-sshd") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if exitErr != "" {
		t.Fatalf("ssh relay error: %s", exitErr)
	}
	if !strings.Contains(output, "hello-from-sshd") {
		t.Fatalf("missing SSH output, got %q", output)
	}
}
