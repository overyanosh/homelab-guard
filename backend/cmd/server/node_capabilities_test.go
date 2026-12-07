package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNodeCapabilityMiddlewareBlocksDockerForLinuxAgent(t *testing.T) {
	st := newExportTestStore(t)
	node, err := st.CreateAgentNodeKind("linux-01", "linux")
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := nodeCapabilityMiddleware(next, st)
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/nodes/%d/containers", node.ID), nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	if _, err := st.UpdateAgentCapabilities(node.ID, []string{"ssh", "docker"}); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after enabling docker, got %d", rec.Code)
	}
}
