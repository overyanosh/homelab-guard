package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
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

	// The agent sends ssh_ready just before registering the relay session, and
	// the login shell may still be printing its MOTD. Probe the shell with a
	// harmless marker and wait until it is actually reading input before sending
	// the command; otherwise the command can be dropped or mangled.
	if err := c.waitSSHShell(ctx, nodeID, sessionID, events); err != nil {
		log.Printf("ai ssh_exec host=%q: %v", host.Name, err)
		return nil, err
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
			// Only a printed marker followed by a numeric exit code is the real
			// result. The command line itself is echoed by the PTY and contains
			// the marker followed by the literal "%s", which must be ignored.
			if text, exitCode, ok := parseAICommandOutput(raw, marker); ok {
				return map[string]any{
					"host": host.Name, "command": command, "exit_code": exitCode,
					"output": text, "truncated": false,
				}, nil
			}
			if event.Done {
				log.Printf("ai ssh_exec host=%q: relay closed without exit marker (%d bytes): %q",
					host.Name, len(raw), truncateEventText(cleanSSHOutput(strings.TrimPrefix(raw, beginMarker)), 600))
				return map[string]any{
					"host": host.Name, "command": command, "error": event.Err,
					"output": cleanSSHOutput(strings.TrimPrefix(raw, beginMarker)), "truncated": false,
				}, nil
			}
		}
	}
}

// waitSSHShell sends a printable marker and waits until the interactive shell
// has echoed and executed it. Retries cover agents 0.13.11 that register the
// relay session just after ssh_ready; the login shell may also still be busy
// with its MOTD.
func (c *aiConsole) waitSSHShell(ctx context.Context, nodeID int64, sessionID string, events <-chan agenthub.SSHEvent) error {
	marker := "__HG_PING_" + newRequestID() + "__"
	for attempt := 0; attempt < 4; attempt++ {
		line := "printf '" + marker + "\\n'\n"
		payload, _ := json.Marshal(map[string]string{
			"data": base64.StdEncoding.EncodeToString([]byte(line)),
		})
		if err := c.hub.SendSSHMessage(nodeID, agenthub.AgentMessage{
			Type: "ssh_input", RequestID: sessionID, Payload: payload,
		}); err != nil {
			return fmt.Errorf("cannot probe SSH shell: %w", err)
		}
		timer := time.NewTimer(1500 * time.Millisecond)
		var output strings.Builder
	waitPing:
		for {
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
				break waitPing
			case event := <-events:
				if event.Err != "" {
					timer.Stop()
					return fmt.Errorf("SSH relay: %s", event.Err)
				}
				output.Write(event.Data)
				// The marker is present twice when the shell has both echoed the
				// input and printed the command result.
				if strings.Count(output.String(), marker) >= 2 {
					timer.Stop()
					return nil
				}
				if event.Done {
					timer.Stop()
					return fmt.Errorf("SSH shell closed before acknowledging input")
				}
			}
		}
	}
	return fmt.Errorf("SSH shell did not acknowledge input")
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
	search := 0
	for {
		index := strings.Index(rest[search:], end)
		if index < 0 {
			return "", 0, false
		}
		index += search
		codeStart := index + len(end)
		codeEnd := codeStart
		for codeEnd < len(rest) && rest[codeEnd] >= '0' && rest[codeEnd] <= '9' {
			codeEnd++
		}
		if codeEnd > codeStart {
			exitCode, err := strconv.Atoi(rest[codeStart:codeEnd])
			if err == nil {
				return cleanSSHOutput(rest[:index]), exitCode, true
			}
		}
		// Echoed command line: marker followed by "%s" (not a number).
		search = index + len(end)
	}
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
