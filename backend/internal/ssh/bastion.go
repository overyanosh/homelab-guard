package ssh

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

// ResizeMessage is sent by the browser as a TEXT frame to resize the PTY.
// Binary frames carry keyboard input.
type ResizeMessage struct {
	Type string `json:"type"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

type SessionRequest struct {
	Host          string
	Port          int
	User          string
	PrivateKeyPEM []byte
	HostKey       ssh.PublicKey
	// Initial terminal size (0 falls back to 40x120).
	Cols int
	Rows int
}

func BridgeWebSocketToSSH(ws *websocket.Conn, req SessionRequest) error {
	signer, err := ssh.ParsePrivateKey(req.PrivateKeyPEM)
	if err != nil {
		return fmt.Errorf("invalid private key: %w", err)
	}

	hostKeyCallback := ssh.InsecureIgnoreHostKey()
	if req.HostKey != nil {
		hostKeyCallback = ssh.FixedHostKey(req.HostKey)
	}

	config := &ssh.ClientConfig{
		User:            req.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: hostKeyCallback,
		Timeout:         10 * time.Second,
	}

	addr := net.JoinHostPort(req.Host, fmt.Sprintf("%d", req.Port))
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return fmt.Errorf("ssh dial failed: %w", err)
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("ssh session failed: %w", err)
	}
	defer session.Close()

	cols, rows := req.Cols, req.Rows
	if cols <= 0 {
		cols = 120
	}
	if rows <= 0 {
		rows = 40
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	// TERM is exported by sshd from this value: full-screen apps (nano, vi, htop)
	// require a real terminal type.
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		return err
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return err
	}

	if err := session.Shell(); err != nil {
		return err
	}

	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				_ = ws.WriteMessage(websocket.BinaryMessage, buf[:n])
			}
			if err != nil {
				if err != io.EOF {
					_ = ws.Close()
				}
				return
			}
		}
	}()

	for {
		msgType, msg, err := ws.ReadMessage()
		if err != nil {
			break
		}

		// Text frames are control messages (resize); binary frames are input.
		if msgType == websocket.TextMessage {
			var rm ResizeMessage
			if json.Unmarshal(msg, &rm) == nil && rm.Type == "resize" && rm.Cols > 0 && rm.Rows > 0 {
				_ = session.WindowChange(rm.Rows, rm.Cols)
				continue
			}
		}
		if _, err := stdin.Write(msg); err != nil {
			break
		}
	}
	return nil
}
