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
	"strings"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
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
	Scope        string               `json:"scope"`
	Items        []exportManifestItem `json:"items"`
	Warnings     []string             `json:"warnings,omitempty"`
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

// registerConfigExportRoutes provides an admin-only ZIP export of local Docker
// compose definitions and their .env files. It can export every live stack and
// standalone container, or only the selected ones.
func registerConfigExportRoutes(mux *http.ServeMux, dockerCli *client.Client, dbStore *store.Store, authProvider *oidc.Provider, criticalCfg *criticalSettings) {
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

		list, err := dockerCli.ContainerList(r.Context(), container.ListOptions{All: true})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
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
		sort.Slice(standalone, func(i, j int) bool {
			return standalone[i].ID < standalone[j].ID
		})

		selectedStacks := []string{}
		for _, name := range stackNames {
			if all || stackFilter[name] {
				selectedStacks = append(selectedStacks, name)
			}
		}
		selectedContainers := []dockerTypes.Container{}
		for _, c := range standalone {
			name := strings.TrimPrefix(c.Names[0], "/")
			if all || containerFilter[c.ID] || containerFilter[ctrinfo.ShortID(c.ID)] || containerFilter[name] {
				selectedContainers = append(selectedContainers, c)
			}
		}
		if len(selectedStacks) == 0 && len(selectedContainers) == 0 {
			http.Error(w, "aucune configuration correspondante", http.StatusNotFound)
			return
		}

		buf := &bytes.Buffer{}
		zw := zip.NewWriter(buf)
		manifest := exportManifest{
			GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
			GuardVersion: appVersion,
			Scope:        map[bool]string{true: "all", false: "partial"}[all],
			Items:        []exportManifestItem{},
		}

		for _, name := range selectedStacks {
			definition, rerr := resolveStackDefinition(r.Context(), dockerCli, dbStore, criticalCfg, authProvider, r, name)
			if rerr != nil {
				manifest.Warnings = append(manifest.Warnings, fmt.Sprintf("stack %q ignorée : %v", name, rerr))
				continue
			}
			dir := path.Join("stacks", safeExportName(name))
			item := exportManifestItem{Kind: "stack", Name: name, Source: definition.Source}
			if err := addZipFile(zw, path.Join(dir, "docker-compose.yml"), definition.YAML); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			item.Files = append(item.Files, path.Join(dir, "docker-compose.yml"))
			if strings.TrimSpace(definition.Env) != "" {
				if err := addZipFile(zw, path.Join(dir, ".env"), definition.Env); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				item.EnvIncluded = true
				item.Files = append(item.Files, path.Join(dir, ".env"))
			} else {
				item.Warnings = append(item.Warnings, "aucun fichier .env disponible")
			}
			if definition.Source == "generated" {
				item.Warnings = append(item.Warnings, "compose reconstruit depuis le conteneur ; à vérifier avant réutilisation")
			}
			manifest.Items = append(manifest.Items, item)
		}

		for _, c := range selectedContainers {
			name := strings.TrimPrefix(c.Names[0], "/")
			if name == "" {
				name = ctrinfo.ShortID(c.ID)
			}
			definition, rerr := resolveContainerDefinition(r.Context(), dockerCli, dbStore, criticalCfg, authProvider, r, c.ID)
			if rerr != nil {
				manifest.Warnings = append(manifest.Warnings, fmt.Sprintf("conteneur %q ignoré : %v", name, rerr))
				continue
			}
			dir := path.Join("containers", safeExportName(name))
			item := exportManifestItem{Kind: "container", Name: name, Source: definition.Source}
			if err := addZipFile(zw, path.Join(dir, "docker-compose.yml"), definition.YAML); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			item.Files = append(item.Files, path.Join(dir, "docker-compose.yml"))
			if strings.TrimSpace(definition.Env) != "" {
				if err := addZipFile(zw, path.Join(dir, ".env"), definition.Env); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				item.EnvIncluded = true
				item.Files = append(item.Files, path.Join(dir, ".env"))
			} else {
				item.Warnings = append(item.Warnings, "aucun fichier .env disponible")
			}
			if definition.Source == "generated" {
				item.Warnings = append(item.Warnings, "compose reconstruit depuis le conteneur ; à vérifier avant réutilisation")
			}
			manifest.Items = append(manifest.Items, item)
		}

		if len(manifest.Items) == 0 {
			http.Error(w, "aucune configuration exportable", http.StatusNotFound)
			return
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
