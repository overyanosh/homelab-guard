package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/events"
	"github.com/overyanosh/homelab-guard/backend/internal/crypto"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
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
		{Node: "Dockerbay", Kind: "container.create", Container: "immich", Source: "docker", At: now},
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
