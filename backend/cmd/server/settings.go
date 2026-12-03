package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/criticallabels"
	"github.com/overyanosh/homelab-guard/backend/internal/criticaltypes"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

const criticalTypesSettingKey = "critical_types"

// criticalSettings keeps the user-defined critical categories in memory and
// persists them in the settings table.
type criticalSettings struct {
	db  *store.Store
	mu  sync.RWMutex
	cfg criticaltypes.Config
}

func newCriticalSettings(db *store.Store) *criticalSettings {
	s := &criticalSettings{db: db, cfg: criticaltypes.Defaults()}
	raw, err := db.GetSetting(criticalTypesSettingKey)
	if err == nil && strings.TrimSpace(raw) != "" {
		if cfg, perr := criticaltypes.Parse(raw); perr == nil {
			s.cfg = cfg
		} else {
			log.Printf("WARNING: invalid stored critical types, using defaults: %v", perr)
		}
	}
	return s
}

func (s *criticalSettings) Get() criticaltypes.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.cfg
	cfg.Categories = append([]criticaltypes.Category(nil), s.cfg.Categories...)
	return cfg
}

func (s *criticalSettings) Save(cfg criticaltypes.Config) error {
	if err := cfg.Normalize(); err != nil {
		return err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := s.db.SaveSetting(criticalTypesSettingKey, string(raw)); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	return nil
}

func (s *criticalSettings) Reset() (criticaltypes.Config, error) {
	cfg := criticaltypes.Defaults()
	return cfg, s.Save(cfg)
}

// Augment injects guard.critical into services detected as critical. Errors are
// logged and the original definition is returned: a settings failure must never
// block a deployment.
func (s *criticalSettings) Augment(doc string) (string, []criticallabels.Added) {
	cfg := s.Get()
	if !cfg.Enabled || !cfg.InjectLabels {
		return doc, nil
	}
	out, added, err := criticallabels.Augment(doc, cfg)
	if err != nil {
		log.Printf("WARNING: automatic critical label injection failed: %v", err)
		return doc, nil
	}
	return out, added
}

// Apply derives criticality from the configured types when the label is absent.
func (s *criticalSettings) Apply(g labels.GuardConfig, image string, names ...string) labels.GuardConfig {
	if g.Critical {
		return g
	}
	cat, ok := s.Get().Match(append([]string{image}, names...)...)
	if ok {
		g.Critical = true
		g.CriticalType = cat.Label
	}
	return g
}

// IsCritical reports whether an inspected container is critical, either by
// label or by automatic type detection.
func (s *criticalSettings) IsCritical(insp dockerTypes.ContainerJSON) bool {
	if insp.Config == nil {
		return false
	}
	g := labels.ParseDockerLabels(insp.Config.Labels)
	if g.Critical {
		return true
	}
	service := insp.Config.Labels["guard.service"]
	_, ok := s.Get().Match(insp.Config.Image, containerName(insp), service)
	return ok
}

// CriticalInStack lists critical containers of a local stack, including those
// detected automatically from their image/name.
func (s *criticalSettings) CriticalInStack(ctx context.Context, dockerCli *client.Client, stack string) []string {
	list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil
	}
	cfg := s.Get()
	stack = strings.TrimSpace(stack)
	names := make([]string, 0)
	for _, c := range list {
		owner := strings.TrimSpace(c.Labels["guard.stack"])
		if owner == "" {
			owner = strings.TrimSpace(c.Labels["com.docker.compose.project"])
		}
		if !strings.EqualFold(owner, stack) {
			continue
		}
		name := c.Labels["guard.service"]
		if name == "" && len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		g := labels.ParseDockerLabels(c.Labels)
		if g.Critical {
			names = append(names, name)
			continue
		}
		if _, ok := cfg.Match(c.Image, name); ok {
			names = append(names, name)
		}
	}
	return uniqueSorted(names)
}

// RemoteCriticalName asks the agent for its container list and reports whether
// the target is critical by label or by automatic type detection.
func (s *criticalSettings) RemoteCriticalName(hub *agenthub.Hub, nodeID int64, cid string) (string, bool) {
	raw, err := hub.SendCommand(nodeID, "list_containers", nil, 20*time.Second)
	if err != nil {
		return "", false
	}
	var list []struct {
		ID    string             `json:"id"`
		Names []string           `json:"names"`
		Image string             `json:"image"`
		Guard labels.GuardConfig `json:"guard"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return "", false
	}
	cfg := s.Get()
	short := func(id string) string {
		if len(id) > 12 {
			return id[:12]
		}
		return id
	}
	target := short(cid)
	for _, c := range list {
		if c.ID != cid && short(c.ID) != target {
			continue
		}
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		if c.Guard.Critical {
			return name, true
		}
		if _, ok := cfg.Match(append([]string{c.Image}, c.Names...)...); ok {
			return name, true
		}
		return "", false
	}
	return "", false
}

func canManageSettings(provider *oidc.Provider, r *http.Request) bool {
	// No OIDC means no identity: the instance is read-only by policy. This is
	// defense in depth on top of rbacMiddleware.
	if provider == nil || !provider.Enabled() {
		return false
	}
	sess, ok := provider.SessionFromRequest(r)
	return ok && sess.Admin
}

func registerCriticalSettingsRoutes(mux *http.ServeMux, s *criticalSettings, provider *oidc.Provider) {
	mux.HandleFunc("GET /api/settings/critical-types", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"config":   s.Get(),
			"defaults": criticaltypes.Defaults(),
		})
	})

	mux.HandleFunc("PUT /api/settings/critical-types", func(w http.ResponseWriter, r *http.Request) {
		if !canManageSettings(provider, r) {
			http.Error(w, "droits administrateur requis pour modifier les types critiques", http.StatusForbidden)
			return
		}
		var cfg criticaltypes.Config
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := s.Save(cfg); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": s.Get()})
	})

	mux.HandleFunc("POST /api/settings/critical-types/reset", func(w http.ResponseWriter, r *http.Request) {
		if !canManageSettings(provider, r) {
			http.Error(w, "droits administrateur requis pour modifier les types critiques", http.StatusForbidden)
			return
		}
		cfg, err := s.Reset()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
	})
}
