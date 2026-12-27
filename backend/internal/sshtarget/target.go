// Package sshtarget validates and normalizes SSH target coordinates before
// they are stored by Guard or dialed by an agent.
package sshtarget

import (
	"fmt"
	"net"
	"strings"
	"unicode"
)

// Normalize validates a host, port and username and returns their canonical
// forms. Port 0 defaults to 22. Bracketed IPv6 literals are accepted and
// returned without brackets so net.JoinHostPort can be used safely.
func Normalize(host string, port int, username string) (string, int, string, error) {
	if strings.ContainsFunc(host, unicode.IsControl) {
		return "", 0, "", fmt.Errorf("hôte SSH invalide")
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return "", 0, "", fmt.Errorf("hôte SSH requis")
	}
	if len(host) > 253 {
		return "", 0, "", fmt.Errorf("hôte SSH trop long (max 253 caractères)")
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		inner := host[1 : len(host)-1]
		if net.ParseIP(inner) == nil {
			return "", 0, "", fmt.Errorf("adresse IPv6 entre crochets invalide")
		}
		host = inner
	}
	for _, r := range host {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", 0, "", fmt.Errorf("hôte SSH invalide")
		}
	}
	if ip := net.ParseIP(host); ip == nil {
		if strings.Contains(host, ":") {
			return "", 0, "", fmt.Errorf("adresse IP ou hôte SSH invalide")
		}
		if strings.Contains(host, "..") || strings.Trim(host, ".") == "" {
			return "", 0, "", fmt.Errorf("hôte SSH invalide")
		}
		for _, r := range host {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
				continue
			}
			return "", 0, "", fmt.Errorf("hôte SSH invalide")
		}
	}
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return "", 0, "", fmt.Errorf("port SSH invalide (1-65535)")
	}

	if strings.ContainsFunc(username, unicode.IsControl) {
		return "", 0, "", fmt.Errorf("utilisateur SSH invalide")
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return "", 0, "", fmt.Errorf("utilisateur SSH requis")
	}
	if len(username) > 128 {
		return "", 0, "", fmt.Errorf("utilisateur SSH trop long (max 128 caractères)")
	}
	for _, r := range username {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", 0, "", fmt.Errorf("utilisateur SSH invalide")
		}
	}
	return host, port, username, nil
}
