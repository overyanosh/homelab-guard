package sshtarget

import "testing"

func TestNormalize(t *testing.T) {
	cases := []struct {
		name      string
		host      string
		port      int
		username  string
		wantHost  string
		wantPort  int
		wantUser  string
		wantError bool
	}{
		{name: "hostname default port", host: " node-a ", port: 0, username: " root ", wantHost: "node-a", wantPort: 22, wantUser: "root"},
		{name: "ipv4", host: "192.0.2.20", port: 2222, username: "admin", wantHost: "192.0.2.20", wantPort: 2222, wantUser: "admin"},
		{name: "ipv6", host: "2001:db8::10", port: 22, username: "admin", wantHost: "2001:db8::10", wantPort: 22, wantUser: "admin"},
		{name: "bracketed ipv6", host: "[2001:db8::10]", port: 22, username: "admin", wantHost: "2001:db8::10", wantPort: 22, wantUser: "admin"},
		{name: "fqdn with underscore", host: "docker_host.local", port: 22, username: "admin", wantHost: "docker_host.local", wantPort: 22, wantUser: "admin"},
		{name: "empty host", host: "", port: 22, username: "root", wantError: true},
		{name: "empty user", host: "host", port: 22, username: "", wantError: true},
		{name: "bad port low", host: "host", port: -1, username: "root", wantError: true},
		{name: "bad port high", host: "host", port: 65536, username: "root", wantError: true},
		{name: "whitespace in host", host: "bad host", port: 22, username: "root", wantError: true},
		{name: "newline in host", host: "host\n", port: 22, username: "root", wantError: true},
		{name: "control in user", host: "host", port: 22, username: "root\x00", wantError: true},
		{name: "shell chars in host", host: "host;rm", port: 22, username: "root", wantError: true},
		{name: "invalid ipv6 brackets", host: "[not-ipv6]", port: 22, username: "root", wantError: true},
		{name: "empty label", host: "host..local", port: 22, username: "root", wantError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, port, username, err := Normalize(tc.host, tc.port, tc.username)
			if tc.wantError {
				if err == nil {
					t.Fatalf("Normalize(%q, %d, %q) should fail", tc.host, tc.port, tc.username)
				}
				return
			}
			if err != nil {
				t.Fatalf("Normalize(%q, %d, %q): %v", tc.host, tc.port, tc.username, err)
			}
			if host != tc.wantHost || port != tc.wantPort || username != tc.wantUser {
				t.Fatalf("Normalize = (%q, %d, %q), want (%q, %d, %q)",
					host, port, username, tc.wantHost, tc.wantPort, tc.wantUser)
			}
		})
	}
}
