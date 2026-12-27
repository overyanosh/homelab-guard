package main

import (
	"testing"
	"time"
)

func TestUpdateWindowAt(t *testing.T) {
	loc := time.UTC
	cfg := updateWindowConfig{
		Enabled:         true,
		Days:            []int{1}, // Monday
		Start:           "03:00",
		DurationMinutes: 120,
	}
	inside := time.Date(2026, 12, 28, 3, 30, 0, 0, loc) // Monday
	if active, occurrence := cfg.windowAt(inside); !active || occurrence != "2026-12-28T03:00" {
		t.Fatalf("inside window = %v, %q", active, occurrence)
	}
	outside := time.Date(2026, 12, 28, 5, 1, 0, 0, loc)
	if active, _ := cfg.windowAt(outside); active {
		t.Fatal("time after the window should be inactive")
	}
	wrongDay := time.Date(2026, 12, 29, 3, 30, 0, 0, loc) // Tuesday
	if active, _ := cfg.windowAt(wrongDay); active {
		t.Fatal("an unselected day should be inactive")
	}

	disabled := cfg
	disabled.Enabled = false
	if active, _ := disabled.windowAt(inside); active {
		t.Fatal("a disabled window should never be active")
	}
}

func TestUpdateWindowCrossesMidnight(t *testing.T) {
	loc := time.UTC
	cfg := updateWindowConfig{
		Enabled:         true,
		Days:            []int{1}, // Monday
		Start:           "23:00",
		DurationMinutes: 120,
	}
	// Tuesday 00:30 belongs to Monday's window.
	afterMidnight := time.Date(2026, 12, 29, 0, 30, 0, 0, loc)
	active, occurrence := cfg.windowAt(afterMidnight)
	if !active || occurrence != "2026-12-28T23:00" {
		t.Fatalf("cross-midnight window = %v, %q", active, occurrence)
	}
	// Tuesday 01:30 is outside.
	if active, _ := cfg.windowAt(time.Date(2026, 12, 29, 1, 30, 0, 0, loc)); active {
		t.Fatal("window should have ended at 01:00")
	}
}

func TestNormalizeUpdateWindowConfig(t *testing.T) {
	cfg, err := normalizeUpdateWindowConfig(updateWindowConfig{
		Enabled:         true,
		Days:            []int{3, 1, 3},
		Start:           "02:30",
		DurationMinutes: 90,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Days) != 2 || cfg.Days[0] != 1 || cfg.Days[1] != 3 {
		t.Fatalf("days not normalized: %v", cfg.Days)
	}

	for _, invalid := range []updateWindowConfig{
		{Enabled: true, Days: nil, Start: "03:00", DurationMinutes: 60},
		{Enabled: true, Days: []int{1}, Start: "25:00", DurationMinutes: 60},
		{Enabled: true, Days: []int{1}, Start: "03:00", DurationMinutes: 2},
		{Enabled: true, Days: []int{7}, Start: "03:00", DurationMinutes: 60},
	} {
		if _, err := normalizeUpdateWindowConfig(invalid); err == nil {
			t.Fatalf("expected validation error for %+v", invalid)
		}
	}
}

func TestCronMatches(t *testing.T) {
	now := time.Date(2026, 12, 28, 3, 15, 0, 0, time.UTC) // Monday 03:15
	cases := []struct {
		expr string
		want bool
	}{
		{"* * * * *", true},
		{"15 3 * * *", true},
		{"15 3 * * 1", true},
		{"*/5 3 * * 1", true},
		{"0-20 3 * * 1", true},
		{"0,15,30 3 * * 1", true},
		{"0 3 * * *", false},
		{"15 4 * * *", false},
		{"15 3 * * 2", false},
		{"not a cron", false},
		{"*/0 * * * *", false},
	}
	for _, tc := range cases {
		if got := cronMatches(tc.expr, now); got != tc.want {
			t.Fatalf("cronMatches(%q) = %v, want %v", tc.expr, got, tc.want)
		}
	}
}

func TestUpdateWindowRBAC(t *testing.T) {
	// Reading the window is available to every authenticated role; writing it
	// stays admin-only through the settings_write permission.
	if ok, permission := authorize(RoleUser, "GET", "/api/settings/update-window"); !ok || permission != PermissionRead {
		t.Fatalf("user read = %v, %q", ok, permission)
	}
	if ok, permission := authorize(RoleViewer, "GET", "/api/settings/update-window"); !ok || permission != PermissionRead {
		t.Fatalf("viewer read = %v, %q", ok, permission)
	}
	if ok, permission := authorize(RoleUser, "PUT", "/api/settings/update-window"); ok || permission != PermissionSettingsWrite {
		t.Fatalf("user write = %v, %q", ok, permission)
	}
	if ok, _ := authorize(RoleAdmin, "PUT", "/api/settings/update-window"); !ok {
		t.Fatal("admin should be allowed to write the window")
	}
}
