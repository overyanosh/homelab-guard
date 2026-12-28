package main

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBodyLimitRejectsOversizedContentLength(t *testing.T) {
	var called bool
	h := bodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader("{}"))
	req.ContentLength = maxAIBody + 1
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if called {
		t.Fatal("handler must not run on an oversized body")
	}
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestBodyLimitUpgradesDecodeFailure(t *testing.T) {
	h := bodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		http.Error(w, "invalid request", http.StatusBadRequest)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/docker/compose/validate", strings.NewReader(strings.Repeat("a", int(maxComposeBody)+1)))
	req.ContentLength = -1
	req.TransferEncoding = []string{"chunked"}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413 (body: %q)", rec.Code, rec.Body.String())
	}
}

func TestBodyLimitLeavesGetAlone(t *testing.T) {
	h := bodyLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/docker/containers", nil)
	req.ContentLength = 1 << 30
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestMutationGuardRejectsCrossOrigin(t *testing.T) {
	h := mutationGuardMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/docker/containers/abc/start", nil)
	req.Host = "guard.example.com"
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestMutationGuardAcceptsSameOriginJSON(t *testing.T) {
	h := mutationGuardMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/docker/containers/abc/start", strings.NewReader(`{"x":1}`))
	req.Host = "guard.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Origin", "https://guard.example.com")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body: %q)", rec.Code, rec.Body.String())
	}
}

func TestMutationGuardRequiresJSONBody(t *testing.T) {
	h := mutationGuardMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPut, "/api/settings/update-window", strings.NewReader("x=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want 415", rec.Code)
	}
}

func TestMutationGuardRejectsCrossSiteFetchMetadata(t *testing.T) {
	h := mutationGuardMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodDelete, "/api/ssh/hosts/1", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestRateLimiterBurstThenDeny(t *testing.T) {
	l := newRateLimiter(1, 2)
	if ok, _ := l.Allow("ip:1.2.3.4"); !ok {
		t.Fatal("first call must be allowed")
	}
	if ok, _ := l.Allow("ip:1.2.3.4"); !ok {
		t.Fatal("second call must be allowed (burst)")
	}
	if ok, _ := l.Allow("ip:1.2.3.4"); ok {
		t.Fatal("third immediate call must be denied")
	}
	if ok, _ := l.Allow("ip:5.6.7.8"); !ok {
		t.Fatal("another key must have its own bucket")
	}
}

func TestRateLimitMiddlewareReturns429(t *testing.T) {
	old := rateLimitDisabled
	rateLimitDisabled = false
	defer func() { rateLimitDisabled = old }()
	oldLimiter := aiRateLimiter
	aiRateLimiter = newRateLimiter(1, 0)
	defer func() { aiRateLimiter = oldLimiter }()

	h := rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), nil)
	req := httptest.NewRequest(http.MethodPost, "/api/ai/chat", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 must include Retry-After")
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := securityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	for _, name := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Strict-Transport-Security"} {
		if rec.Header().Get(name) == "" {
			t.Fatalf("missing header %s", name)
		}
	}
}

func TestSanitizeLogValue(t *testing.T) {
	got := sanitizeLogValue("GET /api\nforged log line\r\x00")
	if strings.ContainsAny(got, "\n\r\x00") {
		t.Fatalf("control characters survived: %q", got)
	}
	if strings.Contains(got, "forged") && !strings.Contains(got, " forged") {
		t.Fatalf("expected newline to become a space: %q", got)
	}
}

func TestWriteUpstreamErrorHidesDetail(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/docker/stacks", nil)
	writeUpstreamError(rec, req, errors.New("dial unix /var/run/docker.sock: permission denied"))

	body := rec.Body.String()
	if strings.Contains(body, "docker.sock") {
		t.Fatalf("internal detail leaked: %s", body)
	}
	if !strings.Contains(body, "request_id") {
		t.Fatalf("missing correlation id: %s", body)
	}
	if !strings.Contains(logs.String(), "docker.sock") {
		t.Fatal("full error must be logged server-side")
	}
}

func TestStatusWriterRecordsStatus(t *testing.T) {
	sw := &statusWriter{ResponseWriter: httptest.NewRecorder()}
	sw.WriteHeader(http.StatusTeapot)
	if sw.status != http.StatusTeapot {
		t.Fatalf("status = %d", sw.status)
	}
	sw.WriteHeader(http.StatusOK)
	if sw.status != http.StatusTeapot {
		t.Fatalf("status overwritten: %d", sw.status)
	}
}

func TestRequestOriginRejectsInjectedHost(t *testing.T) {
	t.Setenv("GUARD_PUBLIC_URL", "")
	req := httptest.NewRequest(http.MethodGet, "http://guard.example.com/robots.txt", nil)
	req.Host = "guard.example.com"
	req.Header.Set("X-Forwarded-Host", "evil.example\r\nSet-Cookie: x=y")
	if got := requestOrigin(req); strings.ContainsAny(got, "\r\n") {
		t.Fatalf("control characters in origin: %q", got)
	}
}

func TestRequestOriginPrefersPublicURL(t *testing.T) {
	t.Setenv("GUARD_PUBLIC_URL", "https://guard.example.com")
	req := httptest.NewRequest(http.MethodGet, "http://internal/robots.txt", nil)
	req.Host = "internal"
	if got := requestOrigin(req); got != "https://guard.example.com" {
		t.Fatalf("origin = %q", got)
	}
}

// TestHardenedChainOrder wires the same order as main() and checks that the
// guards run before the handler without an OIDC provider (viewer mode).
func TestHardenedChainOrder(t *testing.T) {
	mux := http.NewServeMux()
	var reached bool
	mux.HandleFunc("POST /api/docker/containers/{id}/start", func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusAccepted)
	})
	handler := rbacMiddleware(mux, nil)
	handler = bodyLimitMiddleware(handler)
	handler = mutationGuardMiddleware(handler)
	handler = auditLogMiddleware(handler, nil, nil)
	handler = authMiddleware(handler, nil)
	handler = rateLimitMiddleware(handler, nil)
	handler = securityHeadersMiddleware(handler)

	req := httptest.NewRequest(http.MethodPost, "/api/docker/containers/abc/start", nil)
	req.RemoteAddr = "198.51.100.10:5555"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if reached {
		t.Fatal("viewer must not reach the handler")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body: %q)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("security headers must be applied on error responses too")
	}
}
