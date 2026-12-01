package imageupdate

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		ref      string
		registry string
		repo     string
		tag      string
		wantErr  bool
	}{
		{"nginx:1.27", "registry-1.docker.io", "library/nginx", "1.27", false},
		{"docker.io/library/redis:7.2", "registry-1.docker.io", "library/redis", "7.2", false},
		{"ghcr.io/goauthentik/server:2026.8.7", "ghcr.io", "goauthentik/server", "2026.8.7", false},
		{"lscr.io/linuxserver/sonarr:latest", "lscr.io", "linuxserver/sonarr", "latest", false},
		{"quay.io/prometheus/node-exporter:v1.8.2", "quay.io", "prometheus/node-exporter", "v1.8.2", false},
		{"localhost:5000/private/app:1.0", "", "", "", true},
		{"unknown.example/app:1.0", "", "", "", true},
		{"sha256:abcdef", "", "", "", true},
	}
	for _, test := range tests {
		got, err := Parse(test.ref)
		if test.wantErr {
			if err == nil {
				t.Fatalf("%s: expected error, got %+v", test.ref, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", test.ref, err)
		}
		if got.Registry != test.registry || got.Repository != test.repo || got.Tag != test.tag {
			t.Fatalf("%s: got %+v", test.ref, got)
		}
	}
}

func TestVersionPartsAndCompare(t *testing.T) {
	tests := []struct {
		tag    string
		parts  []int
		suffix string
		ok     bool
	}{
		{"2026.8.7", []int{2026, 8, 7}, "", true},
		{"v1.27.3", []int{1, 27, 3}, "", true},
		{"16-alpine", []int{16}, "-alpine", true},
		{"1.27-alpine", []int{1, 27}, "-alpine", true},
		{"latest", nil, "", false},
		{"stable", nil, "", false},
	}
	for _, test := range tests {
		parts, suffix, ok := versionParts(test.tag)
		if ok != test.ok {
			t.Fatalf("%s: ok=%v", test.tag, ok)
		}
		if !ok {
			continue
		}
		if suffix != test.suffix || compareVersions(parts, test.parts) != 0 {
			t.Fatalf("%s: got %v %q", test.tag, parts, suffix)
		}
	}
	if compareVersions([]int{2026, 8, 8}, []int{2026, 8, 7}) <= 0 {
		t.Fatal("2026.8.8 should be newer than 2026.8.7")
	}
	if compareVersions([]int{17}, []int{16}) <= 0 {
		t.Fatal("17 should be newer than 16")
	}
}

func TestMatchingDigest(t *testing.T) {
	local := []string{
		"sha256:old",
		"sha256:renewed",
	}
	if got := matchingDigest(local, "sha256:renewed"); got != "sha256:renewed" {
		t.Fatalf("expected renewed digest, got %q", got)
	}
	if got := matchingDigest(local, "sha256:missing"); got != "" {
		t.Fatalf("expected no match, got %q", got)
	}
	if got := matchingDigest(nil, "sha256:renewed"); got != "" {
		t.Fatalf("expected no match on empty list, got %q", got)
	}
}

func TestFormatTargetImage(t *testing.T) {
	ref, err := Parse("postgres:16-alpine")
	if err != nil {
		t.Fatal(err)
	}
	if got := formatTargetImage(ref, "16.4-alpine"); got != "docker.io/library/postgres:16.4-alpine" {
		t.Fatalf("unexpected target image %q", got)
	}
	ref, err = Parse("ghcr.io/goauthentik/server:2026.8.7")
	if err != nil {
		t.Fatal(err)
	}
	if got := formatTargetImage(ref, "2026.9.0"); got != "ghcr.io/goauthentik/server:2026.9.0" {
		t.Fatalf("unexpected target image %q", got)
	}
}
