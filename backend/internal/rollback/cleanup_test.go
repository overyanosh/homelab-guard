package rollback

import "testing"

func TestNumericBase(t *testing.T) {
	cases := []struct {
		name string
		base string
		ok   bool
	}{
		{"homelab-guard-0131", "homelab-guard", true},
		{"homelab-guard-agent-0121", "homelab-guard-agent", true},
		{"homelab-guard", "", false},
		{"app-1234", "app", true},
		{"app-12", "", false},
		{"app-12345", "", false},
		{"app-12x4", "", false},
		{"app__guard_prev", "", false},
	}
	for _, tc := range cases {
		base, ok := numericBase(tc.name)
		if ok != tc.ok || base != tc.base {
			t.Fatalf("numericBase(%q) = %q,%v want %q,%v", tc.name, base, ok, tc.base, tc.ok)
		}
	}
}
