package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/gorilla/websocket"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/terminal"
)

const execShellCommand = "command -v bash >/dev/null && exec bash || exec sh"

func registerExecRoutes(mux *http.ServeMux, dockerCli *client.Client, hub *agenthub.Hub, provider *oidc.Provider, db *store.Store) {
	mux.HandleFunc("GET /ws/exec/{node}/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !hasPermission(provider, r, PermissionExec) {
			http.Error(w, "administrator access required for container exec", http.StatusForbidden)
			return
		}
		node := r.PathValue("node")
		containerID := strings.TrimSpace(r.PathValue("id"))
		if containerID == "" {
			http.Error(w, "container id required", http.StatusBadRequest)
			return
		}
		var nodeID int64
		if node != "local" {
			var err error
			nodeID, err = strconv.ParseInt(node, 10, 64)
			if err != nil {
				http.Error(w, "invalid node id", http.StatusBadRequest)
				return
			}
			if !nodeHasCapability(db, nodeID, "exec") {
				http.Error(w, "cet agent n'a pas la capacité exec", http.StatusForbidden)
				return
			}
		}

		rawWS, err := browserWSUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		ws := newWSConn(rawWS, maxBrowserWSMessageBytes)
		defer ws.Close()

		if node == "local" {
			serveLocalExec(ws, dockerCli, containerID)
			return
		}
		serveRemoteExec(ws, hub, nodeID, containerID)
	})
}

func writeExecError(ws *wsConn, message string) {
	_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\n\x1b[31m"+message+"\x1b[0m\r\n"))
	_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "exec ended"), time.Now().Add(time.Second))
	_ = ws.Close()
}

func serveLocalExec(ws *wsConn, dockerCli *client.Client, containerID string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	created, err := dockerCli.ContainerExecCreate(ctx, containerID, container.ExecOptions{
		Cmd:          []string{"/bin/sh", "-c", execShellCommand},
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          true,
		ConsoleSize:  &[2]uint{24, 80},
	})
	if err != nil {
		writeExecError(ws, err.Error())
		return
	}
	attach, err := dockerCli.ContainerExecAttach(ctx, created.ID, container.ExecAttachOptions{Tty: true})
	if err != nil {
		writeExecError(ws, err.Error())
		return
	}
	defer attach.Close()

	go func() {
		buf := make([]byte, 8192)
		for {
			n, readErr := attach.Reader.Read(buf)
			if n > 0 {
				if writeErr := ws.WriteMessage(websocket.BinaryMessage, buf[:n]); writeErr != nil {
					return
				}
			}
			if readErr != nil {
				_ = ws.WriteControl(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, "shell exited"),
					time.Now().Add(time.Second),
				)
				_ = ws.Close()
				return
			}
		}
	}()

	for {
		mt, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if mt == websocket.BinaryMessage {
			if _, err := attach.Conn.Write(data); err != nil {
				return
			}
			continue
		}
		var ctl struct {
			Type string `json:"type"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if json.Unmarshal(data, &ctl) == nil && ctl.Type == "resize" && terminal.ValidSize(ctl.Cols, ctl.Rows) {
			_ = dockerCli.ContainerExecResize(ctx, created.ID, container.ResizeOptions{
				Height: uint(ctl.Rows),
				Width:  uint(ctl.Cols),
			})
		}
	}
}

func serveRemoteExec(ws *wsConn, hub *agenthub.Hub, nodeID int64, containerID string) {
	execID := fmt.Sprintf("exec-%d-%d", nodeID, time.Now().UnixNano())
	events, done, unregister := hub.RegisterExec(nodeID, execID)
	defer unregister()

	payload, _ := json.Marshal(map[string]any{
		"container_id": containerID,
		"cols":         80,
		"rows":         24,
	})
	if err := hub.SendExecMessage(nodeID, agenthub.AgentMessage{
		Type:      "exec_start",
		RequestID: execID,
		Payload:   payload,
	}); err != nil {
		writeExecError(ws, err.Error())
		return
	}

	var closeOnce sync.Once
	closeWS := func() {
		closeOnce.Do(func() {
			_ = ws.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, "shell exited"),
				time.Now().Add(time.Second),
			)
			_ = ws.Close()
		})
	}

	go func() {
		for {
			select {
			case event := <-events:
				if len(event.Data) > 0 {
					if err := ws.WriteMessage(websocket.BinaryMessage, event.Data); err != nil {
						closeWS()
						return
					}
				}
				if event.Done {
					if event.Err != "" {
						_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\n\x1b[31m"+event.Err+"\x1b[0m\r\n"))
					}
					closeWS()
					return
				}
			case <-done:
				return
			}
		}
	}()

	for {
		mt, data, err := ws.ReadMessage()
		if err != nil {
			_ = hub.SendExecClose(nodeID, execID)
			return
		}
		if mt == websocket.BinaryMessage {
			encoded := base64.StdEncoding.EncodeToString(data)
			raw, _ := json.Marshal(map[string]string{"data": encoded})
			if err := hub.SendExecMessage(nodeID, agenthub.AgentMessage{
				Type:      "exec_input",
				RequestID: execID,
				Payload:   raw,
			}); err != nil {
				writeExecError(ws, err.Error())
				return
			}
			continue
		}
		var ctl struct {
			Type string `json:"type"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if json.Unmarshal(data, &ctl) == nil && ctl.Type == "resize" && terminal.ValidSize(ctl.Cols, ctl.Rows) {
			raw, _ := json.Marshal(map[string]int{"cols": ctl.Cols, "rows": ctl.Rows})
			_ = hub.SendExecMessage(nodeID, agenthub.AgentMessage{
				Type:      "exec_resize",
				RequestID: execID,
				Payload:   raw,
			})
		}
	}
}
