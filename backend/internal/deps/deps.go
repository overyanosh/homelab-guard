// Package deps extracts service dependency hints from container metadata.
//
// Docker networks are deliberately NOT used as a dependency source: a shared
// reverse-proxy network (for example "proxy") makes every service appear related
// to every other one. Dependencies must be declared (labels, Compose) or
// inferred from what a container actually references (environment endpoints,
// NPM upstreams).
package deps

import (
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

var hostnameRe = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9._-]*[a-zA-Z0-9])?$`)

var hostKeyHints = []string{
	"host", "url", "uri", "addr", "address", "endpoint", "server",
	"upstream", "gateway",
}

var ignoredHosts = map[string]bool{
	"localhost":                    true,
	"127.0.0.1":                    true,
	"0.0.0.0":                      true,
	"::1":                          true,
	"host.docker.internal":         true,
	"gateway.docker.internal":      true,
	"host.containers.internal":     true,
	"docker.for.mac.host.internal": true,
	"host.internal":                true,
}

// ServiceName returns the Compose/Guard service name of a container.
func ServiceName(labels map[string]string) string {
	if value := strings.TrimSpace(labels["guard.service"]); value != "" {
		return value
	}
	return strings.TrimSpace(labels["com.docker.compose.service"])
}

// ParseDependsOn parses the guard.depends_on label. Commas, semicolons and
// whitespace all act as separators; duplicates are removed.
func ParseDependsOn(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
	})
	seen := map[string]bool{}
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" || seen[strings.ToLower(field)] {
			continue
		}
		seen[strings.ToLower(field)] = true
		out = append(out, field)
	}
	return out
}

// EnvHosts extracts likely service hostnames from container environment
// variables. A value is kept when it carries a URL scheme, or when the variable
// itself names an address (host, url, server, endpoint, gateway, ...). Bare
// values of resource settings (POSTGRES_DB, DB_ENGINE, POSTGRES_USER, ...) are
// names or drivers, not hosts, and are ignored to avoid phantom edges.
func EnvHosts(env []string, selfNames []string) []string {
	self := map[string]bool{}
	for _, name := range selfNames {
		self[strings.ToLower(strings.TrimSpace(name))] = true
	}
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	add := func(host string) {
		host = strings.ToLower(strings.TrimSpace(host))
		host = strings.TrimSuffix(host, ".")
		if host == "" || len(host) > 253 || len(out) >= 20 {
			return
		}
		if ignoredHosts[host] || self[host] || seen[host] {
			return
		}
		if net.ParseIP(host) != nil || !hostnameRe.MatchString(host) {
			return
		}
		seen[host] = true
		out = append(out, host)
	}

	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if value == "" || portKey(key) {
			continue
		}
		// A bare token is only a hostname when the variable itself names an
		// address (DB_HOST, REDIS_URL, SMTP_SERVER). Resource settings such as
		// POSTGRES_DB=litellm or DB_ENGINE=postgres hold a database name or a
		// driver, not a reachable host. Values carrying a scheme are always
		// parsed, whatever the key.
		hasScheme := strings.Contains(value, "://")
		if !hasScheme && !hostKey(key) {
			continue
		}
		for _, token := range splitEnvValue(value) {
			add(hostFromToken(token))
		}
	}
	sort.Strings(out)
	return out
}

func hostKey(key string) bool {
	for _, hint := range hostKeyHints {
		if strings.Contains(key, hint) {
			return true
		}
	}
	return false
}

// portKey drops variables such as DB_PORT=5432: a port is not a hostname and
// "5432" would otherwise pass the hostname regexp.
func portKey(key string) bool {
	return key == "port" || strings.HasSuffix(key, "_port")
}

func splitEnvValue(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
	})
	if len(fields) == 0 {
		return []string{value}
	}
	return fields
}

func hostFromToken(token string) string {
	token = strings.Trim(strings.TrimSpace(token), `"'`)
	if token == "" {
		return ""
	}
	if strings.Contains(token, "://") {
		parsed, err := url.Parse(token)
		if err != nil {
			return ""
		}
		return parsed.Hostname()
	}
	// host:port and host/path
	if host, _, err := net.SplitHostPort(token); err == nil {
		return host
	}
	if idx := strings.IndexAny(token, "/?#"); idx >= 0 {
		token = token[:idx]
	}
	return token
}
