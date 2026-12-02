package updater

import (
	"testing"
	"time"
)

func TestDeployHealthGrace(t *testing.T) {
	cases := []struct {
		value string
		want  time.Duration
	}{
		{"", 10 * time.Second},
		{"0s", 0},
		{"30s", 30 * time.Second},
		{"250ms", 250 * time.Millisecond},
		{"bad", 10 * time.Second},
		{"-1s", 10 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("GUARD_DEPLOY_HEALTH_GRACE", tc.value)
			if got := deployHealthGrace(); got != tc.want {
				t.Fatalf("deployHealthGrace(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
