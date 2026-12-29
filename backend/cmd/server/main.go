package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/gorilla/websocket"
	"github.com/overyanosh/homelab-guard/backend/internal/agentcrypto"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/agentproto"
	"github.com/overyanosh/homelab-guard/backend/internal/crypto"
	"github.com/overyanosh/homelab-guard/backend/internal/ctrinfo"
	"github.com/overyanosh/homelab-guard/backend/internal/imageupdate"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/proxmox"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/terminal"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
	"github.com/overyanosh/homelab-guard/backend/web"
	"golang.org/x/crypto/ssh"
)

type ContainerSummary struct {
	ID       string             `json:"id"`
	Names    []string           `json:"names"`
	Image    string             `json:"image"`
	State    string             `json:"state"`
	Status   string             `json:"status"`
	Runtime  string             `json:"runtime"`
	Networks []string           `json:"networks"`
	Ports    []string           `json:"ports"`
	Stack    string             `json:"stack,omitempty"`
	Guard    labels.GuardConfig `json:"guard"`
}

// New type for update check response
type UpdateCheckResult struct {
	HasUpdate bool `json:"has_update"`
}

// appVersion is surfaced by /api/health and /api/version.
const appVersion = "0.13.20"

// proxmoxAgentInstaller is served to Proxmox nodes. The agent binaries
// themselves are bundled in the image (see Dockerfile).
//
//go:embed install-proxmox-agent.sh
var proxmoxAgentInstaller []byte

//go:embed install-linux-agent.sh
var linuxAgentInstaller []byte

var startedAt = time.Now().UTC().Format(time.RFC3339)

func main() {
	vault, err := crypto.NewVault(os.Getenv("MASTER_KEY"))
	if err != nil {
		log.Fatalf("Vault initialization error: %v", err)
	}

	dbStore, err := store.NewStore("/data/homelab-guard.db", vault)
	if err != nil {
		log.Fatalf("SQLite store error: %v", err)
	}

	if bad := dbStore.CountUndecryptableSecrets(); bad > 0 {
		// #nosec G706 -- integer count only, no request-derived string
		log.Printf("WARNING: %d stored secret(s) cannot be decrypted with the current MASTER_KEY "+
			"(SSH keys / Proxmox tokens). Check that the container uses the same MASTER_KEY as when they were saved.", bad)
	}

	dockerCli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		log.Fatalf("Docker client error: %v", err)
	}

	runtimeName := ctrinfo.RuntimeName(dockerCli)
	log.Printf("Container engine detected: %s", runtimeName)

	// Optional OIDC login gate, enabled only when OIDC_ISSUER/OIDC_CLIENT_ID are set.
	authProvider := oidc.NewFromEnv(os.Getenv("MASTER_KEY"))

	// User-defined critical service types (DNS, auth, proxy...) used both to
	// protect containers automatically and to inject guard.critical into composes.
	criticalCfg := newCriticalSettings(dbStore)

	updateEngine := updater.NewEngine(dockerCli, "http://127.0.0.1:8001")
	recoveryCtx, cancelRecovery := context.WithTimeout(context.Background(), 30*time.Second)
	updateEngine.RecoverInterruptedUpdates(recoveryCtx)
	cancelRecovery()
	updateEngine.SetAIConfigProvider(func() updater.AIRequestConfig {
		return loadAIRequestConfig(dbStore)
	})
	imageUpdateChecker := imageupdate.New(24 * time.Hour)
	hub := agenthub.NewHub()
	pveHist := newPVEHistory(pveHistoryMaxSample)
	go pveHist.run(dbStore, hub)

	mux := http.NewServeMux()
	jobs := newJobStore()
	registerJobRoutes(mux, jobs)
	registerEventRoutes(mux, dbStore)
	spa := web.SPAHandler()

	agentBinaryDir := os.Getenv("AGENT_BINARY_DIR")
	if agentBinaryDir == "" {
		agentBinaryDir = "/usr/local/share/homelab-guard/agent"
	}

	// Public installer for Proxmox nodes: no Docker/Podman required. The
	// binary is bundled in the server image and version-matched with Guard.
	mux.HandleFunc("GET /install/proxmox-agent.sh", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(proxmoxAgentInstaller)
	})

	mux.HandleFunc("GET /install/linux-agent.sh", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(linuxAgentInstaller)
	})

	mux.HandleFunc("GET /install/agent/{arch}", func(w http.ResponseWriter, r *http.Request) {
		arch := r.PathValue("arch")
		if arch != "amd64" && arch != "arm64" {
			http.NotFound(w, r)
			return
		}
		file := filepath.Join(agentBinaryDir, "homelab-guard-agent-linux-"+arch)
		if _, err := os.Stat(file); err != nil {
			http.Error(w, "agent binary is not bundled in this server image", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(file)))
		http.ServeFile(w, r, file)
	})

	mux.HandleFunc("GET /install/agent/{arch}/sha256", func(w http.ResponseWriter, r *http.Request) {
		arch := r.PathValue("arch")
		if arch != "amd64" && arch != "arm64" {
			http.NotFound(w, r)
			return
		}
		file := filepath.Join(agentBinaryDir, "homelab-guard-agent-linux-"+arch+".sha256")
		if _, err := os.Stat(file); err != nil {
			http.Error(w, "agent checksum is not bundled in this server image", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, file)
	})

	registerAuthRoutes(mux, authProvider)
	registerPublicPages(mux, authProvider)
	registerCriticalSettingsRoutes(mux, criticalCfg, authProvider)
	updateWindowCfg := newUpdateWindowSettings(dbStore)
	updateWindow := newUpdateWindowScheduler(dbStore, updateWindowCfg, updateEngine, criticalCfg, dockerCli, hub)
	registerUpdateWindowRoutes(mux, updateWindowCfg, updateWindow, authProvider)
	rollbackCfg := newRollbackSettings(dbStore)
	registerRollbackRoutes(mux, rollbackCfg, func(ctx context.Context) []string {
		return runRollbackCleanup(ctx, dockerCli, hub, dbStore, rollbackCfg)
	})
	if updateWindowCfg.Get().Enabled {
		if authProvider.Enabled() {
			log.Printf("Automatic update window enabled (%s, %d min)", updateWindowCfg.Get().Start, updateWindowCfg.Get().DurationMinutes)
			updateWindow.Start(context.Background())
		} else {
			// Without OIDC the instance is explicitly read-only: no automatic
			// mutation is allowed, even if a window was stored earlier.
			log.Printf("Automatic update window ignored: OIDC is disabled (read-only mode)")
		}
	}
	if authProvider.Enabled() {
		log.Printf("OIDC authentication enabled (issuer: %s)", sanitizeLogValue(os.Getenv("OIDC_ISSUER")))
	} else {
		log.Printf("OIDC authentication disabled (no OIDC_ISSUER/OIDC_CLIENT_ID)")
	}

	// Networks, images, volumes and disk-usage management (local + remote).
	registerResourceRoutes(mux, dockerCli)
	registerNodeResourceRoutes(mux, hub)
	registerExecRoutes(mux, dockerCli, hub, authProvider, dbStore)
	registerCloudflareRoutes(mux, dbStore, dockerCli, authProvider)
	registerTailscaleRoutes(mux, dbStore, dockerCli, hub, authProvider)
	registerAIRoutes(mux, dbStore, authProvider)

	// Multi-service compose stacks (local) and everything remote-agent related.
	registerConfigExportRoutes(mux, dockerCli, hub, dbStore, authProvider, criticalCfg)
	registerNodeComposeRoutes(mux, hub, dbStore, authProvider, criticalCfg, jobs)

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "homelab-guard",
			"version": appVersion,
		})
	})

	// Version/asset stamp: lets the SPA detect it is running an outdated bundle.
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"version":    appVersion,
			"asset":      web.CurrentAsset(),
			"engine":     runtimeName,
			"public_url": publicURL(r),
			"started_at": startedAt,
		})
	})

	// --- Auto-register Local Agent (stable row, renameable) ---
	localAgentNode, err := dbStore.EnsureLocalAgent("Local Host")
	localNodeName := "local"
	if err != nil {
		log.Printf("Warning: could not register local agent: %v", err)
	} else {
		localNodeName = localAgentNode.Name
		// #nosec G706 -- name is sanitized before logging
		log.Printf("✅ Local agent ready (ID: %d, Name: %s)", localAgentNode.ID, sanitizeLogValue(localAgentNode.Name))
	}
	runEventRetention(context.Background(), dbStore)
	startRollbackCleanup(context.Background(), dockerCli, hub, dbStore, rollbackCfg)
	registerStackRoutes(mux, dockerCli, dbStore, updateEngine, authProvider, criticalCfg, jobs, localNodeName)
	catalogCollector := registerCatalogRoutes(mux, dockerCli, hub, dbStore, criticalCfg, localNodeName)
	startDockerEventWatcher(context.Background(), dockerCli, dbStore, localNodeName, catalogCollector.Invalidate)
	startAgentEventIngest(hub, dbStore, localAgentNode.ID, catalogCollector.Invalidate)
	registerAIConsoleRoutes(mux, newAIConsole(dbStore, dockerCli, hub, updateEngine, jobs, criticalCfg, localNodeName), authProvider)

	// --- Remote Agent Hub ---
	mux.HandleFunc("GET /ws/agent", func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		node, err := dbStore.ValidateAgentToken(strings.TrimSpace(token))
		if err != nil {
			log.Printf("agent websocket rejected: invalid token from ip=%s", clientIP(r))
			http.Error(w, "unauthorized agent token", http.StatusUnauthorized)
			return
		}
		agentPublicKey := strings.TrimSpace(r.Header.Get("X-Agent-Public-Key"))
		if node.PublicKey != "" && agentPublicKey == "" {
			log.Printf("agent websocket rejected: missing identity for %s from ip=%s", sanitizeLogValue(node.Name), clientIP(r))
			http.Error(w, "agent identity required", http.StatusUnauthorized)
			return
		}
		if agentPublicKey != "" {
			if _, err := dbStore.SetAgentPublicKeyIfEmpty(node.ID, agentPublicKey); err != nil {
				log.Printf("agent identity rejected for %s: %v", sanitizeLogValue(node.Name), err)
				http.Error(w, "agent identity rejected: explicit rotation required", http.StatusConflict)
				return
			}
		}
		ws, err := agentWSUpgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("agent websocket upgrade failed for %s from ip=%s: %v", sanitizeLogValue(node.Name), clientIP(r), err)
			return
		}
		registered, _ := json.Marshal(agentproto.Registered{
			NodeID:          node.ID,
			Capabilities:    node.Capabilities,
			ProtocolVersion: agentproto.Version,
			ServerVersion:   appVersion,
		})
		_ = ws.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
		_ = ws.WriteJSON(agenthub.AgentMessage{Type: agentproto.TypeRegistered, Payload: registered})
		if agentPublicKey != "" {
			if migrated, err := dbStore.MigrateLegacySSHHosts(node.ID, agentPublicKey); err != nil {
				log.Printf("SSH envelope migration failed for agent %s: %v", sanitizeLogValue(node.Name), err)
			} else if migrated > 0 {
				// #nosec G706 -- name is sanitized before logging
				log.Printf("SSH envelope migration: %d host(s) re-encrypted for agent %s", migrated, sanitizeLogValue(node.Name))
			}
		}
		log.Printf("Agent enrolled & connected: %s (id=%d)", sanitizeLogValue(node.Name), node.ID)
		hub.Register(node.ID, node.Name, ws)
	})

	mux.HandleFunc("GET /api/nodes", func(w http.ResponseWriter, r *http.Request) {
		nodes, err := dbStore.ListAgentNodes()
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		connected := hub.ListConnectedNodes()

		type nodeStatus struct {
			store.AgentNode
			Online        bool                    `json:"online"`
			Protocol      string                  `json:"protocol,omitempty"`
			LastHeartbeat *agenthub.NodeHeartbeat `json:"last_heartbeat,omitempty"`
		}
		out := make([]nodeStatus, 0, len(nodes))
		for _, n := range nodes {
			item := nodeStatus{AgentNode: n}
			// The local agent is self-managing and always online.
			if n.IsLocal {
				item.Online = true
				item.Protocol = agentproto.Version
				hb := agenthub.NodeHeartbeat{
					Hostname:      "localhost",
					Runtime:       runtimeName,
					Version:       appVersion,
					Protocol:      agentproto.Version,
					Capabilities:  []string{"docker", "exec", "ssh"},
					SwarmActive:   true,
					SwarmNodeRole: "manager",
					Containers:    0,
					Timestamp:     time.Now().Unix(),
				}
				item.LastHeartbeat = &hb
			} else if live, ok := connected[n.ID]; ok {
				item.Online = true
				item.Protocol = live.Protocol
				hb := live.LastHeartbeat
				item.LastHeartbeat = &hb
			}
			out = append(out, item)
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("POST /api/nodes", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name         string   `json:"name"`
			Kind         string   `json:"kind"`
			Capabilities []string `json:"capabilities"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			http.Error(w, "node name is required", http.StatusBadRequest)
			return
		}
		kind := strings.TrimSpace(strings.ToLower(req.Kind))
		if kind == "" {
			kind = "docker"
		}
		node, err := dbStore.CreateAgentNodeKind(strings.TrimSpace(req.Name), kind)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(req.Capabilities) > 0 {
			nodeID := node.ID
			node, err = dbStore.UpdateAgentCapabilities(nodeID, req.Capabilities)
			if err != nil {
				_ = dbStore.DeleteAgentNode(nodeID)
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		writeJSON(w, http.StatusCreated, node)
	})

	mux.HandleFunc("PATCH /api/nodes/{id}/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if !canManageAgents(authProvider, r) {
			http.Error(w, "gestion des capacités réservée aux administrateurs", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		var req struct {
			Capabilities []string `json:"capabilities"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		node, err := dbStore.UpdateAgentCapabilities(id, req.Capabilities)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		payload, _ := json.Marshal(map[string]any{
			"node_id": node.ID, "capabilities": node.Capabilities,
		})
		_ = hub.Send(id, agenthub.AgentMessage{Type: "registered", Payload: payload})
		writeJSON(w, http.StatusOK, node)
	})

	mux.HandleFunc("PATCH /api/nodes/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		node, err := dbStore.RenameAgentNode(id, req.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, node)
	})

	mux.HandleFunc("POST /api/nodes/{id}/reset-key", func(w http.ResponseWriter, r *http.Request) {
		if !isAdminRequest(authProvider, r) {
			http.Error(w, "réinitialisation de l'identité agent réservée aux administrateurs OIDC", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		if err := dbStore.ResetAgentKey(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("DELETE /api/nodes/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		if err := dbStore.DeleteAgentNode(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/nodes/{id}/containers", func(w http.ResponseWriter, r *http.Request) {
		nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		raw, err := hub.SendCommand(nodeID, "list_containers", nil, 15*time.Second)
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		var list []ContainerSummary
		if err := json.Unmarshal(raw, &list); err != nil {
			// Preserve the agent's error payload ({"error": ...}).
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
			return
		}
		for i := range list {
			list[i].Guard = criticalCfg.Apply(list[i].Guard, list[i].Image, list[i].Names...)
		}
		writeJSON(w, http.StatusOK, list)
	})

	mux.HandleFunc("POST /api/nodes/{id}/containers/{cid}/action", func(w http.ResponseWriter, r *http.Request) {
		nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		var req struct {
			Action string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Action == "" {
			http.Error(w, "action is required", http.StatusBadRequest)
			return
		}
		disruptive := req.Action == "stop" || req.Action == "restart" || req.Action == "pause"
		if disruptive && !criticalConfirmed(r) {
			if name, ok := criticalCfg.RemoteCriticalName(hub, nodeID, r.PathValue("cid")); ok {
				if !requireCriticalConfirmation(w, r, []string{name}) {
					return
				}
			}
		}
		raw, err := hub.SendCommand(nodeID, "container_action", map[string]any{
			"container_id":     r.PathValue("cid"),
			"action":           req.Action,
			"confirm_critical": criticalConfirmed(r),
		}, 30*time.Second)
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		if msg := commandError(raw); msg != "" {
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "action": req.Action})
	})

	mux.HandleFunc("GET /api/nodes/{id}/containers/{cid}/logs", func(w http.ResponseWriter, r *http.Request) {
		nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		tail := r.URL.Query().Get("tail")
		if tail == "" {
			tail = "200"
		}
		raw, err := hub.SendCommand(nodeID, "container_logs", map[string]any{
			"container_id": r.PathValue("cid"),
			"tail":         tail,
		}, 30*time.Second)
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		var payload struct {
			Logs  string `json:"logs"`
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &payload)
		if payload.Error != "" {
			http.Error(w, payload.Error, http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		_, _ = w.Write([]byte(payload.Logs))
	})

	mux.HandleFunc("DELETE /api/nodes/{id}/containers/{cid}", func(w http.ResponseWriter, r *http.Request) {
		nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		if !criticalConfirmed(r) {
			if name, ok := criticalCfg.RemoteCriticalName(hub, nodeID, r.PathValue("cid")); ok {
				if !requireCriticalConfirmation(w, r, []string{name}) {
					return
				}
			}
		}
		raw, err := hub.SendCommand(nodeID, "container_remove", map[string]any{
			"container_id":     r.PathValue("cid"),
			"force":            r.URL.Query().Get("force") == "true",
			"confirm_critical": criticalConfirmed(r),
		}, 30*time.Second)
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		if msg := commandError(raw); msg != "" {
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/nodes/{id}/containers/{cid}/upgrade", func(w http.ResponseWriter, r *http.Request) {
		nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		if !criticalConfirmed(r) {
			if name, ok := criticalCfg.RemoteCriticalName(hub, nodeID, r.PathValue("cid")); ok {
				if !requireCriticalConfirmation(w, r, []string{name}) {
					return
				}
			}
		}
		var req struct {
			TargetImage string `json:"target_image"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		payload := map[string]any{
			"container_id":     r.PathValue("cid"),
			"target_image":     strings.TrimSpace(req.TargetImage),
			"force":            r.URL.Query().Get("force") == "true",
			"confirm_critical": criticalConfirmed(r),
		}
		actor := requestActor(authProvider, r)
		nodeName := nodeNameFor(dbStore, nodeID, "")
		containerRef := remoteContainerName(hub, nodeID, r.PathValue("cid"))
		if containerRef == "" {
			containerRef = r.PathValue("cid")
		}
		runLongOperation(w, r, jobs, http.StatusBadGateway, func(context.Context) (any, error) {
			raw, err := hub.SendCommand(nodeID, "upgrade_container", payload, 2*time.Minute)
			if err != nil {
				recordUpdateOutcome(dbStore, nodeName, actor, "api", containerRef, strings.TrimSpace(req.TargetImage), nil, err)
				return nil, err
			}
			var result updater.UpdateResult
			if unmarshalErr := json.Unmarshal(raw, &result); unmarshalErr != nil {
				recordUpdateOutcome(dbStore, nodeName, actor, "api", containerRef, strings.TrimSpace(req.TargetImage), nil,
					fmt.Errorf("invalid agent upgrade response: %w", unmarshalErr))
				return rawJSON(raw), nil
			}
			// The registry check may have been a stale digest false positive:
			// always drop the cache entry so the next check reflects the image
			// that is actually running now.
			imageUpdateChecker.Forget(result.Image)
			imageUpdateChecker.Forget(req.TargetImage)
			recordUpdateOutcome(dbStore, nodeName, actor, "api", containerRef, strings.TrimSpace(req.TargetImage), &result, nil)
			return rawJSON(raw), nil
		})
	})

	// Roll back a remote container to the stopped version kept by the last
	// successful update. The agent performs the same transactional swap as an
	// update and restores the current version if the target fails to start.
	mux.HandleFunc("POST /api/nodes/{id}/containers/{cid}/rollback", func(w http.ResponseWriter, r *http.Request) {
		nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		cid := r.PathValue("cid")
		if !criticalConfirmed(r) {
			if name, ok := criticalCfg.RemoteCriticalName(hub, nodeID, cid); ok {
				if !requireCriticalConfirmation(w, r, []string{name}) {
					return
				}
			}
		}
		rawPrevious, err := hub.SendCommand(nodeID, "container_previous", map[string]any{"container_id": cid}, 20*time.Second)
		if err != nil || commandError(rawPrevious) != "" {
			http.Error(w, "aucune version précédente disponible pour ce conteneur", http.StatusConflict)
			return
		}
		actor := requestActor(authProvider, r)
		nodeName := nodeNameFor(dbStore, nodeID, "")
		containerRef := remoteContainerName(hub, nodeID, cid)
		if containerRef == "" {
			containerRef = cid
		}
		runLongOperation(w, r, jobs, http.StatusBadGateway, func(context.Context) (any, error) {
			raw, err := hub.SendCommand(nodeID, "container_rollback", map[string]any{"container_id": cid}, 10*time.Minute)
			if err != nil {
				recordRollbackOutcome(dbStore, nodeName, actor, "api", containerRef, nil, err)
				return nil, err
			}
			if msg := commandError(raw); msg != "" {
				recordRollbackOutcome(dbStore, nodeName, actor, "api", containerRef, nil, fmt.Errorf("%s", msg))
				return nil, fmt.Errorf("%s", msg)
			}
			var result updater.UpdateResult
			if unmarshalErr := json.Unmarshal(raw, &result); unmarshalErr != nil {
				recordRollbackOutcome(dbStore, nodeName, actor, "api", containerRef, nil,
					fmt.Errorf("invalid agent rollback response: %w", unmarshalErr))
				return rawJSON(raw), nil
			}
			imageUpdateChecker.Forget(result.Image)
			recordRollbackOutcome(dbStore, nodeName, actor, "api", containerRef, &result, nil)
			return rawJSON(raw), nil
		})
	})

	// --- Local Docker ---
	mux.HandleFunc("GET /api/docker/containers", func(w http.ResponseWriter, r *http.Request) {
		containers, err := dockerCli.ContainerList(context.Background(), container.ListOptions{All: true})
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		res := make([]ContainerSummary, 0, len(containers))
		for _, c := range containers {
			networks := []string{}
			ports := []string{}
			if insp, err := dockerCli.ContainerInspect(r.Context(), c.ID); err == nil {
				networks = ctrinfo.NetworkNames(insp)
				ports = ctrinfo.PortNames(insp)
			}
			res = append(res, ContainerSummary{
				ID:       ctrinfo.ShortID(c.ID),
				Names:    c.Names,
				Image:    c.Image,
				State:    c.State,
				Status:   c.Status,
				Runtime:  runtimeName,
				Networks: networks,
				Ports:    ports,
				Stack:    stackNameOfLabels(c.Labels),
				Guard:    criticalCfg.Apply(labels.ParseDockerLabels(c.Labels).WithImage(c.Image), c.Image, c.Names...),
			})
		}
		writeJSON(w, http.StatusOK, res)
	})

	// --- Logs Viewer ---
	mux.HandleFunc("GET /api/docker/containers/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		reader, err := dockerCli.ContainerLogs(context.Background(), id, container.LogsOptions{
			ShowStdout: true,
			ShowStderr: true,
			Tail:       "100",
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		defer reader.Close()
		var buf bytes.Buffer
		_, _ = stdcopy.StdCopy(&buf, &buf, reader)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		w.Write(buf.Bytes())
	})

	// --- Per-service Compose (view / edit) ---
	mux.HandleFunc("GET /api/docker/containers/{id}/compose", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		definition, err := resolveContainerDefinition(r.Context(), dockerCli, dbStore, criticalCfg, authProvider, r, id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"service":       definition.Name,
			"yaml":          definition.YAML,
			"source":        definition.Source,
			"env":           definition.Env,
			"env_exists":    strings.TrimSpace(definition.Env) != "",
			"files_allowed": definition.FilesAllowed,
		})
	})

	mux.HandleFunc("PUT /api/docker/containers/{id}/compose", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var req struct {
			YAML string `json:"yaml"`
			Env  string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		insp, err := dockerCli.ContainerInspect(context.Background(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		service := strings.TrimPrefix(insp.Name, "/")
		if service == "" {
			service = id
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if err := dbStore.SaveCompose(service, req.YAML); err != nil {
			writeServerError(w, r, err)
			return
		}
		if err := dbStore.SaveComposeEnv(service, req.Env); err != nil {
			writeServerError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"service":    service,
			"yaml":       req.YAML,
			"source":     "stored",
			"env":        req.Env,
			"env_exists": strings.TrimSpace(req.Env) != "",
		})
	})

	// --- Container lifecycle actions (start / stop / pause / unpause) ---
	containerAction := func(w http.ResponseWriter, r *http.Request, act func(id string) error, label string, disruptive bool) {
		id := r.PathValue("id")
		insp, err := dockerCli.ContainerInspect(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if isSelfContainer(insp.ID) {
			http.Error(w, fmt.Sprintf("action « %s » refusée sur le conteneur Homelab Guard lui-même", label), http.StatusConflict)
			return
		}
		if disruptive && criticalCfg.IsCritical(insp) {
			if !requireCriticalConfirmation(w, r, []string{containerName(insp)}) {
				return
			}
		}
		if err := act(id); err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}

	mux.HandleFunc("POST /api/docker/containers/{id}/start", func(w http.ResponseWriter, r *http.Request) {
		containerAction(w, r, func(id string) error {
			return dockerCli.ContainerStart(r.Context(), id, container.StartOptions{})
		}, "démarrer", false)
	})

	mux.HandleFunc("POST /api/docker/containers/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		containerAction(w, r, func(id string) error {
			timeout := 10
			return dockerCli.ContainerStop(r.Context(), id, container.StopOptions{Timeout: &timeout})
		}, "arrêter", true)
	})

	mux.HandleFunc("POST /api/docker/containers/{id}/pause", func(w http.ResponseWriter, r *http.Request) {
		containerAction(w, r, func(id string) error {
			return dockerCli.ContainerPause(r.Context(), id)
		}, "suspendre", true)
	})

	mux.HandleFunc("POST /api/docker/containers/{id}/unpause", func(w http.ResponseWriter, r *http.Request) {
		containerAction(w, r, func(id string) error {
			return dockerCli.ContainerUnpause(r.Context(), id)
		}, "reprendre", false)
	})

	// --- Remove a container (cannot remove Homelab Guard itself) ---
	mux.HandleFunc("DELETE /api/docker/containers/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		insp, err := dockerCli.ContainerInspect(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if isSelfContainer(insp.ID) {
			http.Error(w, "impossible de supprimer le conteneur Homelab Guard lui-même", http.StatusConflict)
			return
		}
		if criticalCfg.IsCritical(insp) {
			if !requireCriticalConfirmation(w, r, []string{containerName(insp)}) {
				return
			}
		}
		force := r.URL.Query().Get("force") == "true"
		if force {
			timeout := 10
			_ = dockerCli.ContainerStop(r.Context(), id, container.StopOptions{Timeout: &timeout})
		}
		if err := dockerCli.ContainerRemove(r.Context(), id, container.RemoveOptions{Force: force}); err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// --- Compose validation (used by the non-AI container creation form) ---
	mux.HandleFunc("POST /api/docker/compose/validate", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			YAML string `json:"yaml"`
			Env  string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, updater.ValidateCompose(req.YAML, req.Env))
	})

	// --- Save & apply: recreate the container from the compose definition ---
	mux.HandleFunc("POST /api/docker/containers/compose", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name    string `json:"name"`
			Service string `json:"service"`
			YAML    string `json:"yaml"`
			Env     string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			http.Error(w, "container name is required", http.StatusBadRequest)
			return
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		} else if len(result.Services) > 1 {
			http.Error(w,
				"la création simple n'accepte qu'un seul service — utilisez « Stacks » pour déployer plusieurs services",
				http.StatusBadRequest)
			return
		}

		actor := requestActor(authProvider, r)
		runLongOperation(w, r, jobs, http.StatusBadRequest, func(ctx context.Context) (any, error) {
			result, err := updateEngine.CreateFromCompose(ctx, name, "", req.YAML, req.Env)
			recordComposeOutcome(dbStore, localNodeName, actor, "api", name, result, err)
			if err != nil {
				return nil, err
			}
			// Keep the definition for the new container's compose tab.
			service := result.ContainerName
			_ = dbStore.SaveCompose(service, req.YAML)
			_ = dbStore.SaveComposeEnv(service, req.Env)
			return result, nil
		})
	})

	mux.HandleFunc("POST /api/docker/containers/{id}/compose/apply", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var req struct {
			Service string `json:"service"`
			YAML    string `json:"yaml"`
			Env     string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		insp, err := dockerCli.ContainerInspect(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if criticalCfg.IsCritical(insp) {
			if !requireCriticalConfirmation(w, r, []string{containerName(insp)}) {
				return
			}
		}
		service := strings.TrimSpace(req.Service)
		if service == "" {
			service = strings.TrimPrefix(insp.Name, "/")
		}
		if service == "" {
			service = id
		}

		req.YAML, _ = criticalCfg.Augment(req.YAML)
		// Validate before touching the running container.
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		}

		// Persist first so the definition is never lost, even if the apply fails.
		if err := dbStore.SaveCompose(service, req.YAML); err != nil {
			writeServerError(w, r, err)
			return
		}
		if err := dbStore.SaveComposeEnv(service, req.Env); err != nil {
			writeServerError(w, r, err)
			return
		}

		actor := requestActor(authProvider, r)
		runLongOperation(w, r, jobs, http.StatusBadRequest, func(ctx context.Context) (any, error) {
			result, err := updateEngine.ApplyCompose(ctx, id, service, req.YAML, req.Env)
			recordComposeOutcome(dbStore, localNodeName, actor, "api", service, result, err)
			return result, err
		})
	})

	// --- Image Version Check ---
	mux.HandleFunc("POST /api/docker/images/check-update", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ImageName string `json:"image_name"`
			Force     bool   `json:"force"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ImageName == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		force := req.Force || r.URL.Query().Get("force") == "true"
		if cached, ok := imageUpdateChecker.Cached(req.ImageName); ok && !force {
			writeJSON(w, http.StatusOK, cached)
			return
		}
		localDigests := []string{}
		sourceURL := ""
		if inspect, _, err := dockerCli.ImageInspectWithRaw(r.Context(), req.ImageName); err == nil {
			for _, repoDigest := range inspect.RepoDigests {
				if _, digest, ok := strings.Cut(repoDigest, "@"); ok && digest != "" {
					localDigests = append(localDigests, digest)
				}
			}
			if inspect.Config != nil {
				for _, key := range []string{"org.opencontainers.image.source", "org.opencontainers.image.url"} {
					value := strings.TrimSpace(inspect.Config.Labels[key])
					if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
						sourceURL = strings.TrimSuffix(value, ".git")
						break
					}
				}
			}
		}
		result := imageUpdateChecker.Check(r.Context(), req.ImageName, localDigests, sourceURL, force)
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /api/docker/containers/{id}/upgrade", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		insp, err := dockerCli.ContainerInspect(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if criticalCfg.IsCritical(insp) {
			if !requireCriticalConfirmation(w, r, []string{containerName(insp)}) {
				return
			}
		}
		var req struct {
			TargetImage string `json:"target_image"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		targetImage := strings.TrimSpace(req.TargetImage)
		if targetImage != "" {
			currentRef, currentErr := imageupdate.Parse(insp.Config.Image)
			targetRef, targetErr := imageupdate.Parse(targetImage)
			if currentErr != nil || targetErr != nil ||
				currentRef.Registry != targetRef.Registry ||
				currentRef.Repository != targetRef.Repository {
				http.Error(w, "target image must use the same repository", http.StatusBadRequest)
				return
			}
		}
		force := r.URL.Query().Get("force") == "true"
		actor := requestActor(authProvider, r)
		runLongOperation(w, r, jobs, http.StatusInternalServerError, func(ctx context.Context) (any, error) {
			result, err := updateEngine.EvaluateAndUpgradeTo(ctx, id, targetImage, force)
			recordUpdateOutcome(dbStore, localNodeName, actor, "api", containerName(insp), targetImage, result, err)
			if err != nil {
				return nil, err
			}
			// Always invalidate the check cache: after a pull the same tag may now
			// resolve to the running image, and the UI must stop showing an update.
			imageUpdateChecker.Forget(insp.Config.Image)
			imageUpdateChecker.Forget(targetImage)
			return result, nil
		})
	})

	mux.HandleFunc("POST /api/docker/containers/{id}/rollback", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		insp, err := dockerCli.ContainerInspect(r.Context(), id)
		if err != nil {
			http.Error(w, "container not found", http.StatusNotFound)
			return
		}
		if criticalCfg.IsCritical(insp) {
			if !requireCriticalConfirmation(w, r, []string{containerName(insp)}) {
				return
			}
		}
		if _, err := updateEngine.PreviousVersion(r.Context(), id); err != nil {
			http.Error(w, "aucune version précédente disponible pour ce conteneur", http.StatusConflict)
			return
		}
		actor := requestActor(authProvider, r)
		runLongOperation(w, r, jobs, http.StatusBadGateway, func(ctx context.Context) (any, error) {
			result, err := updateEngine.RollbackToPrevious(ctx, id)
			recordRollbackOutcome(dbStore, localNodeName, actor, "api", containerName(insp), result, err)
			if err != nil {
				return nil, err
			}
			imageUpdateChecker.Forget(result.Image)
			return result, nil
		})
	})

	mux.HandleFunc("POST /api/docker/fleet/reconcile", func(w http.ResponseWriter, r *http.Request) {
		containers, err := dockerCli.ContainerList(r.Context(), container.ListOptions{All: false})
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		results := make([]*updater.UpdateResult, 0)
		for _, c := range containers {
			cfg := labels.ParseDockerLabels(c.Labels)
			if !cfg.Enabled {
				continue
			}
			if insp, ierr := dockerCli.ContainerInspect(r.Context(), c.ID); ierr == nil && criticalCfg.IsCritical(insp) {
				results = append(results, &updater.UpdateResult{
					ContainerName: strings.TrimPrefix(c.Names[0], "/"),
					Image:         c.Image,
					Status:        "critical-hold",
				})
				continue
			}
			res, err := updateEngine.EvaluateAndUpgrade(r.Context(), c.ID, false)
			if err != nil {
				res = &updater.UpdateResult{
					ContainerName: strings.TrimPrefix(c.Names[0], "/"),
					Image:         c.Image,
					Status:        "error",
					Message:       err.Error(),
				}
			}
			results = append(results, res)
			recordUpdateOutcome(dbStore, localNodeName, requestActor(authProvider, r), "api", res.ContainerName, "", res, nil)
		}
		writeJSON(w, http.StatusOK, results)
	})

	// --- SSH Bastion ---
	mux.HandleFunc("GET /api/ssh/hosts", func(w http.ResponseWriter, r *http.Request) {
		hosts, err := dbStore.ListSSHHosts()
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		// Public keys are no longer part of the general host list: they are
		// returned only by the admin-only endpoint below.
		for i := range hosts {
			hosts[i].PublicKey = ""
		}
		writeJSON(w, http.StatusOK, hosts)
	})

	mux.HandleFunc("POST /api/ssh/hosts", func(w http.ResponseWriter, r *http.Request) {
		var req store.SSHHost
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := normalizeSSHHostInput(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		expectedFingerprint, err := store.NormalizeSSHHostKeyFingerprint(req.ExpectedHostKeyFingerprint)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.ExpectedHostKeyFingerprint = expectedFingerprint
		if req.NodeID == 0 {
			req.NodeID, err = dbStore.LocalAgentID()
			if err != nil {
				http.Error(w, "aucun agent local disponible pour relayer le SSH", http.StatusServiceUnavailable)
				return
			}
		}
		agentNode, err := dbStore.GetAgentNode(req.NodeID)
		if err != nil || agentNode.PublicKey == "" {
			http.Error(w, "l'agent relais doit être connecté au moins une fois pour publier sa clé de chiffrement", http.StatusConflict)
			return
		}
		recipientKey, err := base64.RawStdEncoding.DecodeString(agentNode.PublicKey)
		if err != nil || len(recipientKey) != 32 {
			http.Error(w, "clé publique de chiffrement de l'agent invalide", http.StatusConflict)
			return
		}
		privPEM, pubKey, err := store.GenerateEd25519KeyPair("homelab-guard@" + req.Name)
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		req.PublicKey = pubKey
		id, err := dbStore.InsertSSHHostPending(req)
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		ctx := agentcrypto.Context{AgentID: req.NodeID, SSHHostID: id, Purpose: agentcrypto.PurposeSSHPrivateKey, Version: agentcrypto.Version}
		envelope, err := agentcrypto.Seal(recipientKey, []byte(privPEM), ctx)
		if err != nil {
			_ = dbStore.DeleteSSHHost(id)
			writeServerError(w, r, err)
			return
		}
		rawEnvelope, _ := json.Marshal(envelope)
		if err := dbStore.SetSSHHostEnvelope(id, string(rawEnvelope)); err != nil {
			_ = dbStore.DeleteSSHHost(id)
			writeServerError(w, r, err)
			return
		}
		req.ID = id
		req.PrivateKeyPEM = ""
		req.SecretEnvelope = ""
		writeJSON(w, http.StatusCreated, req)
	})

	mux.HandleFunc("PATCH /api/ssh/hosts/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !isAdminRequest(authProvider, r) {
			http.Error(w, "modification du relais SSH réservée aux administrateurs OIDC", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid host id", http.StatusBadRequest)
			return
		}
		var req struct {
			NodeID int64 `json:"node_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.NodeID < 0 {
			http.Error(w, "node_id d'agent relais invalide", http.StatusBadRequest)
			return
		}
		if req.NodeID == 0 {
			req.NodeID, err = dbStore.LocalAgentID()
			if err != nil {
				http.Error(w, "aucun agent local disponible pour relayer le SSH", http.StatusServiceUnavailable)
				return
			}
		}
		agentNode, err := dbStore.GetAgentNode(req.NodeID)
		if err != nil || agentNode.PublicKey == "" {
			http.Error(w, "agent relais introuvable ou sans clé de chiffrement publiée", http.StatusConflict)
			return
		}
		host, err := dbStore.GetSSHHost(id)
		if err != nil {
			http.Error(w, "ssh host not found", http.StatusNotFound)
			return
		}
		if host.NodeID == req.NodeID {
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "node_id": req.NodeID, "public_key": "", "changed": false})
			return
		}
		recipientKey, err := base64.RawStdEncoding.DecodeString(agentNode.PublicKey)
		if err != nil || len(recipientKey) != 32 {
			http.Error(w, "clé publique de chiffrement de l'agent invalide", http.StatusConflict)
			return
		}
		privPEM, pubKey, err := store.GenerateEd25519KeyPair("homelab-guard@" + host.Name)
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		ctx := agentcrypto.Context{AgentID: req.NodeID, SSHHostID: id, Purpose: agentcrypto.PurposeSSHPrivateKey, Version: agentcrypto.Version}
		envelope, err := agentcrypto.Seal(recipientKey, []byte(privPEM), ctx)
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		rawEnvelope, _ := json.Marshal(envelope)
		if err := dbStore.ReassociateSSHHost(id, req.NodeID, pubKey, string(rawEnvelope)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "node_id": req.NodeID, "public_key": pubKey, "changed": true})
	})

	mux.HandleFunc("DELETE /api/ssh/hosts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid host id", http.StatusBadRequest)
			return
		}
		if err := dbStore.DeleteSSHHost(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/ssh/hosts/{id}/public-key", func(w http.ResponseWriter, r *http.Request) {
		// Strictly admin-only: when OIDC is disabled there is no admin identity,
		// so the key is never re-exposed (same policy as compose-file reads).
		if !isAdminRequest(authProvider, r) {
			http.Error(w, "affichage de la clé publique réservé aux administrateurs OIDC", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid host id", http.StatusBadRequest)
			return
		}
		name, publicKey, err := dbStore.GetSSHHostPublicKey(id)
		if err != nil || strings.TrimSpace(publicKey) == "" {
			http.Error(w, "clé publique indisponible pour cet hôte", http.StatusNotFound)
			return
		}
		fingerprint, err := sshPublicKeyFingerprint(publicKey)
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":          id,
			"name":        name,
			"public_key":  publicKey,
			"fingerprint": fingerprint,
		})
	})

	mux.HandleFunc("DELETE /api/ssh/hosts/{id}/host-key", func(w http.ResponseWriter, r *http.Request) {
		if !isAdminRequest(authProvider, r) {
			http.Error(w, "réinitialisation de la clé d'hôte réservée aux administrateurs OIDC", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid host id", http.StatusBadRequest)
			return
		}
		if err := dbStore.ResetSSHHostKey(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /ws/ssh/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid host id", http.StatusBadRequest)
			return
		}
		host, err := dbStore.GetSSHHost(id)
		if err != nil {
			log.Printf("ssh: host %d unavailable: %v", id, err)
			http.Error(w, "hôte SSH introuvable", http.StatusNotFound)
			return
		}
		nodeID := host.NodeID
		if nodeID == 0 {
			// Migration path for hosts created before the agent-relay model:
			// relay through the stable local agent instead of dialing directly.
			nodeID, err = dbStore.LocalAgentID()
			if err != nil {
				http.Error(w, "aucun agent local disponible pour relayer le SSH", http.StatusServiceUnavailable)
				return
			}
		}
		if !hub.IsConnected(nodeID) {
			http.Error(w, "agent relais hors ligne pour cet hôte SSH", http.StatusBadGateway)
			return
		}
		if !nodeHasCapability(dbStore, nodeID, "ssh") {
			http.Error(w, "cet agent n'a pas la capacité SSH", http.StatusForbidden)
			return
		}
		if strings.TrimSpace(host.SecretEnvelope) == "" {
			http.Error(w, "secret SSH non ré-enveloppé pour cet agent : réassociez l'hôte à son agent", http.StatusConflict)
			return
		}

		rawWS, err := browserWSUpgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("ssh: websocket upgrade failed for %s: %v", sanitizeLogValue(host.Name), err)
			return
		}
		ws := newWSConn(rawWS, maxBrowserWSMessageBytes)
		defer ws.Close()

		sessionID := fmt.Sprintf("ssh-%d-%d", host.ID, time.Now().UnixNano())
		events, done, cleanup := hub.RegisterSSH(nodeID, sessionID)
		defer cleanup()
		defer func() { _ = hub.SendSSHClose(nodeID, sessionID) }()

		openPayload, _ := json.Marshal(map[string]any{
			"host":                          host.Host,
			"port":                          host.Port,
			"username":                      host.Username,
			"agent_id":                      nodeID,
			"ssh_host_id":                   host.ID,
			"envelope":                      json.RawMessage(host.SecretEnvelope),
			"host_key":                      host.HostKey,
			"expected_host_key_fingerprint": host.ExpectedHostKeyFingerprint,
		})
		if err := hub.SendSSHMessage(nodeID, agenthub.AgentMessage{
			Type: "ssh_open", RequestID: sessionID, Payload: openPayload,
		}); err != nil {
			log.Printf("ssh: cannot open relay for %s via node %d: %v", sanitizeLogValue(host.Name), nodeID, err)
			_ = ws.WriteMessage(websocket.TextMessage, []byte(
				"\r\n\x1b[31m[SSH error]\x1b[0m agent relais indisponible : "+err.Error()+"\r\n"))
			return
		}

		// Browser -> agent: binary frames are terminal input, text frames resize.
		go func() {
			defer cleanup()
			for {
				msgType, data, readErr := ws.ReadMessage()
				if readErr != nil {
					_ = hub.SendSSHClose(nodeID, sessionID)
					return
				}
				if msgType == websocket.TextMessage {
					var rm struct {
						Type string `json:"type"`
						Cols int    `json:"cols"`
						Rows int    `json:"rows"`
					}
					if json.Unmarshal(data, &rm) == nil && rm.Type == "resize" && terminal.ValidSize(rm.Cols, rm.Rows) {
						resize, _ := json.Marshal(map[string]int{"cols": rm.Cols, "rows": rm.Rows})
						_ = hub.SendSSHMessage(nodeID, agenthub.AgentMessage{
							Type: "ssh_resize", RequestID: sessionID, Payload: resize,
						})
						continue
					}
				}
				input, _ := json.Marshal(map[string]string{
					"data": base64.StdEncoding.EncodeToString(data),
				})
				if err := hub.SendSSHMessage(nodeID, agenthub.AgentMessage{
					Type: "ssh_input", RequestID: sessionID, Payload: input,
				}); err != nil {
					return
				}
			}
		}()

		ready := false
		readyTimer := time.NewTimer(15 * time.Second)
		defer readyTimer.Stop()
		for {
			select {
			case <-done:
				return
			case <-readyTimer.C:
				if !ready {
					_ = ws.WriteMessage(websocket.TextMessage, []byte(
						"\r\n\x1b[31m[SSH error]\x1b[0m aucun agent compatible avec le relais SSH (agent trop ancien ?)\r\n"))
					return
				}
			case event := <-events:
				if event.Ready {
					ready = true
					readyTimer.Stop()
					if verifyErr := verifyAndTrustSSHHostKey(dbStore, host, event); verifyErr != nil {
						log.Printf("ssh: host key rejected for %s: %v", sanitizeLogValue(host.Name), verifyErr)
						_ = ws.WriteMessage(websocket.TextMessage, []byte(
							"\r\n\x1b[31m[SSH error]\x1b[0m clé d'hôte refusée : "+verifyErr.Error()+"\r\n"))
						_ = hub.SendSSHClose(nodeID, sessionID)
						return
					}
				}
				if len(event.Data) > 0 {
					if writeErr := ws.WriteMessage(websocket.BinaryMessage, event.Data); writeErr != nil {
						_ = hub.SendSSHClose(nodeID, sessionID)
						return
					}
				}
				if event.Done {
					if event.Err != "" {
						log.Printf("ssh: session %s via node %d failed: %v", sanitizeLogValue(host.Name), nodeID, event.Err)
						_ = ws.WriteMessage(websocket.TextMessage, []byte(
							"\r\n\x1b[31m[SSH error]\x1b[0m "+event.Err+"\r\n"))
					}
					return
				}
			}
		}
	})

	// --- Proxmox VE ---
	mux.HandleFunc("GET /api/proxmox/clusters", func(w http.ResponseWriter, r *http.Request) {
		clusters, err := dbStore.ListProxmoxClusters()
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, clusters)
	})

	mux.HandleFunc("POST /api/proxmox/clusters", func(w http.ResponseWriter, r *http.Request) {
		if !canManageAgents(authProvider, r) {
			http.Error(w, "droits administrateur requis pour déployer un agent Proxmox", http.StatusForbidden)
			return
		}
		var req struct {
			Name        string `json:"name"`
			Endpoint    string `json:"endpoint"`
			TokenID     string `json:"token_id"`
			InsecureTLS bool   `json:"insecure_tls"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			http.Error(w, "cluster name is required", http.StatusBadRequest)
			return
		}
		normalized, err := proxmox.ValidateEndpoint(req.Endpoint)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.TokenID) == "" {
			http.Error(w, "Proxmox token ID is required", http.StatusBadRequest)
			return
		}
		// The Proxmox API token secret is never sent to Guard: the browser builds
		// the deployment command and passes it directly to the agent.

		node, err := dbStore.CreateAgentNodeKind(name, "proxmox")
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		cluster := store.ProxmoxCluster{
			Name:        name,
			Endpoint:    normalized,
			NodeID:      node.ID,
			TokenID:     strings.TrimSpace(req.TokenID),
			InsecureTLS: req.InsecureTLS,
		}
		id, err := dbStore.SaveProxmoxCluster(cluster)
		if err != nil {
			_ = dbStore.DeleteAgentNode(node.ID)
			writeServerError(w, r, err)
			return
		}
		cluster.ID = id
		writeJSON(w, http.StatusCreated, map[string]any{
			"cluster":      cluster,
			"node":         node,
			"enroll_token": node.EnrollToken,
		})
	})

	mux.HandleFunc("DELETE /api/proxmox/clusters/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !canManageSettings(authProvider, r) {
			http.Error(w, "droits administrateur requis pour configurer Proxmox VE", http.StatusForbidden)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid cluster id", http.StatusBadRequest)
			return
		}
		cluster, cerr := dbStore.GetProxmoxCluster(id)
		if cerr != nil {
			http.Error(w, cerr.Error(), http.StatusNotFound)
			return
		}
		if err := dbStore.DeleteProxmoxCluster(id); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		pveHist.Delete(id)
		if cluster.NodeID > 0 {
			_ = dbStore.DeleteAgentNode(cluster.NodeID)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/proxmox/clusters/{id}/resources", func(w http.ResponseWriter, r *http.Request) {
		pve, err := getPVEClient(dbStore, hub, r.PathValue("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resources, err := pve.GetClusterResources(r.URL.Query().Get("type"))
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, resources)
	})

	mux.HandleFunc("GET /api/proxmox/clusters/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid cluster id", http.StatusBadRequest)
			return
		}
		if _, err := dbStore.GetProxmoxCluster(id); err != nil {
			http.Error(w, "cluster not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"interval_seconds":  int(pveHistoryInterval.Seconds()),
			"retention_seconds": int(pveHistoryInterval.Seconds()) * pveHistoryMaxSample,
			"samples":           pveHist.Get(id),
		})
	})

	mux.HandleFunc("GET /api/proxmox/clusters/{id}/ips", func(w http.ResponseWriter, r *http.Request) {
		pve, err := getPVEClient(dbStore, hub, r.PathValue("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resources, err := pve.GetClusterResources("")
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}

		type ipResult struct {
			VMID      int      `json:"vmid"`
			Node      string   `json:"node"`
			Type      string   `json:"type"`
			IPs       []string `json:"ips"`
			DiskUsed  int64    `json:"disk_used,omitempty"`
			DiskTotal int64    `json:"disk_total,omitempty"`
			Error     string   `json:"error,omitempty"`
		}

		vms := make([]proxmox.ClusterResource, 0, len(resources))
		for _, vm := range resources {
			if vm.VMID <= 0 || vm.Status != "running" || (vm.Type != "qemu" && vm.Type != "lxc") {
				continue
			}
			vms = append(vms, vm)
		}
		out := make([]ipResult, 0, len(vms))
		if len(vms) == 0 {
			writeJSON(w, http.StatusOK, out)
			return
		}

		results := make(chan ipResult, len(vms))
		sem := make(chan struct{}, 4)
		for _, vm := range vms {
			go func(vm proxmox.ClusterResource) {
				sem <- struct{}{}
				defer func() { <-sem }()

				ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
				defer cancel()
				var (
					ips       []string
					ipErr     error
					diskUsed  int64
					diskTotal int64
					diskErr   error
					wg        sync.WaitGroup
				)
				wg.Add(1)
				go func() {
					defer wg.Done()
					ips, ipErr = pve.GetGuestIPs(ctx, vm.Node, vm.Type, vm.VMID)
				}()
				if vm.Type == "qemu" {
					wg.Add(1)
					go func() {
						defer wg.Done()
						diskUsed, diskTotal, diskErr = pve.GetGuestDiskUsage(ctx, vm.Node, vm.Type, vm.VMID)
					}()
				}
				wg.Wait()

				res := ipResult{
					VMID:      vm.VMID,
					Node:      vm.Node,
					Type:      vm.Type,
					IPs:       ips,
					DiskUsed:  diskUsed,
					DiskTotal: diskTotal,
				}
				if res.IPs == nil {
					res.IPs = []string{}
				}
				if ipErr != nil {
					res.Error = ipErr.Error()
				} else if diskErr != nil {
					res.Error = diskErr.Error()
				}
				results <- res
			}(vm)
		}
		for range vms {
			out = append(out, <-results)
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("POST /api/proxmox/clusters/{id}/nodes/{node}/{type}/{vmid}/power/{action}", func(w http.ResponseWriter, r *http.Request) {
		pve, err := getPVEClient(dbStore, hub, r.PathValue("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		vmid, err := strconv.Atoi(r.PathValue("vmid"))
		if err != nil {
			http.Error(w, "invalid vmid", http.StatusBadRequest)
			return
		}
		upid, err := pve.GuestPowerAction(r.PathValue("node"), r.PathValue("type"), vmid, r.PathValue("action"))
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"task_upid": upid})
	})

	mux.HandleFunc("POST /api/proxmox/clusters/{id}/nodes/{node}/{type}/{vmid}/snapshot", func(w http.ResponseWriter, r *http.Request) {
		pve, err := getPVEClient(dbStore, hub, r.PathValue("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		vmid, _ := strconv.Atoi(r.PathValue("vmid"))
		snapName := fmt.Sprintf("guard_%d", time.Now().Unix())
		upid, err := pve.CreateSnapshot(r.PathValue("node"), r.PathValue("type"), vmid, snapName, "Homelab Guard automated snapshot", false)
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"snapshot": snapName, "task_upid": upid})
	})

	mux.Handle("/", spa)

	addr := ":9015"
	log.Printf("Homelab Guard Core listening on %s", addr)
	handler := nodeCapabilityMiddleware(mux, dbStore)
	handler = rbacMiddleware(handler, authProvider)
	handler = bodyLimitMiddleware(handler)
	handler = mutationGuardMiddleware(handler)
	handler = auditLogMiddleware(handler, authProvider, dbStore)
	handler = authMiddleware(handler, authProvider)
	handler = rateLimitMiddleware(handler, authProvider)
	handler = securityHeadersMiddleware(handler)

	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	log.Fatal(srv.ListenAndServe())
}

// sshPublicKeyFingerprint returns the SHA256 fingerprint of an authorized_keys
// line, as displayed by ssh-keygen -lf.
func sshPublicKeyFingerprint(publicKey string) (string, error) {
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(publicKey)))
	if err != nil {
		return "", err
	}
	return ssh.FingerprintSHA256(pk), nil
}

func getPVEClient(s *store.Store, hub *agenthub.Hub, rawID string) (*proxmox.Client, error) {
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid cluster id")
	}
	cluster, err := s.GetProxmoxCluster(id)
	if err != nil {
		return nil, err
	}
	if cluster.NodeID > 0 {
		return proxmox.NewClientWithTransport(
			cluster.Endpoint,
			"",
			"",
			false,
			proxmox.NewAgentTransport(hub, cluster.NodeID),
		)
	}
	return nil, fmt.Errorf("cluster not attached to a Proxmox agent; recreate it from Proxmox settings")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	// Live operational data must never be served from the browser cache: it made
	// the "Actualiser" button appear broken and newly created containers invisible.
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// commandError extracts an {"error": "..."} payload returned by an agent.
func commandError(raw json.RawMessage) string {
	var payload struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &payload)
	return payload.Error
}

// isSelfContainer reports whether id is the container running this process.
func isSelfContainer(id string) bool {
	self, err := os.Hostname()
	return err == nil && self != "" && strings.HasPrefix(id, self)
}
