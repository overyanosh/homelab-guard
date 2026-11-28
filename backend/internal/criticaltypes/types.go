// Package criticaltypes defines the categories of services whose interruption
// has an infrastructure-wide blast radius (DNS, auth, reverse proxy, tunnel,
// the guard itself...). The list is user-editable and drives both automatic
// protection and label injection into compose definitions.
package criticaltypes

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Category is one configurable family of critical services.
type Category struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Enabled  bool     `json:"enabled"`
	Patterns []string `json:"patterns"`
}

// Config is persisted in the settings table.
type Config struct {
	Enabled      bool       `json:"enabled"`
	InjectLabels bool       `json:"inject_labels"`
	Categories   []Category `json:"categories"`
}

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Defaults returns the built-in categories. Patterns are matched
// case-insensitively against the image reference, container name and compose
// service name. A pattern containing '*' is used as a glob, otherwise it is a
// substring.
func Defaults() Config {
	return Config{
		Enabled:      true,
		InjectLabels: true,
		Categories: []Category{
			{
				ID:      "dns",
				Label:   "DNS",
				Enabled: true,
				Patterns: []string{
					"adguard", "adguardhome", "pihole", "pi-hole", "technitium",
					"coredns", "unbound", "powerdns", "dnsmasq", "bind9", "knot",
				},
			},
			{
				ID:      "auth",
				Label:   "Authentification",
				Enabled: true,
				Patterns: []string{
					"authelia", "authentik", "goauthentik", "keycloak", "lldap",
					"kanidm", "oauth2-proxy", "zitadel", "dexidp", "casdoor",
				},
			},
			{
				ID:      "proxy",
				Label:   "Proxy / reverse proxy",
				Enabled: true,
				Patterns: []string{
					"nginx-proxy-manager", "nginxproxymanager", "traefik", "caddy",
					"haproxy", "envoy", "swag", "nginx-proxy", "squid",
				},
			},
			{
				ID:       "cloudflared",
				Label:    "Cloudflare Tunnel",
				Enabled:  true,
				Patterns: []string{"cloudflared", "cloudflare/cloudflared"},
			},
			{
				ID:       "homelab-guard",
				Label:    "Homelab Guard",
				Enabled:  true,
				Patterns: []string{"homelab-guard"},
			},
		},
	}
}

// Parse decodes and normalises a stored JSON configuration.
func Parse(raw string) (Config, error) {
	var cfg Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.Normalize(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Normalize trims and de-duplicates patterns and validates identifiers.
func (c *Config) Normalize() error {
	if len(c.Categories) > 100 {
		return fmt.Errorf("trop de types critiques (maximum 100)")
	}
	seenIDs := map[string]bool{}
	for i := range c.Categories {
		cat := &c.Categories[i]
		cat.ID = strings.ToLower(strings.TrimSpace(cat.ID))
		cat.Label = strings.TrimSpace(cat.Label)
		if !idRe.MatchString(cat.ID) {
			return fmt.Errorf("identifiant de type invalide %q (lettres minuscules, chiffres et tirets)", cat.ID)
		}
		if seenIDs[cat.ID] {
			return fmt.Errorf("identifiant de type dupliqué %q", cat.ID)
		}
		seenIDs[cat.ID] = true
		if cat.Label == "" {
			cat.Label = cat.ID
		}
		if len(cat.Patterns) > 100 {
			return fmt.Errorf("trop de motifs pour le type %q (maximum 100)", cat.ID)
		}
		cleaned := make([]string, 0, len(cat.Patterns))
		seen := map[string]bool{}
		for _, p := range cat.Patterns {
			p = strings.TrimSpace(p)
			if p == "" || len(p) > 200 {
				continue
			}
			key := strings.ToLower(p)
			if seen[key] {
				continue
			}
			seen[key] = true
			cleaned = append(cleaned, p)
		}
		cat.Patterns = cleaned
	}
	return nil
}

// ActivePatterns flattens the patterns of every enabled category. Used by the
// agent to evaluate a remote stack without sharing the whole settings object.
func (c Config) ActivePatterns() []string {
	if !c.Enabled {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, cat := range c.Categories {
		if !cat.Enabled {
			continue
		}
		for _, p := range cat.Patterns {
			key := strings.ToLower(strings.TrimSpace(p))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

// Match returns the first enabled category matching one of the parts.
func (c Config) Match(parts ...string) (Category, bool) {
	if !c.Enabled {
		return Category{}, false
	}
	for _, cat := range c.Categories {
		if !cat.Enabled {
			continue
		}
		if MatchPatterns(cat.Patterns, parts...) {
			return cat, true
		}
	}
	return Category{}, false
}

// MatchPatterns reports whether any pattern matches any part.
func MatchPatterns(patterns []string, parts ...string) bool {
	for _, raw := range patterns {
		pattern := strings.ToLower(strings.TrimSpace(raw))
		if pattern == "" {
			continue
		}
		for _, rawPart := range parts {
			part := strings.ToLower(strings.TrimSpace(rawPart))
			if part == "" {
				continue
			}
			if matchOne(pattern, part) {
				return true
			}
		}
	}
	return false
}

func matchOne(pattern, part string) bool {
	tokens := tokenize(part)
	if strings.Contains(pattern, "*") {
		if ok, err := path.Match(pattern, part); err == nil && ok {
			return true
		}
		for _, token := range tokens {
			if ok, err := path.Match(pattern, token); err == nil && ok {
				return true
			}
		}
		return false
	}
	for _, token := range tokens {
		if tokenMatches(pattern, token) {
			return true
		}
	}
	return false
}

// tokenMatches compares the pattern to a hyphen-delimited component sequence.
// "squid" matches "my-squid-proxy" and "squid", but not "squidfunk".
// "homelab-guard" matches "homelab-guard-agent". Multi-part patterns must match
// consecutive components.
func tokenMatches(pattern, token string) bool {
	patternParts := strings.Split(pattern, "-")
	tokenParts := strings.Split(token, "-")
	if len(patternParts) == 1 {
		for _, part := range tokenParts {
			if part == pattern {
				return true
			}
		}
		return false
	}
	for i := 0; i+len(patternParts) <= len(tokenParts); i++ {
		match := true
		for j := range patternParts {
			if tokenParts[i+j] != patternParts[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// tokenize splits an image reference or container name on the delimiters used
// by Docker, keeping hyphens inside a token so "nginx-proxy-manager" stays one
// component while "adguard/adguardhome:v1" becomes adguard, adguardhome, v1.
func tokenize(part string) []string {
	return strings.FieldsFunc(part, func(r rune) bool {
		if r == '-' {
			return false
		}
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})
}
