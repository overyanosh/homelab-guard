package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowedRBACMatrix(t *testing.T) {
	type tc struct {
		name   string
		role   Role
		method string
		path   string
		want   bool
	}
	cases := []tc{
		// No-OIDC viewer: read-only plus AI compose generator.
		{"viewer lists containers", RoleViewer, http.MethodGet, "/api/docker/containers", true},
		{"viewer views logs", RoleViewer, http.MethodGet, "/api/docker/containers/abc/logs", true},
		{"viewer cannot read compose", RoleViewer, http.MethodGet, "/api/docker/containers/abc/compose", false},
		{"viewer cannot read stack definition", RoleViewer, http.MethodGet, "/api/docker/stacks/web", false},
		{"viewer cannot validate compose", RoleViewer, http.MethodPost, "/api/docker/compose/validate", false},
		{"viewer cannot start container", RoleViewer, http.MethodPost, "/api/docker/containers/abc/start", false},
		{"viewer cannot exec", RoleViewer, http.MethodGet, "/ws/exec/local/abc", false},
		{"viewer cannot SSH", RoleViewer, http.MethodGet, "/ws/ssh/1", false},
		{"viewer cannot create SSH host", RoleViewer, http.MethodPost, "/api/ssh/hosts", false},
		{"viewer cannot manage agents", RoleViewer, http.MethodPost, "/api/nodes", false},
		{"viewer cannot publish tunnel", RoleViewer, http.MethodPost, "/api/cloudflare/publish", false},
		{"viewer cannot rewrite DNS", RoleViewer, http.MethodPost, "/api/adguard/rewrites", false},
		{"viewer cannot change settings", RoleViewer, http.MethodPut, "/api/settings/critical-types", false},
		{"viewer can generate compose", RoleViewer, http.MethodPost, "/api/ai/generate-compose", true},
		{"viewer can check updates", RoleViewer, http.MethodPost, "/api/docker/images/check-update", true},

		// OIDC user: read-only, compose read-only, AI compose generator.
		{"user reads compose", RoleUser, http.MethodGet, "/api/docker/containers/abc/compose", true},
		{"user reads stack definition", RoleUser, http.MethodGet, "/api/docker/stacks/web", true},
		{"user validates compose", RoleUser, http.MethodPost, "/api/docker/compose/validate", true},
		{"user cannot save compose", RoleUser, http.MethodPut, "/api/docker/containers/abc/compose", false},
		{"user cannot apply compose", RoleUser, http.MethodPost, "/api/docker/containers/abc/compose/apply", false},
		{"user cannot start container", RoleUser, http.MethodPost, "/api/docker/containers/abc/start", false},
		{"user cannot exec", RoleUser, http.MethodGet, "/ws/exec/local/abc", false},
		{"user cannot SSH", RoleUser, http.MethodGet, "/ws/ssh/1", false},
		{"user cannot create SSH host", RoleUser, http.MethodPost, "/api/ssh/hosts", false},
		{"user cannot delete SSH host", RoleUser, http.MethodDelete, "/api/ssh/hosts/1", false},
		{"user cannot reset host key", RoleUser, http.MethodDelete, "/api/ssh/hosts/1/host-key", false},
		{"user cannot re-display public key", RoleUser, http.MethodGet, "/api/ssh/hosts/1/public-key", false},
		{"user cannot create agent", RoleUser, http.MethodPost, "/api/nodes", false},
		{"user cannot change agent capabilities", RoleUser, http.MethodPatch, "/api/nodes/7/capabilities", false},
		{"user cannot rename agent", RoleUser, http.MethodPatch, "/api/nodes/7", false},
		{"user cannot delete agent", RoleUser, http.MethodDelete, "/api/nodes/7", false},
		{"user cannot deploy Proxmox agent", RoleUser, http.MethodPost, "/api/proxmox/clusters", false},
		{"user cannot act on Proxmox VM", RoleUser, http.MethodPost, "/api/proxmox/clusters/1/nodes/pve/qemu/100/power/start", false},
		{"user cannot publish tunnel", RoleUser, http.MethodPost, "/api/cloudflare/publish", false},
		{"user cannot read Cloudflare config", RoleUser, http.MethodGet, "/api/cloudflare/config", false},
		{"user cannot read Tailscale config", RoleUser, http.MethodGet, "/api/tailscale/config", false},
		{"user cannot rewrite DNS", RoleUser, http.MethodPost, "/api/adguard/rewrites", false},
		{"user cannot write settings", RoleUser, http.MethodPut, "/api/settings/critical-types", false},
		{"user cannot use AI console", RoleUser, http.MethodPost, "/api/ai/chat", false},
		{"user can generate compose", RoleUser, http.MethodPost, "/api/ai/generate-compose", true},
		{"user cannot use unknown mutation", RoleUser, http.MethodPost, "/api/unknown", false},

		// Admin: full access.
		{"admin can start container", RoleAdmin, http.MethodPost, "/api/docker/containers/abc/start", true},
		{"admin can exec", RoleAdmin, http.MethodGet, "/ws/exec/local/abc", true},
		{"admin can delete SSH host", RoleAdmin, http.MethodDelete, "/api/ssh/hosts/1", true},
		{"admin can publish tunnel", RoleAdmin, http.MethodPost, "/api/cloudflare/publish", true},
		{"admin can write settings", RoleAdmin, http.MethodPut, "/api/settings/critical-types", true},

		// Anonymous never reaches protected routes, but must not be allowed if it did.
		{"anonymous cannot read", RoleAnonymous, http.MethodGet, "/api/docker/containers", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := allowed(c.role, c.method, c.path); got != c.want {
				t.Fatalf("allowed(%s, %s, %s) = %v, want %v", c.role, c.method, c.path, got, c.want)
			}
		})
	}
}

func TestCapabilitiesForRole(t *testing.T) {
	viewer := capabilitiesFor(RoleViewer)
	if !viewer.Read || !viewer.AICompose {
		t.Fatalf("viewer must read and generate compose: %+v", viewer)
	}
	if viewer.ComposeRead || viewer.ComposeValidate || viewer.ComposeWrite || viewer.Exec || viewer.AgentsManage ||
		viewer.SSHCreate || viewer.SSHConnect || viewer.SSHManage || viewer.CloudflareWrite ||
		viewer.AdGuardWrite || viewer.TailscaleWrite || viewer.ProxmoxWrite || viewer.SettingsWrite ||
		viewer.AIConsole {
		t.Fatalf("viewer has unexpected write capability: %+v", viewer)
	}

	user := capabilitiesFor(RoleUser)
	if !user.Read || !user.ComposeRead || !user.ComposeValidate || !user.AICompose {
		t.Fatalf("user is missing expected capabilities: %+v", user)
	}
	if user.ComposeWrite || user.Exec || user.AgentsManage || user.SSHCreate ||
		user.SSHConnect || user.SSHManage || user.CloudflareWrite || user.AdGuardWrite ||
		user.TailscaleWrite || user.ProxmoxWrite || user.SettingsWrite || user.AIConsole {
		t.Fatalf("user has unexpected write capability: %+v", user)
	}

	admin := capabilitiesFor(RoleAdmin)
	if !admin.Read || !admin.ComposeRead || !admin.ComposeValidate || !admin.ComposeWrite ||
		!admin.Exec || !admin.SettingsWrite || !admin.AIConsole {
		t.Fatalf("admin is missing full capabilities: %+v", admin)
	}
}

func TestAuthMeNoOIDCReportsViewer(t *testing.T) {
	mux := http.NewServeMux()
	registerAuthRoutes(mux, nil)
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Role        string      `json:"role"`
		Permissions Permissions `json:"permissions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Role != string(RoleViewer) {
		t.Fatalf("role = %q, want %q", body.Role, RoleViewer)
	}
	if !body.Permissions.Read || !body.Permissions.AICompose || body.Permissions.DockerWrite {
		t.Fatalf("unexpected viewer permissions: %+v", body.Permissions)
	}
}

func TestRBACMiddlewareNoOIDC(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := authMiddleware(rbacMiddleware(next, nil), nil)

	t.Run("read allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/docker/containers", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("write denied", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/docker/containers/abc/start", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("compose read denied", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/docker/containers/abc/compose", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("ai compose allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/ai/generate-compose", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})
}

func TestRequiredPermission(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		want   Permission
	}{
		{"read by default", http.MethodGet, "/api/docker/containers", PermissionRead},
		{"compose read", http.MethodGet, "/api/docker/containers/abc/compose", PermissionComposeRead},
		{"compose validate", http.MethodPost, "/api/docker/compose/validate", PermissionComposeValidate},
		{"compose write", http.MethodPost, "/api/docker/stacks", PermissionComposeWrite},
		{"docker write", http.MethodPost, "/api/docker/containers/abc/start", PermissionDockerWrite},
		{"agent manage", http.MethodPost, "/api/nodes", PermissionAgentsManage},
		{"agent capabilities", http.MethodPatch, "/api/nodes/7/capabilities", PermissionAgentsManage},
		{"ssh create", http.MethodPost, "/api/ssh/hosts", PermissionSSHCreate},
		{"ssh manage", http.MethodDelete, "/api/ssh/hosts/1", PermissionSSHManage},
		{"ssh public key", http.MethodGet, "/api/ssh/hosts/1/public-key", PermissionSSHManage},
		{"exec websocket", http.MethodGet, "/ws/exec/local/abc", PermissionExec},
		{"ssh websocket", http.MethodGet, "/ws/ssh/1", PermissionSSHConnect},
		{"unknown mutation denied", http.MethodPost, "/api/unknown", PermissionDeny},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := requiredPermission(tc.method, tc.path); got != tc.want {
				t.Fatalf("requiredPermission(%s, %s) = %q, want %q", tc.method, tc.path, got, tc.want)
			}
		})
	}
}

func TestAuthorizeReturnsPermission(t *testing.T) {
	ok, permission := authorize(RoleUser, http.MethodPost, "/api/docker/compose/validate")
	if !ok || permission != PermissionComposeValidate {
		t.Fatalf("authorize(user, validate) = %v, %q", ok, permission)
	}
	ok, permission = authorize(RoleViewer, http.MethodPost, "/api/docker/compose/validate")
	if ok || permission != PermissionComposeValidate {
		t.Fatalf("authorize(viewer, validate) = %v, %q", ok, permission)
	}
	ok, permission = authorize(RoleAdmin, http.MethodPost, "/api/unknown")
	if !ok || permission != PermissionDeny {
		t.Fatalf("admin should remain authoritative: %v, %q", ok, permission)
	}
}
