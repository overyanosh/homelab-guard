package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/terminal"
)

const agentExecShellCommand = "command -v bash >/dev/null && exec bash || exec sh"

type agentExecSession struct {
	execID       string
	dockerExecID string
	conn         net.Conn
	reader       *bufio.Reader
	closeFn      func()
	closeOnce    sync.Once
}

func (s *agentExecSession) close() {
	s.closeOnce.Do(func() {
		if s.closeFn != nil {
			s.closeFn()
		}
	})
}

func execExitPayload(message string) json.RawMessage {
	raw, _ := json.Marshal(map[string]string{"error": message})
	return raw
}

func writeExecExit(writeJSON func(any) error, execID, message string) {
	_ = writeJSON(AgentMessage{
		Type:      "exec_exit",
		RequestID: execID,
		Payload:   execExitPayload(message),
	})
}

func handleExecStart(ctx context.Context, writeJSON func(any) error, dockerCli *client.Client, sessions map[string]*agentExecSession, mu *sync.Mutex, msg AgentMessage) {
	var req struct {
		ContainerID string `json:"container_id"`
		Cols        int    `json:"cols"`
		Rows        int    `json:"rows"`
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.ContainerID == "" {
		writeExecExit(writeJSON, msg.RequestID, "invalid exec request")
		return
	}

	execCfg := container.ExecOptions{
		Cmd:          []string{"/bin/sh", "-c", agentExecShellCommand},
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          true,
	}
	if terminal.ValidSize(req.Cols, req.Rows) {
		execCfg.ConsoleSize = &[2]uint{uint(req.Rows), uint(req.Cols)}
	}
	created, err := dockerCli.ContainerExecCreate(ctx, req.ContainerID, execCfg)
	if err != nil {
		writeExecExit(writeJSON, msg.RequestID, err.Error())
		return
	}
	attach, err := dockerCli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{Tty: true})
	if err != nil {
		writeExecExit(writeJSON, msg.RequestID, err.Error())
		return
	}

	session := &agentExecSession{
		execID:       msg.RequestID,
		dockerExecID: created.ID,
		conn:         attach.Conn,
		reader:       attach.Reader,
		closeFn:      attach.Close,
	}
	mu.Lock()
	sessions[msg.RequestID] = session
	mu.Unlock()

	go func() {
		defer func() {
			mu.Lock()
			if sessions[msg.RequestID] == session {
				delete(sessions, msg.RequestID)
			}
			mu.Unlock()
			session.close()
			writeExecExit(writeJSON, msg.RequestID, "")
		}()

		buf := make([]byte, 8192)
		for {
			n, readErr := session.reader.Read(buf)
			if n > 0 {
				raw, _ := json.Marshal(map[string]string{
					"data": base64.StdEncoding.EncodeToString(buf[:n]),
				})
				if err := writeJSON(AgentMessage{
					Type:      "exec_output",
					RequestID: msg.RequestID,
					Payload:   raw,
				}); err != nil {
					return
				}
			}
			if readErr != nil {
				return
			}
		}
	}()
}

func handleExecInput(sessions map[string]*agentExecSession, mu *sync.Mutex, msg AgentMessage) {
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
	if session != nil {
		_, _ = session.conn.Write(data)
	}
}

func handleExecResize(ctx context.Context, dockerCli *client.Client, sessions map[string]*agentExecSession, mu *sync.Mutex, msg AgentMessage) {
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
	if session == nil {
		return
	}
	_ = dockerCli.ContainerExecResize(ctx, session.dockerExecID, container.ResizeOptions{
		Height: uint(req.Rows),
		Width:  uint(req.Cols),
	})
}

func handleExecClose(sessions map[string]*agentExecSession, mu *sync.Mutex, msg AgentMessage) {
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

func closeAllExecSessions(sessions map[string]*agentExecSession, mu *sync.Mutex) {
	mu.Lock()
	list := make([]*agentExecSession, 0, len(sessions))
	for id, session := range sessions {
		list = append(list, session)
		delete(sessions, id)
	}
	mu.Unlock()
	for _, session := range list {
		session.close()
	}
}
