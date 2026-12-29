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
		{"ssh public key", http.MethodGet, "/api/ssh/hosts/1/public-key", PermissionAdmin},
		{"cloudflare config", http.MethodGet, "/api/cloudflare/config", PermissionAdmin},
		{"tailscale acl", http.MethodGet, "/api/tailscale/acl", PermissionAdmin},
		{"config export", http.MethodGet, "/api/docker/config/export", PermissionAdmin},
		{"job result", http.MethodGet, "/api/jobs/abc", PermissionAdmin},
		{"unknown read denied", http.MethodGet, "/api/unknown", PermissionDeny},
		{"exec websocket", http.MethodGet, "/ws/exec/local/abc", PermissionExec},
		{"ssh websocket", http.MethodGet, "/ws/ssh/1", PermissionSSHConnect},
		{"unknown mutation denied", http.MethodPost, "/api/unknown", PermissionDeny},
		{"catalog dependency add", http.MethodPost, "/api/catalog/dependencies", PermissionSettingsWrite},
		{"catalog dependency delete", http.MethodDelete, "/api/catalog/dependencies/1", PermissionSettingsWrite},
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
	if ok || permission != PermissionDeny {
		t.Fatalf("admin must be denied on unclassified routes: %v, %q", ok, permission)
	}
	ok, permission = authorize(RoleAdmin, http.MethodGet, "/api/docker/config/export")
	if !ok || permission != PermissionAdmin {
		t.Fatalf("admin export = %v, %q", ok, permission)
	}
	ok, permission = authorize(RoleUser, http.MethodGet, "/api/docker/config/export")
	if ok || permission != PermissionAdmin {
		t.Fatalf("user export must be denied: %v, %q", ok, permission)
	}
}

// TestReadRouteInventory is a fail-closed guard: every read route Guard
// registers must be classified explicitly. A new GET endpoint that forgets to
// appear here is denied at runtime, but this test makes the gap visible before
// it ships.
func TestReadRouteInventory(t *testing.T) {
	composeRead := map[string]bool{
		"/api/docker/containers/abc/compose":  true,
		"/api/docker/stacks/web":              true,
		"/api/nodes/1/containers/abc/compose": true,
		"/api/nodes/1/stacks/web":             true,
	}
	adminOnly := map[string]bool{
		"/api/cloudflare/config":      true,
		"/api/cloudflare/warp":        true,
		"/api/docker/config/export":   true,
		"/api/jobs/abc":               true,
		"/api/ssh/hosts/1/public-key": true,
		"/api/tailscale/acl":          true,
		"/api/tailscale/config":       true,
		"/api/tailscale/dns":          true,
		"/api/tailscale/keys":         true,
	}
	reads := []string{
		"/api/adguard/rewrites",
		"/api/ai/config",
		"/api/cloudflare/publications",
		"/api/docker/containers",
		"/api/events",
		"/api/catalog",
		"/api/docker/containers/abc/logs",
		"/api/docker/disk-usage",
		"/api/docker/images",
		"/api/docker/networks",
		"/api/docker/stacks",
		"/api/docker/volumes",
		"/api/nodes",
		"/api/nodes/1/containers",
		"/api/nodes/1/containers/abc/logs",
		"/api/nodes/1/disk-usage",
		"/api/nodes/1/images",
		"/api/nodes/1/networks",
		"/api/nodes/1/stacks",
		"/api/nodes/1/volumes",
		"/api/proxmox/clusters",
		"/api/proxmox/clusters/1/history",
		"/api/proxmox/clusters/1/ips",
		"/api/proxmox/clusters/1/resources",
		"/api/settings/critical-types",
		"/api/settings/update-window",
		"/api/settings/rollback",
		"/api/ssh/hosts",
		"/api/tailscale/status",
	}
	for path := range composeRead {
		if got := requiredPermission(http.MethodGet, path); got != PermissionComposeRead {
			t.Errorf("requiredPermission(GET, %s) = %q, want %q", path, got, PermissionComposeRead)
		}
	}
	for path := range adminOnly {
		if got := requiredPermission(http.MethodGet, path); got != PermissionAdmin {
			t.Errorf("requiredPermission(GET, %s) = %q, want %q", path, got, PermissionAdmin)
		}
	}
	for _, path := range reads {
		if got := requiredPermission(http.MethodGet, path); got != PermissionRead {
			t.Errorf("requiredPermission(GET, %s) = %q, want %q", path, got, PermissionRead)
		}
	}
	for _, role := range []Role{RoleViewer, RoleUser} {
		for path := range adminOnly {
			if allowed(role, http.MethodGet, path) {
				t.Errorf("%s must not read admin-only %s", role, path)
			}
		}
	}
}

// TestMutationRouteInventory ensures every mutation route is classified. An
// unclassified route stays denied for every role, including administrators, so
// a forgotten route would fail closed (and be caught here).
func TestMutationRouteInventory(t *testing.T) {
	routes := [][2]string{
		{"DELETE", "/api/adguard/rewrites"},
		{"DELETE", "/api/ai/endpoints/1"},
		{"DELETE", "/api/docker/containers/1"},
		{"DELETE", "/api/docker/images/1"},
		{"DELETE", "/api/docker/networks/1"},
		{"DELETE", "/api/docker/stacks/web"},
		{"DELETE", "/api/docker/volumes/web"},
		{"DELETE", "/api/nodes/1"},
		{"DELETE", "/api/nodes/1/containers/abc"},
		{"DELETE", "/api/nodes/1/images/img"},
		{"DELETE", "/api/nodes/1/networks/net"},
		{"DELETE", "/api/nodes/1/stacks/web"},
		{"DELETE", "/api/nodes/1/volumes/web"},
		{"DELETE", "/api/proxmox/clusters/1"},
		{"DELETE", "/api/ssh/hosts/1"},
		{"DELETE", "/api/ssh/hosts/1/host-key"},
		{"DELETE", "/api/tailscale/devices/1"},
		{"DELETE", "/api/tailscale/keys/1"},
		{"PATCH", "/api/nodes/1"},
		{"PATCH", "/api/nodes/1/capabilities"},
		{"PATCH", "/api/ssh/hosts/1"},
		{"POST", "/api/adguard/rewrites"},
		{"POST", "/api/adguard/test"},
		{"POST", "/api/ai/chat"},
		{"POST", "/api/ai/endpoints"},
		{"POST", "/api/ai/generate-compose"},
		{"POST", "/api/ai/models"},
		{"POST", "/api/cloudflare/npm/access-lists/1/warp"},
		{"POST", "/api/cloudflare/npm/hosts"},
		{"POST", "/api/cloudflare/publish"},
		{"POST", "/api/cloudflare/test"},
		{"POST", "/api/cloudflare/unpublish"},
		{"POST", "/api/docker/build-cache/prune"},
		{"POST", "/api/docker/compose/validate"},
		{"POST", "/api/docker/containers/1/compose/apply"},
		{"POST", "/api/docker/containers/1/pause"},
		{"POST", "/api/docker/containers/1/start"},
		{"POST", "/api/docker/containers/1/stop"},
		{"POST", "/api/docker/containers/1/unpause"},
		{"POST", "/api/docker/containers/1/upgrade"},
		{"POST", "/api/docker/containers/compose"},
		{"POST", "/api/docker/fleet/reconcile"},
		{"POST", "/api/docker/images/check-update"},
		{"POST", "/api/docker/images/prune"},
		{"POST", "/api/docker/networks"},
		{"POST", "/api/docker/networks/prune"},
		{"POST", "/api/docker/stacks"},
		{"POST", "/api/docker/stacks/web/down"},
		{"POST", "/api/docker/volumes"},
		{"POST", "/api/docker/volumes/prune"},
		{"POST", "/api/nodes"},
		{"POST", "/api/nodes/1/build-cache/prune"},
		{"POST", "/api/nodes/1/containers/abc/action"},
		{"POST", "/api/nodes/1/containers/abc/compose/apply"},
		{"POST", "/api/nodes/1/containers/abc/upgrade"},
		{"POST", "/api/nodes/1/containers/compose"},
		{"POST", "/api/nodes/1/images/prune"},
		{"POST", "/api/nodes/1/networks"},
		{"POST", "/api/nodes/1/networks/prune"},
		{"POST", "/api/nodes/1/reset-key"},
		{"POST", "/api/nodes/1/stacks"},
		{"POST", "/api/nodes/1/volumes"},
		{"POST", "/api/nodes/1/volumes/prune"},
		{"POST", "/api/proxmox/clusters"},
		{"POST", "/api/proxmox/clusters/1/nodes/pve/qemu/100/power/start"},
		{"POST", "/api/proxmox/clusters/1/nodes/pve/qemu/100/snapshot"},
		{"POST", "/api/settings/critical-types/reset"},
		{"POST", "/api/ssh/hosts"},
		{"POST", "/api/tailscale/container/start"},
		{"POST", "/api/tailscale/devices/1/authorized"},
		{"POST", "/api/tailscale/devices/1/key"},
		{"POST", "/api/tailscale/devices/1/name"},
		{"POST", "/api/tailscale/devices/1/routes"},
		{"POST", "/api/tailscale/dns/split"},
		{"POST", "/api/tailscale/keys"},
		{"POST", "/api/tailscale/test"},
		{"PUT", "/api/ai/config"},
		{"PUT", "/api/ai/endpoints/1"},
		{"PUT", "/api/cloudflare/config"},
		{"PUT", "/api/cloudflare/npm/hosts/1/access"},
		{"PUT", "/api/cloudflare/warp/1"},
		{"PUT", "/api/docker/containers/1/compose"},
		{"PUT", "/api/docker/stacks/web"},
		{"PUT", "/api/nodes/1/containers/abc/compose"},
		{"PUT", "/api/nodes/1/stacks/web"},
		{"PUT", "/api/settings/critical-types"},
		{"PUT", "/api/settings/update-window"},
		{"PUT", "/api/settings/rollback"},
		{"POST", "/api/settings/rollback/cleanup"},
		{"PUT", "/api/tailscale/acl"},
		{"PUT", "/api/tailscale/config"},
		{"PUT", "/api/tailscale/dns"},
	}
	allowedForUser := map[string]bool{
		"POST /api/ai/generate-compose":        true,
		"POST /api/docker/compose/validate":    true,
		"POST /api/docker/images/check-update": true,
	}
	for _, route := range routes {
		method, path := route[0], route[1]
		permission := requiredPermission(method, path)
		if permission == PermissionDeny {
			t.Errorf("%s %s is not classified", method, path)
			continue
		}
		if !allowed(RoleAdmin, method, path) {
			t.Errorf("admin must be allowed on %s %s (permission %q)", method, path, permission)
		}
		if allowedForUser[method+" "+path] {
			continue
		}
		for _, role := range []Role{RoleViewer, RoleUser} {
			if allowed(role, method, path) {
				t.Errorf("%s must not be allowed on %s %s", role, method, path)
			}
		}
	}
}
