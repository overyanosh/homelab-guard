package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

const (
	rollbackRetentionKey         = "rollback_retention_days"
	defaultRollbackRetentionDays = 7
	maxRollbackRetentionDays     = 3650
)

// rollbackSettings persists how long the single previous version is kept.
// Zero means unlimited (the previous container is still deduplicated).
type rollbackSettings struct {
	db   *store.Store
	mu   sync.RWMutex
	days int
}

func newRollbackSettings(db *store.Store) *rollbackSettings {
	settings := &rollbackSettings{db: db, days: defaultRollbackRetentionDays}
	if db == nil {
		return settings
	}
	raw, err := db.GetSetting(rollbackRetentionKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return settings
	}
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || days < 0 || days > maxRollbackRetentionDays {
		return settings
	}
	settings.days = days
	return settings
}

func (s *rollbackSettings) Get() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.days
}

func (s *rollbackSettings) Retention() time.Duration {
	days := s.Get()
	if days <= 0 {
		return 0
	}
	return time.Duration(days) * 24 * time.Hour
}

func (s *rollbackSettings) Save(days int) error {
	if days < 0 || days > maxRollbackRetentionDays {
		return fmt.Errorf("retention must be between 0 and %d days", maxRollbackRetentionDays)
	}
	if s.db != nil {
		if err := s.db.SaveSetting(rollbackRetentionKey, strconv.Itoa(days)); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.days = days
	s.mu.Unlock()
	return nil
}
