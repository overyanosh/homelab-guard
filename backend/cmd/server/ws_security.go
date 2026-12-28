package main

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// Browser frames carry terminal input or small resize controls.
	maxBrowserWSMessageBytes = 1 << 20
	// Agent responses can contain compose files or bounded log tails.
	maxAgentWSMessageBytes = 8 << 20
	wsHandshakeTimeout     = 10 * time.Second
	wsWriteTimeout         = 10 * time.Second
)

var (
	// Browser endpoints authenticate with an OIDC cookie, so cross-origin
	// upgrades must be rejected (cross-site WebSocket hijacking).
	browserWSUpgrader = websocket.Upgrader{
		HandshakeTimeout: wsHandshakeTimeout,
		CheckOrigin:      checkBrowserWSOrigin,
	}
	// Agents authenticate with a bearer token and never send a browser Origin.
	// If an Origin is present anyway, it must still be same-origin.
	agentWSUpgrader = websocket.Upgrader{
		HandshakeTimeout: wsHandshakeTimeout,
		CheckOrigin:      checkAgentWSOrigin,
	}
)

func checkBrowserWSOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return false
	}
	return wsOriginAllowed(r, origin)
}

func checkAgentWSOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	return wsOriginAllowed(r, origin)
}

func wsOriginAllowed(r *http.Request, rawOrigin string) bool {
	origin := normalizeWSOrigin(rawOrigin)
	if origin == "" {
		return false
	}
	for _, allowed := range allowedWSOrigins(r) {
		if origin == allowed {
			return true
		}
	}
	return false
}

// allowedWSOrigins covers the public URL configured for deployment, explicit
// proxy overrides, and the origin reconstructed from proxy/request headers.
func allowedWSOrigins(r *http.Request) []string {
	var out []string
	add := func(candidate string) {
		if candidate == "" {
			return
		}
		for _, existing := range out {
			if existing == candidate {
				return
			}
		}
		out = append(out, candidate)
	}
	add(originFromURL(os.Getenv("GUARD_PUBLIC_URL")))
	for _, part := range strings.Split(os.Getenv("GUARD_ALLOWED_ORIGINS"), ",") {
		add(originFromURL(part))
	}
	add(originFromURL(requestOrigin(r)))
	return out
}

// normalizeWSOrigin validates an Origin header value. It must contain only
// scheme://host[:port] (no path, query, fragment or userinfo).
func normalizeWSOrigin(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "null") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	if u.Path != "" && u.Path != "/" {
		return ""
	}
	return canonicalOrigin(u)
}

// originFromURL extracts the origin of a configured public URL or origin.
func originFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return ""
	}
	return canonicalOrigin(u)
}

func canonicalOrigin(u *url.URL) string {
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if !validHostname(host) {
		return ""
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		return scheme + "://" + host + ":" + port
	}
	return scheme + "://" + host
}

// validHostname accepts DNS labels and IP literals. Origin and Host headers are
// attacker-controlled, so anything with separators or control characters is
// rejected before being compared or printed.
func validHostname(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				continue
			}
			return false
		}
	}
	return true
}

// wsConn serializes writes and applies a write deadline to every frame. Gorilla
// forbids concurrent writers, and error paths can race with terminal streaming.
type wsConn struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

func newWSConn(conn *websocket.Conn, readLimit int64) *wsConn {
	conn.SetReadLimit(readLimit)
	return &wsConn{conn: conn}
}

func (c *wsConn) ReadMessage() (int, []byte, error) {
	return c.conn.ReadMessage()
}

func (c *wsConn) WriteMessage(messageType int, data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout)); err != nil {
		return err
	}
	return c.conn.WriteMessage(messageType, data)
}

func (c *wsConn) WriteJSON(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout)); err != nil {
		return err
	}
	return c.conn.WriteJSON(v)
}

func (c *wsConn) WriteControl(messageType int, data []byte, deadline time.Time) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.conn.WriteControl(messageType, data, deadline)
}

func (c *wsConn) Close() error {
	return c.conn.Close()
}
