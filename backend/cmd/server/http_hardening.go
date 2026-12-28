package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"golang.org/x/time/rate"
)

// Request body limits, per endpoint family. They bound JSON decoding and YAML
// parsing so an authenticated caller cannot turn a large upload into memory or
// CPU exhaustion. Compose payloads are the only documents that legitimately
// grow beyond a megabyte.
const (
	maxJSONBody    int64 = 1 << 20 // 1 MiB
	maxComposeBody int64 = 4 << 20 // 4 MiB
	maxAIBody      int64 = 2 << 20 // 2 MiB
	maxImportBody  int64 = 8 << 20 // 8 MiB
)

func requestBodyLimit(path string) int64 {
	switch {
	case strings.Contains(path, "/compose"), strings.Contains(path, "/stacks"):
		return maxComposeBody
	case strings.HasPrefix(path, "/api/ai/"):
		return maxAIBody
	case strings.Contains(path, "/config/"):
		return maxImportBody
	default:
		return maxJSONBody
	}
}

func isMutation(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// limitedBody flags the exact moment the size limit is exceeded so the response
// writer can turn a handler's generic 400 ("invalid request") into a 413.
type limitedBody struct {
	io.ReadCloser
	hit *bool
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		*b.hit = true
	}
	return n, err
}

type bodyLimitWriter struct {
	http.ResponseWriter
	hit         *bool
	wroteHeader bool
	upgraded    bool
}

func (w *bodyLimitWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	if *w.hit && code >= 400 && code < 500 {
		w.upgraded = true
		w.ResponseWriter.Header().Set("Content-Type", "application/json")
		w.ResponseWriter.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = io.WriteString(w.ResponseWriter, "{\"error\":\"request body too large\"}\n")
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *bodyLimitWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.upgraded {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

// bodyLimitMiddleware bounds the size of mutation request bodies. It is applied
// before authentication so oversized payloads never reach a decoder, but the
// limit depends only on the path family, never on the caller.
func bodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isMutation(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		limit := requestBodyLimit(r.URL.Path)
		if r.ContentLength > limit {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body too large"})
			return
		}
		hit := false
		r.Body = &limitedBody{ReadCloser: http.MaxBytesReader(w, r.Body, limit), hit: &hit}
		next.ServeHTTP(&bodyLimitWriter{ResponseWriter: w, hit: &hit}, r)
	})
}

const defaultContentSecurityPolicy = "default-src 'self'; " +
	"img-src 'self' data:; " +
	"style-src 'self' 'unsafe-inline'; " +
	"script-src 'self'; " +
	"connect-src 'self' ws: wss:; " +
	"font-src 'self' data:; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
}

// securityHeadersMiddleware adds the browser protections Homelab Guard can
// enforce itself, without depending on the reverse proxy. Handlers may override
// the CSP when they need a per-response nonce (see web.SPAHandler).
func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", defaultContentSecurityPolicy)
		if isHTTPSRequest(r) {
			h.Set("Strict-Transport-Security", "max-age=15552000")
		}
		next.ServeHTTP(w, r)
	})
}

// mutationGuardMiddleware rejects cross-site mutations and non-JSON bodies.
// SameSite=Lax already blocks most cross-site POSTs; this closes the gap for a
// compromised sibling subdomain and for clients that skip the JSON content type.
func mutationGuardMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isMutation(r.Method) || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !wsOriginAllowed(r, origin) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-origin request rejected"})
				return
			}
		} else if site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); site != "" &&
			site != "same-origin" && site != "none" {
			// Origin is the primary signal and honours GUARD_ALLOWED_ORIGINS.
			// Sec-Fetch-Site only covers clients/proxies that strip Origin.
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-site request rejected"})
			return
		}
		if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
			contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
			if !strings.HasPrefix(contentType, "application/json") {
				writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "application/json required"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP returns the best-effort caller address. Guard is meant to run behind
// a reverse proxy, so the first X-Forwarded-For hop is used when present; the
// proxy must overwrite that header rather than forward client-supplied values.
func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); forwarded != "" {
		if net.ParseIP(forwarded) != nil {
			return forwarded
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func requestIdentity(provider *oidc.Provider, r *http.Request) string {
	if provider != nil && provider.Enabled() {
		if sess, ok := provider.SessionFromRequest(r); ok && sess.Email != "" {
			return "user:" + sess.Email
		}
	}
	return "ip:" + clientIP(r)
}

// rateLimiter is a bounded in-memory token bucket keyed by caller identity. It
// has no external dependency and is deliberately per-process: the goal is to
// stop a single caller from hammering the IdP, an AI provider or a registry.
type rateLimiter struct {
	mu        sync.Mutex
	entries   map[string]*rateEntry
	limit     rate.Limit
	burst     int
	ttl       time.Duration
	lastSweep time.Time
}

type rateEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newRateLimiter(perMinute, burst int) *rateLimiter {
	return &rateLimiter{
		entries:   map[string]*rateEntry{},
		limit:     rate.Limit(float64(perMinute) / 60.0),
		burst:     burst,
		ttl:       30 * time.Minute,
		lastSweep: time.Now(),
	}
}

func (l *rateLimiter) Allow(key string) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) > 10*time.Minute {
		for k, e := range l.entries {
			if now.Sub(e.lastSeen) > l.ttl {
				delete(l.entries, k)
			}
		}
		l.lastSweep = now
	}
	e, ok := l.entries[key]
	if !ok {
		e = &rateEntry{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.entries[key] = e
	}
	e.lastSeen = now
	if e.limiter.Allow() {
		return true, 0
	}
	return false, time.Second
}

var (
	rateLimitDisabled = strings.EqualFold(strings.TrimSpace(os.Getenv("GUARD_RATE_LIMIT")), "off")
	// Login/callback and agent enrollment are per-IP: they happen before (or
	// without) a session.
	authRateLimiter   = newRateLimiter(30, 10)
	agentRateLimiter  = newRateLimiter(60, 20)
	aiRateLimiter     = newRateLimiter(12, 6)
	updateRateLimiter = newRateLimiter(60, 15)
)

// rateLimitMiddleware throttles the endpoints that trigger external work. Every
// other route is left untouched so normal navigation stays unaffected.
func rateLimitMiddleware(next http.Handler, provider *oidc.Provider) http.Handler {
	if rateLimitDisabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var limiter *rateLimiter
		var key string
		switch {
		case r.URL.Path == "/auth/login" || r.URL.Path == "/auth/callback":
			limiter, key = authRateLimiter, "ip:"+clientIP(r)
		case r.URL.Path == "/ws/agent":
			limiter, key = agentRateLimiter, "ip:"+clientIP(r)
		case r.Method == http.MethodPost && (r.URL.Path == "/api/ai/generate-compose" || r.URL.Path == "/api/ai/chat"):
			limiter, key = aiRateLimiter, requestIdentity(provider, r)
		case r.Method == http.MethodPost && r.URL.Path == "/api/docker/images/check-update":
			limiter, key = updateRateLimiter, requestIdentity(provider, r)
		}
		if limiter != nil {
			ok, retryAfter := limiter.Allow(key)
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many requests"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// statusWriter records the response status for the audit log.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

// auditLogMiddleware emits one structured line per successful or failed API
// mutation: who acted, on what, and the outcome. Read-only traffic is excluded.
func auditLogMiddleware(next http.Handler, provider *oidc.Provider, db *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isMutation(r.Method) || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		// #nosec G706 -- structured audit line; user and path are sanitized
		role := roleForRequest(provider, r)
		actor := identityEmail(provider, r)
		if actor == "" {
			actor = string(role)
		}
		// #nosec G706 -- structured audit line; user and path are sanitized
		log.Printf("audit: role=%s user=%q method=%s path=%q status=%d duration=%s ip=%s",
			role,
			sanitizeLogValue(actor),
			r.Method,
			sanitizeLogValue(r.URL.Path),
			status,
			time.Since(start).Round(time.Millisecond),
			clientIP(r),
		)
		if db != nil {
			event := store.Event{
				Kind:    eventAPIMutation,
				Status:  strconv.Itoa(status),
				Actor:   actor,
				Source:  "api",
				Message: r.Method + " " + sanitizeLogValue(r.URL.Path),
			}
			eventCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if err := db.AddEvent(eventCtx, event); err != nil {
				log.Printf("events: store api mutation: %v", err)
			}
			cancel()
		}
	})
}

func identityEmail(provider *oidc.Provider, r *http.Request) string {
	if provider == nil || !provider.Enabled() {
		return ""
	}
	if sess, ok := provider.SessionFromRequest(r); ok {
		return sess.Email
	}
	return ""
}

// sanitizeLogValue strips control characters that would let a request forge
// extra log lines, and bounds the length of the logged value.
func sanitizeLogValue(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
		if b.Len() >= 512 {
			break
		}
	}
	return b.String()
}

func newRequestID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

// writeUpstreamError hides internal and upstream details from the client while
// keeping the full error in the server log under a correlation id.
func writeUpstreamError(w http.ResponseWriter, r *http.Request, err error) {
	id := newRequestID()
	// #nosec G706 -- correlation log; path is sanitized
	log.Printf("request failed: id=%s method=%s path=%q: %v", id, r.Method, sanitizeLogValue(r.URL.Path), err)
	writeJSON(w, http.StatusBadGateway, map[string]string{
		"error":      "upstream request failed",
		"request_id": id,
	})
}

// writeServerError is the 500 counterpart of writeUpstreamError.
func writeServerError(w http.ResponseWriter, r *http.Request, err error) {
	id := newRequestID()
	// #nosec G706 -- correlation log; path is sanitized
	log.Printf("request failed: id=%s method=%s path=%q: %v", id, r.Method, sanitizeLogValue(r.URL.Path), err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{
		"error":      "internal error",
		"request_id": id,
	})
}
