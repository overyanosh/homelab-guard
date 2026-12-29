// Package rollback keeps the number of rollback containers bounded.
//
// Two kinds of previous versions exist:
//   - the engine's stable <service>__guard_prev container (one per service);
//   - legacy deployment rollbacks named <base>-<digits>, created when an
//     operator replaces Guard or an agent by renaming the running container.
//
// The cleanup keeps at most one legacy rollback per base and removes it once
// the retention period has elapsed. It never touches a running container.
package rollback

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

const (
	PreviousSuffix = "__guard_prev"
	BackupInfix    = "__guard_backup_"
)

type candidate struct {
	id   string
	name string
	at   time.Time
}

// Cleanup removes excess rollback containers. legacyBases limits the numeric
// rollback pattern (<base>-<digits>) to known products so an unrelated stopped
// container named "app-1234" is never considered. A zero retention keeps the
// single previous container forever.
func Cleanup(ctx context.Context, cli *client.Client, retention time.Duration, legacyBases []string) ([]string, error) {
	if cli == nil {
		return nil, nil
	}
	list, err := cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, err
	}
	allowedBase := map[string]bool{}
	for _, base := range legacyBases {
		allowedBase[strings.ToLower(strings.TrimSpace(base))] = true
	}

	numeric := map[string][]candidate{}
	previous := []candidate{}
	backups := []candidate{}

	for _, item := range list {
		if len(item.Names) == 0 || item.State == "running" {
			continue
		}
		name := strings.TrimPrefix(item.Names[0], "/")
		stoppedAt := containerStoppedAt(ctx, cli, item.ID)
		switch {
		case strings.HasSuffix(name, PreviousSuffix):
			previous = append(previous, candidate{id: item.ID, name: name, at: stoppedAt})
		case strings.Contains(name, BackupInfix):
			backups = append(backups, candidate{id: item.ID, name: name, at: stoppedAt})
		default:
			if base, ok := numericBase(name); ok && allowedBase[strings.ToLower(base)] {
				numeric[base] = append(numeric[base], candidate{id: item.ID, name: name, at: stoppedAt})
			}
		}
	}

	cutoff := time.Time{}
	if retention > 0 {
		cutoff = time.Now().UTC().Add(-retention)
	}
	removed := []string{}
	remove := func(item candidate) {
		if err := cli.ContainerRemove(ctx, item.id, container.RemoveOptions{Force: true}); err != nil {
			return
		}
		removed = append(removed, item.name)
	}

	// Numeric deployment rollbacks: keep the newest, delete the others at once.
	for _, group := range numeric {
		sort.Slice(group, func(i, j int) bool { return group[i].at.After(group[j].at) })
		for index, item := range group {
			if index == 0 {
				if !cutoff.IsZero() && !item.at.IsZero() && item.at.Before(cutoff) {
					remove(item)
				}
				continue
			}
			remove(item)
		}
	}

	// Engine previous containers: one per service, remove after retention.
	for _, item := range previous {
		if !cutoff.IsZero() && !item.at.IsZero() && item.at.Before(cutoff) {
			remove(item)
		}
	}

	// Stale interrupted backups: only once older than the retention period.
	for _, item := range backups {
		if !cutoff.IsZero() && !item.at.IsZero() && item.at.Before(cutoff) {
			remove(item)
		}
	}

	return removed, nil
}

func numericBase(name string) (string, bool) {
	idx := strings.LastIndex(name, "-")
	if idx <= 0 {
		return "", false
	}
	suffix := name[idx+1:]
	if len(suffix) < 3 || len(suffix) > 4 {
		return "", false
	}
	for _, r := range suffix {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return name[:idx], true
}

func containerStoppedAt(ctx context.Context, cli *client.Client, id string) time.Time {
	inspect, err := cli.ContainerInspect(ctx, id)
	if err != nil || inspect.State == nil {
		return time.Time{}
	}
	if finished, err := time.Parse(time.RFC3339Nano, inspect.State.FinishedAt); err == nil && !finished.IsZero() {
		return finished
	}
	if created, err := time.Parse(time.RFC3339Nano, inspect.Created); err == nil {
		return created
	}
	return time.Time{}
}
