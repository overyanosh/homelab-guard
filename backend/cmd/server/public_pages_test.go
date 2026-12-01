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
	registerPublicPages(mux, provider, spa)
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

	// With OIDC disabled the root keeps serving the console.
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

	// robots.txt and sitemap.xml stay public for crawlers.
	for _, path := range []string{"/robots.txt", "/sitemap.xml"} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
	}
}

func TestPublicHomeWithoutSession(t *testing.T) {
	t.Setenv("OIDC_ISSUER", "https://issuer.example.test")
	t.Setenv("OIDC_CLIENT_ID", "guard-client")
	provider := oidc.NewFromEnv("test-master-key")
	if !provider.Enabled() {
		t.Fatal("provider should be enabled")
	}
	mux := newPublicTestMux(provider)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{"À quoi sert Homelab Guard ?", "Se connecter", "/privacy", "/terms"} {
		if !strings.Contains(body, want) {
			t.Fatalf("home page missing %q", want)
		}
	}

	// A valid session gets the console, not the public landing.
	issue := httptest.NewRecorder()
	provider.IssueSession(issue, httptest.NewRequest(http.MethodGet, "/", nil), &oidc.Claims{
		Sub:   "user-1",
		Email: "user@example.test",
		Name:  "User",
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range issue.Result().Cookies() {
		req.AddCookie(cookie)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Body.String() != "SPA" {
		t.Fatalf("authenticated root should serve the SPA, got %q", rec.Body.String())
	}
}
