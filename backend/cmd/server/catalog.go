package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/ctrinfo"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

// CatalogService is one running (or stopped) container seen through Guard,
// enriched with the metadata the UI and future alerts need.
type CatalogService struct {
	ID       string   `json:"id"`
	Node     string   `json:"node"`
	Name     string   `json:"name"`
	Stack    string   `json:"stack,omitempty"`
	Group    string   `json:"group,omitempty"`
	Image    string   `json:"image"`
	State    string   `json:"state"`
	Status   string   `json:"status,omitempty"`
	Runtime  string   `json:"runtime,omitempty"`
	Networks []string `json:"networks,omitempty"`
	Ports    []string `json:"ports,omitempty"`
	URLs     []string `json:"urls,omitempty"`
	Critical bool     `json:"critical"`
	Stateful bool     `json:"stateful"`
	Managed  bool     `json:"managed"`
}

// CatalogLink is one inferred dependency between two services.
type CatalogLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Kind   string `json:"kind"` // stack | network | proxy
	Label  string `json:"label,omitempty"`
}

type CatalogResponse struct {
	GeneratedAt string           `json:"generated_at"`
	Services    []CatalogService `json:"services"`
	Links       []CatalogLink    `json:"links"`
	Warnings    []string         `json:"warnings,omitempty"`
}

// catalogContainer is the neutral input shared by the local Docker collector
// and the agent summaries.
type catalogContainer struct {
	Node     string
	Name     string
	Image    string
	State    string
	Status   string
	Runtime  string
	Stack    string
	Networks []string
	Ports    []string
	Guard    labels.GuardConfig
}

type catalogProxy struct {
	Domains     []string
	Scheme      string
	ForwardHost string
	ForwardPort int
	Enabled     bool
}

type agentCatalogContainer struct {
	Names    []string           `json:"names"`
	Image    string             `json:"image"`
	State    string             `json:"state"`
	Status   string             `json:"status"`
	Runtime  string             `json:"runtime"`
	Networks []string           `json:"networks"`
	Ports    []string           `json:"ports"`
	Stack    string             `json:"stack,omitempty"`
	Guard    labels.GuardConfig `json:"guard"`
}

const (
	catalogDefaultTTL = 10 * time.Second
	catalogMaxLinks   = 2000
)

// catalogCollector aggregates containers from the local engine and registered
// agents, plus NPM upstreams, with a short TTL so a page refresh does not hammer
// every node and the NPM API.
type catalogCollector struct {
	docker    *client.Client
	hub       *agenthub.Hub
	db        *store.Store
	critical  *criticalSettings
	localNode string

	mu       sync.Mutex
	builtAt  time.Time
	snapshot CatalogResponse
}

func newCatalogCollector(docker *client.Client, hub *agenthub.Hub, db *store.Store, critical *criticalSettings, localNode string) *catalogCollector {
	return &catalogCollector{docker: docker, hub: hub, db: db, critical: critical, localNode: localNode}
}

func (c *catalogCollector) Snapshot(ctx context.Context) CatalogResponse {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.builtAt.IsZero() && time.Since(c.builtAt) < catalogDefaultTTL {
		return c.snapshot
	}
	c.snapshot = c.collect(ctx)
	c.builtAt = time.Now()
	return c.snapshot
}

func (c *catalogCollector) collect(ctx context.Context) CatalogResponse {
	containers := []catalogContainer{}
	warnings := []string{}

	if c.docker != nil {
		list, err := c.docker.ContainerList(ctx, container.ListOptions{All: true})
		if err != nil {
			warnings = append(warnings, "local engine: "+err.Error())
		} else {
			runtimeName := ctrinfo.RuntimeName(c.docker)
			for _, item := range list {
				if len(item.Names) == 0 {
					continue
				}
				inspect, err := c.docker.ContainerInspect(ctx, item.ID)
				if err != nil {
					continue
				}
				name := strings.TrimPrefix(item.Names[0], "/")
				names := make([]string, 0, len(item.Names))
				for _, n := range item.Names {
					names = append(names, strings.TrimPrefix(n, "/"))
				}
				guard := labels.ParseDockerLabels(inspect.Config.Labels).WithImage(item.Image)
				if c.critical != nil {
					guard = c.critical.Apply(guard, item.Image, names...)
				}
				containers = append(containers, catalogContainer{
					Node: c.localNode, Name: name, Image: item.Image,
					State: item.State, Status: item.Status,
					Runtime:  runtimeName,
					Stack:    stackNameOfLabels(inspect.Config.Labels),
					Networks: ctrinfo.NetworkNames(inspect),
					Ports:    ctrinfo.PortNames(inspect),
					Guard:    guard,
				})
			}
		}
	}

	if c.hub != nil && c.db != nil {
		nodes, err := c.db.ListAgentNodes()
		if err != nil {
			warnings = append(warnings, "agents: "+err.Error())
		} else {
			type remoteResult struct {
				node  store.AgentNode
				items []agentCatalogContainer
				err   string
			}
			results := make(chan remoteResult, len(nodes))
			pending := 0
			for _, node := range nodes {
				if node.IsLocal || node.Kind == "proxmox" {
					continue
				}
				pending++
				go func(node store.AgentNode) {
					raw, err := c.hub.SendCommand(node.ID, "list_containers", nil, 8*time.Second)
					if err != nil {
						results <- remoteResult{node: node, err: err.Error()}
						return
					}
					if msg := commandError(raw); msg != "" {
						results <- remoteResult{node: node, err: msg}
						return
					}
					var summaries []agentCatalogContainer
					if err := json.Unmarshal(raw, &summaries); err != nil {
						results <- remoteResult{node: node, err: "invalid agent response"}
						return
					}
					results <- remoteResult{node: node, items: summaries}
				}(node)
			}
			for i := 0; i < pending; i++ {
				result := <-results
				if result.err != "" {
					warnings = append(warnings, result.node.Name+": "+result.err)
					continue
				}
				for _, item := range result.items {
					if len(item.Names) == 0 {
						continue
					}
					name := strings.TrimPrefix(item.Names[0], "/")
					names := make([]string, 0, len(item.Names))
					for _, n := range item.Names {
						names = append(names, strings.TrimPrefix(n, "/"))
					}
					guard := item.Guard.WithImage(item.Image)
					if c.critical != nil {
						guard = c.critical.Apply(guard, item.Image, names...)
					}
					containers = append(containers, catalogContainer{
						Node: result.node.Name, Name: name, Image: item.Image,
						State: item.State, Status: item.Status, Runtime: item.Runtime,
						Stack: item.Stack, Networks: item.Networks, Ports: item.Ports, Guard: guard,
					})
				}
			}
		}
	}

	proxies := c.collectProxies(ctx, &warnings)
	return buildCatalog(containers, proxies, warnings)
}

func (c *catalogCollector) collectProxies(ctx context.Context, warnings *[]string) []catalogProxy {
	if c.db == nil {
		return nil
	}
	cfg, _, npmSecret, _ := loadIntegration(c.db)
	if strings.TrimSpace(cfg.NPMURL) == "" || strings.TrimSpace(cfg.NPMIdentity) == "" || strings.TrimSpace(npmSecret) == "" {
		return nil
	}
	npmCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	hosts, err := npmClient(cfg, npmSecret).ListProxyHosts(npmCtx)
	if err != nil {
		*warnings = append(*warnings, "NPM: "+err.Error())
		return nil
	}
	out := make([]catalogProxy, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, catalogProxy{
			Domains: host.DomainNames, Scheme: host.ForwardScheme,
			ForwardHost: host.ForwardHost, ForwardPort: host.ForwardPort, Enabled: host.Enabled,
		})
	}
	return out
}

// buildCatalog is the pure aggregation used by the handler and the tests.
func buildCatalog(containers []catalogContainer, proxies []catalogProxy, warnings []string) CatalogResponse {
	services := make([]CatalogService, 0, len(containers))
	byID := map[string]int{}
	for _, item := range containers {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		id := item.Node + "/" + name
		if _, exists := byID[id]; exists {
			continue
		}
		guard := item.Guard
		if guard.Group == "" {
			guard.Group = "default"
		}
		service := CatalogService{
			ID: id, Node: item.Node, Name: name, Stack: item.Stack, Group: guard.Group,
			Image: item.Image, State: item.State, Status: item.Status, Runtime: item.Runtime,
			Networks: uniqueSorted(item.Networks), Ports: uniqueSorted(item.Ports),
			Critical: guard.Critical, Stateful: guard.Stateful, Managed: guard.Enabled,
		}
		byID[id] = len(services)
		services = append(services, service)
	}

	links := make([]CatalogLink, 0)
	seen := map[string]bool{}
	addLink := func(source, target, kind, label string) {
		if source == "" || target == "" || source == target || len(links) >= catalogMaxLinks {
			return
		}
		key := source + "\x00" + target + "\x00" + kind + "\x00" + label
		reverse := target + "\x00" + source + "\x00" + kind + "\x00" + label
		if seen[key] || seen[reverse] {
			return
		}
		seen[key] = true
		links = append(links, CatalogLink{Source: source, Target: target, Kind: kind, Label: label})
	}

	// Stack membership: every service of the same stack depends on the stack.
	stackGroups := map[string][]string{}
	for _, service := range services {
		if service.Stack != "" {
			key := service.Node + "\x00" + service.Stack
			stackGroups[key] = append(stackGroups[key], service.ID)
		}
	}
	for _, ids := range stackGroups {
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				addLink(ids[i], ids[j], "stack", "")
			}
		}
	}

	// Shared user-defined networks. Group by node: a network name is local to
	// one Docker engine unless Swarm is used.
	type networkKey struct{ node, network string }
	networkGroups := map[networkKey][]string{}
	for _, service := range services {
		for _, network := range service.Networks {
			switch strings.ToLower(network) {
			case "bridge", "host", "none", "default":
				continue
			}
			key := networkKey{node: service.Node, network: network}
			networkGroups[key] = append(networkGroups[key], service.ID)
		}
	}
	for key, ids := range networkGroups {
		if len(ids) < 2 || len(ids) > 40 {
			continue // a 40+ service network is not a useful dependency graph
		}
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				addLink(ids[i], ids[j], "network", key.network)
			}
		}
	}

	// NPM upstreams: attach public URLs and a proxy dependency.
	proxyService := ""
	for _, service := range services {
		lower := strings.ToLower(service.Name)
		if strings.Contains(lower, "nginx-proxy-manager") || lower == "npm" {
			proxyService = service.ID
			break
		}
	}
	for _, proxy := range proxies {
		if !proxy.Enabled || proxy.ForwardHost == "" {
			continue
		}
		targetID := ""
		proxyNode := ""
		if idx, ok := byID[proxyService]; ok {
			proxyNode = services[idx].Node
		}
		// Prefer a container on the proxy node: NPM can only resolve names on
		// its own Docker network.
		for _, service := range services {
			if proxyNode != "" && service.Node != proxyNode {
				continue
			}
			if strings.EqualFold(service.Name, proxy.ForwardHost) {
				targetID = service.ID
				break
			}
		}
		if targetID == "" {
			for _, service := range services {
				if strings.EqualFold(service.Name, proxy.ForwardHost) {
					targetID = service.ID
					break
				}
			}
		}
		if targetID == "" {
			for _, service := range services {
				if service.Stack != "" && strings.EqualFold(service.Stack, proxy.ForwardHost) {
					targetID = service.ID
					break
				}
			}
		}
		if targetID == "" {
			continue
		}
		scheme := proxy.Scheme
		if scheme == "" {
			scheme = "https"
		}
		for _, domain := range proxy.Domains {
			domain = strings.TrimSpace(domain)
			if domain == "" {
				continue
			}
			url := scheme + "://" + domain
			idx := byID[targetID]
			services[idx].URLs = uniqueSorted(append(services[idx].URLs, url))
			if proxyService != "" {
				addLink(proxyService, targetID, "proxy", domain)
			}
		}
	}

	sort.Slice(services, func(i, j int) bool {
		if services[i].Node != services[j].Node {
			return services[i].Node < services[j].Node
		}
		if services[i].Stack != services[j].Stack {
			return services[i].Stack < services[j].Stack
		}
		return services[i].Name < services[j].Name
	})
	sort.Slice(links, func(i, j int) bool {
		if links[i].Kind != links[j].Kind {
			return links[i].Kind < links[j].Kind
		}
		if links[i].Source != links[j].Source {
			return links[i].Source < links[j].Source
		}
		return links[i].Target < links[j].Target
	})

	return CatalogResponse{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Services:    services,
		Links:       links,
		Warnings:    warnings,
	}
}

func registerCatalogRoutes(mux *http.ServeMux, docker *client.Client, hub *agenthub.Hub, db *store.Store, critical *criticalSettings, localNode string) {
	collector := newCatalogCollector(docker, hub, db, critical, localNode)
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		snapshot := collector.Snapshot(ctx)
		if len(snapshot.Warnings) > 0 {
			log.Printf("catalog: %d warning(s), first=%q", len(snapshot.Warnings), snapshot.Warnings[0])
		}
		writeJSON(w, http.StatusOK, snapshot)
	})
}
