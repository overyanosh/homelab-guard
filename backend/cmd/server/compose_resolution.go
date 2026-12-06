package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/composegen"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

// resolvedComposeDefinition is a compose file and optional .env resolved from
// the stored definition, the original project files, or container inspection.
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
