package store

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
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
	TokenID     string `json:"token_id"`
	TokenSecret string `json:"token_secret,omitempty"`
	InsecureTLS bool   `json:"insecure_tls"`
}

type SSHHost struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Username      string `json:"username"`
	PrivateKeyPEM string `json:"private_key_pem,omitempty"`
	PublicKey     string `json:"public_key,omitempty"`
}

type AgentNode struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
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
		encrypted_private_key TEXT NOT NULL,
		public_key TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS agent_nodes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		token_hash TEXT NOT NULL UNIQUE,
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

	return &Store{db: db, vault: vault}, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateAgentNode(name string) (*AgentNode, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	rawToken := "hlg_" + hex.EncodeToString(buf)
	res, err := s.db.Exec(`INSERT INTO agent_nodes (name, token_hash) VALUES (?, ?)`, name, hashToken(rawToken))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &AgentNode{ID: id, Name: name, EnrollToken: rawToken}, nil
}

func (s *Store) ValidateAgentToken(rawToken string) (*AgentNode, error) {
	var n AgentNode
	err := s.db.QueryRow(`SELECT id, name FROM agent_nodes WHERE token_hash = ?`, hashToken(rawToken)).Scan(&n.ID, &n.Name)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (s *Store) ListAgentNodes() ([]AgentNode, error) {
	rows, err := s.db.Query(`SELECT id, name, created_at FROM agent_nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []AgentNode{}
	for rows.Next() {
		var n AgentNode
		if err := rows.Scan(&n.ID, &n.Name, &n.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return list, nil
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
	encKey, err := s.vault.Encrypt([]byte(privPEM))
	if err != nil {
		return 0, "", err
	}
	res, err := s.db.Exec(
		`INSERT INTO ssh_hosts (name, host, port, username, encrypted_private_key, public_key) VALUES (?, ?, ?, ?, ?, ?)`,
		h.Name, h.Host, h.Port, h.Username, encKey, pubKey,
	)
	if err != nil {
		return 0, "", err
	}
	id, _ := res.LastInsertId()
	return id, pubKey, nil
}

func (s *Store) GetSSHHost(id int64) (*SSHHost, error) {
	var h SSHHost
	var encKey string
	err := s.db.QueryRow(
		`SELECT id, name, host, port, username, encrypted_private_key, COALESCE(public_key, '') FROM ssh_hosts WHERE id = ?`, id,
	).Scan(&h.ID, &h.Name, &h.Host, &h.Port, &h.Username, &encKey, &h.PublicKey)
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
	rows, err := s.db.Query(`SELECT id, name, host, port, username, COALESCE(public_key, '') FROM ssh_hosts ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []SSHHost{}
	for rows.Next() {
		var h SSHHost
		if err := rows.Scan(&h.ID, &h.Name, &h.Host, &h.Port, &h.Username, &h.PublicKey); err != nil {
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
		`INSERT INTO proxmox_clusters (name, endpoint, token_id, encrypted_secret, insecure_tls) VALUES (?, ?, ?, ?, ?)`,
		c.Name, c.Endpoint, c.TokenID, encSecret, insecure,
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
		`SELECT id, name, endpoint, token_id, encrypted_secret, insecure_tls FROM proxmox_clusters WHERE id = ?`, id,
	).Scan(&c.ID, &c.Name, &c.Endpoint, &c.TokenID, &encSecret, &insecure)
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
	rows, err := s.db.Query(`SELECT id, name, endpoint, token_id, insecure_tls FROM proxmox_clusters ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ProxmoxCluster{}
	for rows.Next() {
		var c ProxmoxCluster
		var insecure int
		if err := rows.Scan(&c.ID, &c.Name, &c.Endpoint, &c.TokenID, &insecure); err != nil {
			return nil, err
		}
		c.InsecureTLS = insecure == 1
		list = append(list, c)
	}
	return list, nil
}

// DeleteAgentNode removes a remote agent node. The self-registered local agent
// (name containing "Local") is protected and can never be deleted.
func (s *Store) DeleteAgentNode(id int64) error {
	res, err := s.db.Exec(`DELETE FROM agent_nodes WHERE id = ? AND name <> 'Local Host'`, id)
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
