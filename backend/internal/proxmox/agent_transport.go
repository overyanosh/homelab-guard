package proxmox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AgentCommandSender is the subset of the agent hub used by AgentTransport.
// Keeping it as an interface makes the transport testable without a WebSocket.
type AgentCommandSender interface {
	SendCommand(nodeID int64, action string, payload any, timeout time.Duration) (json.RawMessage, error)
}

// AgentTransport executes Proxmox API requests through an agent's outbound
// WebSocket. The agent owns the Proxmox credentials (configured locally); Guard
// only sends the endpoint path, method, headers and body, and strips any
// Authorization header before transmission.
type AgentTransport struct {
	Sender  AgentCommandSender
	NodeID  int64
	Timeout time.Duration
}

func NewAgentTransport(sender AgentCommandSender, nodeID int64) *AgentTransport {
	return &AgentTransport{
		Sender:  sender,
		NodeID:  nodeID,
		Timeout: 30 * time.Second,
	}
}

type agentProxmoxRequest struct {
	URL       string              `json:"url"`
	Path      string              `json:"path"`
	Method    string              `json:"method"`
	Headers   map[string][]string `json:"headers"`
	Body      string              `json:"body"`
	TimeoutMS int64               `json:"timeout_ms,omitempty"`
}

type agentProxmoxResponse struct {
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
	Error   string              `json:"error"`
}

func (t *AgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.Sender == nil {
		return nil, fmt.Errorf("proxmox agent transport has no sender")
	}
	var body []byte
	if req.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(req.Body, 1<<20))
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
	}
	payload := agentProxmoxRequest{
		URL:     req.URL.String(),
		Path:    req.URL.RequestURI(),
		Method:  req.Method,
		Headers: make(map[string][]string, len(req.Header)),
		Body:    string(body),
	}
	for k, values := range req.Header {
		// Credentials stay on the agent: they are never sent by Guard.
		if strings.EqualFold(k, "Authorization") {
			continue
		}
		payload.Headers[k] = values
	}

	// Keep the agent-side Proxmox request shorter than Guard's HTTP client
	// timeout (25 s) so a slow PVE API returns a real error instead of the
	// generic "agent command timed out".
	commandTimeout := t.Timeout
	if commandTimeout <= 0 {
		commandTimeout = 30 * time.Second
	}
	requestTimeout := 20 * time.Second
	if deadline, ok := req.Context().Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < requestTimeout {
			requestTimeout = remaining
		}
		commandTimeout = requestTimeout + 3*time.Second
		if t.Timeout > 0 && t.Timeout < commandTimeout {
			commandTimeout = t.Timeout
		}
	}
	if commandTimeout > 23*time.Second {
		commandTimeout = 23 * time.Second
	}
	if requestTimeout < time.Second {
		requestTimeout = time.Second
	}
	payload.TimeoutMS = requestTimeout.Milliseconds()
	raw, err := t.Sender.SendCommand(t.NodeID, "proxmox_request", payload, commandTimeout)
	if err != nil {
		return nil, fmt.Errorf("proxmox agent request failed: %w", err)
	}
	var out agentProxmoxResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("invalid proxmox agent response: %w", err)
	}
	if out.Error != "" {
		return nil, fmt.Errorf("%s", out.Error)
	}
	if out.Status < 100 || out.Status > 599 {
		return nil, fmt.Errorf("invalid proxmox agent status %d", out.Status)
	}
	header := make(http.Header, len(out.Headers))
	for k, values := range out.Headers {
		for _, v := range values {
			header.Add(k, v)
		}
	}
	if header.Get("Content-Type") == "" {
		header.Set("Content-Type", "application/json")
	}
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", out.Status, http.StatusText(out.Status)),
		StatusCode:    out.Status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader([]byte(out.Body))),
		ContentLength: int64(len(out.Body)),
		Request:       req,
	}, nil
}
