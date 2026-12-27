package labels

import "strings"

// statefulImageNames lists repository names (the last path component of an
// image reference) that keep persistent state in a data directory. They are
// handled conservatively during an update: the previous container is kept until
// the replacement is healthy, and automatic updates are opt-in.
var statefulImageNames = map[string]bool{
	"postgres":        true,
	"postgresql":      true,
	"timescaledb":     true,
	"pgvector":        true,
	"mysql":           true,
	"mariadb":         true,
	"percona":         true,
	"mongodb":         true,
	"mongo":           true,
	"redis":           true,
	"valkey":          true,
	"keydb":           true,
	"dragonfly":       true,
	"influxdb":        true,
	"elasticsearch":   true,
	"opensearch":      true,
	"clickhouse":      true,
	"cockroach":       true,
	"cockroachdb":     true,
	"cassandra":       true,
	"scylla":          true,
	"neo4j":           true,
	"arangodb":        true,
	"rethinkdb":       true,
	"couchdb":         true,
	"etcd":            true,
	"consul":          true,
	"zookeeper":       true,
	"kafka":           true,
	"redpanda":        true,
	"rabbitmq":        true,
	"minio":           true,
	"garage":          true,
	"seaweedfs":       true,
	"nats":            true,
	"vaultwarden":     true,
	"mattermost":      true,
	"passbolt":        true,
	"paperless":       true,
	"paperless-ngx":   true,
	"nextcloud":       true,
	"photoprism":      true,
	"immich":          true,
	"immich-server":   true,
	"gitea":           true,
	"forgejo":         true,
	"gitlab":          true,
	"sonarqube":       true,
	"grafana":         true,
	"prometheus":      true,
	"loki":            true,
	"victoriametrics": true,
	"uptime-kuma":     true,
	"home-assistant":  true,
	"nodered":         true,
}

// IsStatefulImage reports whether an image reference looks like a stateful
// service. Matching is done on the repository name (the last path component),
// so "postgres" matches "postgres:16" and "bitnami/postgresql", while
// "prometheuscommunity/postgres-exporter" is not treated as a database.
func IsStatefulImage(image string) bool {
	name := imageRepository(image)
	return statefulImageNames[name]
}

func imageRepository(image string) string {
	image = strings.ToLower(strings.TrimSpace(image))
	if i := strings.LastIndexByte(image, '@'); i > 0 {
		image = image[:i]
	}
	// Drop the tag without breaking a registry host that contains a colon.
	if i := strings.LastIndexByte(image, ':'); i > strings.LastIndexByte(image, '/') {
		image = image[:i]
	}
	if i := strings.LastIndexByte(image, '/'); i >= 0 {
		image = image[i+1:]
	}
	return image
}

// IsStateful reports whether a container is stateful, either through the
// explicit label or through its image.
func (c GuardConfig) IsStateful(image string) bool {
	return c.Stateful || IsStatefulImage(image)
}

// WithImage fills the fields that are derived from the image reference, so the
// UI and the update pipeline agree even without an explicit label.
func (c GuardConfig) WithImage(image string) GuardConfig {
	c.Stateful = c.IsStateful(image)
	return c
}
