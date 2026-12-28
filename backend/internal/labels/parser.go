package labels

import (
	"strconv"
	"strings"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/deps"
)

type GuardConfig struct {
	Enabled         bool          `json:"enabled"`
	Critical        bool          `json:"critical"`
	CriticalType    string        `json:"critical_type,omitempty"`
	Stateful        bool          `json:"stateful"`
	Group           string        `json:"group"`
	UpdateMode      string        `json:"update_mode"`
	UpdateSchedule  string        `json:"update_schedule"`
	TestStrategy    string        `json:"test_strategy"`
	TestEndpoint    string        `json:"test_endpoint"`
	TestCmd         string        `json:"test_cmd"`
	TestTimeout     time.Duration `json:"test_timeout"`
	AIContext       string        `json:"ai_context"`
	BackupPreUpdate bool          `json:"backup_pre_update"`
	// DependsOn lists service names declared by the operator via
	// guard.depends_on. It is the most reliable dependency source.
	DependsOn []string `json:"depends_on,omitempty"`
}

func ParseDockerLabels(raw map[string]string) GuardConfig {
	cfg := GuardConfig{
		Enabled:    false,
		Group:      "default",
		UpdateMode: "notify",
		// The global maintenance window configured in Guard is the primary
		// gate. A container only narrows it with guard.update.schedule.
		UpdateSchedule: "* * * * *",
		TestStrategy:   "healthcheck",
		TestTimeout:    60 * time.Second,
	}

	if val, ok := raw["guard.enable"]; ok {
		cfg.Enabled, _ = strconv.ParseBool(strings.TrimSpace(val))
	}
	// guard.critical marks a service whose interruption has a blast radius beyond
	// itself (DNS resolver, reverse proxy, identity provider...). Homelab Guard
	// then requires an explicit confirmation before any disruptive action and
	// never updates it automatically.
	if val, ok := raw["guard.critical"]; ok {
		cfg.Critical, _ = strconv.ParseBool(strings.TrimSpace(val))
	}
	// guard.update.stateful marks a service whose data directory holds live
	// state (database, broker...). Such services are recreated with a tested
	// rollback path and excluded from automatic updates unless explicitly
	// allowed by the operator.
	if val, ok := raw["guard.update.stateful"]; ok {
		cfg.Stateful, _ = strconv.ParseBool(strings.TrimSpace(val))
	}
	if val, ok := raw["guard.group"]; ok && val != "" {
		cfg.Group = strings.TrimSpace(val)
	}
	if val, ok := raw["guard.update.mode"]; ok {
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "manual", "notify", "auto":
			cfg.UpdateMode = strings.ToLower(strings.TrimSpace(val))
		}
	}
	if val, ok := raw["guard.update.schedule"]; ok && val != "" {
		cfg.UpdateSchedule = strings.TrimSpace(val)
	}
	if val, ok := raw["guard.test.strategy"]; ok {
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "healthcheck", "http", "tcp", "exec":
			cfg.TestStrategy = strings.ToLower(strings.TrimSpace(val))
		}
	}
	if val, ok := raw["guard.test.endpoint"]; ok {
		cfg.TestEndpoint = strings.TrimSpace(val)
	}
	if val, ok := raw["guard.test.cmd"]; ok {
		cfg.TestCmd = strings.TrimSpace(val)
	}
	if val, ok := raw["guard.test.timeout"]; ok {
		if d, err := time.ParseDuration(strings.TrimSpace(val)); err == nil {
			cfg.TestTimeout = d
		}
	}
	if val, ok := raw["guard.ai.context"]; ok {
		cfg.AIContext = strings.TrimSpace(val)
	}
	if val, ok := raw["guard.backup.pre-update"]; ok {
		cfg.BackupPreUpdate, _ = strconv.ParseBool(strings.TrimSpace(val))
	}
	if val, ok := raw["guard.depends_on"]; ok {
		cfg.DependsOn = deps.ParseDependsOn(val)
	}

	return cfg
}
