// Package agentproto defines the contract between Homelab Guard and its agents.
//
// The wire format is JSON over a single outbound WebSocket. This package is the
// source of truth for the envelope, the handshake, the heartbeat and the
// protocol version. The normative documentation lives in docs/AGENT-PROTOCOL.md.
package agentproto

import (
	"encoding/json"
	"strings"
	"time"
)

// Version is the protocol version spoken by this build. Compatibility is
// decided on the major component only ("1" for "1.0", "1.3"...).
const Version = "1.0"

const (
	// HeartbeatInterval is how often an agent reports its state.
	HeartbeatInterval = 15 * time.Second
	// ReadTimeout is how long Guard waits for any frame before considering the
	// control channel dead (four heartbeat intervals).
	ReadTimeout = 60 * time.Second
	// WriteTimeout bounds a single frame write on both sides.
	WriteTimeout = 10 * time.Second
	// MaxMessageBytes is the largest accepted frame in either direction.
	MaxMessageBytes = 8 << 20
)

// Message types (envelope "type").
const (
	TypeHello      = "hello"
	TypeRegistered = "registered"
	TypeHeartbeat  = "heartbeat"
	TypeCommand    = "command"
	TypeResponse   = "response"
	TypeError      = "error"
	// TypeEvent carries an unsolicited infrastructure event (Docker lifecycle)
	// from an agent to the control plane. Older peers ignore unknown frames.
	TypeEvent = "event"

	TypeExecStart  = "exec_start"
	TypeExecInput  = "exec_input"
	TypeExecResize = "exec_resize"
	TypeExecClose  = "exec_close"
	TypeExecOutput = "exec_output"
	TypeExecExit   = "exec_exit"

	TypeSSHOpen   = "ssh_open"
	TypeSSHInput  = "ssh_input"
	TypeSSHResize = "ssh_resize"
	TypeSSHClose  = "ssh_close"
	TypeSSHReady  = "ssh_ready"
	TypeSSHOutput = "ssh_output"
	TypeSSHExit   = "ssh_exit"
)

// Error codes carried by Failure. They complement the human-readable "error"
// field and remain optional so older peers can ignore them.
const (
	CodeInvalidRequest       = "invalid_request"
	CodeUnsupportedAction    = "unsupported_action"
	CodeCapabilityDenied     = "capability_denied"
	CodeProtocolIncompatible = "protocol_incompatible"
	CodeNotFound             = "not_found"
	CodeInternal             = "internal"
)

// Envelope is the common JSON frame exchanged in both directions.
type Envelope struct {
	Type      string          `json:"type"`
	RequestID string          `json:"request_id,omitempty"`
	Action    string          `json:"action,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

// Hello is the first frame sent by an agent after the WebSocket is established.
// Older agents do not send it; Guard then treats them as legacy protocol v1.
type Hello struct {
	ProtocolVersion string   `json:"protocol_version"`
	AgentVersion    string   `json:"agent_version"`
	Runtime         string   `json:"runtime,omitempty"`
	Hostname        string   `json:"hostname,omitempty"`
	Capabilities    []string `json:"capabilities,omitempty"`
	SwarmActive     bool     `json:"swarm_active,omitempty"`
	SwarmNodeRole   string   `json:"swarm_node_role,omitempty"`
}

// Registered is Guard's answer to the agent identity check. It tells the agent
// which capabilities it may use and which protocol Guard speaks.
type Registered struct {
	NodeID          int64    `json:"node_id"`
	Capabilities    []string `json:"capabilities"`
	ProtocolVersion string   `json:"protocol_version,omitempty"`
	ServerVersion   string   `json:"server_version,omitempty"`
}

// Heartbeat is sent periodically by the agent.
type Heartbeat struct {
	Hostname      string   `json:"hostname"`
	Runtime       string   `json:"runtime,omitempty"`
	Version       string   `json:"version,omitempty"`
	Protocol      string   `json:"protocol,omitempty"`
	Capabilities  []string `json:"capabilities,omitempty"`
	SwarmActive   bool     `json:"swarm_active"`
	SwarmNodeRole string   `json:"swarm_node_role,omitempty"`
	Containers    int      `json:"containers"`
	Timestamp     int64    `json:"timestamp"`
}

// Failure is the structured error returned in a command response or an error
// frame. "error" stays the primary readable message; "code" is stable.
type Failure struct {
	Code  string `json:"code,omitempty"`
	Error string `json:"error"`
}

// Major returns the major component of a protocol version.
func Major(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return ""
	}
	base, _, _ := strings.Cut(version, "-")
	major, _, _ := strings.Cut(base, ".")
	return strings.TrimSpace(major)
}

// Compatible reports whether a peer protocol version can talk to this build.
// An empty version denotes a legacy peer that predates the handshake: it is
// accepted as v1, because that is the protocol it has always used.
func Compatible(peer string) bool {
	peer = strings.TrimSpace(peer)
	if peer == "" {
		return true
	}
	return Major(peer) == Major(Version)
}

// Display renders a peer version for logs and the API, marking legacy peers.
func Display(peer string) string {
	peer = strings.TrimSpace(peer)
	if peer == "" {
		return Version + " (legacy)"
	}
	return peer
}
