package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/crypto"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

type fakeExportSender struct {
	responses map[string]string
}

func (f *fakeExportSender) SendCommand(_ int64, action string, _ any, _ time.Duration) (json.RawMessage, error) {
	resp, ok := f.responses[action]
	if !ok {
		return nil, fmt.Errorf("unexpected action %s", action)
	}
	return json.RawMessage(resp), nil
}

func newExportTestStore(t *testing.T) *store.Store {
	t.Helper()
	vault, err := crypto.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.NewStore(filepath.Join(t.TempDir(), "guard.db"), vault)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestCollectRemoteExportItems(t *testing.T) {
	st := newExportTestStore(t)
	sender := &fakeExportSender{responses: map[string]string{
		"stacks_list":     `[{"name":"searxng"}]`,
		"list_containers": `[{"id":"abc123","names":["/standalone"],"stack":""},{"id":"def456","names":["/web"],"stack":"searxng"}]`,
		"stack_compose":   `{"name":"searxng","yaml":"services:\n  web:\n    image: nginx:alpine\n","env":"SEARXNG_SECRET=abc\n","source":"filesystem"}`,
		"compose_get":     `{"service":"standalone","yaml":"services:\n  standalone:\n    image: alpine:3\n","env":"","source":"generated"}`,
	}}
	items, warnings, err := collectRemoteExportItems(
		httptest.NewRequest("GET", "/", nil), sender, st, newCriticalSettings(st),
		2, true, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %+v (warnings=%v)", items, warnings)
	}
	if items[0].Kind != "stack" || items[0].Name != "searxng" || items[0].Definition.Env == "" {
		t.Fatalf("unexpected stack item %+v", items[0])
	}
	if items[1].Kind != "container" || items[1].Name != "standalone" {
		t.Fatalf("unexpected container item %+v", items[1])
	}
}

func TestCollectRemoteExportItemsPartialSelection(t *testing.T) {
	st := newExportTestStore(t)
	sender := &fakeExportSender{responses: map[string]string{
		"stacks_list":     `[{"name":"searxng"},{"name":"arr"}]`,
		"list_containers": `[{"id":"abc123","names":["/standalone"],"stack":""}]`,
		"stack_compose":   `{"name":"searxng","yaml":"services: {}\n","env":"","source":"filesystem"}`,
		"compose_get":     `{"service":"standalone","yaml":"services: {}\n","env":"","source":"generated"}`,
	}}
	items, _, err := collectRemoteExportItems(
		httptest.NewRequest("GET", "/", nil), sender, st, newCriticalSettings(st),
		2, false, map[string]bool{"searxng": true}, map[string]bool{"abc123": true},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected selected stack and container, got %+v", items)
	}
	if items[0].Name != "searxng" || items[1].Name != "standalone" {
		t.Fatalf("unexpected selection %+v", items)
	}
}
