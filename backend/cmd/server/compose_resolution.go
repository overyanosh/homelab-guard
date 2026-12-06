package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/composegen"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

// resolvedComposeDefinition is a compose file and optional .env resolved from
// the stored definition, the original project files, or container inspection.
type agentCommandSender interface {
	SendCommand(nodeID int64, action string, payload any, timeout time.Duration) (json.RawMessage, error)
}

type resolvedComposeDefinition struct {
	Name         string
	Service      string
	YAML         string
	Env          string
	Source       string
	FilesAllowed bool
}

func resolveStackDefinition(ctx context.Context, dockerCli *client.Client, dbStore *store.Store, criticalCfg *criticalSettings, authProvider *oidc.Provider, r *http.Request, name string) (*resolvedComposeDefinition, error) {
	filesAllowed := isAdminRequest(authProvider, r)
	yamlDoc, env, err := dbStore.GetStack(name)
	if err == nil {
		return &resolvedComposeDefinition{
			Name: name, YAML: yamlDoc, Env: env, Source: "stored", FilesAllowed: filesAllowed,
		}, nil
	}

	list, lerr := dockerCli.ContainerList(ctx, container.ListOptions{All: true})
	if lerr != nil {
		return nil, lerr
	}
	inspections := []dockerTypes.ContainerJSON{}
	for _, c := range list {
		if !strings.EqualFold(stackNameOfLabels(c.Labels), name) {
			continue
		}
		if insp, ierr := dockerCli.ContainerInspect(ctx, c.ID); ierr == nil {
			inspections = append(inspections, insp)
		}
	}
	if len(inspections) == 0 {
		return nil, fmt.Errorf("stack not found")
	}

	hostRoot := strings.TrimSpace(os.Getenv("GUARD_HOST_ROOT"))
	for _, insp := range inspections {
		if !filesAllowed {
			break
		}
		if fileYAML, fileEnv, ok := composegen.ProjectFiles(insp, hostRoot); ok {
			return &resolvedComposeDefinition{
				Name: name, YAML: fileYAML, Env: fileEnv, Source: "filesystem", FilesAllowed: true,
			}, nil
		}
	}

	rebuilt := composegen.FromStack(inspections, serviceNameOfInspect)
	rebuilt, _ = criticalCfg.Augment(rebuilt)
	return &resolvedComposeDefinition{
		Name: name, YAML: rebuilt, Env: "", Source: "generated", FilesAllowed: filesAllowed,
	}, nil
}

func resolveContainerDefinition(ctx context.Context, dockerCli *client.Client, dbStore *store.Store, criticalCfg *criticalSettings, authProvider *oidc.Provider, r *http.Request, id string) (*resolvedComposeDefinition, error) {
	insp, err := dockerCli.ContainerInspect(ctx, id)
	if err != nil {
		return nil, err
	}
	service := strings.TrimPrefix(insp.Name, "/")
	if service == "" {
		service = id
	}
	hostRoot := strings.TrimSpace(os.Getenv("GUARD_HOST_ROOT"))
	filesAllowed := isAdminRequest(authProvider, r)
	yamlDoc, err := dbStore.GetCompose(service)
	source := "stored"
	env := ""
	if err == nil && strings.TrimSpace(yamlDoc) != "" {
		if storedEnv, eerr := dbStore.GetComposeEnv(service); eerr == nil {
			env = storedEnv
		}
	} else if fileYAML, fileEnv, ok := composegen.ProjectFiles(insp, hostRoot); filesAllowed && ok {
		yamlDoc, env, source = fileYAML, fileEnv, "filesystem"
	} else {
		yamlDoc = composegen.FromInspect(insp)
		source = "generated"
		if detected := composegen.DetectEnvFile(insp); detected != "" {
			env = detected
		}
	}
	if source == "generated" {
		yamlDoc, _ = criticalCfg.Augment(yamlDoc)
	}
	return &resolvedComposeDefinition{
		Name: service, Service: service, YAML: yamlDoc, Env: env, Source: source, FilesAllowed: filesAllowed,
	}, nil
}

func resolveRemoteStackDefinition(hub agentCommandSender, dbStore *store.Store, criticalCfg *criticalSettings, nodeID int64, name string, filesAllowed bool) (*resolvedComposeDefinition, error) {
	key := fmt.Sprintf("node%d/stack/%s", nodeID, name)
	if stored, err := dbStore.GetCompose(key); err == nil && strings.TrimSpace(stored) != "" {
		env, _ := dbStore.GetComposeEnv(key)
		return &resolvedComposeDefinition{Name: name, YAML: stored, Env: env, Source: "stored", FilesAllowed: filesAllowed}, nil
	}

	raw, err := hub.SendCommand(nodeID, "stack_compose", map[string]any{
		"name": name, "allow_files": filesAllowed,
	}, 30*time.Second)
	if err != nil {
		return nil, err
	}
	if msg := commandError(raw); msg != "" {
		return nil, fmt.Errorf("%s", msg)
	}
	var payload struct {
		Name   string `json:"name"`
		YAML   string `json:"yaml"`
		Env    string `json:"env"`
		Source string `json:"source"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if payload.Name == "" {
		payload.Name = name
	}
	if payload.Source == "generated" {
		payload.YAML, _ = criticalCfg.Augment(payload.YAML)
	}
	return &resolvedComposeDefinition{
		Name: payload.Name, YAML: payload.YAML, Env: payload.Env, Source: payload.Source, FilesAllowed: filesAllowed,
	}, nil
}

func resolveRemoteContainerDefinition(hub agentCommandSender, dbStore *store.Store, criticalCfg *criticalSettings, nodeID int64, containerID string, filesAllowed bool) (*resolvedComposeDefinition, error) {
	raw, err := hub.SendCommand(nodeID, "compose_get", map[string]any{
		"container_id": containerID, "allow_files": filesAllowed,
	}, 20*time.Second)
	if err != nil {
		return nil, err
	}
	if msg := commandError(raw); msg != "" {
		return nil, fmt.Errorf("%s", msg)
	}
	var payload struct {
		Service string `json:"service"`
		YAML    string `json:"yaml"`
		Env     string `json:"env"`
		Source  string `json:"source"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	service := strings.TrimSpace(payload.Service)
	if service == "" {
		service = containerID
	}
	key := fmt.Sprintf("node%d/%s", nodeID, service)
	if stored, err := dbStore.GetCompose(key); err == nil && strings.TrimSpace(stored) != "" {
		payload.YAML = stored
		payload.Source = "stored"
	}
	if env, err := dbStore.GetComposeEnv(key); err == nil && strings.TrimSpace(env) != "" {
		payload.Env = env
	}
	if payload.Source == "generated" {
		payload.YAML, _ = criticalCfg.Augment(payload.YAML)
	}
	return &resolvedComposeDefinition{
		Name: service, Service: service, YAML: payload.YAML, Env: payload.Env, Source: payload.Source, FilesAllowed: filesAllowed,
	}, nil
}
