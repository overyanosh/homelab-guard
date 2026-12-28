package web

import (
	"crypto/rand"
	"embed"
	"encoding/base64"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

var assetRe = regexp.MustCompile(`(?:src|href)="(/assets/[^"]+\.js)"`)

// CurrentAsset returns the JS bundle referenced by the embedded index.html
// (e.g. "index-BC7HJvnI.js"). It lets the UI detect that it is running an
// outdated bundle after a deployment.
func CurrentAsset() string {
	b, err := fs.ReadFile(distFS, "dist/index.html")
	if err != nil {
		return ""
	}
	m := assetRe.FindSubmatch(b)
	if len(m) != 2 {
		return ""
	}
	full := string(m[1])
	if i := strings.LastIndexByte(full, '/'); i >= 0 {
		return full[i+1:]
	}
	return full
}

// indexHTML is the shell served for / and every client-side route. It is kept
// in memory so the inline theme bootstrap can receive a per-response nonce.
var indexHTML = func() []byte {
	b, err := fs.ReadFile(distFS, "dist/index.html")
	if err != nil {
		panic(err)
	}
	return b
}()

func cspNonce() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawStdEncoding.EncodeToString(buf)
}

// SPAHandler serves the embedded frontend. Hashed assets are cached forever
// (their name changes on every build) while index.html must always be
// revalidated, otherwise browsers keep loading an outdated bundle.
func SPAHandler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path != "/" {
			if _, err := fs.Stat(sub, strings.TrimPrefix(path, "/")); err != nil {
				path = "/"
				r.URL.Path = "/"
			}
		}

		if strings.HasPrefix(path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			// index.html (and SPA fallback): never serve a stale shell.
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
		}

		if path == "/" || path == "/index.html" {
			serveIndex(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

// serveIndex serves the SPA shell with a nonce-based CSP. The only inline
// script is the theme bootstrap in index.html; without a nonce the strict
// script-src policy set by the HTTP middleware would block it.
func serveIndex(w http.ResponseWriter, r *http.Request) {
	nonce := cspNonce()
	html := indexHTML
	if nonce != "" {
		html = []byte(strings.Replace(string(indexHTML), "<script>", `<script nonce="`+nonce+`">`, 1))
		w.Header().Set("Content-Security-Policy", "default-src 'self'; "+
			"img-src 'self' data:; "+
			"style-src 'self' 'unsafe-inline'; "+
			"script-src 'self' 'nonce-"+nonce+"'; "+
			"connect-src 'self' ws: wss:; "+
			"font-src 'self' data:; "+
			"object-src 'none'; "+
			"base-uri 'self'; "+
			"form-action 'self'; "+
			"frame-ancestors 'none'")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(html)
}
