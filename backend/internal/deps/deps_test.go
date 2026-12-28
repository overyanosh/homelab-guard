package deps

import (
	"reflect"
	"testing"
)

func TestParseDependsOn(t *testing.T) {
	got := ParseDependsOn("postgres, redis;litellm  postgres")
	want := []string{"postgres", "redis", "litellm"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseDependsOn = %#v, want %#v", got, want)
	}
}

func TestServiceName(t *testing.T) {
	if got := ServiceName(map[string]string{"guard.service": "web", "com.docker.compose.service": "app"}); got != "web" {
		t.Fatalf("guard.service must win, got %q", got)
	}
	if got := ServiceName(map[string]string{"com.docker.compose.service": "app"}); got != "app" {
		t.Fatalf("compose service = %q", got)
	}
}

func TestEnvHosts(t *testing.T) {
	env := []string{
		"DATABASE_URL=postgresql://nextcloud:secret@postgres:5432/nextcloud",
		"REDIS_HOST=redis",
		"MEILI_URL=http://meilisearch:7700",
		"LITELLM_BASE_URL=https://litellm.example.com/v1",
		"HOME=/config",
		"SELF_URL=http://nextcloud:8080",
		"IGNORED=localhost",
		"PORT=8080",
		"WEIRD=not a host",
	}
	got := EnvHosts(env, []string{"nextcloud"})
	want := []string{"litellm.example.com", "meilisearch", "postgres", "redis"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("EnvHosts = %#v, want %#v", got, want)
	}
}

func TestEnvHostsRejectsIPsAndSelf(t *testing.T) {
	env := []string{
		"DB_HOST=192.168.1.10",
		"CACHE_HOST=cache",
		"SELF_HOST=self",
	}
	got := EnvHosts(env, []string{"self"})
	if len(got) != 1 || got[0] != "cache" {
		t.Fatalf("EnvHosts = %#v", got)
	}
}
