package main

import (
	"net/http"
	"sort"
	"strings"

	dockerTypes "github.com/docker/docker/api/types"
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
