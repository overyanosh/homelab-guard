package store

import (
	"context"
	"testing"
	"time"
)

func TestEventJournalLifecycle(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

	events := []Event{
		{Node: "NAS", Kind: "container.start", Container: "sonarr", Image: "lscr.io/linuxserver/sonarr", Source: "docker", At: base},
		{Node: "NAS", Kind: "container.die", Container: "sonarr", Status: "137", Source: "docker", Details: "exit logs", At: base.Add(time.Minute)},
		{Node: "Dockerbay", Kind: "container.create", Container: "immich", Source: "docker", At: base.Add(2 * time.Minute)},
	}
	for _, event := range events {
		if err := st.AddEvent(ctx, event); err != nil {
			t.Fatalf("add event: %v", err)
		}
	}

	all, err := st.ListEvents(ctx, EventFilter{})
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("events = %d, want 3", len(all))
	}
	if all[0].Container != "immich" {
		t.Fatalf("events must be newest first, got %q", all[0].Container)
	}
	if all[0].CreatedAt == "" {
		t.Fatal("created_at must be filled")
	}
	if all[1].Details != "exit logs" {
		t.Fatalf("details = %q", all[1].Details)
	}

	byNode, err := st.ListEvents(ctx, EventFilter{Node: "NAS"})
	if err != nil || len(byNode) != 2 {
		t.Fatalf("node filter = %d events, err %v", len(byNode), err)
	}

	byKind, err := st.ListEvents(ctx, EventFilter{Kind: "container.create"})
	if err != nil || len(byKind) != 1 || byKind[0].Container != "immich" {
		t.Fatalf("kind filter = %+v, err %v", byKind, err)
	}

	byQuery, err := st.ListEvents(ctx, EventFilter{Query: "sonarr"})
	if err != nil || len(byQuery) != 2 {
		t.Fatalf("query filter = %d events, err %v", len(byQuery), err)
	}

	older, err := st.ListEvents(ctx, EventFilter{BeforeID: all[0].ID})
	if err != nil || len(older) != 2 {
		t.Fatalf("before filter = %d events, err %v", len(older), err)
	}

	removed, err := st.PruneEvents(ctx, base.Add(90*time.Second))
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if removed != 2 {
		t.Fatalf("pruned = %d, want 2", removed)
	}
	remaining, _ := st.ListEvents(ctx, EventFilter{})
	if len(remaining) != 1 || remaining[0].Container != "immich" {
		t.Fatalf("remaining = %+v", remaining)
	}
}

func TestAddEventRequiresKind(t *testing.T) {
	st := newTestStore(t)
	if err := st.AddEvent(context.Background(), Event{Container: "x"}); err == nil {
		t.Fatal("an event without kind must be rejected")
	}
}

func TestEventKindsFilter(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	for _, event := range []Event{
		{Node: "NAS", Kind: "container.update", Container: "a"},
		{Node: "NAS", Kind: "compose.apply", Container: "b"},
		{Node: "NAS", Kind: "stack.deploy", Container: "c"},
	} {
		if err := st.AddEvent(ctx, event); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	list, err := st.ListEvents(ctx, EventFilter{Kinds: []string{"container.update", "stack.deploy"}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("events = %d, want 2", len(list))
	}
}
