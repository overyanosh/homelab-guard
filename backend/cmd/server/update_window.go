package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/ctrinfo"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
)

const (
	updateWindowSettingKey    = "update_window"
	updateWindowLastRunKey    = "update_window_last_run"
	updateWindowOccurrenceKey = "update_window_occurrence"
)

// updateWindowConfig is the global maintenance window in which automatic
// updates may run. Per-container labels still decide whether a service is
// eligible (guard.update.mode=auto) and may narrow the window further with
// guard.update.schedule.
type updateWindowConfig struct {
	Enabled         bool   `json:"enabled"`
	Days            []int  `json:"days"` // 0 = Sunday ... 6 = Saturday
	Start           string `json:"start"`
	DurationMinutes int    `json:"duration_minutes"`
	IncludeStateful bool   `json:"include_stateful"`
	Remote          bool   `json:"remote"`
}

func defaultUpdateWindowConfig() updateWindowConfig {
	return updateWindowConfig{
		Enabled:         false,
		Days:            []int{0, 1, 2, 3, 4, 5, 6},
		Start:           "03:00",
		DurationMinutes: 120,
		IncludeStateful: false,
		Remote:          true,
	}
}

func normalizeUpdateWindowConfig(cfg updateWindowConfig) (updateWindowConfig, error) {
	days := make([]int, 0, len(cfg.Days))
	seen := map[int]bool{}
	for _, day := range cfg.Days {
		if day < 0 || day > 6 {
			return cfg, fmt.Errorf("jour invalide : %d", day)
		}
		if seen[day] {
			continue
		}
		seen[day] = true
		days = append(days, day)
	}
	if len(days) == 0 {
		return cfg, fmt.Errorf("sélectionnez au moins un jour")
	}
	sort.Ints(days)
	cfg.Days = days

	if _, _, ok := parseClock(cfg.Start); !ok {
		return cfg, fmt.Errorf("heure de début invalide (format HH:MM)")
	}
	if cfg.DurationMinutes < 5 || cfg.DurationMinutes > 1440 {
		return cfg, fmt.Errorf("durée invalide : entre 5 et 1440 minutes")
	}
	return cfg, nil
}

func parseClock(value string) (hour, minute int, ok bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, 0, false
	}
	minute, err = strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

func containsDay(days []int, day int) bool {
	for _, candidate := range days {
		if candidate == day {
			return true
		}
	}
	return false
}

// windowAt reports whether now falls in the configured window. The occurrence
// key identifies the window start, so a restart in the middle of a window does
// not replay the same run. Windows that cross midnight are supported.
func (c updateWindowConfig) windowAt(now time.Time) (bool, string) {
	if !c.Enabled || c.DurationMinutes <= 0 {
		return false, ""
	}
	hour, minute, ok := parseClock(c.Start)
	if !ok {
		return false, ""
	}
	duration := time.Duration(c.DurationMinutes) * time.Minute
	for _, offset := range []int{0, -1} {
		day := now.AddDate(0, 0, offset)
		if !containsDay(c.Days, int(day.Weekday())) {
			continue
		}
		begin := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, now.Location())
		if !now.Before(begin) && now.Before(begin.Add(duration)) {
			return true, begin.Format("2006-01-02T15:04")
		}
	}
	return false, ""
}

// cronMatches evaluates the five standard cron fields (minute, hour, day of
// month, month, day of week) used by guard.update.schedule. An invalid
// expression never matches: a malformed schedule must not trigger an automatic
// update.
func cronMatches(expr string, now time.Time) bool {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return false
	}
	values := []struct {
		field      string
		value, min int
		max        int
	}{
		{fields[0], now.Minute(), 0, 59},
		{fields[1], now.Hour(), 0, 23},
		{fields[2], now.Day(), 1, 31},
		{fields[3], int(now.Month()), 1, 12},
		{fields[4], int(now.Weekday()), 0, 6},
	}
	for _, item := range values {
		if !cronFieldMatches(item.field, item.value, item.min, item.max) {
			return false
		}
	}
	return true
}

func cronFieldMatches(field string, value, min, max int) bool {
	field = strings.TrimSpace(field)
	if field == "" {
		return false
	}
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		step := 1
		if base, rawStep, found := strings.Cut(part, "/"); found {
			parsed, err := strconv.Atoi(rawStep)
			if err != nil || parsed <= 0 {
				return false
			}
			step = parsed
			part = strings.TrimSpace(base)
		}
		low, high := min, max
		switch {
		case part == "*" || part == "":
		case strings.Contains(part, "-"):
			bounds := strings.SplitN(part, "-", 2)
			parsedLow, errLow := strconv.Atoi(strings.TrimSpace(bounds[0]))
			parsedHigh, errHigh := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if errLow != nil || errHigh != nil || parsedLow > parsedHigh {
				return false
			}
			low, high = parsedLow, parsedHigh
		default:
			parsed, err := strconv.Atoi(part)
			if err != nil {
				return false
			}
			low, high = parsed, parsed
		}
		if value < low || value > high {
			continue
		}
		if (value-low)%step == 0 {
			return true
		}
	}
	return false
}

// updateWindowSettings persists the window configuration.
type updateWindowSettings struct {
	db  *store.Store
	mu  sync.RWMutex
	cfg updateWindowConfig
}

func newUpdateWindowSettings(db *store.Store) *updateWindowSettings {
	s := &updateWindowSettings{db: db, cfg: defaultUpdateWindowConfig()}
	raw, err := db.GetSetting(updateWindowSettingKey)
	if err == nil && strings.TrimSpace(raw) != "" {
		var cfg updateWindowConfig
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			log.Printf("WARNING: invalid stored update window, using defaults: %v", err)
		} else if normalized, nerr := normalizeUpdateWindowConfig(cfg); nerr != nil {
			log.Printf("WARNING: invalid stored update window, using defaults: %v", nerr)
		} else {
			s.cfg = normalized
		}
	}
	return s
}

func (s *updateWindowSettings) Get() updateWindowConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.cfg
	cfg.Days = append([]int(nil), s.cfg.Days...)
	return cfg
}

func (s *updateWindowSettings) Save(cfg updateWindowConfig) error {
	normalized, err := normalizeUpdateWindowConfig(cfg)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	if err := s.db.SaveSetting(updateWindowSettingKey, string(raw)); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg = normalized
	s.mu.Unlock()
	return nil
}

// updateWindowResult is one line of an automatic run.
type updateWindowResult struct {
	Node      string `json:"node"`
	Container string `json:"container"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
}

type updateWindowRun struct {
	StartedAt  string               `json:"started_at"`
	FinishedAt string               `json:"finished_at,omitempty"`
	Occurrence string               `json:"occurrence"`
	Results    []updateWindowResult `json:"results"`
	Updated    int                  `json:"updated"`
	Failed     int                  `json:"failed"`
	Error      string               `json:"error,omitempty"`
}

// updateWindowScheduler runs automatic updates once per window occurrence.
type updateWindowScheduler struct {
	cfg      *updateWindowSettings
	docker   *client.Client
	hub      *agenthub.Hub
	db       *store.Store
	engine   *updater.Engine
	critical *criticalSettings

	mu             sync.Mutex
	running        bool
	lastOccurrence string
	lastRun        *updateWindowRun
}

func newUpdateWindowScheduler(db *store.Store, cfg *updateWindowSettings, engine *updater.Engine, critical *criticalSettings, dockerCli *client.Client, hub *agenthub.Hub) *updateWindowScheduler {
	s := &updateWindowScheduler{cfg: cfg, db: db, engine: engine, critical: critical, docker: dockerCli, hub: hub}
	if raw, err := db.GetSetting(updateWindowOccurrenceKey); err == nil {
		s.lastOccurrence = strings.TrimSpace(raw)
	}
	if raw, err := db.GetSetting(updateWindowLastRunKey); err == nil && strings.TrimSpace(raw) != "" {
		var run updateWindowRun
		if err := json.Unmarshal([]byte(raw), &run); err == nil {
			s.lastRun = &run
		}
	}
	return s
}

func (s *updateWindowScheduler) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		s.tick(time.Now())
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.tick(now)
			}
		}
	}()
}

func (s *updateWindowScheduler) tick(now time.Time) {
	cfg := s.cfg.Get()
	active, occurrence := cfg.windowAt(now)
	if !active {
		return
	}
	s.mu.Lock()
	if s.running || s.lastOccurrence == occurrence {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.lastOccurrence = occurrence
	s.mu.Unlock()

	if err := s.db.SaveSetting(updateWindowOccurrenceKey, occurrence); err != nil {
		log.Printf("update window: could not persist occurrence: %v", err)
	}
	log.Printf("update window: starting automatic updates (occurrence %s)", occurrence)
	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}()
		s.execute(occurrence)
	}()
}

// status returns the current window state and the last run for the UI.
func (s *updateWindowScheduler) status(now time.Time) map[string]any {
	cfg := s.cfg.Get()
	active, occurrence := cfg.windowAt(now)
	s.mu.Lock()
	last := s.lastRun
	running := s.running
	s.mu.Unlock()
	return map[string]any{
		"active":     active,
		"occurrence": occurrence,
		"running":    running,
		"last_run":   last,
	}
}

func (s *updateWindowScheduler) execute(occurrence string) {
	cfg := s.cfg.Get()
	run := updateWindowRun{
		StartedAt:  time.Now().UTC().Format(time.RFC3339),
		Occurrence: occurrence,
		Results:    []updateWindowResult{},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()

	run.Results = append(run.Results, s.runLocal(ctx, cfg)...)
	if cfg.Remote && s.hub != nil && s.db != nil {
		run.Results = append(run.Results, s.runRemote(ctx, cfg)...)
	}
	for _, result := range run.Results {
		switch result.Status {
		case "promoted", "updated":
			run.Updated++
		case "rolled-back", "test-failed", "failed", "error":
			run.Failed++
		}
	}
	run.FinishedAt = time.Now().UTC().Format(time.RFC3339)

	s.mu.Lock()
	s.lastRun = &run
	s.mu.Unlock()
	if raw, err := json.Marshal(run); err == nil {
		_ = s.db.SaveSetting(updateWindowLastRunKey, string(raw))
	}
	s.recordUpdateEvents(run.Results)
	// #nosec G706 -- only integer counters, no request-derived string
	log.Printf("update window: finished (updated=%d failed=%d results=%d)", run.Updated, run.Failed, len(run.Results))
}

// recordUpdateEvents turns each container outcome into a journal event so the
// UI shows what the automatic window changed, including rollbacks.
func (s *updateWindowScheduler) recordUpdateEvents(results []updateWindowResult) {
	if s.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, result := range results {
		event := store.Event{
			Node:      result.Node,
			Kind:      eventContainerUpdate,
			Container: result.Container,
			Status:    result.Status,
			Actor:     "scheduler",
			Source:    "auto",
			Message:   result.Message,
		}
		if err := s.db.AddEvent(ctx, event); err != nil {
			log.Printf("events: store update window result: %v", err)
			return
		}
	}
}

func (s *updateWindowScheduler) runLocal(ctx context.Context, cfg updateWindowConfig) []updateWindowResult {
	if s.docker == nil || s.engine == nil {
		return nil
	}
	list, err := s.docker.ContainerList(ctx, container.ListOptions{All: false})
	if err != nil {
		return []updateWindowResult{{Node: "local", Status: "error", Message: err.Error()}}
	}
	now := time.Now()
	out := make([]updateWindowResult, 0, len(list))
	for _, c := range list {
		name := ctrinfo.ShortID(c.ID)
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		g := labels.ParseDockerLabels(c.Labels)
		reason := s.ineligible(g, c.Image, name, now, cfg)
		if reason != "" {
			if reason != "ignored" {
				out = append(out, updateWindowResult{Node: "local", Container: name, Status: reason})
			}
			continue
		}
		timeout := g.TestTimeout + 5*time.Minute
		if timeout < 10*time.Minute {
			timeout = 10 * time.Minute
		}
		itemCtx, cancel := context.WithTimeout(ctx, timeout)
		result, err := s.engine.EvaluateAndUpgrade(itemCtx, c.ID, false)
		cancel()
		outcome := updateWindowResult{Node: "local", Container: name}
		if err != nil {
			outcome.Status = "error"
			outcome.Message = err.Error()
		} else if result != nil {
			outcome.Status = result.Status
			outcome.Message = result.Message
			if outcome.Message == "" {
				outcome.Message = result.AIDiagnosis
			}
		}
		out = append(out, outcome)
	}
	return out
}

func (s *updateWindowScheduler) runRemote(ctx context.Context, cfg updateWindowConfig) []updateWindowResult {
	nodes, err := s.db.ListAgentNodes()
	if err != nil {
		return []updateWindowResult{{Node: "agents", Status: "error", Message: err.Error()}}
	}
	now := time.Now()
	out := []updateWindowResult{}
	for _, node := range nodes {
		if node.IsLocal || !s.hub.IsConnected(node.ID) || !hasCapability(node.Capabilities, "docker") {
			continue
		}
		raw, err := s.hub.SendCommand(node.ID, "list_containers", nil, 20*time.Second)
		if err != nil {
			out = append(out, updateWindowResult{Node: node.Name, Status: "error", Message: err.Error()})
			continue
		}
		var containers []struct {
			ID    string             `json:"id"`
			Names []string           `json:"names"`
			Image string             `json:"image"`
			Guard labels.GuardConfig `json:"guard"`
		}
		if err := json.Unmarshal(raw, &containers); err != nil {
			out = append(out, updateWindowResult{Node: node.Name, Status: "error", Message: err.Error()})
			continue
		}
		for _, c := range containers {
			name := c.ID
			if len(c.Names) > 0 {
				name = strings.TrimPrefix(c.Names[0], "/")
			}
			reason := s.ineligible(c.Guard, c.Image, name, now, cfg)
			if reason != "" {
				if reason != "ignored" {
					out = append(out, updateWindowResult{Node: node.Name, Container: name, Status: reason})
				}
				continue
			}
			rawResult, err := s.hub.SendCommand(node.ID, "upgrade_container", map[string]any{
				"container_id": c.ID,
				"force":        false,
			}, 10*time.Minute)
			outcome := updateWindowResult{Node: node.Name, Container: name}
			if err != nil {
				outcome.Status = "error"
				outcome.Message = err.Error()
			} else {
				var parsed struct {
					Status      string `json:"status"`
					Message     string `json:"message"`
					AIDiagnosis string `json:"ai_diagnosis"`
					Error       string `json:"error"`
				}
				if err := json.Unmarshal(rawResult, &parsed); err != nil {
					outcome.Status = "error"
					outcome.Message = err.Error()
				} else if parsed.Error != "" {
					outcome.Status = "error"
					outcome.Message = parsed.Error
				} else {
					outcome.Status = parsed.Status
					outcome.Message = parsed.Message
					if outcome.Message == "" {
						outcome.Message = parsed.AIDiagnosis
					}
				}
			}
			out = append(out, outcome)
		}
	}
	return out
}

// ineligible returns "" when the container may be updated automatically, or a
// short status explaining why it is skipped.
func (s *updateWindowScheduler) ineligible(g labels.GuardConfig, image, name string, now time.Time, cfg updateWindowConfig) string {
	if !g.Enabled {
		return "ignored"
	}
	if g.UpdateMode != "auto" {
		return "ignored"
	}
	if !cronMatches(g.UpdateSchedule, now) {
		return "schedule-hold"
	}
	if s.critical != nil {
		g = s.critical.Apply(g, image, name)
	}
	if g.Critical {
		return "critical-hold"
	}
	if g.IsStateful(image) && !cfg.IncludeStateful {
		return "stateful-hold"
	}
	return ""
}

func hasCapability(capabilities []string, wanted string) bool {
	for _, capability := range capabilities {
		if capability == wanted {
			return true
		}
	}
	return false
}

func registerUpdateWindowRoutes(mux *http.ServeMux, s *updateWindowSettings, scheduler *updateWindowScheduler, provider *oidc.Provider) {
	mux.HandleFunc("GET /api/settings/update-window", func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{
			"config":   s.Get(),
			"defaults": defaultUpdateWindowConfig(),
		}
		if scheduler != nil {
			payload["status"] = scheduler.status(time.Now())
		}
		writeJSON(w, http.StatusOK, payload)
	})

	mux.HandleFunc("PUT /api/settings/update-window", func(w http.ResponseWriter, r *http.Request) {
		if !canManageSettings(provider, r) {
			http.Error(w, "droits administrateur requis pour modifier le créneau de mise à jour", http.StatusForbidden)
			return
		}
		var cfg updateWindowConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := s.Save(cfg); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		payload := map[string]any{"config": s.Get()}
		if scheduler != nil {
			payload["status"] = scheduler.status(time.Now())
		}
		writeJSON(w, http.StatusOK, payload)
	})
}
