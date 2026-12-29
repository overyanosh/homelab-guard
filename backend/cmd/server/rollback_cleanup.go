package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/rollback"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

const rollbackCleanupInterval = 6 * time.Hour

// runRollbackCleanup prunes legacy Guard/agent rollbacks locally and asks every
// remote Docker agent to prune its own. It returns the names removed locally.
func runRollbackCleanup(ctx context.Context, docker *client.Client, hub *agenthub.Hub, db *store.Store, cfg *rollbackSettings) []string {
	if cfg == nil {
		return nil
	}
	retention := cfg.Retention()
	removed := []string{}
	if local, err := rollback.Cleanup(ctx, docker, retention, []string{"homelab-guard", "homelab-guard-agent"}); err != nil {
		log.Printf("rollback cleanup: local: %v", err)
	} else {
		removed = append(removed, local...)
		if len(local) > 0 {
			log.Printf("rollback cleanup: removed %d local rollback(s)", len(local))
		}
	}
	if hub == nil || db == nil {
		return removed
	}
	nodes, err := db.ListAgentNodes()
	if err != nil {
		log.Printf("rollback cleanup: nodes: %v", err)
		return removed
	}
	for _, node := range nodes {
		if node.IsLocal || node.Kind == "proxmox" {
			continue
		}
		raw, err := hub.SendCommand(node.ID, "cleanup_rollbacks", map[string]any{
			"retention_days": cfg.Get(),
		}, 30*time.Second)
		if err != nil {
			log.Printf("rollback cleanup: %s: %v", node.Name, err)
			continue
		}
		var payload struct {
			Removed []string `json:"removed"`
			Error   string   `json:"error"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			log.Printf("rollback cleanup: %s: invalid response", node.Name)
			continue
		}
		if payload.Error != "" {
			log.Printf("rollback cleanup: %s: %s", node.Name, payload.Error)
			continue
		}
		if len(payload.Removed) > 0 {
			log.Printf("rollback cleanup: removed %d rollback(s) on %s", len(payload.Removed), node.Name)
		}
	}
	return removed
}

func startRollbackCleanup(ctx context.Context, docker *client.Client, hub *agenthub.Hub, db *store.Store, cfg *rollbackSettings) {
	if cfg == nil {
		return
	}
	go func() {
		run := func() {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			runRollbackCleanup(cleanupCtx, docker, hub, db, cfg)
		}
		run()
		ticker := time.NewTicker(rollbackCleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}

func registerRollbackRoutes(mux *http.ServeMux, cfg *rollbackSettings, cleanup func(context.Context) []string) {
	mux.HandleFunc("GET /api/settings/rollback", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"retention_days": cfg.Get()})
	})
	mux.HandleFunc("PUT /api/settings/rollback", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RetentionDays int `json:"retention_days"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := cfg.Save(req.RetentionDays); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"retention_days": cfg.Get()})
	})
	mux.HandleFunc("POST /api/settings/rollback/cleanup", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		removed := cleanup(ctx)
		writeJSON(w, http.StatusOK, map[string]any{
			"removed":        removed,
			"retention_days": cfg.Get(),
		})
	})
}
