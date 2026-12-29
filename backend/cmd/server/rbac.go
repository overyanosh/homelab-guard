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
	// observation, read-only compose access and the AI Compose generator.
	RoleUser Role = "user"
	// RoleAdmin has full access.
	RoleAdmin Role = "admin"
)

// Permission is one unit of authorization enforced by the central RBAC matrix.
type Permission string

const (
	PermissionDeny Permission = ""
	// PermissionAdmin marks routes reserved to administrators (secrets export,
	// private keys, integration credentials). It is explicit so a route is never
	// silently authorized merely because the caller is an administrator.
	PermissionAdmin           Permission = "admin"
	PermissionRead            Permission = "read"
	PermissionComposeRead     Permission = "compose_read"
	PermissionComposeValidate Permission = "compose_validate"
	PermissionComposeWrite    Permission = "compose_write"
	PermissionExec            Permission = "exec"
	PermissionDockerWrite     Permission = "docker_write"
	PermissionAgentsManage    Permission = "agents_manage"
	PermissionSSHCreate       Permission = "ssh_create"
	PermissionSSHConnect      Permission = "ssh_connect"
	PermissionSSHManage       Permission = "ssh_manage"
	PermissionCloudflareWrite Permission = "cloudflare_write"
	PermissionAdGuardWrite    Permission = "adguard_write"
	PermissionTailscaleWrite  Permission = "tailscale_write"
	PermissionProxmoxWrite    Permission = "proxmox_write"
	PermissionSettingsWrite   Permission = "settings_write"
	PermissionAICompose       Permission = "ai_compose"
	PermissionAIConsole       Permission = "ai_console"
)

// Permissions is the capability set exposed to the UI. The server enforces the
// same matrix in allowed(); the UI uses it to hide or disable controls.
type Permissions struct {
	Read            bool `json:"read"`
	ComposeRead     bool `json:"compose_read"`
	ComposeValidate bool `json:"compose_validate"`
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
			Read: true, ComposeRead: true, ComposeValidate: true, ComposeWrite: true, Exec: true,
			DockerWrite: true, AgentsManage: true, SSHCreate: true,
			SSHConnect: true, SSHManage: true, CloudflareWrite: true,
			AdGuardWrite: true, TailscaleWrite: true, ProxmoxWrite: true,
			SettingsWrite: true, AICompose: true, AIConsole: true,
		}
	case RoleUser:
		return Permissions{
			Read: true, ComposeRead: true, ComposeValidate: true, AICompose: true,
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
	nodeSubManage     = regexp.MustCompile(`^/api/nodes/[^/]+/(reset-key|capabilities)$`)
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

func isComposeWrite(method, path string) bool {
	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
		return false
	}
	if strings.HasPrefix(path, "/api/docker/stacks") {
		return true
	}
	if path == "/api/docker/containers/compose" {
		return true
	}
	if strings.HasPrefix(path, "/api/docker/containers/") &&
		(strings.HasSuffix(path, "/compose") || strings.HasSuffix(path, "/compose/apply")) {
		return true
	}
	if strings.HasPrefix(path, "/api/nodes/") &&
		(strings.Contains(path, "/stacks") || strings.HasSuffix(path, "/compose") || strings.HasSuffix(path, "/compose/apply")) {
		return true
	}
	return false
}

func isAdminOnlyRead(method, path string) bool {
	return method == http.MethodGet && sshPublicKeyPath.MatchString(path)
}

// isKnownReadPath is the fail-closed allowlist for read-only API routes. Any
// GET/HEAD route that is not listed here is denied instead of being implicitly
// readable, so a new endpoint cannot leak data by omission.
func isKnownReadPath(path string) bool {
	switch {
	case path == "/api/health", path == "/api/version":
		return true
	case strings.HasPrefix(path, "/api/docker/"):
		return true
	case path == "/api/nodes" || strings.HasPrefix(path, "/api/nodes/"):
		return true
	case strings.HasPrefix(path, "/api/proxmox/clusters"):
		return true
	case strings.HasPrefix(path, "/api/ssh/hosts"):
		return true
	case path == "/api/events", path == "/api/catalog":
		return true
	case path == "/api/tailscale/status":
		return true
	case path == "/api/cloudflare/publications":
		return true
	case path == "/api/adguard/rewrites":
		return true
	case path == "/api/settings/critical-types", path == "/api/settings/update-window", path == "/api/settings/rollback":
		return true
	default:
		return false
	}
}

// hasPermission is the handler-level entry point for defense-in-depth checks.
// The middleware remains authoritative, but handlers can refuse a narrower
// permission when an endpoint shares a path with another capability.
func hasPermission(provider *oidc.Provider, r *http.Request, permission Permission) bool {
	return permissionAllowed(roleForRequest(provider, r), permission)
}

// canManageAgents reports whether the caller may deploy or manage agents.
func canManageAgents(provider *oidc.Provider, r *http.Request) bool {
	return hasPermission(provider, r, PermissionAgentsManage)
}

func isAgentManagement(method, path string) bool {
	switch method {
	case http.MethodPost:
		// Creating a Docker/Podman agent node, a Proxmox agent cluster, or
		// resetting an agent identity.
		return path == "/api/nodes" || path == "/api/proxmox/clusters" || nodeSubManage.MatchString(path)
	case http.MethodPatch, http.MethodDelete:
		return nodeIDPath.MatchString(path) || (method == http.MethodPatch && nodeSubManage.MatchString(path))
	}
	return false
}

// requiredPermission maps a request to the single permission it needs. The
// default for non-mutating requests is read access; unknown mutations are
// denied unless a rule explicitly grants them.
func requiredPermission(method, path string) Permission {
	if strings.HasPrefix(path, "/ws/") {
		switch {
		case strings.HasPrefix(path, "/ws/exec/"):
			return PermissionExec
		case strings.HasPrefix(path, "/ws/ssh/"):
			return PermissionSSHConnect
		default:
			return PermissionDeny
		}
	}

	switch {
	case method == http.MethodPost && path == "/api/ai/generate-compose":
		return PermissionAICompose
	case method == http.MethodPost && path == "/api/docker/compose/validate":
		return PermissionComposeValidate
	case method == http.MethodPost && path == "/api/docker/images/check-update":
		return PermissionRead
	case path == "/api/ai/chat":
		return PermissionAIConsole
	case isComposeRead(method, path):
		return PermissionComposeRead
	case isAdminOnlyRead(method, path):
		return PermissionAdmin
	}

	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
		switch {
		case path == "/api/docker/config/export":
			return PermissionAdmin
		case path == "/api/cloudflare/config", path == "/api/cloudflare/warp":
			return PermissionAdmin
		case strings.HasPrefix(path, "/api/tailscale/config"),
			strings.HasPrefix(path, "/api/tailscale/keys"),
			strings.HasPrefix(path, "/api/tailscale/acl"),
			strings.HasPrefix(path, "/api/tailscale/dns"):
			return PermissionAdmin
		case strings.HasPrefix(path, "/api/jobs/"):
			// Job results can embed compose files, agent payloads and errors.
			return PermissionAdmin
		case path == "/api/ai/config":
			// Public model list (no secrets): the AI compose generator needs it
			// for every role, including the no-OIDC viewer.
			return PermissionRead
		case isKnownReadPath(path):
			return PermissionRead
		default:
			return PermissionDeny
		}
	}

	switch {
	case isComposeWrite(method, path):
		return PermissionComposeWrite
	case method == http.MethodPost && path == "/api/ssh/hosts":
		return PermissionSSHCreate
	case isAgentManagement(method, path):
		return PermissionAgentsManage
	case strings.HasPrefix(path, "/api/ssh/"):
		return PermissionSSHManage
	case strings.HasPrefix(path, "/api/cloudflare/"):
		return PermissionCloudflareWrite
	case strings.HasPrefix(path, "/api/adguard/"):
		return PermissionAdGuardWrite
	case strings.HasPrefix(path, "/api/tailscale/"):
		return PermissionTailscaleWrite
	case strings.HasPrefix(path, "/api/proxmox/"):
		return PermissionProxmoxWrite
	case strings.HasPrefix(path, "/api/settings/"):
		return PermissionSettingsWrite
	case strings.HasPrefix(path, "/api/catalog/dependencies"):
		return PermissionSettingsWrite
	case strings.HasPrefix(path, "/api/ai/"):
		return PermissionAIConsole
	case strings.HasPrefix(path, "/api/nodes/"):
		return PermissionDockerWrite
	case strings.HasPrefix(path, "/api/docker/"):
		return PermissionDockerWrite
	default:
		return PermissionDeny
	}
}

func permissionAllowed(role Role, permission Permission) bool {
	if permission == PermissionDeny {
		return false
	}
	if permission == PermissionAdmin {
		return role == RoleAdmin
	}
	if role == RoleAdmin {
		return true
	}
	caps := capabilitiesFor(role)
	switch permission {
	case PermissionRead:
		return caps.Read
	case PermissionComposeRead:
		return caps.ComposeRead
	case PermissionComposeValidate:
		return caps.ComposeValidate
	case PermissionComposeWrite:
		return caps.ComposeWrite
	case PermissionExec:
		return caps.Exec
	case PermissionDockerWrite:
		return caps.DockerWrite
	case PermissionAgentsManage:
		return caps.AgentsManage
	case PermissionSSHCreate:
		return caps.SSHCreate
	case PermissionSSHConnect:
		return caps.SSHConnect
	case PermissionSSHManage:
		return caps.SSHManage
	case PermissionCloudflareWrite:
		return caps.CloudflareWrite
	case PermissionAdGuardWrite:
		return caps.AdGuardWrite
	case PermissionTailscaleWrite:
		return caps.TailscaleWrite
	case PermissionProxmoxWrite:
		return caps.ProxmoxWrite
	case PermissionSettingsWrite:
		return caps.SettingsWrite
	case PermissionAICompose:
		return caps.AICompose
	case PermissionAIConsole:
		return caps.AIConsole
	default:
		return false
	}
}

// authorize returns the decision and the permission that was evaluated. Keeping
// both values makes denial logs and tests unambiguous. PermissionDeny always
// wins, including for administrators: an unclassified route is closed.
func authorize(role Role, method, path string) (bool, Permission) {
	permission := requiredPermission(method, path)
	if permission == PermissionDeny {
		return false, permission
	}
	return role == RoleAdmin || permissionAllowed(role, permission), permission
}

func allowed(role Role, method, path string) bool {
	ok, _ := authorize(role, method, path)
	return ok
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
		ok, permission := authorize(role, r.Method, r.URL.Path)
		if !ok {
			// #nosec G706 -- structured denial log; path is sanitized
			log.Printf("rbac: denied method=%s path=%q role=%s permission=%s",
				r.Method, sanitizeLogValue(r.URL.Path), role, permission)
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusForbidden, map[string]any{
					"error":      "forbidden",
					"role":       role,
					"permission": permission,
				})
				return
			}
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
