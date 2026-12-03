package store

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"strings"

	"github.com/overyanosh/homelab-guard/backend/internal/crypto"
	"golang.org/x/crypto/ssh"
	_ "modernc.org/sqlite"
)

type Store struct {
	db    *sql.DB
	vault *crypto.Vault
}

type ProxmoxCluster struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Endpoint    string `json:"endpoint"`
	NodeID      int64  `json:"node_id"`
	TokenID     string `json:"token_id"`
	TokenSecret string `json:"token_secret,omitempty"`
	InsecureTLS bool   `json:"insecure_tls"`
}

type SSHHost struct {
	ID                         int64  `json:"id"`
	Name                       string `json:"name"`
	Host                       string `json:"host"`
	Port                       int    `json:"port"`
	Username                   string `json:"username"`
	NodeID                     int64  `json:"node_id"`
	PrivateKeyPEM              string `json:"private_key_pem,omitempty"`
	PublicKey                  string `json:"public_key,omitempty"`
	HostKey                    string `json:"-"`
	HostKeyFingerprint         string `json:"host_key_fingerprint,omitempty"`
	ExpectedHostKeyFingerprint string `json:"expected_host_key_fingerprint,omitempty"`
	HostKeyFirstSeen           string `json:"host_key_first_seen,omitempty"`
}

type AgentNode struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	IsLocal     bool   `json:"local"`
	EnrollToken string `json:"enroll_token,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
}

func NewStore(dbPath string, vault *crypto.Vault) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}

	schema := `
	CREATE TABLE IF NOT EXISTS proxmox_clusters (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		endpoint TEXT NOT NULL,
		node_id INTEGER NOT NULL DEFAULT 0,
		token_id TEXT NOT NULL,
		encrypted_secret TEXT NOT NULL,
		insecure_tls INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS ssh_hosts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		host TEXT NOT NULL,
		port INTEGER NOT NULL DEFAULT 22,
		username TEXT NOT NULL,
		node_id INTEGER NOT NULL DEFAULT 0,
		encrypted_private_key TEXT NOT NULL,
		public_key TEXT,
		host_key TEXT NOT NULL DEFAULT '',
		host_key_fingerprint TEXT NOT NULL DEFAULT '',
		expected_host_key_fingerprint TEXT NOT NULL DEFAULT '',
		host_key_first_seen DATETIME,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS agent_nodes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		token_hash TEXT NOT NULL UNIQUE,
		kind TEXT NOT NULL DEFAULT 'docker',
		is_local INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS compose_files (
		service TEXT PRIMARY KEY,
		yaml TEXT NOT NULL,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS compose_env (
		service TEXT PRIMARY KEY,
		env TEXT NOT NULL,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS stacks (
		name TEXT PRIMARY KEY,
		yaml TEXT NOT NULL,
		env TEXT NOT NULL DEFAULT '',
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`

	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("schema migration failed: %w", err)
	}

	// Older databases predate the stable "local agent" flag. Add it once, then
	// mark the historical "Local Host" row. This keeps the local agent protected
	// and marked online even if its display name is later changed.
	if _, err := db.Exec(`ALTER TABLE agent_nodes ADD COLUMN is_local INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return nil, fmt.Errorf("agent_nodes migration failed: %w", err)
	}
	if _, err := db.Exec(`UPDATE agent_nodes SET is_local = 1 WHERE name = 'Local Host' AND is_local = 0`); err != nil {
		return nil, fmt.Errorf("local agent migration failed: %w", err)
	}
	if _, err := db.Exec(`ALTER TABLE agent_nodes ADD COLUMN kind TEXT NOT NULL DEFAULT 'docker'`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return nil, fmt.Errorf("agent kind migration failed: %w", err)
	}

	// Proxmox clusters can be reached directly by the server (node_id = 0) or
	// through an agent's outbound WebSocket (node_id = agent node ID).
	if _, err := db.Exec(`ALTER TABLE proxmox_clusters ADD COLUMN node_id INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return nil, fmt.Errorf("proxmox_clusters migration failed: %w", err)
	}

	// SSH host key (TOFU) columns. Existing hosts start with no trusted key and
	// will pin the target's key on their next successful connection.
	for _, stmt := range []string{
		`ALTER TABLE ssh_hosts ADD COLUMN node_id INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE ssh_hosts ADD COLUMN host_key TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ssh_hosts ADD COLUMN host_key_fingerprint TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ssh_hosts ADD COLUMN expected_host_key_fingerprint TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE ssh_hosts ADD COLUMN host_key_first_seen DATETIME`,
	} {
		if _, err := db.Exec(stmt); err != nil &&
			!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return nil, fmt.Errorf("ssh_hosts migration failed: %w", err)
		}
	}

	return &Store{db: db, vault: vault}, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateAgentNode(name string) (*AgentNode, error) {
	return s.CreateAgentNodeKind(name, "docker")
}

// CreateAgentNodeKind creates a node with a role: "docker" (default) or
// "proxmox". Proxmox agents are hidden from the Docker node selector.
func (s *Store) CreateAgentNodeKind(name, kind string) (*AgentNode, error) {
	kind = strings.TrimSpace(strings.ToLower(kind))
	if kind != "docker" && kind != "proxmox" {
		return nil, fmt.Errorf("invalid agent kind %q", kind)
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	rawToken := "hlg_" + hex.EncodeToString(buf)
	res, err := s.db.Exec(
		`INSERT INTO agent_nodes (name, token_hash, kind, is_local) VALUES (?, ?, ?, 0)`,
		name, hashToken(rawToken), kind,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &AgentNode{ID: id, Name: name, Kind: kind, EnrollToken: rawToken}, nil
}

// EnsureLocalAgent returns the stable local-agent row, creating it once if
// needed. The is_local flag is authoritative; the display name can be renamed.
func (s *Store) EnsureLocalAgent(name string) (*AgentNode, error) {
	var n AgentNode
	var local int
	err := s.db.QueryRow(
		`SELECT id, name, kind, is_local, created_at FROM agent_nodes WHERE is_local = 1 ORDER BY id LIMIT 1`,
	).Scan(&n.ID, &n.Name, &n.Kind, &local, &n.CreatedAt)
	if err == nil {
		n.IsLocal = true
		return &n, nil
	}

	// Migration path: the historical row may still be named "Local Host" but
	// without the flag (handled at startup too). Adopt it.
	err = s.db.QueryRow(
		`SELECT id, name, kind, created_at FROM agent_nodes WHERE name = ?`, name,
	).Scan(&n.ID, &n.Name, &n.Kind, &n.CreatedAt)
	if err == nil {
		if _, uerr := s.db.Exec(`UPDATE agent_nodes SET is_local = 1, kind = 'docker' WHERE id = ?`, n.ID); uerr != nil {
			return nil, uerr
		}
		n.IsLocal = true
		n.Kind = "docker"
		return &n, nil
	}

	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	rawToken := "hlg_" + hex.EncodeToString(buf)
	res, err := s.db.Exec(
		`INSERT INTO agent_nodes (name, token_hash, kind, is_local) VALUES (?, ?, 'docker', 1)`,
		name, hashToken(rawToken),
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &AgentNode{ID: id, Name: name, Kind: "docker", IsLocal: true, EnrollToken: rawToken}, nil
}

func (s *Store) ValidateAgentToken(rawToken string) (*AgentNode, error) {
	var n AgentNode
	var local int
	err := s.db.QueryRow(
		`SELECT id, name, kind, is_local FROM agent_nodes WHERE token_hash = ?`, hashToken(rawToken),
	).Scan(&n.ID, &n.Name, &n.Kind, &local)
	if err != nil {
		return nil, err
	}
	n.IsLocal = local == 1
	return &n, nil
}

func (s *Store) GetAgentNode(id int64) (*AgentNode, error) {
	var n AgentNode
	var local int
	err := s.db.QueryRow(
		`SELECT id, name, kind, is_local, created_at FROM agent_nodes WHERE id = ?`, id,
	).Scan(&n.ID, &n.Name, &n.Kind, &local, &n.CreatedAt)
	if err != nil {
		return nil, err
	}
	n.IsLocal = local == 1
	return &n, nil
}

// RenameAgentNode changes the display name only. The stable is_local flag and
// enrollment token are preserved.
func (s *Store) RenameAgentNode(id int64, name string) (*AgentNode, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("node name is required")
	}
	if len([]rune(name)) > 80 {
		return nil, fmt.Errorf("node name is too long (max 80 characters)")
	}
	res, err := s.db.Exec(`UPDATE agent_nodes SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, fmt.Errorf("a node with this name already exists")
		}
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, fmt.Errorf("node not found")
	}
	return s.GetAgentNode(id)
}

func (s *Store) ListAgentNodes() ([]AgentNode, error) {
	rows, err := s.db.Query(`SELECT id, name, kind, is_local, created_at FROM agent_nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []AgentNode{}
	for rows.Next() {
		var n AgentNode
		var local int
		if err := rows.Scan(&n.ID, &n.Name, &n.Kind, &local, &n.CreatedAt); err != nil {
			return nil, err
		}
		n.IsLocal = local == 1
		list = append(list, n)
	}
	return list, nil
}

// LocalAgentID returns the stable local agent node ID, or 0 when the local
// agent has not been registered yet.
func (s *Store) LocalAgentID() (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM agent_nodes WHERE is_local = 1 ORDER BY id LIMIT 1`).Scan(&id)
	return id, err
}

// UpdateSSHHostNode changes the agent relay used by an SSH host.
func (s *Store) UpdateSSHHostNode(id, nodeID int64) error {
	res, err := s.db.Exec(`UPDATE ssh_hosts SET node_id = ? WHERE id = ?`, nodeID, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("ssh host not found")
	}
	return nil
}

func GenerateEd25519KeyPair(comment string) (privatePEM string, authorizedKey string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	pemBlock, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		return "", "", err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", "", err
	}
	return string(pem.EncodeToMemory(pemBlock)), string(ssh.MarshalAuthorizedKey(sshPub)), nil
}

func (s *Store) SaveSSHHost(h SSHHost) (int64, string, error) {
	privPEM := h.PrivateKeyPEM
	pubKey := h.PublicKey
	if privPEM == "" {
		var err error
		privPEM, pubKey, err = GenerateEd25519KeyPair("homelab-guard@" + h.Name)
		if err != nil {
			return 0, "", err
		}
	}
	if h.Port == 0 {
		h.Port = 22
	}
	expectedFingerprint, err := NormalizeSSHHostKeyFingerprint(h.ExpectedHostKeyFingerprint)
	if err != nil {
		return 0, "", err
	}
	encKey, err := s.vault.Encrypt([]byte(privPEM))
	if err != nil {
		return 0, "", err
	}
	res, err := s.db.Exec(
		`INSERT INTO ssh_hosts (name, host, port, username, node_id, encrypted_private_key, public_key, expected_host_key_fingerprint) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		h.Name, h.Host, h.Port, h.Username, h.NodeID, encKey, pubKey, expectedFingerprint,
	)
	if err != nil {
		return 0, "", err
	}
	id, _ := res.LastInsertId()
	return id, pubKey, nil
}

// NormalizeSSHHostKeyFingerprint accepts the SHA256 fingerprint printed by
// ssh-keygen (optionally with trailing base64 padding) and returns the canonical
// form used by ssh.FingerprintSHA256. An empty value means "trust on first use".
func NormalizeSSHHostKeyFingerprint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) < len("SHA256:") || !strings.EqualFold(raw[:len("SHA256:")], "SHA256:") {
		return "", fmt.Errorf("host key fingerprint must start with SHA256:")
	}
	payload := strings.TrimRight(strings.TrimSpace(raw[len("SHA256:"):]), "=")
	if len(payload) != 43 {
		return "", fmt.Errorf("invalid SHA256 fingerprint length (want 43 base64 characters)")
	}
	if _, err := base64.RawStdEncoding.DecodeString(payload); err != nil {
		return "", fmt.Errorf("invalid SHA256 fingerprint: %w", err)
	}
	return "SHA256:" + payload, nil
}

// TrustSSHHostKey pins the presented host key for an existing bastion entry.
// The conditional UPDATE makes concurrent first connections safe: the winner
// stores the key, and the loser must present the same key.
func (s *Store) TrustSSHHostKey(id int64, key ssh.PublicKey) error {
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	fingerprint := ssh.FingerprintSHA256(key)
	res, err := s.db.Exec(
		`UPDATE ssh_hosts SET host_key = ?, host_key_fingerprint = ?, host_key_first_seen = CURRENT_TIMESTAMP
		 WHERE id = ? AND (host_key IS NULL OR host_key = '')`,
		line, fingerprint, id,
	)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 1 {
		return nil
	}

	var stored string
	if err := s.db.QueryRow(`SELECT COALESCE(host_key, '') FROM ssh_hosts WHERE id = ?`, id).Scan(&stored); err != nil {
		return err
	}
	if strings.TrimSpace(stored) == "" {
		return fmt.Errorf("ssh host not found")
	}
	existing, _, _, _, err := ssh.ParseAuthorizedKey([]byte(stored))
	if err != nil {
		return fmt.Errorf("stored host key is invalid: %w", err)
	}
	if !bytes.Equal(existing.Marshal(), key.Marshal()) {
		return fmt.Errorf(
			"host key changed concurrently: stored %s, presented %s",
			ssh.FingerprintSHA256(existing), fingerprint,
		)
	}
	return nil
}

// ResetSSHHostKey forgets both the trusted key and the optional expected
// fingerprint. The next successful connection starts a fresh TOFU.
func (s *Store) ResetSSHHostKey(id int64) error {
	res, err := s.db.Exec(
		`UPDATE ssh_hosts SET host_key = '', host_key_fingerprint = '', host_key_first_seen = NULL,
		 expected_host_key_fingerprint = '' WHERE id = ?`, id,
	)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("ssh host not found")
	}
	return nil
}

func (s *Store) GetSSHHost(id int64) (*SSHHost, error) {
	var h SSHHost
	var encKey string
	err := s.db.QueryRow(
		`SELECT id, name, host, port, username, COALESCE(node_id, 0), encrypted_private_key, COALESCE(public_key, ''),
		 COALESCE(host_key, ''), COALESCE(host_key_fingerprint, ''),
		 COALESCE(expected_host_key_fingerprint, ''), COALESCE(host_key_first_seen, '')
		 FROM ssh_hosts WHERE id = ?`, id,
	).Scan(
		&h.ID, &h.Name, &h.Host, &h.Port, &h.Username, &h.NodeID, &encKey, &h.PublicKey,
		&h.HostKey, &h.HostKeyFingerprint, &h.ExpectedHostKeyFingerprint, &h.HostKeyFirstSeen,
	)
	if err != nil {
		return nil, err
	}
	plainKey, err := s.vault.Decrypt(encKey)
	if err != nil {
		return nil, err
	}
	h.PrivateKeyPEM = string(plainKey)
	return &h, nil
}

// GetSSHHostPublicKey returns only the name and public key of a host, without
// decrypting the private key. Used by the admin-only "show public key" action.
func (s *Store) GetSSHHostPublicKey(id int64) (name, publicKey string, err error) {
	err = s.db.QueryRow(
		`SELECT name, COALESCE(public_key, '') FROM ssh_hosts WHERE id = ?`, id,
	).Scan(&name, &publicKey)
	return name, publicKey, err
}

func (s *Store) ListSSHHosts() ([]SSHHost, error) {
	rows, err := s.db.Query(
		`SELECT id, name, host, port, username, COALESCE(node_id, 0), COALESCE(public_key, ''),
		 COALESCE(host_key_fingerprint, ''), COALESCE(expected_host_key_fingerprint, ''),
		 COALESCE(host_key_first_seen, '')
		 FROM ssh_hosts ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []SSHHost{}
	for rows.Next() {
		var h SSHHost
		if err := rows.Scan(
			&h.ID, &h.Name, &h.Host, &h.Port, &h.Username, &h.NodeID, &h.PublicKey,
			&h.HostKeyFingerprint, &h.ExpectedHostKeyFingerprint, &h.HostKeyFirstSeen,
		); err != nil {
			return nil, err
		}
		list = append(list, h)
	}
	return list, nil
}

func (s *Store) SaveProxmoxCluster(c ProxmoxCluster) (int64, error) {
	encSecret, err := s.vault.Encrypt([]byte(c.TokenSecret))
	if err != nil {
		return 0, err
	}
	insecure := 0
	if c.InsecureTLS {
		insecure = 1
	}

	res, err := s.db.Exec(
		`INSERT INTO proxmox_clusters (name, endpoint, node_id, token_id, encrypted_secret, insecure_tls) VALUES (?, ?, ?, ?, ?, ?)`,
		c.Name, c.Endpoint, c.NodeID, c.TokenID, encSecret, insecure,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) GetProxmoxCluster(id int64) (*ProxmoxCluster, error) {
	var c ProxmoxCluster
	var encSecret string
	var insecure int

	err := s.db.QueryRow(
		`SELECT id, name, endpoint, node_id, token_id, encrypted_secret, insecure_tls FROM proxmox_clusters WHERE id = ?`, id,
	).Scan(&c.ID, &c.Name, &c.Endpoint, &c.NodeID, &c.TokenID, &encSecret, &insecure)
	if err != nil {
		return nil, err
	}

	plainSecret, err := s.vault.Decrypt(encSecret)
	if err != nil {
		return nil, err
	}
	c.TokenSecret = string(plainSecret)
	c.InsecureTLS = insecure == 1
	return &c, nil
}

func (s *Store) ListProxmoxClusters() ([]ProxmoxCluster, error) {
	rows, err := s.db.Query(`SELECT id, name, endpoint, node_id, token_id, insecure_tls FROM proxmox_clusters ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ProxmoxCluster{}
	for rows.Next() {
		var c ProxmoxCluster
		var insecure int
		if err := rows.Scan(&c.ID, &c.Name, &c.Endpoint, &c.NodeID, &c.TokenID, &insecure); err != nil {
			return nil, err
		}
		c.InsecureTLS = insecure == 1
		list = append(list, c)
	}
	return list, nil
}

// DeleteAgentNode removes a remote agent node. The self-registered local agent
// is protected by the stable is_local flag and can never be deleted.
func (s *Store) DeleteAgentNode(id int64) error {
	res, err := s.db.Exec(`DELETE FROM agent_nodes WHERE id = ? AND is_local = 0`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("node not found or protected (the local agent cannot be removed)")
	}
	return nil
}

// DeleteProxmoxCluster removes a stored Proxmox VE connection.
func (s *Store) DeleteProxmoxCluster(id int64) error {
	res, err := s.db.Exec(`DELETE FROM proxmox_clusters WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("proxmox cluster not found")
	}
	return nil
}

// DeleteSSHHost removes a stored SSH bastion connection.
func (s *Store) DeleteSSHHost(id int64) error {
	res, err := s.db.Exec(`DELETE FROM ssh_hosts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("ssh host not found")
	}
	return nil
}

// GetCompose returns the stored compose definition for a service, if any.
func (s *Store) GetCompose(service string) (string, error) {
	var y string
	err := s.db.QueryRow(`SELECT yaml FROM compose_files WHERE service = ?`, service).Scan(&y)
	if err != nil {
		return "", err
	}
	return y, nil
}

// SaveCompose upserts the compose definition for a service.
func (s *Store) SaveCompose(service, yaml string) error {
	_, err := s.db.Exec(
		`INSERT INTO compose_files (service, yaml) VALUES (?, ?)
		 ON CONFLICT(service) DO UPDATE SET yaml = excluded.yaml, updated_at = CURRENT_TIMESTAMP`,
		service, yaml,
	)
	return err
}

// GetComposeEnv returns the stored .env for a service, if any.
func (s *Store) GetComposeEnv(service string) (string, error) {
	var e string
	err := s.db.QueryRow(`SELECT env FROM compose_env WHERE service = ?`, service).Scan(&e)
	if err != nil {
		return "", err
	}
	return e, nil
}

// SaveComposeEnv upserts the .env for a service. An empty value removes it.
func (s *Store) SaveComposeEnv(service, env string) error {
	if strings.TrimSpace(env) == "" {
		_, err := s.db.Exec(`DELETE FROM compose_env WHERE service = ?`, service)
		return err
	}
	_, err := s.db.Exec(
		`INSERT INTO compose_env (service, env) VALUES (?, ?)
		 ON CONFLICT(service) DO UPDATE SET env = excluded.env, updated_at = CURRENT_TIMESTAMP`,
		service, env,
	)
	return err
}

// SaveStack upserts a stack definition.
func (s *Store) SaveStack(name, yamlDoc, env string) error {
	_, err := s.db.Exec(
		`INSERT INTO stacks (name, yaml, env) VALUES (?, ?, ?)
		 ON CONFLICT(name) DO UPDATE SET yaml = excluded.yaml, env = excluded.env, updated_at = CURRENT_TIMESTAMP`,
		name, yamlDoc, env,
	)
	return err
}

// GetStack returns the stored definition of a stack.
func (s *Store) GetStack(name string) (yamlDoc string, env string, err error) {
	err = s.db.QueryRow(`SELECT yaml, env FROM stacks WHERE name = ?`, name).Scan(&yamlDoc, &env)
	return yamlDoc, env, err
}

// DeleteStack removes a stored stack definition.
func (s *Store) DeleteStack(name string) error {
	_, err := s.db.Exec(`DELETE FROM stacks WHERE name = ?`, name)
	return err
}

// DeleteCompose removes a stored compose definition.
func (s *Store) DeleteCompose(service string) error {
	_, err := s.db.Exec(`DELETE FROM compose_files WHERE service = ?`, service)
	return err
}

// DeleteComposeEnv removes a stored .env for a service.
func (s *Store) DeleteComposeEnv(service string) error {
	_, err := s.db.Exec(`DELETE FROM compose_env WHERE service = ?`, service)
	return err
}

// GetSetting returns a generic settings value, or sql.ErrNoRows when unset.
func (s *Store) GetSetting(key string) (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	return value, err
}

// SaveSetting upserts a generic settings value.
func (s *Store) SaveSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`,
		key, value,
	)
	return err
}

// DeleteSetting removes a generic settings value.
func (s *Store) DeleteSetting(key string) error {
	_, err := s.db.Exec(`DELETE FROM settings WHERE key = ?`, key)
	return err
}

// SaveEncryptedSetting stores a secret encrypted with the vault key.
func (s *Store) SaveEncryptedSetting(key, value string) error {
	encrypted, err := s.vault.Encrypt([]byte(value))
	if err != nil {
		return err
	}
	return s.SaveSetting(key, encrypted)
}

// GetEncryptedSetting loads and decrypts a secret stored with SaveEncryptedSetting.
func (s *Store) GetEncryptedSetting(key string) (string, error) {
	encrypted, err := s.GetSetting(key)
	if err != nil {
		return "", err
	}
	plain, err := s.vault.Decrypt(encrypted)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// CountUndecryptableSecrets reports how many stored secrets cannot be decrypted
// with the current vault key (wrong MASTER_KEY), without revealing anything.
func (s *Store) CountUndecryptableSecrets() int {
	bad := 0
	rows, err := s.db.Query(`SELECT encrypted_private_key FROM ssh_hosts`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var enc string
			if rows.Scan(&enc) == nil {
				if _, derr := s.vault.Decrypt(enc); derr != nil {
					bad++
				}
			}
		}
	}
	rows2, err := s.db.Query(`SELECT encrypted_secret FROM proxmox_clusters`)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var enc string
			if rows2.Scan(&enc) == nil {
				if _, derr := s.vault.Decrypt(enc); derr != nil {
					bad++
				}
			}
		}
	}
	return bad
}
