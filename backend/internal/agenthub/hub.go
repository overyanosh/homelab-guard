package agenthub

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/overyanosh/homelab-guard/backend/internal/agentproto"
)

// AgentMessage is the protocol envelope. It is kept as an alias so existing
// call sites continue to read naturally.
type AgentMessage = agentproto.Envelope

// NodeHeartbeat is the periodic agent state.
type NodeHeartbeat = agentproto.Heartbeat

type ConnectedNode struct {
	NodeID        int64         `json:"node_id"`
	Name          string        `json:"name"`
	Online        bool          `json:"online"`
	Protocol      string        `json:"protocol,omitempty"`
	LastHeartbeat NodeHeartbeat `json:"last_heartbeat"`
	ConnectedAt   time.Time     `json:"connected_at"`
}

const (
	agentWSReadTimeout     = agentproto.ReadTimeout
	agentWSWriteTimeout    = agentproto.WriteTimeout
	maxAgentWSMessageBytes = agentproto.MaxMessageBytes
)

type agentSession struct {
	nodeID      int64
	name        string
	conn        *websocket.Conn
	writeMu     sync.Mutex
	connectedAt time.Time
	heartbeat   NodeHeartbeat
	hello       agentproto.Hello
	protocol    string
}

func (s *agentSession) writeJSON(msg AgentMessage) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.conn.SetWriteDeadline(time.Now().Add(agentWSWriteTimeout)); err != nil {
		return err
	}
	return s.conn.WriteJSON(msg)
}

// ExecEvent is a chunk of terminal output or the end of an exec session.
type ExecEvent struct {
	Data []byte
	Err  string
	Done bool
}

type execStream struct {
	events chan ExecEvent
	done   chan struct{}
}

// SSHEvent is a chunk of SSH output, the host key observed on first contact,
// or the end of an SSH session.
type SSHEvent struct {
	Data        []byte
	HostKey     string
	Fingerprint string
	Err         string
	Ready       bool
	Done        bool
}

type sshStream struct {
	events chan SSHEvent
	done   chan struct{}
}

type Hub struct {
	mu       sync.RWMutex
	sessions map[int64]*agentSession
	pending  map[string]chan json.RawMessage
	execs    map[string]*execStream
	execNode map[string]int64
	sshs     map[string]*sshStream
	sshNode  map[string]int64

	eventSink func(nodeID int64, nodeName string, payload json.RawMessage)
}

// SetEventSink registers the callback that receives unsolicited agent events
// (Docker lifecycle). It is called from the read loop, so it must not block.
func (h *Hub) SetEventSink(sink func(nodeID int64, nodeName string, payload json.RawMessage)) {
	h.mu.Lock()
	h.eventSink = sink
	h.mu.Unlock()
}

func NewHub() *Hub {
	return &Hub{
		sessions: make(map[int64]*agentSession),
		pending:  make(map[string]chan json.RawMessage),
		execs:    make(map[string]*execStream),
		execNode: make(map[string]int64),
		sshs:     make(map[string]*sshStream),
		sshNode:  make(map[string]int64),
	}
}

func (h *Hub) Register(nodeID int64, name string, conn *websocket.Conn) {
	sess := &agentSession{
		nodeID:      nodeID,
		name:        name,
		conn:        conn,
		connectedAt: time.Now(),
	}

	h.mu.Lock()
	if old, exists := h.sessions[nodeID]; exists {
		_ = old.conn.Close()
	}
	h.sessions[nodeID] = sess
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		if current, ok := h.sessions[nodeID]; ok && current == sess {
			delete(h.sessions, nodeID)
		}
		for execID, execNodeID := range h.execNode {
			if execNodeID != nodeID {
				continue
			}
			if stream := h.execs[execID]; stream != nil {
				select {
				case stream.events <- ExecEvent{Err: "agent disconnected", Done: true}:
				default:
				}
			}
		}
		for sshID, sshNodeID := range h.sshNode {
			if sshNodeID != nodeID {
				continue
			}
			if stream := h.sshs[sshID]; stream != nil {
				select {
				case stream.events <- SSHEvent{Err: "agent disconnected", Done: true}:
				default:
				}
			}
		}
		h.mu.Unlock()
		_ = conn.Close()
	}()

	conn.SetReadLimit(maxAgentWSMessageBytes)
	for {
		// Agents send a heartbeat every 15 seconds; a silent connection that
		// misses several heartbeats is considered dead and released.
		_ = conn.SetReadDeadline(time.Now().Add(agentWSReadTimeout))
		var msg AgentMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}

		switch msg.Type {
		case agentproto.TypeHello:
			var hello agentproto.Hello
			if err := json.Unmarshal(msg.Payload, &hello); err != nil {
				log.Printf("agent %s: invalid hello frame: %v", name, err)
				continue
			}
			if !agentproto.Compatible(hello.ProtocolVersion) {
				reason := fmt.Sprintf("protocol %s incompatible with server %s", agentproto.Display(hello.ProtocolVersion), agentproto.Version)
				log.Printf("agent %s (%s) rejected: %s", name, hello.AgentVersion, reason)
				payload, _ := json.Marshal(agentproto.Failure{Code: agentproto.CodeProtocolIncompatible, Error: reason})
				_ = sess.writeJSON(agentproto.Envelope{Type: agentproto.TypeError, Payload: payload})
				return
			}
			h.mu.Lock()
			sess.hello = hello
			sess.protocol = agentproto.Display(hello.ProtocolVersion)
			h.mu.Unlock()
			log.Printf("agent %s handshake: version=%s protocol=%s runtime=%s",
				name, hello.AgentVersion, agentproto.Display(hello.ProtocolVersion), hello.Runtime)
		case agentproto.TypeHeartbeat:
			var hb NodeHeartbeat
			if err := json.Unmarshal(msg.Payload, &hb); err == nil {
				if !agentproto.Compatible(hb.Protocol) {
					log.Printf("agent %s: heartbeat protocol %s incompatible, closing", name, agentproto.Display(hb.Protocol))
					return
				}
				h.mu.Lock()
				sess.heartbeat = hb
				if sess.protocol == "" {
					sess.protocol = agentproto.Display(hb.Protocol)
				}
				h.mu.Unlock()
			}
		case agentproto.TypeEvent:
			h.mu.RLock()
			sink := h.eventSink
			h.mu.RUnlock()
			if sink != nil {
				sink(nodeID, name, msg.Payload)
			}
		case agentproto.TypeResponse:
			h.mu.RLock()
			ch, ok := h.pending[msg.RequestID]
			h.mu.RUnlock()
			if ok {
				select {
				case ch <- msg.Payload:
				default:
				}
			}
		case agentproto.TypeExecOutput:
			var payload struct {
				Data string `json:"data"`
			}
			_ = json.Unmarshal(msg.Payload, &payload)
			data, _ := base64.StdEncoding.DecodeString(payload.Data)
			h.dispatchExec(msg.RequestID, ExecEvent{Data: data})
		case agentproto.TypeExecExit:
			var payload struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(msg.Payload, &payload)
			h.dispatchExec(msg.RequestID, ExecEvent{Err: payload.Error, Done: true})
		case agentproto.TypeSSHReady:
			var payload struct {
				HostKey     string `json:"host_key"`
				Fingerprint string `json:"fingerprint"`
			}
			_ = json.Unmarshal(msg.Payload, &payload)
			h.dispatchSSH(msg.RequestID, SSHEvent{
				HostKey: payload.HostKey, Fingerprint: payload.Fingerprint, Ready: true,
			})
		case agentproto.TypeSSHOutput:
			var payload struct {
				Data string `json:"data"`
			}
			_ = json.Unmarshal(msg.Payload, &payload)
			data, _ := base64.StdEncoding.DecodeString(payload.Data)
			h.dispatchSSH(msg.RequestID, SSHEvent{Data: data})
		case agentproto.TypeSSHExit:
			var payload struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(msg.Payload, &payload)
			h.dispatchSSH(msg.RequestID, SSHEvent{Err: payload.Error, Done: true})
		}
	}
}

func (h *Hub) SendCommand(nodeID int64, action string, payload any, timeout time.Duration) (json.RawMessage, error) {
	h.mu.RLock()
	sess, ok := h.sessions[nodeID]
	h.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("node %d is offline", nodeID)
	}

	var rawPayload json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		rawPayload = b
	}

	reqID := fmt.Sprintf("req-%d-%d", nodeID, time.Now().UnixNano())
	respCh := make(chan json.RawMessage, 1)

	h.mu.Lock()
	h.pending[reqID] = respCh
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.pending, reqID)
		h.mu.Unlock()
	}()

	if err := sess.writeJSON(AgentMessage{
		Type:      "command",
		RequestID: reqID,
		Action:    action,
		Payload:   rawPayload,
	}); err != nil {
		return nil, fmt.Errorf("failed to write command to agent: %w", err)
	}

	select {
	case resp := <-respCh:
		return resp, nil
	case <-time.After(timeout):
		return nil, errors.New("agent command timed out")
	}
}

// RegisterExec registers a terminal stream for a remote agent. The done channel
// is closed by the cleanup function; the events channel is never closed so a
// late agent frame cannot panic a sender.
func (h *Hub) RegisterExec(nodeID int64, execID string) (<-chan ExecEvent, <-chan struct{}, func()) {
	stream := &execStream{
		events: make(chan ExecEvent, 256),
		done:   make(chan struct{}),
	}
	h.mu.Lock()
	h.execs[execID] = stream
	h.execNode[execID] = nodeID
	h.mu.Unlock()
	return stream.events, stream.done, func() {
		h.mu.Lock()
		if current, ok := h.execs[execID]; ok && current == stream {
			delete(h.execs, execID)
			delete(h.execNode, execID)
			close(stream.done)
		}
		h.mu.Unlock()
	}
}

func (h *Hub) dispatchExec(execID string, event ExecEvent) {
	h.mu.RLock()
	stream := h.execs[execID]
	h.mu.RUnlock()
	if stream == nil {
		return
	}
	select {
	case stream.events <- event:
	default:
	}
}

// SendExecMessage writes an exec control/input frame to the agent.
func (h *Hub) SendExecMessage(nodeID int64, msg AgentMessage) error {
	h.mu.RLock()
	sess, ok := h.sessions[nodeID]
	h.mu.RUnlock()
	if !ok {
		return fmt.Errorf("node %d is offline", nodeID)
	}
	return sess.writeJSON(msg)
}

// Send writes a control message to an agent session.
func (h *Hub) Send(nodeID int64, msg AgentMessage) error {
	return h.SendExecMessage(nodeID, msg)
}

func (h *Hub) SendExecClose(nodeID int64, execID string) error {
	return h.SendExecMessage(nodeID, AgentMessage{Type: "exec_close", RequestID: execID})
}

// RegisterSSH registers an SSH relay stream for an agent. The done channel is
// closed by the cleanup function; the events channel is never closed.
func (h *Hub) RegisterSSH(nodeID int64, sessionID string) (<-chan SSHEvent, <-chan struct{}, func()) {
	stream := &sshStream{
		events: make(chan SSHEvent, 256),
		done:   make(chan struct{}),
	}
	h.mu.Lock()
	h.sshs[sessionID] = stream
	h.sshNode[sessionID] = nodeID
	h.mu.Unlock()
	return stream.events, stream.done, func() {
		h.mu.Lock()
		if current, ok := h.sshs[sessionID]; ok && current == stream {
			delete(h.sshs, sessionID)
			delete(h.sshNode, sessionID)
			close(stream.done)
		}
		h.mu.Unlock()
	}
}

func (h *Hub) dispatchSSH(sessionID string, event SSHEvent) {
	h.mu.RLock()
	stream := h.sshs[sessionID]
	h.mu.RUnlock()
	if stream == nil {
		return
	}
	select {
	case stream.events <- event:
	default:
	}
}

// SendSSHMessage writes an SSH control/input frame to the agent.
func (h *Hub) SendSSHMessage(nodeID int64, msg AgentMessage) error {
	return h.SendExecMessage(nodeID, msg)
}

func (h *Hub) SendSSHClose(nodeID int64, sessionID string) error {
	return h.SendSSHMessage(nodeID, AgentMessage{Type: "ssh_close", RequestID: sessionID})
}

func (h *Hub) IsConnected(nodeID int64) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.sessions[nodeID]
	return ok
}

func (h *Hub) ListConnectedNodes() map[int64]ConnectedNode {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make(map[int64]ConnectedNode, len(h.sessions))
	for id, sess := range h.sessions {
		out[id] = ConnectedNode{
			NodeID:        id,
			Name:          sess.name,
			Online:        true,
			Protocol:      sess.protocol,
			LastHeartbeat: sess.heartbeat,
			ConnectedAt:   sess.connectedAt,
		}
	}
	return out
}
