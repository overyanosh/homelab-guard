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
		{"", 60 * time.Second},
		{"0s", 0},
		{"30s", 30 * time.Second},
		{"250ms", 250 * time.Millisecond},
		{"bad", 60 * time.Second},
		{"-1s", 60 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv("GUARD_DEPLOY_VALIDATE_GRACE", "")
			t.Setenv("GUARD_DEPLOY_HEALTH_GRACE", tc.value)
			if got := deployHealthGrace(); got != tc.want {
				t.Fatalf("deployHealthGrace(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

func TestValidateGraceOverridesHealthGrace(t *testing.T) {
	t.Setenv("GUARD_DEPLOY_HEALTH_GRACE", "10s")
	t.Setenv("GUARD_DEPLOY_VALIDATE_GRACE", "45s")
	if got := deployHealthGrace(); got != 45*time.Second {
		t.Fatalf("validation grace = %v, want 45s", got)
	}
}

func TestSettleDuration(t *testing.T) {
	t.Setenv("GUARD_DEPLOY_SETTLE", "0s")
	if got := settleDuration(false); got != 0 {
		t.Fatalf("stateless settle = %v, want 0", got)
	}
	if got := settleDuration(true); got != 5*time.Second {
		t.Fatalf("stateful settle = %v, want 5s", got)
	}
	t.Setenv("GUARD_DEPLOY_SETTLE", "12s")
	if got := settleDuration(false); got != 12*time.Second {
		t.Fatalf("configured settle = %v, want 12s", got)
	}
}
