package main

import (
	"context"
	"net/http"
	"sort"
	"strings"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
)

// criticalConfirmHeader is set by the UI once the operator has explicitly
// confirmed a disruptive action on a service labelled guard.critical=true.
const criticalConfirmHeader = "X-Guard-Critical-Confirm"

func criticalConfirmed(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get(criticalConfirmHeader)), "true")
}

func uniqueSorted(names []string) []string {
	seen := make(map[string]struct{}, len(names))
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// requireCriticalConfirmation refuses the request with 409 when it targets at
// least one critical service and the explicit confirmation header is absent.
// The JSON body lists the critical services so the UI can ask a precise
// confirmation and retry.
func requireCriticalConfirmation(w http.ResponseWriter, r *http.Request, names []string) bool {
	names = uniqueSorted(names)
	if len(names) == 0 || criticalConfirmed(r) {
		return true
	}
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":    "modification refusée : service(s) critique(s), confirmation explicite requise",
		"critical": names,
	})
	return false
}

// containerName returns the canonical (slash-less) name of an inspected container.
func containerName(insp dockerTypes.ContainerJSON) string {
	name := strings.TrimPrefix(insp.Name, "/")
	if name == "" && insp.Config != nil {
		name = insp.ID
	}
	return name
}

// isCriticalContainer reports whether the inspected container carries
// guard.critical=true.
func isCriticalContainer(insp dockerTypes.ContainerJSON) bool {
	if insp.Config == nil {
		return false
	}
	return labels.ParseDockerLabels(insp.Config.Labels).Critical
}

// criticalContainersInStack lists the critical containers belonging to a stack.
// It accepts both our guard.stack label and the native compose project label so
// stacks deployed outside Homelab Guard are protected too.
func criticalContainersInStack(ctx context.Context, dockerCli *client.Client, stack string) []string {
	list, err := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil
	}
	stack = strings.TrimSpace(stack)
	names := make([]string, 0)
	for _, c := range list {
		owner := strings.TrimSpace(c.Labels["guard.stack"])
		if owner == "" {
			owner = strings.TrimSpace(c.Labels["com.docker.compose.project"])
		}
		if !strings.EqualFold(owner, stack) {
			continue
		}
		if !labels.ParseDockerLabels(c.Labels).Critical {
			continue
		}
		name := c.Labels["guard.service"]
		if name == "" && len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		names = append(names, name)
	}
	return uniqueSorted(names)
}
