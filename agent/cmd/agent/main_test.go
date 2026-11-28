package main

import "testing"

func TestStackNameOf(t *testing.T) {
	cases := []struct {
		labels map[string]string
		want   string
	}{
		{map[string]string{"guard.stack": "adguard", "com.docker.compose.project": "other"}, "adguard"},
		{map[string]string{"com.docker.compose.project": "beszel"}, "beszel"},
		{map[string]string{}, ""},
	}
	for _, tc := range cases {
		if got := stackNameOf(tc.labels); got != tc.want {
			t.Fatalf("stackNameOf(%v) = %q, want %q", tc.labels, got, tc.want)
		}
	}
}

func TestServiceNameOf(t *testing.T) {
	cases := []struct {
		labels map[string]string
		names  []string
		want   string
	}{
		{map[string]string{"guard.service": "web", "com.docker.compose.service": "other"}, []string{"/c1"}, "web"},
		{map[string]string{"com.docker.compose.service": "adguard-replica"}, []string{"/adguard-replica"}, "adguard-replica"},
		{map[string]string{}, []string{"/fallback"}, "fallback"},
		{map[string]string{}, nil, ""},
	}
	for _, tc := range cases {
		if got := serviceNameOf(tc.labels, tc.names); got != tc.want {
			t.Fatalf("serviceNameOf(%v, %v) = %q, want %q", tc.labels, tc.names, got, tc.want)
		}
	}
}
