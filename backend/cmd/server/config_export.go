package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/ctrinfo"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

type exportManifestItem struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Source      string   `json:"source"`
	EnvIncluded bool     `json:"env_included"`
	Files       []string `json:"files"`
	Warnings    []string `json:"warnings,omitempty"`
}

type exportManifest struct {
	GeneratedAt  string               `json:"generated_at"`
	GuardVersion string               `json:"guard_version"`
	NodeID       int64                `json:"node_id,omitempty"`
	Scope        string               `json:"scope"`
	Items        []exportManifestItem `json:"items"`
	Warnings     []string             `json:"warnings,omitempty"`
}

type exportConfigItem struct {
	Kind       string
	Name       string
	Definition *resolvedComposeDefinition
}

var unsafeExportName = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

func safeExportName(name string) string {
	name = strings.TrimSpace(name)
	name = unsafeExportName.ReplaceAllString(name, "_")
	name = strings.Trim(name, "._-")
	if name == "" {
		return "item"
	}
	return name
}

func csvSet(raw string) map[string]bool {
	out := map[string]bool{}
	for _, value := range strings.Split(raw, ",") {
		if value = strings.TrimSpace(value); value != "" {
			out[value] = true
		}
	}
	return out
}

func addZipFile(zw *zip.Writer, name, content string) error {
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte(content))
	return err
}

// registerConfigExportRoutes provides an admin-only ZIP export of Docker
// compose definitions and their .env files. It supports local configurations
// and remote agents (node=<id>).
func registerConfigExportRoutes(mux *http.ServeMux, dockerCli *client.Client, hub *agenthub.Hub, dbStore *store.Store, authProvider *oidc.Provider, criticalCfg *criticalSettings) {
	mux.HandleFunc("GET /api/docker/config/export", func(w http.ResponseWriter, r *http.Request) {
		if !isAdminRequest(authProvider, r) {
			http.Error(w, "export des configurations réservé aux administrateurs OIDC", http.StatusForbidden)
			return
		}
		all := r.URL.Query().Get("all") == "true"
		stackFilter := csvSet(r.URL.Query().Get("stacks"))
		containerFilter := csvSet(r.URL.Query().Get("containers"))
		if !all && len(stackFilter) == 0 && len(containerFilter) == 0 {
			http.Error(w, "sélectionnez au moins une stack ou un conteneur", http.StatusBadRequest)
			return
		}
		nodeID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("node")), 10, 64)
		if nodeID < 0 {
			nodeID = 0
		}

		var items []exportConfigItem
		var warnings []string
		var err error
		if nodeID > 0 {
			items, warnings, err = collectRemoteExportItems(r, hub, dbStore, criticalCfg, nodeID, all, stackFilter, containerFilter)
		} else {
			items, warnings, err = collectLocalExportItems(r, dockerCli, dbStore, criticalCfg, authProvider, all, stackFilter, containerFilter)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if len(items) == 0 {
			http.Error(w, "aucune configuration exportable", http.StatusNotFound)
			return
		}

		manifest := exportManifest{
			GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
			GuardVersion: appVersion,
			NodeID:       nodeID,
			Scope:        map[bool]string{true: "all", false: "partial"}[all],
			Items:        []exportManifestItem{},
			Warnings:     warnings,
		}
		buf := &bytes.Buffer{}
		zw := zip.NewWriter(buf)
		for _, item := range items {
			kindDir := "containers"
			if item.Kind == "stack" {
				kindDir = "stacks"
			}
			dir := path.Join(kindDir, safeExportName(item.Name))
			entry := exportManifestItem{Kind: item.Kind, Name: item.Name, Source: item.Definition.Source}
			if err := addZipFile(zw, path.Join(dir, "docker-compose.yml"), item.Definition.YAML); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			entry.Files = append(entry.Files, path.Join(dir, "docker-compose.yml"))
			if strings.TrimSpace(item.Definition.Env) != "" {
				if err := addZipFile(zw, path.Join(dir, ".env"), item.Definition.Env); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				entry.EnvIncluded = true
				entry.Files = append(entry.Files, path.Join(dir, ".env"))
			} else {
				entry.Warnings = append(entry.Warnings, "aucun fichier .env disponible")
			}
			if item.Definition.Source == "generated" {
				entry.Warnings = append(entry.Warnings, "compose reconstruit depuis le conteneur ; à vérifier avant réutilisation")
			}
			manifest.Items = append(manifest.Items, entry)
		}
		manifest.Warnings = append(manifest.Warnings,
			"les fichiers .env peuvent contenir des secrets : protéger l'archive et ne pas la committer")

		manifestJSON, _ := json.MarshalIndent(manifest, "", "  ")
		readme := `# Export des configurations Docker — Homelab Guard

Cette archive contient les fichiers Compose et, lorsqu'ils sont disponibles,
les fichiers .env des stacks et conteneurs sélectionnés.

- les fichiers sont rangés dans stacks/<nom>/ et containers/<nom>/ ;
- les fichiers .env peuvent contenir des secrets : protéger l'archive ;
- une configuration dont la source est "generated" a été reconstruite depuis
  les conteneurs et doit être vérifiée avant réutilisation ;
- voir manifest.json pour la source, les fichiers inclus et les avertissements.

Restauration indicative :

    cd stacks/<nom>
    docker compose -f docker-compose.yml --env-file .env up -d

Sans fichier .env, utiliser les variables d'environnement du fichier Compose.
`
		if err := addZipFile(zw, "manifest.json", string(manifestJSON)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := addZipFile(zw, "README.txt", readme); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := zw.Close(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		filename := fmt.Sprintf("homelab-guard-configs-%s.zip", time.Now().Format("20060102-150405"))
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	})
}

func collectLocalExportItems(r *http.Request, dockerCli *client.Client, dbStore *store.Store, criticalCfg *criticalSettings, authProvider *oidc.Provider, all bool, stackFilter, containerFilter map[string]bool) ([]exportConfigItem, []string, error) {
	list, err := dockerCli.ContainerList(r.Context(), container.ListOptions{All: true})
	if err != nil {
		return nil, nil, err
	}
	stackNames := []string{}
	seenStacks := map[string]bool{}
	standalone := []dockerTypes.Container{}
	for _, c := range list {
		if name := stackNameOfLabels(c.Labels); name != "" {
			if !seenStacks[name] {
				seenStacks[name] = true
				stackNames = append(stackNames, name)
			}
			continue
		}
		standalone = append(standalone, c)
	}
	sort.Strings(stackNames)
	sort.Slice(standalone, func(i, j int) bool { return standalone[i].ID < standalone[j].ID })

	items := []exportConfigItem{}
	warnings := []string{}
	for _, name := range stackNames {
		if !all && !stackFilter[name] {
			continue
		}
		definition, rerr := resolveStackDefinition(r.Context(), dockerCli, dbStore, criticalCfg, authProvider, r, name)
		if rerr != nil {
			warnings = append(warnings, fmt.Sprintf("stack %q ignorée : %v", name, rerr))
			continue
		}
		items = append(items, exportConfigItem{Kind: "stack", Name: name, Definition: definition})
	}
	for _, c := range standalone {
		name := ctrinfo.ShortID(c.ID)
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		if !all && !containerFilter[c.ID] && !containerFilter[ctrinfo.ShortID(c.ID)] && !containerFilter[name] {
			continue
		}
		if name == "" {
			name = ctrinfo.ShortID(c.ID)
		}
		definition, rerr := resolveContainerDefinition(r.Context(), dockerCli, dbStore, criticalCfg, authProvider, r, c.ID)
		if rerr != nil {
			warnings = append(warnings, fmt.Sprintf("conteneur %q ignoré : %v", name, rerr))
			continue
		}
		items = append(items, exportConfigItem{Kind: "container", Name: name, Definition: definition})
	}
	return items, warnings, nil
}

func collectRemoteExportItems(r *http.Request, hub *agenthub.Hub, dbStore *store.Store, criticalCfg *criticalSettings, nodeID int64, all bool, stackFilter, containerFilter map[string]bool) ([]exportConfigItem, []string, error) {
	rawStacks, err := hub.SendCommand(nodeID, "stacks_list", nil, 20*time.Second)
	if err != nil {
		return nil, nil, err
	}
	if msg := commandError(rawStacks); msg != "" {
		return nil, nil, fmt.Errorf("%s", msg)
	}
	var stacks []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(rawStacks, &stacks); err != nil {
		return nil, nil, err
	}
	sort.Slice(stacks, func(i, j int) bool { return stacks[i].Name < stacks[j].Name })

	rawContainers, err := hub.SendCommand(nodeID, "list_containers", nil, 15*time.Second)
	if err != nil {
		return nil, nil, err
	}
	if msg := commandError(rawContainers); msg != "" {
		return nil, nil, fmt.Errorf("%s", msg)
	}
	var containers []ContainerSummary
	if err := json.Unmarshal(rawContainers, &containers); err != nil {
		return nil, nil, err
	}
	containerName := func(c ContainerSummary) string {
		if len(c.Names) > 0 {
			return strings.TrimPrefix(c.Names[0], "/")
		}
		return c.ID
	}
	sort.Slice(containers, func(i, j int) bool { return containerName(containers[i]) < containerName(containers[j]) })

	items := []exportConfigItem{}
	warnings := []string{}
	for _, stack := range stacks {
		if !all && !stackFilter[stack.Name] {
			continue
		}
		definition, rerr := resolveRemoteStackDefinition(hub, dbStore, criticalCfg, nodeID, stack.Name, true)
		if rerr != nil {
			warnings = append(warnings, fmt.Sprintf("stack %q ignorée : %v", stack.Name, rerr))
			continue
		}
		items = append(items, exportConfigItem{Kind: "stack", Name: stack.Name, Definition: definition})
	}
	for _, c := range containers {
		if c.Stack != "" {
			continue
		}
		name := containerName(c)
		if !all && !containerFilter[c.ID] && !containerFilter[name] {
			continue
		}
		definition, rerr := resolveRemoteContainerDefinition(hub, dbStore, criticalCfg, nodeID, c.ID, true)
		if rerr != nil {
			warnings = append(warnings, fmt.Sprintf("conteneur %q ignoré : %v", name, rerr))
			continue
		}
		items = append(items, exportConfigItem{Kind: "container", Name: name, Definition: definition})
	}
	return items, warnings, nil
}
