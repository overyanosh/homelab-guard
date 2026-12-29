package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/events"
	"github.com/overyanosh/homelab-guard/backend/internal/crypto"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
)

func newEventTestStore(t *testing.T) *store.Store {
	t.Helper()
	vault, err := crypto.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	st, err := store.NewStore(filepath.Join(t.TempDir(), "guard.db"), vault)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return st
}

func TestDockerEventToStore(t *testing.T) {
	base := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		action    events.Action
		wantKind  string
		wantOK    bool
		wantState string
	}{
		{"create", eventContainerCreate, true, ""},
		{"start", eventContainerStart, true, ""},
		{"die", eventContainerDie, true, "137"},
		{"destroy", eventContainerGone, true, ""},
		{"health_status: healthy", eventContainerHealth, true, "healthy"},
		{"exec_start: sh", "", false, ""},
	}
	for _, tc := range cases {
		msg := events.Message{
			Type:     events.ContainerEventType,
			Action:   tc.action,
			TimeNano: base.UnixNano(),
			Actor: events.Actor{
				Attributes: map[string]string{
					"name":     "/sonarr",
					"image":    "lscr.io/linuxserver/sonarr",
					"exitCode": "137",
				},
			},
		}
		event, ok := dockerEventToStore(msg, "NAS")
		if ok != tc.wantOK {
			t.Fatalf("%s: ok = %v, want %v", tc.action, ok, tc.wantOK)
		}
		if !ok {
			continue
		}
		if event.Kind != tc.wantKind {
			t.Fatalf("%s: kind = %q, want %q", tc.action, event.Kind, tc.wantKind)
		}
		if event.Container != "sonarr" {
			t.Fatalf("%s: container = %q", tc.action, event.Container)
		}
		if event.Status != tc.wantState {
			t.Fatalf("%s: status = %q, want %q", tc.action, event.Status, tc.wantState)
		}
		if event.Node != "NAS" || event.Source != "docker" {
			t.Fatalf("%s: unexpected event %+v", tc.action, event)
		}
	}
}

func TestEventsHandlerFilters(t *testing.T) {
	st := newEventTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for _, event := range []store.Event{
		{Node: "NAS", Kind: "container.start", Container: "sonarr", Source: "docker", At: now.Add(-time.Minute)},
		{Node: "node-b", Kind: "container.create", Container: "immich", Source: "docker", At: now},
	} {
		if err := st.AddEvent(ctx, event); err != nil {
			t.Fatalf("add: %v", err)
		}
	}

	mux := http.NewServeMux()
	registerEventRoutes(mux, st)
	req := httptest.NewRequest(http.MethodGet, "/api/events?node=NAS", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var payload struct {
		Events []store.Event `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Events) != 1 || payload.Events[0].Container != "sonarr" {
		t.Fatalf("events = %+v", payload.Events)
	}
}

func TestAuditMiddlewareRecordsAPIMutation(t *testing.T) {
	st := newEventTestStore(t)
	handler := auditLogMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}), nil, st)

	req := httptest.NewRequest(http.MethodPost, "/api/docker/containers/abc/start", nil)
	req.RemoteAddr = "203.0.113.5:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	eventsList, err := st.ListEvents(context.Background(), store.EventFilter{Kind: eventAPIMutation})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(eventsList) != 1 {
		t.Fatalf("api mutation events = %d, want 1", len(eventsList))
	}
	event := eventsList[0]
	if event.Status != "202" || event.Source != "api" || event.Actor != string(RoleViewer) {
		t.Fatalf("unexpected event %+v", event)
	}
	if !strings.Contains(event.Message, "/api/docker/containers/abc/start") {
		t.Fatalf("message = %q", event.Message)
	}
}

func TestRecordUpdateOutcomeKeepsDiagnostics(t *testing.T) {
	st := newEventTestStore(t)
	result := &updater.UpdateResult{
		ContainerName: "sonarr",
		Image:         "lscr.io/linuxserver/sonarr:latest",
		Status:        "test-failed",
		Message:       "healthcheck did not pass",
		Logs:          "starting sonarr\nmissing /config",
		AIDiagnosis:   "mount /config and retry",
	}
	recordUpdateOutcome(st, "NAS", "admin@example.com", "api", "abc123", "", result, nil)
	recordUpdateOutcome(st, "NAS", "admin@example.com", "api", "immich", "", nil, errors.New("image pull failed: denied"))

	eventsList, err := st.ListEvents(context.Background(), store.EventFilter{Kind: eventContainerUpdate, Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(eventsList) != 2 {
		t.Fatalf("events = %d, want 2", len(eventsList))
	}
	hard := eventsList[0]
	if hard.Container != "immich" || hard.Status != "error" || !strings.Contains(hard.Message, "pull failed") {
		t.Fatalf("hard error event = %+v", hard)
	}
	soft := eventsList[1]
	if soft.Container != "sonarr" || soft.Status != "test-failed" {
		t.Fatalf("soft failure event = %+v", soft)
	}
	if !strings.Contains(soft.Details, "missing /config") || !strings.Contains(soft.Details, "mount /config") {
		t.Fatalf("details lost logs or diagnosis: %q", soft.Details)
	}
}

func TestAIListUpdateEventsFiltersFailures(t *testing.T) {
	st := newEventTestStore(t)
	ctx := context.Background()
	for _, event := range []store.Event{
		{Node: "NAS", Kind: eventContainerUpdate, Container: "sonarr", Status: "promoted", Source: "api"},
		{Node: "NAS", Kind: eventContainerUpdate, Container: "immich", Status: "rolled-back", Message: "unhealthy", Details: "logs", Source: "api"},
	} {
		if err := st.AddEvent(ctx, event); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	console := &aiConsole{db: st, localNode: "NAS"}
	tool, ok := console.findTool("list_update_events")
	if !ok {
		t.Fatal("list_update_events tool missing")
	}
	raw, err := tool.Run(ctx, map[string]any{"node": "local", "limit": float64(10)})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	items, ok := raw.([]map[string]any)
	if !ok {
		t.Fatalf("unexpected result type %T", raw)
	}
	if len(items) != 1 || items[0]["container"] != "immich" {
		t.Fatalf("failures = %+v", items)
	}
	withSuccess, err := tool.Run(ctx, map[string]any{"node": "local", "failures_only": false})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if all := withSuccess.([]map[string]any); len(all) != 2 {
		t.Fatalf("all events = %d, want 2", len(all))
	}
}

func TestRecordComposeAndStackOutcomes(t *testing.T) {
	st := newEventTestStore(t)
	ctx := context.Background()
	apply := &updater.ApplyResult{
		ContainerName: "sonarr",
		Image:         "lscr.io/linuxserver/sonarr:latest",
		Status:        "rolled-back",
		Message:       "new container unhealthy",
		Logs:          "healthcheck failed",
		AIDiagnosis:   "check /config permissions",
	}
	recordComposeOutcome(st, "NAS", "admin@example.com", "api", "sonarr", apply, nil)
	recordComposeOutcome(st, "node-b", "admin@example.com", "api", "immich", nil, errors.New("compose rejected by agent"))
	recordStackOutcome(st, "NAS", "admin@example.com", "api", "media", []updater.StackServiceResult{
		{Service: "sonarr", ContainerName: "sonarr", Status: "failed", Message: "port conflict", Logs: "bind: address already in use"},
	}, nil)

	compose, err := st.ListEvents(ctx, store.EventFilter{Kinds: []string{eventComposeApply}})
	if err != nil {
		t.Fatalf("list compose: %v", err)
	}
	if len(compose) != 2 {
		t.Fatalf("compose events = %d, want 2", len(compose))
	}
	if compose[1].Status != "rolled-back" || !strings.Contains(compose[1].Details, "healthcheck failed") {
		t.Fatalf("compose result lost details: %+v", compose[1])
	}
	if compose[0].Status != "error" || !strings.Contains(compose[0].Message, "rejected") {
		t.Fatalf("compose error = %+v", compose[0])
	}

	stack, err := st.ListEvents(ctx, store.EventFilter{Kinds: []string{eventStackDeploy}})
	if err != nil {
		t.Fatalf("list stack: %v", err)
	}
	if len(stack) != 1 || stack[0].Status != "failed" || !strings.Contains(stack[0].Details, "address already in use") {
		t.Fatalf("stack events = %+v", stack)
	}
}

func TestAgentEventFrameRoundTrip(t *testing.T) {
	original := events.Message{
		Type:     events.ContainerEventType,
		Action:   "die",
		TimeNano: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC).UnixNano(),
		Actor: events.Actor{
			ID:         "abc",
			Attributes: map[string]string{"name": "/immich", "image": "ghcr.io/immich-app/immich", "exitCode": "137"},
		},
	}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded events.Message
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	event, ok := dockerEventToStore(decoded, "node-b")
	if !ok {
		t.Fatal("event must be kept")
	}
	if event.Node != "node-b" || event.Container != "immich" || event.Status != "137" || event.Kind != eventContainerDie {
		t.Fatalf("unexpected event %+v", event)
	}
}

func TestParseEventLimit(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{"", 0},
		{"abc", 0},
		{"-1", 0},
		{"0", 0},
		{"250", 250},
		{"500", 500},
		{"999999999999999999999999", 0},
	}
	for _, tc := range cases {
		if got := parseEventLimit(tc.raw); got != tc.want {
			t.Fatalf("parseEventLimit(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}
