package main

import (
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
)

// Role is the effective RBAC role for a request.
type Role string

const (
	// RoleAnonymous is an unauthenticated OIDC user. It is only used by public
	// routes; protected API routes reject it before RBAC.
	RoleAnonymous Role = "anonymous"
	// RoleViewer is the no-OIDC mode: read-only observation plus the AI Compose
	// generator. No write, no Compose read, no exec, no SSH.
	RoleViewer Role = "viewer"
	// RoleUser is an authenticated OIDC user without the admin group: read-only
	// compose access, agent management, SSH host creation/connection and the AI
	// Compose generator.
	RoleUser Role = "user"
	// RoleAdmin has full access.
	RoleAdmin Role = "admin"
)

// Permissions is the capability set exposed to the UI. The server enforces the
// same matrix in allowed(); the UI uses it to hide or disable controls.
type Permissions struct {
	Read            bool `json:"read"`
	ComposeRead     bool `json:"compose_read"`
	ComposeWrite    bool `json:"compose_write"`
	Exec            bool `json:"exec"`
	DockerWrite     bool `json:"docker_write"`
	AgentsManage    bool `json:"agents_manage"`
	SSHCreate       bool `json:"ssh_create"`
	SSHConnect      bool `json:"ssh_connect"`
	SSHManage       bool `json:"ssh_manage"`
	CloudflareWrite bool `json:"cloudflare_write"`
	AdGuardWrite    bool `json:"adguard_write"`
	TailscaleWrite  bool `json:"tailscale_write"`
	ProxmoxWrite    bool `json:"proxmox_write"`
	SettingsWrite   bool `json:"settings_write"`
	AICompose       bool `json:"ai_compose"`
	AIConsole       bool `json:"ai_console"`
}

func capabilitiesFor(role Role) Permissions {
	switch role {
	case RoleAdmin:
		return Permissions{
			Read: true, ComposeRead: true, ComposeWrite: true, Exec: true,
			DockerWrite: true, AgentsManage: true, SSHCreate: true,
			SSHConnect: true, SSHManage: true, CloudflareWrite: true,
			AdGuardWrite: true, TailscaleWrite: true, ProxmoxWrite: true,
			SettingsWrite: true, AICompose: true, AIConsole: true,
		}
	case RoleUser:
		return Permissions{
			Read: true, ComposeRead: true, AgentsManage: true,
			SSHCreate: true, SSHConnect: true, AICompose: true,
		}
	case RoleViewer:
		return Permissions{Read: true, AICompose: true}
	default:
		return Permissions{}
	}
}

var (
	nodeIDPath        = regexp.MustCompile(`^/api/nodes/[^/]+$`)
	containerCompose  = regexp.MustCompile(`^/api/docker/containers/[^/]+/compose$`)
	nodeContainerComp = regexp.MustCompile(`^/api/nodes/[^/]+/containers/[^/]+/compose$`)
	stackDefinition   = regexp.MustCompile(`^/api/docker/stacks/[^/]+$`)
	nodeStackDef      = regexp.MustCompile(`^/api/nodes/[^/]+/stacks/[^/]+$`)
	sshPublicKeyPath  = regexp.MustCompile(`^/api/ssh/hosts/[^/]+/public-key$`)
)

// roleForRequest derives the effective role. When OIDC is disabled there is no
// identity: the instance is in explicit read-only viewer mode.
func roleForRequest(provider *oidc.Provider, r *http.Request) Role {
	if provider == nil || !provider.Enabled() {
		return RoleViewer
	}
	sess, ok := provider.SessionFromRequest(r)
	if !ok {
		return RoleAnonymous
	}
	if sess.Admin {
		return RoleAdmin
	}
	return RoleUser
}

func isComposeRead(method, path string) bool {
	if method != http.MethodGet {
		return false
	}
	return containerCompose.MatchString(path) ||
		nodeContainerComp.MatchString(path) ||
		stackDefinition.MatchString(path) ||
		nodeStackDef.MatchString(path)
}

func isAdminOnlyRead(method, path string) bool {
	return method == http.MethodGet && sshPublicKeyPath.MatchString(path)
}

// canManageAgents reports whether the caller may deploy or manage agents. OIDC
// users and administrators can; the no-OIDC viewer cannot.
func canManageAgents(provider *oidc.Provider, r *http.Request) bool {
	role := roleForRequest(provider, r)
	return role == RoleUser || role == RoleAdmin
}

func isAgentManagement(method, path string) bool {
	switch method {
	case http.MethodPost:
		// Creating a Docker/Podman agent node or a Proxmox agent cluster.
		return path == "/api/nodes" || path == "/api/proxmox/clusters"
	case http.MethodPatch, http.MethodDelete:
		return nodeIDPath.MatchString(path)
	}
	return false
}

// allowed is the authoritative RBAC matrix.
func allowed(role Role, method, path string) bool {
	if role == RoleAdmin {
		return true
	}
	if role == RoleAnonymous {
		return false
	}

	// WebSocket endpoints are GET during the upgrade but carry distinct rights.
	if strings.HasPrefix(path, "/ws/") {
		switch {
		case strings.HasPrefix(path, "/ws/ssh/"):
			return role == RoleUser
		case strings.HasPrefix(path, "/ws/exec/"):
			return false
		default:
			return false
		}
	}

	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
		if isAdminOnlyRead(method, path) {
			return false
		}
		if isComposeRead(method, path) {
			return role == RoleUser
		}
		return true
	}

	// Non-mutating actions available to every role, including the no-OIDC
	// viewer: the AI Compose generator and update detection.
	if method == http.MethodPost {
		switch path {
		case "/api/ai/generate-compose", "/api/docker/images/check-update":
			return true
		}
	}

	if role == RoleViewer {
		return false
	}

	// RoleUser: no destructive or configuration write, except agent management,
	// read-only Compose validation, SSH host creation and Proxmox agent
	// deployment.
	if method == http.MethodPost && path == "/api/docker/compose/validate" {
		return true
	}
	if isAgentManagement(method, path) {
		return true
	}
	if method == http.MethodPost && path == "/api/ssh/hosts" {
		return true
	}
	return false
}

func rbacProtected(path string) bool {
	if path == "/ws/agent" {
		return false
	}
	if !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/ws/") {
		return false
	}
	// Health and version stay public so probes work without a session.
	return path != "/api/health" && path != "/api/version"
}

func rbacMiddleware(next http.Handler, provider *oidc.Provider) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rbacProtected(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		role := roleForRequest(provider, r)
		if !allowed(role, r.Method, r.URL.Path) {
			log.Printf("rbac: denied %s %s for role=%s", r.Method, r.URL.Path, role)
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusForbidden, map[string]any{
					"error": "forbidden",
					"role":  role,
				})
				return
			}
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
