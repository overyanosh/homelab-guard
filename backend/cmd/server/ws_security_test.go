package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBrowserWSOriginValidation(t *testing.T) {
	t.Setenv("GUARD_PUBLIC_URL", "")
	t.Setenv("GUARD_ALLOWED_ORIGINS", "")

	newReq := func(origin string) *http.Request {
		t.Helper()
		req := httptest.NewRequest("GET", "http://guard.example.com/ws/ssh/1", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		return req
	}

	if !checkBrowserWSOrigin(newReq("http://guard.example.com")) {
		t.Fatal("same-origin browser WebSocket should be accepted")
	}
	if checkBrowserWSOrigin(newReq("https://evil.example")) {
		t.Fatal("cross-origin browser WebSocket was accepted")
	}
	if checkBrowserWSOrigin(newReq("")) {
		t.Fatal("browser WebSocket without Origin was accepted")
	}
	if checkBrowserWSOrigin(newReq("null")) {
		t.Fatal("opaque Origin was accepted")
	}
	if checkBrowserWSOrigin(newReq("http://guard.example.com/path")) {
		t.Fatal("Origin with a path was accepted")
	}

	proxied := httptest.NewRequest("GET", "http://homelab-guard:9015/ws/ssh/1", nil)
	proxied.Header.Set("Origin", "https://guard.example.com")
	proxied.Header.Set("X-Forwarded-Host", "guard.example.com")
	proxied.Header.Set("X-Forwarded-Proto", "https")
	if !checkBrowserWSOrigin(proxied) {
		t.Fatal("origin reconstructed from reverse-proxy headers should be accepted")
	}

	t.Setenv("GUARD_PUBLIC_URL", "https://public.example.com")
	publicReq := httptest.NewRequest("GET", "http://homelab-guard:9015/ws/ssh/1", nil)
	publicReq.Header.Set("Origin", "https://public.example.com")
	if !checkBrowserWSOrigin(publicReq) {
		t.Fatal("GUARD_PUBLIC_URL origin should be accepted")
	}

	t.Setenv("GUARD_ALLOWED_ORIGINS", "https://admin.example.com, http://localhost:5173")
	allowed := httptest.NewRequest("GET", "http://homelab-guard:9015/ws/exec/local/abc", nil)
	allowed.Header.Set("Origin", "http://localhost:5173")
	if !checkBrowserWSOrigin(allowed) {
		t.Fatal("GUARD_ALLOWED_ORIGINS origin should be accepted")
	}
}

func TestAgentWSOriginValidation(t *testing.T) {
	t.Setenv("GUARD_PUBLIC_URL", "")
	t.Setenv("GUARD_ALLOWED_ORIGINS", "")

	req := httptest.NewRequest("GET", "http://guard.example.com/ws/agent", nil)
	if !checkAgentWSOrigin(req) {
		t.Fatal("agent without Origin header should be accepted")
	}
	req.Header.Set("Origin", "https://evil.example")
	if checkAgentWSOrigin(req) {
		t.Fatal("agent with cross-origin Origin header was accepted")
	}
	req.Header.Set("Origin", "http://guard.example.com")
	if !checkAgentWSOrigin(req) {
		t.Fatal("agent with same-origin Origin header should be accepted")
	}
}
