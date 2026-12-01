package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
)

func TestPublicPagesAreAnonymous(t *testing.T) {
	mux := http.NewServeMux()
	provider := oidc.NewFromEnv("")
	spa := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("SPA"))
	})
	registerPublicPages(mux, provider)
	mux.Handle("/", spa)

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/privacy", "Politique de confidentialité"},
		{"/terms", "Conditions d’utilisation"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s: missing %q", tc.path, tc.want)
		}
	}

	// The root always serves the SPA (login page when unauthenticated).
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Body.String() != "SPA" {
		t.Fatalf("root should serve the SPA when OIDC is disabled, got %q", rec.Body.String())
	}

	// Non-root paths must still fall through to the SPA handler.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Body.String() != "SPA" {
		t.Fatalf("asset should fall through to the SPA handler, got %q", rec.Body.String())
	}
}
