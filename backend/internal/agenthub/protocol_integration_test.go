package agenthub

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/overyanosh/homelab-guard/backend/internal/agentproto"
)

const integrationNodeID int64 = 42

// newProtocolServer starts a real WebSocket endpoint backed by the hub, the
// same way main.go wires it. Tests speak raw protocol frames over the socket.
func newProtocolServer(t *testing.T) (*Hub, string) {
	t.Helper()
	hub := NewHub()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		hub.Register(integrationNodeID, "it-agent", conn)
	}))
	t.Cleanup(server.Close)
	return hub, "ws" + strings.TrimPrefix(server.URL, "http")
}

func dialProtocolAgent(t *testing.T, hub *Hub, url string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial agent: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.IsConnected(integrationNodeID) {
			return conn
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("agent did not register with the hub")
	return nil
}

func writeFrame(t *testing.T, conn *websocket.Conn, msg agentproto.Envelope) {
	t.Helper()
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("write %q: %v", msg.Type, err)
	}
}

func rawPayload(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return raw
}

func TestIntegrationHandshakeAndHeartbeat(t *testing.T) {
	hub, url := newProtocolServer(t)
	conn := dialProtocolAgent(t, hub, url)

	writeFrame(t, conn, agentproto.Envelope{
		Type: agentproto.TypeHello,
		Payload: rawPayload(t, agentproto.Hello{
			ProtocolVersion: agentproto.Version,
			AgentVersion:    "0.9.76",
			Runtime:         "docker",
			Hostname:        "it-node",
			Capabilities:    []string{"docker", "exec", "ssh"},
		}),
	})
	writeFrame(t, conn, agentproto.Envelope{
		Type: agentproto.TypeHeartbeat,
		Payload: rawPayload(t, agentproto.Heartbeat{
			Hostname:     "it-node",
			Runtime:      "docker",
			Version:      "0.9.76",
			Protocol:     agentproto.Version,
			Capabilities: []string{"docker", "exec", "ssh"},
			Containers:   3,
			Timestamp:    time.Now().Unix(),
		}),
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		nodes := hub.ListConnectedNodes()
		node, ok := nodes[integrationNodeID]
		if ok && node.Protocol == agentproto.Version && node.LastHeartbeat.Hostname == "it-node" {
			if node.LastHeartbeat.Protocol != agentproto.Version {
				t.Fatalf("heartbeat protocol = %q", node.LastHeartbeat.Protocol)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("handshake and heartbeat were not observed by the hub")
}

func TestIntegrationRejectsIncompatibleProtocol(t *testing.T) {
	hub, url := newProtocolServer(t)
	conn := dialProtocolAgent(t, hub, url)

	writeFrame(t, conn, agentproto.Envelope{
		Type: agentproto.TypeHello,
		Payload: rawPayload(t, agentproto.Hello{
			ProtocolVersion: "2.0",
			AgentVersion:    "9.9.9",
		}),
	})

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var reply agentproto.Envelope
	if err := conn.ReadJSON(&reply); err != nil {
		t.Fatalf("read error frame: %v", err)
	}
	if reply.Type != agentproto.TypeError {
		t.Fatalf("reply type = %q, want error", reply.Type)
	}
	var failure agentproto.Failure
	if err := json.Unmarshal(reply.Payload, &failure); err != nil {
		t.Fatalf("decode failure: %v", err)
	}
	if failure.Code != agentproto.CodeProtocolIncompatible {
		t.Fatalf("error code = %q", failure.Code)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("server should close an incompatible protocol connection")
	}
}

func TestIntegrationCommandResponse(t *testing.T) {
	hub, url := newProtocolServer(t)
	conn := dialProtocolAgent(t, hub, url)

	responses := make(chan string, 1)
	go func() {
		for {
			var msg agentproto.Envelope
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			if msg.Type != agentproto.TypeCommand {
				continue
			}
			_ = conn.WriteJSON(agentproto.Envelope{
				Type:      agentproto.TypeResponse,
				RequestID: msg.RequestID,
				Payload:   rawPayload(t, map[string]string{"action": msg.Action}),
			})
			responses <- msg.Action
		}
	}()

	payload, err := hub.SendCommand(integrationNodeID, "list_containers", map[string]any{"all": true}, 2*time.Second)
	if err != nil {
		t.Fatalf("SendCommand: %v", err)
	}
	var decoded map[string]string
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if decoded["action"] != "list_containers" {
		t.Fatalf("response action = %q", decoded["action"])
	}
	select {
	case action := <-responses:
		if action != "list_containers" {
			t.Fatalf("agent received action %q", action)
		}
	case <-time.After(time.Second):
		t.Fatal("agent did not receive the command")
	}
}

func TestIntegrationCommandTimeout(t *testing.T) {
	hub, url := newProtocolServer(t)
	_ = dialProtocolAgent(t, hub, url)
	// The fake agent reads commands in the background but never answers.
	started := time.Now()
	_, err := hub.SendCommand(integrationNodeID, "silent", nil, 300*time.Millisecond)
	if err == nil {
		t.Fatal("expected a timeout")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("unexpected error: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
}

func TestIntegrationExecStream(t *testing.T) {
	hub, url := newProtocolServer(t)
	conn := dialProtocolAgent(t, hub, url)

	events, _, cleanup := hub.RegisterExec(integrationNodeID, "exec-it")
	defer cleanup()

	go func() {
		for {
			var msg agentproto.Envelope
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			if msg.Type != agentproto.TypeExecStart {
				continue
			}
			_ = conn.WriteJSON(agentproto.Envelope{
				Type:      agentproto.TypeExecOutput,
				RequestID: msg.RequestID,
				Payload: rawPayload(t, map[string]string{
					"data": base64.StdEncoding.EncodeToString([]byte("hello-exec")),
				}),
			})
			_ = conn.WriteJSON(agentproto.Envelope{
				Type:      agentproto.TypeExecExit,
				RequestID: msg.RequestID,
				Payload:   rawPayload(t, map[string]string{"error": ""}),
			})
			return
		}
	}()

	if err := hub.SendExecMessage(integrationNodeID, agentproto.Envelope{
		Type: agentproto.TypeExecStart, RequestID: "exec-it",
		Payload: rawPayload(t, map[string]any{"container_id": "abc", "cols": 80, "rows": 24}),
	}); err != nil {
		t.Fatalf("send exec_start: %v", err)
	}

	var output string
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-events:
			if len(event.Data) > 0 {
				output += string(event.Data)
			}
			if event.Done {
				if output != "hello-exec" {
					t.Fatalf("exec output = %q", output)
				}
				return
			}
		case <-deadline:
			t.Fatal("exec stream did not complete")
		}
	}
}

func TestIntegrationSSHStream(t *testing.T) {
	hub, url := newProtocolServer(t)
	conn := dialProtocolAgent(t, hub, url)

	events, _, cleanup := hub.RegisterSSH(integrationNodeID, "ssh-it")
	defer cleanup()

	go func() {
		for {
			var msg agentproto.Envelope
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			if msg.Type != agentproto.TypeSSHOpen {
				continue
			}
			_ = conn.WriteJSON(agentproto.Envelope{
				Type:      agentproto.TypeSSHReady,
				RequestID: msg.RequestID,
				Payload: rawPayload(t, map[string]string{
					"host_key":    "ssh-ed25519 AAAA",
					"fingerprint": "SHA256:test",
				}),
			})
			_ = conn.WriteJSON(agentproto.Envelope{
				Type:      agentproto.TypeSSHOutput,
				RequestID: msg.RequestID,
				Payload: rawPayload(t, map[string]string{
					"data": base64.StdEncoding.EncodeToString([]byte("hello-ssh")),
				}),
			})
			_ = conn.WriteJSON(agentproto.Envelope{
				Type:      agentproto.TypeSSHExit,
				RequestID: msg.RequestID,
				Payload:   rawPayload(t, map[string]string{"error": ""}),
			})
			return
		}
	}()

	if err := hub.SendSSHMessage(integrationNodeID, agentproto.Envelope{
		Type: agentproto.TypeSSHOpen, RequestID: "ssh-it",
		Payload: rawPayload(t, map[string]any{"host": "127.0.0.1", "port": 22, "username": "tester"}),
	}); err != nil {
		t.Fatalf("send ssh_open: %v", err)
	}

	var output string
	ready := false
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-events:
			if event.Ready {
				ready = event.HostKey == "ssh-ed25519 AAAA" && event.Fingerprint == "SHA256:test"
			}
			if len(event.Data) > 0 {
				output += string(event.Data)
			}
			if event.Done {
				if !ready {
					t.Fatal("ssh_ready frame was not delivered")
				}
				if output != "hello-ssh" {
					t.Fatalf("ssh output = %q", output)
				}
				return
			}
		case <-deadline:
			t.Fatal("ssh stream did not complete")
		}
	}
}
