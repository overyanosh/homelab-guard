package main

import (
	"net/http"
	"regexp"
	"strconv"

	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

var remoteDockerPath = regexp.MustCompile(`^/api/nodes/([0-9]+)/(containers|stacks|networks|images|volumes|disk-usage|build-cache)(/|$)`)

// nodeHasCapability checks the capabilities allowed by the server, not the
// capabilities freely announced by an agent.
func nodeHasCapability(db *store.Store, nodeID int64, capability string) bool {
	node, err := db.GetAgentNode(nodeID)
	if err != nil {
		return false
	}
	for _, value := range node.Capabilities {
		if value == capability {
			return true
		}
	}
	return false
}

// nodeCapabilityMiddleware blocks remote Docker API calls for agents that are
// not allowed to manage a container engine. The agent enforces the same limit,
// but the server remains authoritative.
func nodeCapabilityMiddleware(next http.Handler, db *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		match := remoteDockerPath.FindStringSubmatch(r.URL.Path)
		if len(match) >= 3 {
			nodeID, err := strconv.ParseInt(match[1], 10, 64)
			if err != nil || !nodeHasCapability(db, nodeID, "docker") {
				http.Error(w, "cet agent n'a pas la capacité Docker/Podman", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
