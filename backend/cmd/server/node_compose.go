package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
)

// registerNodeComposeRoutes exposes compose editing, container creation and
// stacks for REMOTE agents. Definitions are stored server-side (keyed by node)
// while the Docker operations are executed by the agent.
func registerNodeComposeRoutes(mux *http.ServeMux, hub *agenthub.Hub, dbStore *store.Store, authProvider *oidc.Provider, criticalCfg *criticalSettings, jobs *jobStore) {
	key := func(nodeID int64, suffix string) string {
		return fmt.Sprintf("node%d/%s", nodeID, suffix)
	}
	nodeIDOf := func(r *http.Request) (int64, bool) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		return id, err == nil
	}
	// criticalInStack asks the agent which containers of a remote stack are
	// labelled guard.critical=true. The agent remains the enforcer; this is
	// only used to return a precise 409 to the UI.
	criticalInStack := func(nodeID int64, stack string) []string {
		raw, err := hub.SendCommand(nodeID, "critical_in_stack", map[string]any{
			"name":     stack,
			"patterns": criticalCfg.Get().ActivePatterns(),
		}, 15*time.Second)
		if err != nil {
			return nil
		}
		var payload struct {
			Critical []string `json:"critical"`
		}
		_ = json.Unmarshal(raw, &payload)
		return payload.Critical
	}

	// GET compose of a remote container (stored definition wins, else generated).
	mux.HandleFunc("GET /api/nodes/{id}/containers/{cid}/compose", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		filesAllowed := isAdminRequest(authProvider, r)
		raw, err := hub.SendCommand(nodeID, "compose_get", map[string]any{
			"container_id": r.PathValue("cid"),
			"allow_files":  filesAllowed,
		}, 20*time.Second)
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		if msg := commandError(raw); msg != "" {
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		var payload struct {
			Service   string `json:"service"`
			YAML      string `json:"yaml"`
			Source    string `json:"source"`
			Env       string `json:"env"`
			EnvExists bool   `json:"env_exists"`
		}
		_ = json.Unmarshal(raw, &payload)

		if stored, err := dbStore.GetCompose(key(nodeID, payload.Service)); err == nil && strings.TrimSpace(stored) != "" {
			payload.YAML = stored
			payload.Source = "stored"
		}
		if env, err := dbStore.GetComposeEnv(key(nodeID, payload.Service)); err == nil && strings.TrimSpace(env) != "" {
			payload.Env = env
			payload.EnvExists = true
		}
		if payload.Source == "generated" {
			payload.YAML, _ = criticalCfg.Augment(payload.YAML)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"service":       payload.Service,
			"yaml":          payload.YAML,
			"source":        payload.Source,
			"env":           payload.Env,
			"env_exists":    payload.EnvExists,
			"files_allowed": filesAllowed,
		})
	})

	// PUT stores the definition server-side.
	mux.HandleFunc("PUT /api/nodes/{id}/containers/{cid}/compose", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		var req struct {
			Service string `json:"service"`
			YAML    string `json:"yaml"`
			Env     string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		service := strings.TrimSpace(req.Service)
		if service == "" {
			// Ask the agent which service this container maps to.
			if raw, err := hub.SendCommand(nodeID, "compose_get", map[string]any{
				"container_id": r.PathValue("cid"),
			}, 20*time.Second); err == nil {
				var p struct {
					Service string `json:"service"`
				}
				_ = json.Unmarshal(raw, &p)
				service = p.Service
			}
		}
		if service == "" {
			service = r.PathValue("cid")
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if err := dbStore.SaveCompose(key(nodeID, service), req.YAML); err != nil {
			writeServerError(w, r, err)
			return
		}
		if err := dbStore.SaveComposeEnv(key(nodeID, service), req.Env); err != nil {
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

	// POST applies a compose to a remote container (with rollback).
	mux.HandleFunc("POST /api/nodes/{id}/containers/{cid}/compose/apply", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		var req struct {
			Service string `json:"service"`
			YAML    string `json:"yaml"`
			Env     string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		}
		if !criticalConfirmed(r) {
			if name, ok := criticalCfg.RemoteCriticalName(hub, nodeID, r.PathValue("cid")); ok {
				if !requireCriticalConfirmation(w, r, []string{name}) {
					return
				}
			}
		}
		cid := r.PathValue("cid")
		confirmCritical := criticalConfirmed(r)
		actor := requestActor(authProvider, r)
		nodeName := nodeNameFor(dbStore, nodeID, "")
		containerRef := strings.TrimSpace(req.Service)
		if containerRef == "" {
			containerRef = cid
		}
		runLongOperation(w, r, jobs, http.StatusBadGateway, func(context.Context) (any, error) {
			raw, err := hub.SendCommand(nodeID, "compose_apply", map[string]any{
				"container_id":     cid,
				"service":          req.Service,
				"yaml":             req.YAML,
				"env":              req.Env,
				"confirm_critical": confirmCritical,
			}, 5*time.Minute)
			if err != nil {
				recordRemoteComposeResult(dbStore, nodeName, actor, "api", containerRef, nil, err)
				return nil, err
			}
			if msg := commandError(raw); msg != "" {
				recordRemoteComposeResult(dbStore, nodeName, actor, "api", containerRef, nil, fmt.Errorf("%s", msg))
				return nil, fmt.Errorf("%s", msg)
			}
			if req.Service != "" {
				_ = dbStore.SaveCompose(key(nodeID, req.Service), req.YAML)
				_ = dbStore.SaveComposeEnv(key(nodeID, req.Service), req.Env)
			}
			recordRemoteComposeResult(dbStore, nodeName, actor, "api", containerRef, raw, nil)
			return rawJSON(raw), nil
		})
	})

	// POST creates a new container on a remote agent (single service).
	mux.HandleFunc("POST /api/nodes/{id}/containers/compose", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		var req struct {
			Name    string `json:"name"`
			Service string `json:"service"`
			YAML    string `json:"yaml"`
			Env     string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			http.Error(w, "container name is required", http.StatusBadRequest)
			return
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		} else if len(result.Services) > 1 {
			http.Error(w, "la création simple n'accepte qu'un seul service — utilisez « Stacks »", http.StatusBadRequest)
			return
		}
		actor := requestActor(authProvider, r)
		nodeName := nodeNameFor(dbStore, nodeID, "")
		runLongOperation(w, r, jobs, http.StatusBadGateway, func(context.Context) (any, error) {
			raw, err := hub.SendCommand(nodeID, "container_create", map[string]any{
				"name":    req.Name,
				"service": req.Service,
				"yaml":    req.YAML,
				"env":     req.Env,
			}, 5*time.Minute)
			if err != nil {
				recordRemoteComposeResult(dbStore, nodeName, actor, "api", req.Name, nil, err)
				return nil, err
			}
			if msg := commandError(raw); msg != "" {
				recordRemoteComposeResult(dbStore, nodeName, actor, "api", req.Name, nil, fmt.Errorf("%s", msg))
				return nil, fmt.Errorf("%s", msg)
			}
			var res struct {
				ContainerName string `json:"container_name"`
			}
			_ = json.Unmarshal(raw, &res)
			if res.ContainerName != "" {
				_ = dbStore.SaveCompose(key(nodeID, res.ContainerName), req.YAML)
				_ = dbStore.SaveComposeEnv(key(nodeID, res.ContainerName), req.Env)
			}
			recordRemoteComposeResult(dbStore, nodeName, actor, "api", req.Name, raw, nil)
			return rawJSON(raw), nil
		})
	})

	// Stacks ---------------------------------------------------------------

	mux.HandleFunc("GET /api/nodes/{id}/stacks", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		raw, err := hub.SendCommand(nodeID, "stacks_list", nil, 20*time.Second)
		if err != nil {
			writeUpstreamError(w, r, err)
			return
		}
		if msg := commandError(raw); msg != "" {
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		_, _ = w.Write(raw)
	})

	mux.HandleFunc("POST /api/nodes/{id}/stacks", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		var req struct {
			Name string `json:"name"`
			YAML string `json:"yaml"`
			Env  string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			http.Error(w, "stack name is required", http.StatusBadRequest)
			return
		}
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if critical := criticalInStack(nodeID, req.Name); len(critical) > 0 {
			if !requireCriticalConfirmation(w, r, critical) {
				return
			}
		}
		confirmCritical := criticalConfirmed(r)
		actor := requestActor(authProvider, r)
		nodeName := nodeNameFor(dbStore, nodeID, "")
		runLongOperation(w, r, jobs, http.StatusBadGateway, func(context.Context) (any, error) {
			raw, err := hub.SendCommand(nodeID, "stack_deploy", map[string]any{
				"name":             req.Name,
				"yaml":             req.YAML,
				"env":              req.Env,
				"confirm_critical": confirmCritical,
			}, 10*time.Minute)
			if err != nil {
				recordRemoteStackResult(dbStore, nodeName, actor, "api", req.Name, nil, err)
				return nil, err
			}
			if msg := commandError(raw); msg != "" {
				recordRemoteStackResult(dbStore, nodeName, actor, "api", req.Name, nil, fmt.Errorf("%s", msg))
				return nil, fmt.Errorf("%s", msg)
			}
			_ = dbStore.SaveCompose(key(nodeID, "stack/"+req.Name), req.YAML)
			_ = dbStore.SaveComposeEnv(key(nodeID, "stack/"+req.Name), req.Env)
			recordRemoteStackResult(dbStore, nodeName, actor, "api", req.Name, raw, nil)
			return rawJSON(raw), nil
		})
	})

	// PUT saves a remote stack definition server-side without deploying it.
	mux.HandleFunc("PUT /api/nodes/{id}/stacks/{name}", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		name := strings.TrimSpace(r.PathValue("name"))
		if name == "" {
			http.Error(w, "stack name is required", http.StatusBadRequest)
			return
		}
		var req struct {
			YAML string `json:"yaml"`
			Env  string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if err := dbStore.SaveCompose(key(nodeID, "stack/"+name), req.YAML); err != nil {
			writeServerError(w, r, err)
			return
		}
		if err := dbStore.SaveComposeEnv(key(nodeID, "stack/"+name), req.Env); err != nil {
			writeServerError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"stack": name, "saved": true, "source": "stored",
			"env_exists": strings.TrimSpace(req.Env) != "",
		})
	})

	mux.HandleFunc("GET /api/nodes/{id}/stacks/{name}", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		name := r.PathValue("name")
		yamlDoc, err := dbStore.GetCompose(key(nodeID, "stack/"+name))
		if err == nil && strings.TrimSpace(yamlDoc) != "" {
			env, _ := dbStore.GetComposeEnv(key(nodeID, "stack/"+name))
			writeJSON(w, http.StatusOK, map[string]any{
				"name": name, "yaml": yamlDoc, "env": env, "source": "stored",
				"files_allowed": isAdminRequest(authProvider, r),
			})
			return
		}
		// Rebuild from the agent's containers when this instance did not deploy it.
		raw, cerr := hub.SendCommand(nodeID, "stack_compose", map[string]any{
			"name":        name,
			"allow_files": isAdminRequest(authProvider, r),
		}, 30*time.Second)
		if cerr != nil {
			writeUpstreamError(w, r, cerr)
			return
		}
		if msg := commandError(raw); msg != "" {
			http.Error(w, msg, http.StatusNotFound)
			return
		}
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(raw)
			return
		}
		if src, _ := payload["source"].(string); src == "generated" {
			if y, ok := payload["yaml"].(string); ok {
				payload["yaml"], _ = criticalCfg.Augment(y)
			}
		}
		writeJSON(w, http.StatusOK, payload)
	})

	mux.HandleFunc("DELETE /api/nodes/{id}/stacks/{name}", func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := nodeIDOf(r)
		if !ok {
			http.Error(w, "invalid node id", http.StatusBadRequest)
			return
		}
		name := r.PathValue("name")
		if critical := criticalInStack(nodeID, name); len(critical) > 0 {
			if !requireCriticalConfirmation(w, r, critical) {
				return
			}
		}
		confirmCritical := criticalConfirmed(r)
		runLongOperation(w, r, jobs, http.StatusBadGateway, func(context.Context) (any, error) {
			raw, err := hub.SendCommand(nodeID, "stack_remove", map[string]any{
				"name":             name,
				"confirm_critical": confirmCritical,
			}, 3*time.Minute)
			if err != nil {
				return nil, err
			}
			if msg := commandError(raw); msg != "" {
				return nil, fmt.Errorf("%s", msg)
			}
			_ = dbStore.DeleteCompose(key(nodeID, "stack/"+name))
			_ = dbStore.DeleteComposeEnv(key(nodeID, "stack/"+name))
			return rawJSON(raw), nil
		})
	})
}
