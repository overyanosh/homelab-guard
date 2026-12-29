package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

const (
	aiSSHDefaultTimeout = 30
	aiSSHMaxTimeout     = 120
	aiSSHMaxOutput      = 32 * 1024
)

var ansiEscapeRE = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07]*(?:\x07|\x1b\\)|[@-_])`)

// resolveSSHHost accepts either the numeric host id or its display name.
func (c *aiConsole) resolveSSHHost(spec string) (store.SSHHost, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return store.SSHHost{}, fmt.Errorf("host is required")
	}
	if c.db == nil {
		return store.SSHHost{}, fmt.Errorf("SSH host store unavailable")
	}
	hosts, err := c.db.ListSSHHosts()
	if err != nil {
		return store.SSHHost{}, err
	}
	if id, err := strconv.ParseInt(spec, 10, 64); err == nil {
		for _, host := range hosts {
			if host.ID == id {
				return host, nil
			}
		}
	}
	for _, host := range hosts {
		if strings.EqualFold(strings.TrimSpace(host.Name), spec) {
			return host, nil
		}
	}
	names := make([]string, 0, len(hosts))
	for _, host := range hosts {
		names = append(names, host.Name)
	}
	return store.SSHHost{}, fmt.Errorf("SSH host %q not found (known: %s)", spec, strings.Join(names, ", "))
}

// sshExec runs one non-interactive command through an existing bastion host.
// It reuses the same agent relay as the interactive terminal: open a PTY,
// resize it wide, run the command inside sh, and read until a random end marker
// reports the exit code. The session is closed as soon as the command finishes.
func (c *aiConsole) sshExec(ctx context.Context, args map[string]any) (any, error) {
	if c.hub == nil || c.db == nil {
		return nil, fmt.Errorf("SSH relay unavailable")
	}
	command := strings.TrimSpace(argString(args, "command"))
	if command == "" {
		return nil, fmt.Errorf("command is required")
	}
	if len(command) > 8000 {
		return nil, fmt.Errorf("command is too long (max 8000 characters)")
	}
	if strings.ContainsRune(command, '\x00') {
		return nil, fmt.Errorf("command contains a NUL byte")
	}
	timeout := argInt(args, "timeout_seconds")
	if timeout <= 0 {
		timeout = aiSSHDefaultTimeout
	}
	if timeout > aiSSHMaxTimeout {
		timeout = aiSSHMaxTimeout
	}

	host, err := c.resolveSSHHost(argString(args, "host"))
	if err != nil {
		return nil, err
	}
	nodeID := host.NodeID
	if nodeID == 0 {
		nodeID, err = c.db.LocalAgentID()
		if err != nil {
			return nil, fmt.Errorf("no local relay agent: %w", err)
		}
	}
	if !c.hub.IsConnected(nodeID) {
		return nil, fmt.Errorf("relay agent for %s is offline", host.Name)
	}
	if !nodeHasCapability(c.db, nodeID, "ssh") {
		return nil, fmt.Errorf("relay agent for %s does not have the SSH capability", host.Name)
	}
	if strings.TrimSpace(host.SecretEnvelope) == "" {
		return nil, fmt.Errorf("SSH secret for %s is not associated with its relay agent", host.Name)
	}

	sessionID := "ai-ssh-" + newRequestID()
	events, done, cleanup := c.hub.RegisterSSH(nodeID, sessionID)
	defer cleanup()
	defer c.hub.SendSSHClose(nodeID, sessionID)

	openPayload, _ := json.Marshal(map[string]any{
		"host":                          host.Host,
		"port":                          host.Port,
		"username":                      host.Username,
		"agent_id":                      nodeID,
		"ssh_host_id":                   host.ID,
		"envelope":                      json.RawMessage(host.SecretEnvelope),
		"host_key":                      host.HostKey,
		"expected_host_key_fingerprint": host.ExpectedHostKeyFingerprint,
	})
	if err := c.hub.SendSSHMessage(nodeID, agenthub.AgentMessage{
		Type: "ssh_open", RequestID: sessionID, Payload: openPayload,
	}); err != nil {
		return nil, fmt.Errorf("cannot open SSH relay: %w", err)
	}

	var ready agenthub.SSHEvent
	readyTimer := time.NewTimer(15 * time.Second)
	defer readyTimer.Stop()
waitReady:
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-readyTimer.C:
			return nil, fmt.Errorf("SSH relay did not answer (agent busy or unsupported)")
		case <-done:
			return nil, fmt.Errorf("SSH relay closed before the session was ready")
		case event := <-events:
			if event.Err != "" {
				return nil, fmt.Errorf("SSH relay: %s", event.Err)
			}
			if event.Ready {
				ready = event
				break waitReady
			}
		}
	}
	if err := verifyAndTrustSSHHostKey(c.db, &host, ready); err != nil {
		return nil, fmt.Errorf("host key rejected: %w", err)
	}

	// The agent sends ssh_ready just before registering the relay session. Give
	// it a short window so the following input is not dropped (agents 0.13.11
	// still have this ordering) and let the login shell print its prompt.
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(250 * time.Millisecond):
	}

	resize, _ := json.Marshal(map[string]int{"cols": 300, "rows": 50})
	_ = c.hub.SendSSHMessage(nodeID, agenthub.AgentMessage{
		Type: "ssh_resize", RequestID: sessionID, Payload: resize,
	})

	marker := "HG" + newRequestID()
	script := buildAICommandScript(command, marker)
	input, _ := json.Marshal(map[string]string{
		"data": base64.StdEncoding.EncodeToString([]byte(script)),
	})
	if err := c.hub.SendSSHMessage(nodeID, agenthub.AgentMessage{
		Type: "ssh_input", RequestID: sessionID, Payload: input,
	}); err != nil {
		return nil, fmt.Errorf("cannot send SSH command: %w", err)
	}

	beginMarker := "__" + marker + "_BEGIN__"
	endMarker := "__" + marker + "_END__:"
	deadline := time.NewTimer(time.Duration(timeout) * time.Second)
	defer deadline.Stop()
	var output strings.Builder
	for {
		select {
		case <-ctx.Done():
			return map[string]any{
				"host": host.Name, "command": command, "error": "context cancelled",
				"output": cleanSSHOutput(output.String()), "truncated": false,
			}, nil
		case <-deadline.C:
			return map[string]any{
				"host": host.Name, "command": command, "error": "timeout",
				"output": cleanSSHOutput(output.String()), "truncated": false,
			}, nil
		case <-done:
			return map[string]any{
				"host": host.Name, "command": command, "error": "SSH relay closed",
				"output": cleanSSHOutput(output.String()), "truncated": false,
			}, nil
		case event := <-events:
			if len(event.Data) > 0 {
				if output.Len()+len(event.Data) > aiSSHMaxOutput {
					return map[string]any{
						"host": host.Name, "command": command, "error": "output truncated",
						"output": cleanSSHOutput(output.String()), "truncated": true,
					}, nil
				}
				output.Write(event.Data)
			}
			raw := output.String()
			if !strings.Contains(raw, endMarker) {
				if event.Done {
					return map[string]any{
						"host": host.Name, "command": command, "error": event.Err,
						"output": cleanSSHOutput(strings.TrimPrefix(raw, beginMarker)), "truncated": false,
					}, nil
				}
				continue
			}
			text, exitCode, ok := parseAICommandOutput(raw, marker)
			if !ok {
				return map[string]any{
					"host": host.Name, "command": command, "error": "invalid SSH output",
					"output": cleanSSHOutput(raw), "truncated": false,
				}, nil
			}
			return map[string]any{
				"host": host.Name, "command": command, "exit_code": exitCode,
				"output": text, "truncated": false,
			}, nil
		}
	}
}

func buildAICommandScript(command, marker string) string {
	// Keep the whole injected line on one line: a multi-line single-quoted
	// argument leaves bash/zsh in PS2 (and bracketed paste) mode, which made
	// automated input appear in the transcript without being executed.
	inner := command + "; __hg_rc=$?; printf '\\n__" + marker + "_END__:%s\\n' \"$__hg_rc\""
	return "stty -echo 2>/dev/null; printf '\\n__" + marker + "_BEGIN__\\n'; sh -c " + shellQuote(inner) + "\n"
}

func parseAICommandOutput(raw, marker string) (string, int, bool) {
	begin := "__" + marker + "_BEGIN__"
	end := "__" + marker + "_END__:"
	start := strings.LastIndex(raw, begin)
	if start < 0 {
		return "", 0, false
	}
	rest := raw[start+len(begin):]
	stop := strings.Index(rest, end)
	if stop < 0 {
		return "", 0, false
	}
	exitText := rest[stop+len(end):]
	if index := strings.IndexAny(exitText, "\r\n"); index >= 0 {
		exitText = exitText[:index]
	}
	exitCode, err := strconv.Atoi(strings.TrimSpace(exitText))
	if err != nil {
		return "", 0, false
	}
	return cleanSSHOutput(rest[:stop]), exitCode, true
}

func cleanSSHOutput(raw string) string {
	raw = ansiEscapeRE.ReplaceAllString(raw, "")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "")
	return strings.Trim(raw, "\n")
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
