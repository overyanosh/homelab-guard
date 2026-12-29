package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/events"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/gorilla/websocket"
	"github.com/overyanosh/homelab-guard/backend/internal/agentcrypto"
	"github.com/overyanosh/homelab-guard/backend/internal/agentproto"
	"github.com/overyanosh/homelab-guard/backend/internal/composegen"
	"github.com/overyanosh/homelab-guard/backend/internal/criticaltypes"
	"github.com/overyanosh/homelab-guard/backend/internal/ctrinfo"
	"github.com/overyanosh/homelab-guard/backend/internal/deps"
	"github.com/overyanosh/homelab-guard/backend/internal/dockerops"
	"github.com/overyanosh/homelab-guard/backend/internal/imageupdate"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"github.com/overyanosh/homelab-guard/backend/internal/rollback"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
	"golang.org/x/crypto/ssh"
)

// agentVersion is logged at startup so the deployed build can be identified.
const agentVersion = "0.13.11"

const (
	// The control plane may send large compose payloads but bounded frames.
	maxServerWSMessageBytes = agentproto.MaxMessageBytes
	agentWSWriteTimeout     = agentproto.WriteTimeout
)

type AgentMessage = agentproto.Envelope

type NodeHeartbeat = agentproto.Heartbeat

func main() {
	serverURL := os.Getenv("GUARD_SERVER_URL")
	enrollToken := os.Getenv("GUARD_ENROLL_TOKEN")
	if serverURL == "" || enrollToken == "" {
		log.Fatal("GUARD_SERVER_URL and GUARD_ENROLL_TOKEN are required")
	}

	wsURL := normalizeServerURL(serverURL)
	log.Printf("Homelab Guard agent %s starting (server=%q, websocket=%q)", agentVersion, serverURL, wsURL)

	host, tried := resolveDockerHost()
	if host == "" {
		log.Printf("Warning: no Docker socket found (tried: %s). Set DOCKER_HOST or mount the socket.",
			strings.Join(tried, ", "))
		host = "unix:///var/run/docker.sock"
	}
	log.Printf("Docker endpoint: %s", host)

	dockerCli, err := client.NewClientWithOpts(
		client.WithHost(host),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		log.Fatalf("Docker client error: %v", err)
	}

	// Probe the API once: the Docker client reports any dial failure (including
	// EACCES on a mounted socket) as "Cannot connect ... Is the docker daemon
	// running?", which is misleading. Log an actionable warning instead.
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, pingErr := dockerCli.Ping(pingCtx)
	dockerAvailable := pingErr == nil
	if pingErr != nil {
		if strings.TrimSpace(os.Getenv("GUARD_PROXMOX_URL")) != "" {
			log.Printf("Docker API unreachable (%s): Proxmox capability only", host)
		} else {
			log.Printf("Docker/Podman unavailable (%s): running as a native Linux agent (SSH relay only)", host)
			log.Printf("  → pour autoriser Docker/Podman, donner explicitement accès au socket à l'utilisateur de l'agent.")
		}
	} else {
		log.Printf("Docker API reachable (%s)", host)
	}
	pingCancel()

	engine := updater.NewEngine(dockerCli, serverURL)
	recoveryCtx, cancelRecovery := context.WithTimeout(context.Background(), 30*time.Second)
	engine.RecoverInterruptedUpdates(recoveryCtx)
	cancelRecovery()

	pmxCfg, err := loadProxmoxAgentConfig()
	if err != nil {
		log.Fatalf("Proxmox agent configuration error: %v", err)
	}
	if pmxCfg != nil {
		log.Printf("Proxmox endpoint: %s (proxy mode)", pmxCfg.URL)
	}

	tlsCfg, err := buildMTLSConfig()
	if err != nil {
		log.Fatalf("mTLS configuration error: %v", err)
	}

	dialer := websocket.Dialer{
		TLSClientConfig:  tlsCfg,
		HandshakeTimeout: 15 * time.Second,
	}

	runtimeName := "linux"
	if dockerAvailable {
		runtimeName = ctrinfo.RuntimeName(dockerCli)
	}
	initialCaps := []string{"ssh"}
	if dockerAvailable {
		initialCaps = append(initialCaps, "docker", "exec")
	}
	if pmxCfg != nil {
		initialCaps = append(initialCaps, "proxmox")
	}
	agentPrivateKey, agentPublicKey, keyFile, err := loadOrCreateAgentIdentity()
	if err != nil {
		log.Fatalf("Agent identity error: %v", err)
	}
	log.Printf("Agent identity loaded (%s, fingerprint=%s)", keyFile, agentcrypto.Fingerprint(agentPublicKey))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("Shutting down homelab-guard-agent")
			return
		default:
			if err := runSession(ctx, dialer, wsURL, enrollToken, agentPrivateKey, agentPublicKey, dockerCli, engine, pmxCfg, runtimeName, dockerAvailable, initialCaps); err != nil {
				log.Printf("Connection lost (%v), reconnecting in 5s...", err)
				time.Sleep(5 * time.Second)
			}
		}
	}
}

func buildMTLSConfig() (*tls.Config, error) {
	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: os.Getenv("GUARD_INSECURE_TLS") == "true",
	}

	certFile := os.Getenv("GUARD_CLIENT_CERT")
	keyFile := os.Getenv("GUARD_CLIENT_KEY")
	if certFile != "" && keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, err
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}

	if caFile := os.Getenv("GUARD_CA_CERT"); caFile != "" {
		caPEM, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(caPEM)
		tlsCfg.RootCAs = pool
	}
	return tlsCfg, nil
}

// isSelfContainer reports whether id is the agent's own container.
func isSelfContainer(id string) bool {
	h, err := os.Hostname()
	return err == nil && h != "" && strings.HasPrefix(id, h)
}

// containerIsCritical reports whether the target container is labelled
// guard.critical=true, along with its display name.
func containerIsCritical(ctx context.Context, dockerCli *client.Client, id string) (string, bool) {
	insp, err := dockerCli.ContainerInspect(ctx, id)
	if err != nil || insp.Config == nil {
		return "", false
	}
	if !labels.ParseDockerLabels(insp.Config.Labels).Critical {
		return "", false
	}
	name := strings.TrimPrefix(insp.Name, "/")
	if name == "" {
		name = id
	}
	return name, true
}

// stackNameOf returns the stack owning a container. Containers deployed outside
// Homelab Guard only carry the native compose project label, so it is used as a
// fallback (otherwise remote stacks would be empty).
func stackNameOf(l map[string]string) string {
	if v := strings.TrimSpace(l["guard.stack"]); v != "" {
		return v
	}
	return strings.TrimSpace(l["com.docker.compose.project"])
}

// serviceNameOf returns the compose service name, falling back to the native
// compose label and finally the container name.
func serviceNameOf(l map[string]string, names []string) string {
	if v := strings.TrimSpace(l["guard.service"]); v != "" {
		return v
	}
	if v := strings.TrimSpace(l["com.docker.compose.service"]); v != "" {
		return v
	}
	if len(names) > 0 {
		return strings.TrimPrefix(names[0], "/")
	}
	return ""
}

func serviceNameOfInspect(c dockerTypes.ContainerJSON) string {
	if c.Config != nil {
		if v := strings.TrimSpace(c.Config.Labels["guard.service"]); v != "" {
			return v
		}
		if v := strings.TrimSpace(c.Config.Labels["com.docker.compose.service"]); v != "" {
			return v
		}
	}
	return strings.TrimPrefix(c.Name, "/")
}

// criticalInStack lists the guard.critical containers belonging to a stack.
func criticalInStack(ctx context.Context, dockerCli *client.Client, stack string) []string {
	list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil
	}
	stack = strings.TrimSpace(stack)
	seen := map[string]struct{}{}
	names := make([]string, 0)
	for _, c := range list {
		if !strings.EqualFold(stackNameOf(c.Labels), stack) || !labels.ParseDockerLabels(c.Labels).Critical {
			continue
		}
		name := serviceNameOf(c.Labels, c.Names)
		if _, ok := seen[name]; ok || name == "" {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// criticalRefusal is the error returned when a critical service would be
// disrupted without an explicit confirmation from the operator.
func criticalRefusal(names []string) string {
	return "service(s) critique(s) — confirmation explicite requise : " + strings.Join(names, ", ")
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

type proxmoxAgentConfig struct {
	URL         string
	TokenID     string
	TokenSecret string
	InsecureTLS bool
	client      *http.Client
}

func loadProxmoxAgentConfig() (*proxmoxAgentConfig, error) {
	rawURL := strings.TrimSpace(os.Getenv("GUARD_PROXMOX_URL"))
	if rawURL == "" {
		return nil, nil
	}
	u, err := validateProxmoxEndpoint(rawURL)
	if err != nil {
		return nil, err
	}
	tokenID := strings.TrimSpace(os.Getenv("GUARD_PROXMOX_TOKEN_ID"))
	tokenSecret := strings.TrimSpace(os.Getenv("GUARD_PROXMOX_TOKEN_SECRET"))
	if tokenID == "" || tokenSecret == "" {
		return nil, fmt.Errorf("GUARD_PROXMOX_TOKEN_ID and GUARD_PROXMOX_TOKEN_SECRET are required with GUARD_PROXMOX_URL")
	}
	insecureTLS := strings.EqualFold(strings.TrimSpace(os.Getenv("GUARD_PROXMOX_INSECURE_TLS")), "true")
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		// intentional: administrators may enable self-signed Proxmox certs.
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: insecureTLS}, //nolint:gosec
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
		ForceAttemptHTTP2:   true,
	}
	client := &http.Client{
		Timeout:   20 * time.Second,
		Transport: transport,
		// A redirect could move the request off the configured Proxmox host.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &proxmoxAgentConfig{
		URL:         strings.TrimRight(u.String(), "/"),
		TokenID:     tokenID,
		TokenSecret: tokenSecret,
		InsecureTLS: insecureTLS,
		client:      client,
	}, nil
}

type proxmoxProxyRequest struct {
	// URL is informational only. The agent always targets its locally
	// configured GUARD_PROXMOX_URL; Path carries the API suffix.
	URL       string              `json:"url"`
	Path      string              `json:"path"`
	Method    string              `json:"method"`
	Headers   map[string][]string `json:"headers"`
	Body      string              `json:"body"`
	TimeoutMS int64               `json:"timeout_ms,omitempty"`
}

type proxmoxProxyResponse struct {
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
	Error   string              `json:"error,omitempty"`
}

type sshOpenRequest struct {
	Host                       string                `json:"host"`
	Port                       int                   `json:"port"`
	Username                   string                `json:"username"`
	AgentID                    int64                 `json:"agent_id"`
	SSHHostID                  int64                 `json:"ssh_host_id"`
	Envelope                   *agentcrypto.Envelope `json:"envelope"`
	HostKey                    string                `json:"host_key,omitempty"`
	ExpectedHostKeyFingerprint string                `json:"expected_host_key_fingerprint,omitempty"`
}

type agentSSHSession struct {
	client    *ssh.Client
	session   *ssh.Session
	stdin     io.WriteCloser
	closeOnce sync.Once
}

func validateProxmoxEndpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid Proxmox URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return nil, fmt.Errorf("Proxmox URL must use http or https")
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, fmt.Errorf("Proxmox URL must include a host")
	}
	if u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil, fmt.Errorf("Proxmox URL must not contain credentials, fragment or opaque part")
	}
	return u, nil
}

// resolveProxmoxTarget builds the request URL from the agent's own
// configuration. Guard can only choose the /api2/json/... suffix; it can never
// make the agent contact another scheme, host or port.
func resolveProxmoxTarget(req proxmoxProxyRequest, cfg *proxmoxAgentConfig) (*url.URL, error) {
	rawPath := strings.TrimSpace(req.Path)
	if rawPath == "" {
		u, err := validateProxmoxEndpoint(req.URL)
		if err != nil {
			return nil, err
		}
		rawPath = u.RequestURI()
	}
	rel, err := url.Parse(rawPath)
	if err != nil {
		return nil, fmt.Errorf("invalid Proxmox path: %w", err)
	}
	cleanPath := path.Clean(rel.Path)
	idx := strings.Index(cleanPath, "/api2/json/")
	if idx < 0 {
		return nil, fmt.Errorf("Proxmox path must stay under /api2/json/")
	}
	apiPath := cleanPath[idx:]

	base, err := url.Parse(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid configured Proxmox URL: %w", err)
	}
	basePath := path.Clean(base.Path)
	if basePath == "." || basePath == "/" {
		basePath = ""
	}
	target := *base
	target.Path = strings.TrimRight(basePath, "/") + apiPath
	target.RawPath = ""
	target.RawQuery = rel.RawQuery
	target.Fragment = ""
	return &target, nil
}

func executeProxmoxProxy(ctx context.Context, req proxmoxProxyRequest, cfg *proxmoxAgentConfig) proxmoxProxyResponse {
	if cfg == nil {
		return proxmoxProxyResponse{Error: "Proxmox proxying is not configured on this agent"}
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete:
	default:
		return proxmoxProxyResponse{Error: "unsupported Proxmox HTTP method"}
	}
	u, err := resolveProxmoxTarget(req, cfg)
	if err != nil {
		return proxmoxProxyResponse{Error: err.Error()}
	}
	if req.TimeoutMS > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutMS)*time.Millisecond)
		defer cancel()
	}

	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return proxmoxProxyResponse{Error: err.Error()}
	}
	hopByHop := map[string]bool{
		"Connection": true, "Proxy-Connection": true, "Keep-Alive": true,
		"Proxy-Authenticate": true, "Proxy-Authorization": true,
		"Te": true, "Trailer": true, "Transfer-Encoding": true,
		"Upgrade": true, "Host": true,
	}
	for k, values := range req.Headers {
		if strings.EqualFold(k, "Authorization") || hopByHop[http.CanonicalHeaderKey(k)] {
			continue
		}
		for _, v := range values {
			httpReq.Header.Add(k, v)
		}
	}
	// Credentials never leave the agent.
	httpReq.Header.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s=%s", cfg.TokenID, cfg.TokenSecret))

	if cfg.client == nil {
		return proxmoxProxyResponse{Error: "Proxmox HTTP client is not configured"}
	}
	resp, err := cfg.client.Do(httpReq)
	if err != nil {
		return proxmoxProxyResponse{Error: err.Error()}
	}
	defer resp.Body.Close()

	const maxBody = 16 << 20
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return proxmoxProxyResponse{Error: err.Error()}
	}
	if len(rawBody) > maxBody {
		return proxmoxProxyResponse{Error: "Proxmox response exceeds 16 MiB"}
	}
	return proxmoxProxyResponse{
		Status:  resp.StatusCode,
		Headers: map[string][]string(resp.Header),
		Body:    string(rawBody),
	}
}

// resolveDockerHost returns the first reachable Docker/Podman socket. DOCKER_HOST
// always wins; otherwise the usual docker and podman locations are probed.
func resolveDockerHost() (string, []string) {
	if h := strings.TrimSpace(os.Getenv("DOCKER_HOST")); h != "" {
		return h, nil
	}
	xdg := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR"))
	uid := os.Getuid()
	candidates := []string{
		"unix:///var/run/docker.sock",
		"unix:///run/docker.sock",
	}
	if xdg != "" {
		candidates = append(candidates, "unix://"+filepath.Join(xdg, "docker.sock"))
	}
	candidates = append(candidates,
		fmt.Sprintf("unix:///run/user/%d/docker.sock", uid),
		"unix:///run/podman/podman.sock",
	)
	if xdg != "" {
		candidates = append(candidates, "unix://"+filepath.Join(xdg, "podman", "podman.sock"))
	}
	candidates = append(candidates, fmt.Sprintf("unix:///run/user/%d/podman/podman.sock", uid))

	probed := make([]string, 0, len(candidates))
	for _, c := range candidates {
		path := strings.TrimPrefix(c, "unix://")
		probed = append(probed, path)
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return c, probed
		}
	}
	return "", probed
}

// dockerErrorHint makes socket problems actionable in the UI.
func dockerErrorHint(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "Cannot connect to the Docker daemon") ||
		strings.Contains(msg, "no such file or directory") && strings.Contains(msg, ".sock") {
		return msg + " — deux causes possibles : (1) le socket n'est pas monté " +
			"(-v /var/run/docker.sock:/var/run/docker.sock) ; (2) l'utilisateur de l'agent " +
			"n'a pas les droits dessus (socket root:docker 660) : relancer avec " +
			"--group-add <gid du socket> ou --user 0:0."
	}
	if strings.Contains(msg, "permission denied") {
		return msg + " — droits insuffisants sur le socket : ajoutez le groupe docker " +
			"(--group-add <gid du socket>) ou exécutez avec --user 0:0."
	}
	return msg
}

// journalDockerAction keeps the event stream focused on lifecycle changes; exec
// and network noise stays on the agent.
func journalDockerAction(action string) bool {
	switch action {
	case "create", "start", "die", "stop", "kill", "destroy", "pause", "unpause", "oom", "update", "rename":
		return true
	}
	return strings.HasPrefix(action, "health_status")
}

// streamDockerEvents forwards the local Docker lifecycle to the control plane
// as unsolicited "event" frames. Reconnects with a short backoff when the
// daemon restarts; a write failure ends the session (the read loop reconnects).
func streamDockerEvents(ctx context.Context, cli *client.Client, writeJSON func(any) error) {
	if cli == nil {
		return
	}
	for ctx.Err() == nil {
		msgs, errs := cli.Events(ctx, events.ListOptions{})
	streamLoop:
		for {
			select {
			case <-ctx.Done():
				return
			case err, ok := <-errs:
				if ok && err != nil {
					log.Printf("Docker events stream: %v", err)
				}
				break streamLoop
			case msg, ok := <-msgs:
				if !ok {
					break streamLoop
				}
				if !journalDockerAction(string(msg.Action)) {
					continue
				}
				raw, err := json.Marshal(msg)
				if err != nil {
					continue
				}
				if err := writeJSON(agentproto.Envelope{Type: agentproto.TypeEvent, Payload: raw}); err != nil {
					log.Printf("Docker events forward failed: %v", err)
					return
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// normalizeServerURL accepts http(s)://, ws(s):// or a bare host and returns a
// websocket base URL. The UI generates http(s) URLs, so this keeps both forms
// working instead of failing with "malformed ws or wss URL".
func normalizeServerURL(raw string) string {
	u := strings.TrimSpace(raw)
	u = strings.TrimSuffix(u, "/")
	switch {
	case strings.HasPrefix(u, "https://"):
		return "wss://" + strings.TrimPrefix(u, "https://")
	case strings.HasPrefix(u, "http://"):
		return "ws://" + strings.TrimPrefix(u, "http://")
	case strings.HasPrefix(u, "wss://"), strings.HasPrefix(u, "ws://"):
		return u
	default:
		return "ws://" + u
	}
}

func runSession(ctx context.Context, dialer websocket.Dialer, serverURL, token string, agentPrivateKey, agentPublicKey []byte, dockerCli *client.Client, engine *updater.Engine, pmxCfg *proxmoxAgentConfig, runtimeName string, dockerAvailable bool, initialCaps []string) error {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)
	headers.Set("X-Agent-Public-Key", base64.RawStdEncoding.EncodeToString(agentPublicKey))

	ws, _, err := dialer.DialContext(ctx, serverURL+"/ws/agent", headers)
	if err != nil {
		return err
	}
	defer ws.Close()
	ws.SetReadLimit(maxServerWSMessageBytes)
	log.Printf("Connected to control plane: %s", serverURL)

	sessionCtx, cancelSession := context.WithCancel(ctx)
	defer cancelSession()

	// gorilla/websocket allows only one concurrent writer. Heartbeats and
	// command responses share this mutex to avoid interleaved frames.
	var writeMu sync.Mutex
	writeJSON := func(value any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if err := ws.SetWriteDeadline(time.Now().Add(agentWSWriteTimeout)); err != nil {
			return err
		}
		return ws.WriteJSON(value)
	}

	// Protocol handshake: announce the version before any command can arrive.
	// Older control planes ignore the unknown frame; older agents never send it
	// and are treated as legacy v1 peers.
	hostname, _ := os.Hostname()
	helloPayload, _ := json.Marshal(agentproto.Hello{
		ProtocolVersion: agentproto.Version,
		AgentVersion:    agentVersion,
		Runtime:         runtimeName,
		Hostname:        hostname,
		Capabilities:    initialCaps,
	})
	if err := writeJSON(agentproto.Envelope{Type: agentproto.TypeHello, Payload: helloPayload}); err != nil {
		return fmt.Errorf("send hello: %w", err)
	}
	if dockerAvailable && dockerCli != nil {
		go streamDockerEvents(sessionCtx, dockerCli, writeJSON)
	}

	execSessions := make(map[string]*agentExecSession)
	var execMu sync.Mutex
	var agentNodeID atomic.Int64
	var allowedCaps atomic.Value
	allowedCaps.Store(initialCaps)
	sshSessions := make(map[string]*agentSSHSession)
	var sshMu sync.Mutex
	go func() {
		<-sessionCtx.Done()
		closeAllExecSessions(execSessions, &execMu)
		closeAllSSHSessions(sshSessions, &sshMu)
	}()

	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-sessionCtx.Done():
				return
			case <-ticker.C:
				hb := collectHeartbeat(sessionCtx, dockerCli, pmxCfg, runtimeName, dockerAvailable, allowedCaps.Load().([]string))
				raw, _ := json.Marshal(hb)
				if err := writeJSON(AgentMessage{Type: "heartbeat", Payload: raw}); err != nil {
					log.Printf("Heartbeat write failed (%v), closing control channel", err)
					cancelSession()
					_ = ws.Close()
					return
				}
			}
		}
	}()

	for {
		var msg AgentMessage
		if err := ws.ReadJSON(&msg); err != nil {
			return err
		}
		switch msg.Type {
		case agentproto.TypeRegistered:
			var payload agentproto.Registered
			if err := json.Unmarshal(msg.Payload, &payload); err == nil {
				if !agentproto.Compatible(payload.ProtocolVersion) {
					return fmt.Errorf("control plane protocol %s is incompatible with agent %s",
						agentproto.Display(payload.ProtocolVersion), agentproto.Version)
				}
				agentNodeID.Store(payload.NodeID)
				if len(payload.Capabilities) > 0 {
					allowedCaps.Store(payload.Capabilities)
				}
				log.Printf("Registered as agent node id=%d (capabilities=%s, protocol=%s, server=%s)",
					payload.NodeID, strings.Join(allowedCaps.Load().([]string), ","),
					agentproto.Display(payload.ProtocolVersion), payload.ServerVersion)
			}
		case agentproto.TypeError:
			var failure agentproto.Failure
			if err := json.Unmarshal(msg.Payload, &failure); err == nil {
				if failure.Code == agentproto.CodeProtocolIncompatible {
					return fmt.Errorf("control plane rejected agent: %s", failure.Error)
				}
				log.Printf("Control plane error: %s (code=%q)", failure.Error, failure.Code)
			}
		case agentproto.TypeCommand:
			go handleCommand(sessionCtx, writeJSON, dockerCli, engine, pmxCfg, msg, allowedCaps.Load().([]string))
		case agentproto.TypeExecStart:
			if !hasAgentCapability(allowedCaps.Load().([]string), "exec") {
				writeExecExit(writeJSON, msg.RequestID, "capacité exec non autorisée pour cet agent")
				continue
			}
			go handleExecStart(sessionCtx, writeJSON, dockerCli, execSessions, &execMu, msg)
		case agentproto.TypeExecInput:
			handleExecInput(execSessions, &execMu, msg)
		case agentproto.TypeExecResize:
			handleExecResize(sessionCtx, dockerCli, execSessions, &execMu, msg)
		case agentproto.TypeExecClose:
			handleExecClose(execSessions, &execMu, msg)
		case agentproto.TypeSSHOpen:
			if !hasAgentCapability(allowedCaps.Load().([]string), "ssh") {
				writeSSHExit(writeJSON, msg.RequestID, "capacité SSH non autorisée pour cet agent")
				continue
			}
			go handleSSHOpen(sessionCtx, writeJSON, agentPrivateKey, agentNodeID.Load(), sshSessions, &sshMu, msg)
		case agentproto.TypeSSHInput:
			handleSSHInput(sshSessions, &sshMu, msg)
		case agentproto.TypeSSHResize:
			handleSSHResize(sshSessions, &sshMu, msg)
		case agentproto.TypeSSHClose:
			handleSSHClose(sshSessions, &sshMu, msg)
		}
	}
}

func collectHeartbeat(ctx context.Context, dockerCli *client.Client, pmxCfg *proxmoxAgentConfig, runtimeName string, dockerAvailable bool, allowedCaps []string) NodeHeartbeat {
	hostname, _ := os.Hostname()
	actual := []string{"ssh"}
	containersCount := 0
	role := ""
	if dockerAvailable {
		actual = append(actual, "docker", "exec")
		if info, err := dockerCli.Info(ctx); err == nil {
			if info.Swarm.LocalNodeState == "active" {
				role = "worker"
				if info.Swarm.ControlAvailable {
					role = "manager"
				}
			}
		}
		if list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true}); err == nil {
			containersCount = len(list)
		}
	}
	if pmxCfg != nil {
		actual = append(actual, "proxmox")
	}
	caps := intersectAgentCapabilities(actual, allowedCaps)
	return NodeHeartbeat{
		Hostname:      hostname,
		Runtime:       runtimeName,
		Version:       agentVersion,
		Protocol:      agentproto.Version,
		Capabilities:  caps,
		SwarmActive:   role != "",
		SwarmNodeRole: role,
		Containers:    containersCount,
		Timestamp:     time.Now().Unix(),
	}
}

func handleCommand(ctx context.Context, writeJSON func(any) error, dockerCli *client.Client, engine *updater.Engine, pmxCfg *proxmoxAgentConfig, msg AgentMessage, caps []string) {
	var respPayload any
	required := "docker"
	if msg.Action == "proxmox_request" {
		required = "proxmox"
	}
	if !hasAgentCapability(caps, required) {
		raw, _ := json.Marshal(agentproto.Failure{
			Code:  agentproto.CodeCapabilityDenied,
			Error: "capacité " + required + " non autorisée pour cet agent",
		})
		_ = writeJSON(AgentMessage{Type: agentproto.TypeResponse, RequestID: msg.RequestID, Payload: raw})
		return
	}

	switch msg.Action {
	case "list_containers":
		list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
			break
		}
		type summary struct {
			ID       string             `json:"id"`
			Names    []string           `json:"names"`
			Service  string             `json:"service,omitempty"`
			Image    string             `json:"image"`
			State    string             `json:"state"`
			Status   string             `json:"status"`
			Runtime  string             `json:"runtime"`
			Networks []string           `json:"networks"`
			Ports    []string           `json:"ports"`
			Stack    string             `json:"stack,omitempty"`
			EnvHosts []string           `json:"env_hosts,omitempty"`
			Guard    labels.GuardConfig `json:"guard"`
		}
		runtimeName := ctrinfo.RuntimeName(dockerCli)
		out := make([]summary, 0, len(list))
		for _, c := range list {
			item := summary{
				ID:      ctrinfo.ShortID(c.ID),
				Names:   c.Names,
				Service: deps.ServiceName(c.Labels),
				Image:   c.Image,
				State:   c.State,
				Status:  c.Status,
				Runtime: runtimeName,
				Stack:   stackNameOf(c.Labels),
				Guard:   labels.ParseDockerLabels(c.Labels).WithImage(c.Image),
			}
			if insp, err := dockerCli.ContainerInspect(ctx, c.ID); err == nil {
				item.Networks = ctrinfo.NetworkNames(insp)
				item.Ports = ctrinfo.PortNames(insp)
				names := make([]string, 0, len(c.Names))
				for _, n := range c.Names {
					names = append(names, strings.TrimPrefix(n, "/"))
				}
				if insp.Config != nil {
					item.EnvHosts = deps.EnvHosts(insp.Config.Env, names)
				}
			}
			out = append(out, item)
		}
		respPayload = out

	case "cleanup_rollbacks":
		var req struct {
			RetentionDays int `json:"retention_days"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		days := req.RetentionDays
		if days < 0 {
			days = 0
		}
		retention := time.Duration(days) * 24 * time.Hour
		removed, err := rollback.Cleanup(ctx, dockerCli, retention, []string{"homelab-guard-agent"})
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = map[string]any{"removed": removed}
		}

	case "container_previous":
		var req struct {
			ContainerID string `json:"container_id"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		previous, err := engine.PreviousVersion(ctx, req.ContainerID)
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = previous
		}

	case "container_rollback":
		var req struct {
			ContainerID string `json:"container_id"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		res, err := engine.RollbackToPrevious(ctx, req.ContainerID)
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = res
		}

	case "upgrade_container":
		var req struct {
			ContainerID     string `json:"container_id"`
			TargetImage     string `json:"target_image"`
			Force           bool   `json:"force"`
			ConfirmCritical bool   `json:"confirm_critical"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if name, critical := containerIsCritical(ctx, dockerCli, req.ContainerID); critical && !req.ConfirmCritical {
			respPayload = map[string]string{"error": criticalRefusal([]string{name})}
			break
		}
		if req.TargetImage != "" {
			insp, err := dockerCli.ContainerInspect(ctx, req.ContainerID)
			if err != nil {
				respPayload = map[string]string{"error": err.Error()}
				break
			}
			currentRef, currentErr := imageupdate.Parse(insp.Config.Image)
			targetRef, targetErr := imageupdate.Parse(req.TargetImage)
			if currentErr != nil || targetErr != nil ||
				currentRef.Registry != targetRef.Registry ||
				currentRef.Repository != targetRef.Repository {
				respPayload = map[string]string{"error": "target image must use the same repository"}
				break
			}
		}
		res, err := engine.EvaluateAndUpgradeTo(ctx, req.ContainerID, req.TargetImage, req.Force)
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = res
		}

	case "container_action":
		var req struct {
			ContainerID     string `json:"container_id"`
			Action          string `json:"action"`
			ConfirmCritical bool   `json:"confirm_critical"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if isSelfContainer(req.ContainerID) {
			respPayload = map[string]string{"error": "action refusée sur le conteneur de l'agent lui-même"}
			break
		}
		disruptive := req.Action == "stop" || req.Action == "restart" || req.Action == "pause"
		if disruptive {
			if name, critical := containerIsCritical(ctx, dockerCli, req.ContainerID); critical && !req.ConfirmCritical {
				respPayload = map[string]string{"error": criticalRefusal([]string{name})}
				break
			}
		}
		var err error
		timeout := 10
		switch req.Action {
		case "start":
			err = dockerCli.ContainerStart(ctx, req.ContainerID, container.StartOptions{})
		case "stop":
			err = dockerCli.ContainerStop(ctx, req.ContainerID, container.StopOptions{Timeout: &timeout})
		case "restart":
			err = dockerCli.ContainerRestart(ctx, req.ContainerID, container.StopOptions{Timeout: &timeout})
		case "pause":
			err = dockerCli.ContainerPause(ctx, req.ContainerID)
		case "unpause":
			err = dockerCli.ContainerUnpause(ctx, req.ContainerID)
		default:
			err = fmt.Errorf("action inconnue: %s", req.Action)
		}
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = map[string]string{"status": "ok", "action": req.Action}
		}

	case "container_logs":
		var req struct {
			ContainerID string `json:"container_id"`
			Tail        string `json:"tail"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		tail := req.Tail
		if tail == "" {
			tail = "200"
		}
		reader, err := dockerCli.ContainerLogs(ctx, req.ContainerID, container.LogsOptions{
			ShowStdout: true,
			ShowStderr: true,
			Tail:       tail,
		})
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
			break
		}
		var buf bytes.Buffer
		_, _ = stdcopy.StdCopy(&buf, &buf, reader)
		_ = reader.Close()
		respPayload = map[string]string{"logs": buf.String()}

	case "container_remove":
		var req struct {
			ContainerID     string `json:"container_id"`
			Force           bool   `json:"force"`
			ConfirmCritical bool   `json:"confirm_critical"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if isSelfContainer(req.ContainerID) {
			respPayload = map[string]string{"error": "suppression refusée sur le conteneur de l'agent lui-même"}
			break
		}
		if name, critical := containerIsCritical(ctx, dockerCli, req.ContainerID); critical && !req.ConfirmCritical {
			respPayload = map[string]string{"error": criticalRefusal([]string{name})}
			break
		}
		if req.Force {
			timeout := 10
			_ = dockerCli.ContainerStop(ctx, req.ContainerID, container.StopOptions{Timeout: &timeout})
		}
		if err := dockerCli.ContainerRemove(ctx, req.ContainerID, container.RemoveOptions{Force: req.Force}); err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = map[string]string{"status": "ok"}
		}

	case "networks_list":
		out, err := dockerops.Networks(ctx, dockerCli)
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = out
		}

	case "network_create":
		var req dockerops.NetworkCreateRequest
		_ = json.Unmarshal(msg.Payload, &req)
		id, err := dockerops.CreateNetwork(ctx, dockerCli, req)
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = map[string]string{"id": id, "name": req.Name}
		}

	case "network_remove":
		var req struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if err := dockerops.RemoveNetwork(ctx, dockerCli, req.ID); err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = map[string]string{"status": "ok"}
		}

	case "networks_prune":
		deleted, err := dockerops.PruneNetworks(ctx, dockerCli)
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = map[string]any{"deleted": deleted}
		}

	case "images_list":
		respPayload = dockerops.Images(ctx, dockerCli)

	case "image_remove":
		var req struct {
			ID    string `json:"id"`
			Force bool   `json:"force"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if err := dockerops.RemoveImage(ctx, dockerCli, req.ID, req.Force); err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = map[string]string{"status": "ok"}
		}

	case "images_prune":
		deleted, reclaimed := dockerops.PruneImages(ctx, dockerCli)
		respPayload = map[string]any{"deleted": deleted, "space_reclaimed": reclaimed}

	case "volumes_list":
		respPayload = dockerops.Volumes(ctx, dockerCli)

	case "volume_create":
		var req struct {
			Name   string `json:"name"`
			Driver string `json:"driver"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if err := dockerops.CreateVolume(ctx, dockerCli, req.Name, req.Driver); err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = map[string]string{"name": req.Name}
		}

	case "volume_remove":
		var req struct {
			Name  string `json:"name"`
			Force bool   `json:"force"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if err := dockerops.RemoveVolume(ctx, dockerCli, req.Name, req.Force); err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
		} else {
			respPayload = map[string]string{"status": "ok"}
		}

	case "volumes_prune":
		deleted, reclaimed := dockerops.PruneVolumes(ctx, dockerCli)
		respPayload = map[string]any{"deleted": deleted, "space_reclaimed": reclaimed}

	case "disk_usage":
		respPayload = dockerops.DiskUsage(ctx, dockerCli)

	case "build_cache_prune":
		report, err := dockerCli.BuildCachePrune(ctx, dockerTypes.BuildCachePruneOptions{All: true})
		if err != nil {
			respPayload = map[string]any{"supported": false, "space_reclaimed": 0, "message": err.Error()}
		} else {
			respPayload = map[string]any{"supported": true, "space_reclaimed": report.SpaceReclaimed}
		}

	case "proxmox_request":
		var req proxmoxProxyRequest
		_ = json.Unmarshal(msg.Payload, &req)
		respPayload = executeProxmoxProxy(ctx, req, pmxCfg)

	case "compose_get":
		var req struct {
			ContainerID string `json:"container_id"`
			AllowFiles  bool   `json:"allow_files"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		insp, err := dockerCli.ContainerInspect(ctx, req.ContainerID)
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
			break
		}
		service := strings.TrimPrefix(insp.Name, "/")
		hostRoot := strings.TrimSpace(os.Getenv("GUARD_HOST_ROOT"))
		if fileYAML, fileEnv, ok := composegen.ProjectFiles(insp, hostRoot); req.AllowFiles && ok {
			respPayload = map[string]any{
				"service":    service,
				"yaml":       fileYAML,
				"source":     "filesystem",
				"env":        fileEnv,
				"env_exists": strings.TrimSpace(fileEnv) != "",
			}
			break
		}
		generated := composegen.FromInspect(insp)
		env := composegen.DetectEnvFile(insp)
		respPayload = map[string]any{
			"service":    service,
			"yaml":       generated,
			"source":     "generated",
			"env":        env,
			"env_exists": strings.TrimSpace(env) != "",
		}

	case "compose_apply":
		var req struct {
			ContainerID     string `json:"container_id"`
			Service         string `json:"service"`
			YAML            string `json:"yaml"`
			Env             string `json:"env"`
			ConfirmCritical bool   `json:"confirm_critical"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if name, critical := containerIsCritical(ctx, dockerCli, req.ContainerID); critical && !req.ConfirmCritical {
			respPayload = map[string]string{"error": criticalRefusal([]string{name})}
			break
		}
		res, err := engine.ApplyCompose(ctx, req.ContainerID, req.Service, req.YAML, req.Env)
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = res
		}

	case "container_create":
		var req struct {
			Name    string `json:"name"`
			Service string `json:"service"`
			YAML    string `json:"yaml"`
			Env     string `json:"env"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		res, err := engine.CreateFromCompose(ctx, req.Name, req.Service, req.YAML, req.Env)
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = res
		}

	case "stacks_list":
		list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
			break
		}
		type svc struct {
			Service       string `json:"service"`
			ContainerName string `json:"container_name"`
			State         string `json:"state"`
		}
		type stack struct {
			Name     string `json:"name"`
			Services []svc  `json:"services"`
			Total    int    `json:"total"`
			Running  int    `json:"running"`
		}
		byName := map[string]*stack{}
		for _, c := range list {
			name := stackNameOf(c.Labels)
			if name == "" {
				continue
			}
			st, ok := byName[name]
			if !ok {
				st = &stack{Name: name}
				byName[name] = st
			}
			service := serviceNameOf(c.Labels, c.Names)
			containerName := ""
			if len(c.Names) > 0 {
				containerName = strings.TrimPrefix(c.Names[0], "/")
			}
			st.Services = append(st.Services, svc{Service: service, ContainerName: containerName, State: c.State})
			st.Total++
			if c.State == "running" {
				st.Running++
			}
		}
		out := make([]*stack, 0, len(byName))
		for _, st := range byName {
			out = append(out, st)
		}
		respPayload = out

	case "stack_deploy":
		var req struct {
			Name            string `json:"name"`
			YAML            string `json:"yaml"`
			Env             string `json:"env"`
			ConfirmCritical bool   `json:"confirm_critical"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if critical := criticalInStack(ctx, dockerCli, req.Name); len(critical) > 0 && !req.ConfirmCritical {
			respPayload = map[string]string{"error": criticalRefusal(critical)}
			break
		}
		results, err := engine.DeployStack(ctx, req.Name, req.YAML, req.Env)
		if err != nil {
			respPayload = map[string]string{"error": err.Error()}
		} else {
			respPayload = map[string]any{"stack": req.Name, "services": results}
		}

	case "stack_compose":
		var req struct {
			Name       string `json:"name"`
			AllowFiles bool   `json:"allow_files"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
		if err != nil {
			respPayload = map[string]string{"error": dockerErrorHint(err)}
			break
		}
		inspections := []dockerTypes.ContainerJSON{}
		for _, c := range list {
			if !strings.EqualFold(stackNameOf(c.Labels), req.Name) {
				continue
			}
			if insp, ierr := dockerCli.ContainerInspect(ctx, c.ID); ierr == nil {
				inspections = append(inspections, insp)
			}
		}
		if len(inspections) == 0 {
			respPayload = map[string]string{"error": "stack introuvable sur cet agent"}
			break
		}

		// 1) original compose/.env on disk (requires a read-only host mount)
		hostRoot := strings.TrimSpace(os.Getenv("GUARD_HOST_ROOT"))
		found := false
		for _, insp := range inspections {
			if !req.AllowFiles {
				break
			}
			if fileYAML, fileEnv, ok := composegen.ProjectFiles(insp, hostRoot); ok {
				respPayload = map[string]any{
					"name":       req.Name,
					"yaml":       fileYAML,
					"env":        fileEnv,
					"env_exists": strings.TrimSpace(fileEnv) != "",
					"source":     "filesystem",
				}
				found = true
				break
			}
		}
		if found {
			break
		}

		// 2) rebuild from the running containers
		rebuilt := composegen.FromStack(inspections, serviceNameOfInspect)
		respPayload = map[string]any{
			"name":       req.Name,
			"yaml":       rebuilt,
			"env":        "",
			"env_exists": false,
			"source":     "generated",
		}

	case "stack_remove":
		var req struct {
			Name            string `json:"name"`
			ConfirmCritical bool   `json:"confirm_critical"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		if critical := criticalInStack(ctx, dockerCli, req.Name); len(critical) > 0 && !req.ConfirmCritical {
			respPayload = map[string]string{"error": criticalRefusal(critical)}
			break
		}
		removed, failed := engine.RemoveStack(ctx, req.Name)
		respPayload = map[string]any{"stack": req.Name, "removed": removed, "failed": failed}

	case "critical_in_stack":
		var req struct {
			Name     string   `json:"name"`
			Patterns []string `json:"patterns"`
		}
		_ = json.Unmarshal(msg.Payload, &req)
		names := criticalInStack(ctx, dockerCli, req.Name)
		// Type-based detection: images/names matching the server's configured
		// critical categories are protected even without the label.
		if len(req.Patterns) > 0 {
			list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
			if err == nil {
				for _, c := range list {
					if !strings.EqualFold(stackNameOf(c.Labels), req.Name) {
						continue
					}
					name := serviceNameOf(c.Labels, c.Names)
					if name == "" {
						continue
					}
					if criticaltypes.MatchPatterns(req.Patterns, append([]string{c.Image}, c.Names...)...) {
						names = append(names, name)
					}
				}
			}
		}
		respPayload = map[string]any{"critical": uniqueStrings(names)}

	default:
		respPayload = agentproto.Failure{
			Code:  agentproto.CodeUnsupportedAction,
			Error: "unsupported action: " + msg.Action,
		}
	}

	raw, _ := json.Marshal(respPayload)
	_ = writeJSON(AgentMessage{
		Type:      agentproto.TypeResponse,
		RequestID: msg.RequestID,
		Payload:   raw,
	})
}

func hasAgentCapability(caps []string, wanted string) bool {
	for _, value := range caps {
		if value == wanted {
			return true
		}
	}
	return false
}

func intersectAgentCapabilities(actual, allowed []string) []string {
	if len(allowed) == 0 {
		return actual
	}
	allowedSet := map[string]bool{}
	for _, value := range allowed {
		allowedSet[value] = true
	}
	out := []string{}
	for _, value := range actual {
		if allowedSet[value] {
			out = append(out, value)
		}
	}
	return out
}
