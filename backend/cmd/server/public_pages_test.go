package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
)

func newPublicTestMux(provider *oidc.Provider) *http.ServeMux {
	mux := http.NewServeMux()
	spa := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("SPA"))
	})
	registerPublicPages(mux, provider)
	mux.Handle("/", spa)
	return mux
}

func TestPublicPagesAreAnonymous(t *testing.T) {
	// oidc.NewFromEnv returns nil when OIDC is not configured.
	provider := oidc.NewFromEnv("")
	mux := newPublicTestMux(provider)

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

	// The root always serves the SPA (the login gate when OIDC is enabled).
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Body.String() != "SPA" {
		t.Fatalf("root should serve the SPA, got %q", rec.Body.String())
	}

	// Non-root paths must still fall through to the SPA handler.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Body.String() != "SPA" {
		t.Fatalf("asset should fall through to the SPA handler, got %q", rec.Body.String())
	}

	// robots.txt and sitemap.xml stay public for crawlers.
	for _, path := range []string{"/robots.txt", "/sitemap.xml"} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
	}
}

func TestPublicPagesWithOIDCEnabled(t *testing.T) {
	t.Setenv("OIDC_ISSUER", "https://issuer.example.test")
	t.Setenv("OIDC_CLIENT_ID", "guard-client")
	provider := oidc.NewFromEnv("test-master-key")
	if !provider.Enabled() {
		t.Fatal("provider should be enabled")
	}
	mux := newPublicTestMux(provider)

	// The root is the login gate (SPA), not a server-rendered landing.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Body.String() != "SPA" {
		t.Fatalf("root should serve the SPA login gate, got %q", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/privacy", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/auth/login") {
		t.Fatalf("privacy page should be public and offer a login link")
	}
}

func TestPublicPagesUseRequestOriginAndContact(t *testing.T) {
	t.Setenv("GUARD_CONTACT_EMAIL", "privacy@example.org")
	provider := oidc.NewFromEnv("")
	mux := newPublicTestMux(provider)
	req := httptest.NewRequest(http.MethodGet, "/privacy", nil)
	req.Host = "guard.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, "https://guard.example.com") {
		t.Fatalf("privacy page should use the request origin")
	}
	if !strings.Contains(body, "privacy@example.org") {
		t.Fatalf("privacy page should use GUARD_CONTACT_EMAIL")
	}
}
