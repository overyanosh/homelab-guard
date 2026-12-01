package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/composegen"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
)

// StackServiceStatus describes one container of a deployed stack.
type StackServiceStatus struct {
	Service       string `json:"service"`
	ContainerName string `json:"container_name"`
	State         string `json:"state"`
}

// StackInfo is the UI-facing view of a stack.
type StackInfo struct {
	Name      string               `json:"name"`
	Services  []StackServiceStatus `json:"services"`
	Total     int                  `json:"total"`
	Running   int                  `json:"running"`
	UpdatedAt string               `json:"updated_at,omitempty"`
}

// stackNameOfLabels returns the stack owning a container, falling back to the
// native compose project label for stacks deployed outside Homelab Guard.
func stackNameOfLabels(l map[string]string) string {
	if v := strings.TrimSpace(l["guard.stack"]); v != "" {
		return v
	}
	return strings.TrimSpace(l["com.docker.compose.project"])
}

// serviceNameOfLabels returns the compose service name, falling back to the
// native compose service label and finally the container name.
func serviceNameOfLabels(l map[string]string, names []string) string {
	if v := strings.TrimSpace(l["guard.service"]); v != "" {
		return v
	}
	if v := strings.TrimSpace(l["com.docker.compose.service"]); v != "" {
		return v
	}
	if len(names) > 0 {
		return strings.TrimPrefix(names[0], "/")
	}
	return ""
}

func serviceNameOfInspect(c dockerTypes.ContainerJSON) string {
	if c.Config != nil {
		if v := strings.TrimSpace(c.Config.Labels["guard.service"]); v != "" {
			return v
		}
		if v := strings.TrimSpace(c.Config.Labels["com.docker.compose.service"]); v != "" {
			return v
		}
	}
	return strings.TrimPrefix(c.Name, "/")
}

// registerStackRoutes wires stack management: deploy a multi-service compose,
// list deployed stacks and tear them down.
func registerStackRoutes(mux *http.ServeMux, dockerCli *client.Client, dbStore *store.Store, engine *updater.Engine, authProvider *oidc.Provider, criticalCfg *criticalSettings, jobs *jobStore) {
	mux.HandleFunc("GET /api/docker/stacks", func(w http.ResponseWriter, r *http.Request) {
		stacks := map[string]*StackInfo{}

		// Live containers labelled with their stack.
		list, err := dockerCli.ContainerList(r.Context(), container.ListOptions{All: true})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		for _, c := range list {
			name := stackNameOfLabels(c.Labels)
			if name == "" {
				continue
			}
			info, ok := stacks[name]
			if !ok {
				info = &StackInfo{Name: name}
				stacks[name] = info
			}
			svc := serviceNameOfLabels(c.Labels, c.Names)
			state := c.State
			if state == "" {
				state = c.Status
			}
			info.Services = append(info.Services, StackServiceStatus{
				Service:       svc,
				ContainerName: strings.TrimPrefix(c.Names[0], "/"),
				State:         state,
			})
			info.Total++
			if state == "running" {
				info.Running++
			}
		}

		out := make([]StackInfo, 0, len(stacks))
		for _, info := range stacks {
			sort.Slice(info.Services, func(i, j int) bool {
				return info.Services[i].Service < info.Services[j].Service
			})
			out = append(out, *info)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("POST /api/docker/stacks", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
			YAML string `json:"yaml"`
			Env  string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			http.Error(w, "stack name is required", http.StatusBadRequest)
			return
		}
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)

		// Re-deploying a stack recreates its containers: protect critical services.
		if critical := criticalCfg.CriticalInStack(r.Context(), dockerCli, name); len(critical) > 0 {
			if !requireCriticalConfirmation(w, r, critical) {
				return
			}
		}

		runLongOperation(w, r, jobs, http.StatusBadRequest, func(ctx context.Context) (any, error) {
			results, err := engine.DeployStack(ctx, name, req.YAML, req.Env)
			if err != nil {
				return nil, err
			}
			_ = dbStore.SaveStack(name, req.YAML, req.Env)
			return map[string]any{"stack": name, "services": results}, nil
		})
	})

	// Save the definition without touching the running containers. Deploying
	// remains a separate, explicit action (POST /api/docker/stacks).
	mux.HandleFunc("PUT /api/docker/stacks/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(r.PathValue("name"))
		if name == "" {
			http.Error(w, "stack name is required", http.StatusBadRequest)
			return
		}
		var req struct {
			YAML string `json:"yaml"`
			Env  string `json:"env"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if result := updater.ValidateCompose(req.YAML, req.Env); !result.Valid {
			writeJSON(w, http.StatusBadRequest, result)
			return
		}
		req.YAML, _ = criticalCfg.Augment(req.YAML)
		if err := dbStore.SaveStack(name, req.YAML, req.Env); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"stack": name, "saved": true, "source": "stored",
			"env_exists": strings.TrimSpace(req.Env) != "",
		})
	})

	mux.HandleFunc("GET /api/docker/stacks/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		filesAllowed := isAdminRequest(authProvider, r)
		yamlDoc, env, err := dbStore.GetStack(name)
		if err == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"name": name, "yaml": yamlDoc, "env": env, "source": "stored",
				"files_allowed": filesAllowed,
			})
			return
		}

		// Stack deployed by another instance (no local definition): try the
		// original project files on disk, then rebuild from its containers.
		list, lerr := dockerCli.ContainerList(r.Context(), container.ListOptions{All: true})
		if lerr != nil {
			http.Error(w, lerr.Error(), http.StatusBadGateway)
			return
		}
		inspections := []dockerTypes.ContainerJSON{}
		for _, c := range list {
			if !strings.EqualFold(stackNameOfLabels(c.Labels), name) {
				continue
			}
			if insp, ierr := dockerCli.ContainerInspect(r.Context(), c.ID); ierr == nil {
				inspections = append(inspections, insp)
			}
		}
		if len(inspections) == 0 {
			http.Error(w, "stack not found", http.StatusNotFound)
			return
		}
		hostRoot := strings.TrimSpace(os.Getenv("GUARD_HOST_ROOT"))
		for _, insp := range inspections {
			if !filesAllowed {
				break
			}
			if fileYAML, fileEnv, ok := composegen.ProjectFiles(insp, hostRoot); ok {
				writeJSON(w, http.StatusOK, map[string]any{
					"name": name, "yaml": fileYAML, "env": fileEnv,
					"env_exists": strings.TrimSpace(fileEnv) != "", "source": "filesystem",
					"files_allowed": true,
				})
				return
			}
		}

		rebuilt := composegen.FromStack(inspections, serviceNameOfInspect)
		rebuilt, _ = criticalCfg.Augment(rebuilt)
		writeJSON(w, http.StatusOK, map[string]any{
			"name": name, "yaml": rebuilt, "env": "", "env_exists": false,
			"source": "generated", "files_allowed": filesAllowed,
		})
	})

	mux.HandleFunc("POST /api/docker/stacks/{name}/down", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if critical := criticalCfg.CriticalInStack(r.Context(), dockerCli, name); len(critical) > 0 {
			if !requireCriticalConfirmation(w, r, critical) {
				return
			}
		}
		runLongOperation(w, r, jobs, http.StatusInternalServerError, func(ctx context.Context) (any, error) {
			removed, failed := engine.RemoveStack(ctx, name)
			return map[string]any{"removed": removed, "failed": failed}, nil
		})
	})

	mux.HandleFunc("DELETE /api/docker/stacks/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if critical := criticalCfg.CriticalInStack(r.Context(), dockerCli, name); len(critical) > 0 {
			if !requireCriticalConfirmation(w, r, critical) {
				return
			}
		}
		runLongOperation(w, r, jobs, http.StatusInternalServerError, func(ctx context.Context) (any, error) {
			removed, failed := engine.RemoveStack(ctx, name)
			if len(failed) == 0 {
				_ = dbStore.DeleteStack(name)
			}
			return map[string]any{
				"stack":   name,
				"removed": removed,
				"failed":  failed,
			}, nil
		})
	})
}
