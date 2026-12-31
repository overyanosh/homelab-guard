package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/ctrinfo"
	"github.com/overyanosh/homelab-guard/backend/internal/deps"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"gopkg.in/yaml.v3"
)

// CatalogService is one running (or stopped) container seen through Guard.
type CatalogService struct {
	ID       string   `json:"id"`
	Node     string   `json:"node"`
	Name     string   `json:"name"`
	Service  string   `json:"service,omitempty"`
	Stack    string   `json:"stack,omitempty"`
	Group    string   `json:"group,omitempty"`
	Image    string   `json:"image"`
	State    string   `json:"state"`
	Role     string   `json:"role,omitempty"` // app | proxy | tunnel
	Status   string   `json:"status,omitempty"`
	Runtime  string   `json:"runtime,omitempty"`
	Networks []string `json:"networks,omitempty"`
	Ports    []string `json:"ports,omitempty"`
	URLs     []string `json:"urls,omitempty"`
	Critical bool     `json:"critical"`
	Stateful bool     `json:"stateful"`
	Managed  bool     `json:"managed"`

	// Availability is derived from the container state and the dependency
	// graph: a blocking dependency or a broken ingress chain degrades the
	// service even while its own container runs.
	Availability          string   `json:"availability,omitempty"`
	AvailabilityCause     string   `json:"availability_cause,omitempty"`
	AvailabilityBlockedBy []string `json:"availability_blocked_by,omitempty"`
}

// CatalogDependency is a directed edge: Source depends on Target. Origin and
// Confidence tell the operator (and the UI) why the edge exists.
type CatalogDependency struct {
	ID            int64  `json:"id,omitempty"`
	Source        string `json:"source"`
	Target        string `json:"target"`
	Origin        string `json:"origin"` // manual | label | compose | env | ingress
	Confidence    string `json:"confidence"`
	Note          string `json:"note,omitempty"`
	Bidirectional bool   `json:"bidirectional,omitempty"`
	Optional      bool   `json:"optional,omitempty"`
}

type CatalogResponse struct {
	GeneratedAt  string              `json:"generated_at"`
	Services     []CatalogService    `json:"services"`
	Dependencies []CatalogDependency `json:"dependencies"`
	Warnings     []string            `json:"warnings,omitempty"`
}

const (
	catalogRoleApp    = "app"
	catalogRoleProxy  = "proxy"
	catalogRoleTunnel = "tunnel"
)

const (
	catalogAvailabilityAvailable = "available"
	catalogAvailabilityDegraded  = "degraded"
	catalogAvailabilityDown      = "down"
	catalogAvailabilityUnknown   = "unknown"
)

// detectCatalogRole recognizes the ingress path without labels: reverse proxies
// and tunnels are infrastructure services whose failure breaks public
// availability for every published service.
func detectCatalogRole(name, image, service string) string {
	lowerName := strings.ToLower(name)
	lowerImage := strings.ToLower(image)
	lowerService := strings.ToLower(service)
	if strings.Contains(lowerImage, "cloudflared") || strings.Contains(lowerName, "cloudflared") || strings.Contains(lowerService, "cloudflared") {
		return catalogRoleTunnel
	}
	for _, token := range []string{"nginx-proxy-manager", "traefik", "caddy", "haproxy", "envoy"} {
		if strings.Contains(lowerImage, token) || strings.Contains(lowerName, token) || strings.Contains(lowerService, token) {
			return catalogRoleProxy
		}
	}
	if lowerName == "npm" || strings.HasPrefix(lowerName, "npm-") || strings.Contains(lowerName, "proxy") {
		return catalogRoleProxy
	}
	return catalogRoleApp
}

type catalogContainer struct {
	Node     string
	Name     string
	Service  string
	Image    string
	State    string
	Status   string
	Runtime  string
	Stack    string
	Networks []string
	Ports    []string
	EnvHosts []string
	Guard    labels.GuardConfig
}

type catalogProxy struct {
	Domains     []string
	Scheme      string
	ForwardHost string
	ForwardPort int
	Enabled     bool
}

// catalogProxyHint points the ingress inference at the reverse proxy that the
// NPM integration actually manages. Several NPM containers may run on the
// fleet; only the configured one owns the proxy hosts. Names holds the
// hostnames of NPM_URL and NPM_SERVICE, LocalNode is the node running Guard.
type catalogProxyHint struct {
	Names     []string
	LocalNode string
}

// composeRule is one depends_on/link extracted from a stored compose file.
type composeRule struct {
	Node    string
	Stack   string
	Service string
	Targets []string
}

type agentCatalogContainer struct {
	Names    []string           `json:"names"`
	Service  string             `json:"service,omitempty"`
	Image    string             `json:"image"`
	State    string             `json:"state"`
	Status   string             `json:"status"`
	Runtime  string             `json:"runtime"`
	Networks []string           `json:"networks"`
	Ports    []string           `json:"ports"`
	Stack    string             `json:"stack,omitempty"`
	EnvHosts []string           `json:"env_hosts,omitempty"`
	Guard    labels.GuardConfig `json:"guard"`
}

const (
	catalogDefaultTTL = 10 * time.Second
)

// catalogCollector aggregates containers, NPM upstreams and compose rules with
// a short TTL.
type catalogCollector struct {
	docker    *client.Client
	hub       *agenthub.Hub
	db        *store.Store
	critical  *criticalSettings
	localNode string

	mu              sync.Mutex
	builtAt         time.Time
	generation      atomic.Uint64
	builtGeneration uint64
	snapshot        CatalogResponse
}

func newCatalogCollector(docker *client.Client, hub *agenthub.Hub, db *store.Store, critical *criticalSettings, localNode string) *catalogCollector {
	return &catalogCollector{docker: docker, hub: hub, db: db, critical: critical, localNode: localNode}
}

// Invalidate marks the snapshot stale without taking the collector lock: this
// is called from the Docker/agent event loops and must never wait for a slow
// collection to finish.
func (c *catalogCollector) Invalidate() {
	c.generation.Add(1)
}

func (c *catalogCollector) Snapshot(ctx context.Context) CatalogResponse {
	c.mu.Lock()
	defer c.mu.Unlock()
	generation := c.generation.Load()
	if !c.builtAt.IsZero() && c.builtGeneration == generation && time.Since(c.builtAt) < catalogDefaultTTL {
		return c.snapshot
	}
	c.snapshot = c.collect(ctx)
	c.builtAt = time.Now()
	c.builtGeneration = generation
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
					Node: c.localNode, Name: name,
					Service: deps.ServiceName(inspect.Config.Labels),
					Image:   item.Image, State: item.State, Status: item.Status, Runtime: runtimeName,
					Stack:    stackNameOfLabels(inspect.Config.Labels),
					Networks: ctrinfo.NetworkNames(inspect), Ports: ctrinfo.PortNames(inspect),
					EnvHosts: deps.EnvHosts(inspect.Config.Env, names),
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
						Node: result.node.Name, Name: name,
						Service: item.Service, Image: item.Image,
						State: item.State, Status: item.Status, Runtime: item.Runtime,
						Stack: item.Stack, Networks: item.Networks, Ports: item.Ports,
						EnvHosts: item.EnvHosts, Guard: guard,
					})
				}
			}
		}
	}

	proxies, proxyHint := c.collectProxies(ctx, &warnings)
	composeRules := c.collectComposeRules(&warnings)
	manual := []store.ServiceDependency{}
	if c.db != nil {
		if list, err := c.db.ListServiceDependencies(); err != nil {
			warnings = append(warnings, "dependencies: "+err.Error())
		} else {
			manual = list
		}
	}
	return buildCatalogWithHint(containers, proxies, composeRules, manual, warnings, proxyHint)
}

func (c *catalogCollector) collectProxies(ctx context.Context, warnings *[]string) ([]catalogProxy, catalogProxyHint) {
	hint := catalogProxyHint{LocalNode: c.localNode}
	if c.db == nil {
		return nil, hint
	}
	cfg, _, npmSecret, _ := loadIntegration(c.db)
	hint.Names = proxyHintNames(cfg)
	if strings.TrimSpace(cfg.NPMURL) == "" || strings.TrimSpace(cfg.NPMIdentity) == "" || strings.TrimSpace(npmSecret) == "" {
		return nil, hint
	}
	npmCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	hosts, err := npmClient(cfg, npmSecret).ListProxyHosts(npmCtx)
	if err != nil {
		*warnings = append(*warnings, "NPM: "+err.Error())
		return nil, hint
	}
	out := make([]catalogProxy, 0, len(hosts))
	for _, host := range hosts {
		out = append(out, catalogProxy{
			Domains: host.DomainNames, Scheme: host.ForwardScheme,
			ForwardHost: host.ForwardHost, ForwardPort: host.ForwardPort, Enabled: host.Enabled,
		})
	}
	return out, hint
}

// proxyHintNames extracts the identifiers that can be matched against a
// container: the NPM URL host and the service name used on the tunnel network
// (NPM_SERVICE, for example https://nginx-proxy-manager).
func proxyHintNames(cfg integrationConfig) []string {
	names := []string{}
	for _, raw := range []string{cfg.NPMURL, cfg.NPMService} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if parsed, err := url.Parse(raw); err == nil && parsed.Hostname() != "" {
			names = append(names, parsed.Hostname())
			continue
		}
		names = append(names, raw)
	}
	return uniqueSorted(names)
}

// collectComposeRules reads the compose definitions stored by Guard and turns
// depends_on, links and network_mode: service:... into directed edges.
func (c *catalogCollector) collectComposeRules(warnings *[]string) []composeRule {
	if c.db == nil {
		return nil
	}
	stacks, err := c.db.ListStacks()
	if err != nil {
		*warnings = append(*warnings, "compose definitions: "+err.Error())
		return nil
	}
	rules := []composeRule{}
	for _, stack := range stacks {
		node := c.localNode
		stackName := stack.Name
		if strings.HasPrefix(stack.Name, "node") {
			if idPart, suffix, ok := strings.Cut(strings.TrimPrefix(stack.Name, "node"), "/"); ok {
				if nodeID, err := strconv.ParseInt(idPart, 10, 64); err == nil {
					if agent, err := c.db.GetAgentNode(nodeID); err == nil {
						node = agent.Name
						stackName = suffix
					}
				}
			}
		}
		services := parseComposeDependencies(stack.YAML)
		for service, targets := range services {
			if len(targets) == 0 {
				continue
			}
			rules = append(rules, composeRule{Node: node, Stack: stackName, Service: service, Targets: targets})
		}
	}
	return rules
}

// parseComposeDependencies extracts dependency declarations from a compose
// document. It accepts depends_on as a list or a map, links and
// network_mode: service:<name>.
func parseComposeDependencies(doc string) map[string][]string {
	var parsed struct {
		Services map[string]struct {
			DependsOn   any      `yaml:"depends_on"`
			Links       []string `yaml:"links"`
			NetworkMode string   `yaml:"network_mode"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(doc), &parsed); err != nil {
		return nil
	}
	out := map[string][]string{}
	for name, service := range parsed.Services {
		targets := []string{}
		switch value := service.DependsOn.(type) {
		case []any:
			for _, item := range value {
				if text, ok := item.(string); ok {
					targets = append(targets, text)
				}
			}
		case map[string]any:
			for target := range value {
				targets = append(targets, target)
			}
		case string:
			targets = append(targets, value)
		}
		for _, link := range service.Links {
			if target, _, ok := strings.Cut(link, ":"); ok {
				targets = append(targets, target)
			} else {
				targets = append(targets, link)
			}
		}
		if target, ok := strings.CutPrefix(strings.TrimSpace(service.NetworkMode), "service:"); ok {
			targets = append(targets, target)
		}
		out[name] = uniqueSorted(targets)
	}
	return out
}

type dependencyCandidate struct {
	ID         int64
	Origin     string
	Confidence string
	Note       string
	Priority   int
	Optional   bool
}

func originPriority(origin string) int {
	switch origin {
	case "manual":
		return 5
	case "label":
		return 4
	case "compose":
		return 3
	case "ingress":
		return 3
	case "ingress-path":
		return 3
	case "env":
		return 1
	}
	return 0
}

func confidenceFor(origin string) string {
	if origin == "env" {
		return "medium"
	}
	return "high"
}

// selectCatalogProxy chooses the single proxy that the ingress chain is built
// on. The NPM integration hint wins, then the proxy whose node has the most
// proxy-host upstreams. The local node is the last tie-breaker so an empty NPM
// on a remote node never captures the links.
func selectCatalogProxy(services []CatalogService, proxies []catalogProxy, hint catalogProxyHint) string {
	bestID := ""
	bestScore := -1
	for _, service := range services {
		if service.Role != catalogRoleProxy {
			continue
		}
		score := 0
		for _, name := range hint.Names {
			if proxyNameMatches(service.Name, name) || proxyNameMatches(service.Service, name) {
				score += 100
				break
			}
		}
		score += 10 * countNodeUpstreams(services, proxies, service.Node)
		if hint.LocalNode != "" && service.Node == hint.LocalNode {
			score++
		}
		if score > bestScore || (score == bestScore && (bestID == "" || service.ID < bestID)) {
			bestScore = score
			bestID = service.ID
		}
	}
	return bestID
}

func proxyNameMatches(candidate, name string) bool {
	candidate = strings.ToLower(strings.TrimSpace(candidate))
	name = strings.ToLower(strings.TrimSpace(name))
	if candidate == "" || name == "" {
		return false
	}
	return candidate == name || strings.Contains(candidate, name)
}

// countNodeUpstreams counts the enabled proxy hosts whose ForwardHost names a
// container on the given node. The NPM that owns the configured proxy hosts
// scores high; an NPM with no host scores zero.
func countNodeUpstreams(services []CatalogService, proxies []catalogProxy, node string) int {
	count := 0
	for _, proxy := range proxies {
		if !proxy.Enabled || proxy.ForwardHost == "" {
			continue
		}
		for _, service := range services {
			if service.Node != node {
				continue
			}
			if strings.EqualFold(service.Name, proxy.ForwardHost) || strings.EqualFold(service.Service, proxy.ForwardHost) {
				count++
				break
			}
		}
	}
	return count
}

// buildCatalog is the pure aggregation used by the handler and tests.
func buildCatalog(containers []catalogContainer, proxies []catalogProxy, composeRules []composeRule, manual []store.ServiceDependency, warnings []string) CatalogResponse {
	return buildCatalogWithHint(containers, proxies, composeRules, manual, warnings, catalogProxyHint{})
}

// buildCatalogWithHint is buildCatalog with the NPM integration hint used to
// select the configured reverse proxy among several detected proxies.
func buildCatalogWithHint(containers []catalogContainer, proxies []catalogProxy, composeRules []composeRule, manual []store.ServiceDependency, warnings []string, hint catalogProxyHint) CatalogResponse {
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
		services = append(services, CatalogService{
			ID: id, Node: item.Node, Name: name, Service: item.Service,
			Stack: item.Stack, Group: guard.Group, Image: item.Image,
			Role:  detectCatalogRole(name, item.Image, item.Service),
			State: item.State, Status: item.Status, Runtime: item.Runtime,
			Networks: uniqueSorted(item.Networks), Ports: uniqueSorted(item.Ports),
			Critical: guard.Critical, Stateful: guard.Stateful, Managed: guard.Enabled,
		})
		byID[id] = len(services) - 1
	}

	byNodeName := map[string]map[string]string{}
	byNodeService := map[string]map[string]string{}
	byStackService := map[string]map[string]string{}
	byGlobalName := map[string][]string{}
	byGlobalService := map[string][]string{}
	for _, service := range services {
		if byNodeName[service.Node] == nil {
			byNodeName[service.Node] = map[string]string{}
			byNodeService[service.Node] = map[string]string{}
		}
		byNodeName[service.Node][strings.ToLower(service.Name)] = service.ID
		if service.Service != "" {
			byNodeService[service.Node][strings.ToLower(service.Service)] = service.ID
		}
		if service.Stack != "" && service.Service != "" {
			key := service.Node + "\x00" + service.Stack
			if byStackService[key] == nil {
				byStackService[key] = map[string]string{}
			}
			byStackService[key][strings.ToLower(service.Service)] = service.ID
		}
		byGlobalName[strings.ToLower(service.Name)] = append(byGlobalName[strings.ToLower(service.Name)], service.ID)
		if service.Service != "" {
			byGlobalService[strings.ToLower(service.Service)] = append(byGlobalService[strings.ToLower(service.Service)], service.ID)
		}
	}

	resolve := func(sourceID, raw string, allowGlobal, allowNodeService bool) string {
		token := strings.ToLower(strings.TrimSpace(raw))
		if token == "" {
			return ""
		}
		if idx, ok := byID[raw]; ok && services[idx].ID != sourceID {
			return services[idx].ID
		}
		sourceIdx, ok := byID[sourceID]
		if !ok {
			return ""
		}
		source := services[sourceIdx]
		// Compose service names are only unique inside a stack: "postgres" or
		// "db" exist in many projects on the same node. Resolve them against the
		// source stack first so ai-front/postgres never captures CISO-assistant.
		stackMatch := func(candidate string) string {
			if source.Stack == "" {
				return ""
			}
			if id := byStackService[source.Node+"\x00"+source.Stack][candidate]; id != "" && id != sourceID {
				return id
			}
			return ""
		}
		if id := stackMatch(token); id != "" {
			return id
		}
		if id := byNodeName[source.Node][token]; id != "" && id != sourceID {
			return id
		}
		if allowNodeService {
			if id := byNodeService[source.Node][token]; id != "" && id != sourceID {
				return id
			}
		}
		// FQDN hint: try the first label (postgres.local -> postgres).
		if first, _, ok := strings.Cut(token, "."); ok {
			if id := stackMatch(first); id != "" {
				return id
			}
			if allowNodeService {
				if id := byNodeService[source.Node][first]; id != "" && id != sourceID {
					return id
				}
			}
			if id := byNodeName[source.Node][first]; id != "" && id != sourceID {
				return id
			}
		}
		if allowGlobal {
			if ids := byGlobalName[token]; len(ids) == 1 && ids[0] != sourceID {
				return ids[0]
			}
			if ids := byGlobalService[token]; len(ids) == 1 && ids[0] != sourceID {
				return ids[0]
			}
		}
		return ""
	}

	candidates := map[string]map[string]dependencyCandidate{}
	add := func(source, target, origin, note string, id int64, optional bool) {
		if source == "" || target == "" || source == target {
			return
		}
		if candidates[source] == nil {
			candidates[source] = map[string]dependencyCandidate{}
		}
		priority := originPriority(origin)
		current, exists := candidates[source][target]
		if exists {
			if current.Priority > priority {
				return
			}
			if current.Priority == priority && (!current.Optional || optional) {
				return
			}
		}
		candidates[source][target] = dependencyCandidate{
			ID: id, Origin: origin, Confidence: confidenceFor(origin), Note: note,
			Priority: priority, Optional: optional,
		}
	}

	// 1. Explicit labels: guard.depends_on=postgres,redis? (the "?" suffix
	// marks a non-blocking dependency; anything else blocks by default).
	for _, service := range services {
		for _, rawToken := range serviceDependsOn(containers, service) {
			token, optional := splitOptionalDependency(rawToken)
			target := resolve(service.ID, token, true, true)
			if target == "" {
				warnings = append(warnings, fmt.Sprintf("%s: dépendance déclarée introuvable %q", service.ID, rawToken))
				continue
			}
			add(service.ID, target, "label", "", 0, optional)
		}
	}

	// 2. Environment endpoints (DATABASE_URL, REDIS_HOST, ...).
	for _, service := range services {
		for _, host := range serviceEnvHosts(containers, service) {
			if target := resolve(service.ID, host, false, false); target != "" {
				add(service.ID, target, "env", host, 0, false)
			}
		}
	}

	// 3. Compose depends_on/links/network_mode from stored definitions.
	for _, rule := range composeRules {
		sourceID := ""
		for _, service := range services {
			if service.Node != rule.Node || service.Stack != rule.Stack {
				continue
			}
			if strings.EqualFold(service.Service, rule.Service) || strings.EqualFold(service.Name, rule.Service) {
				sourceID = service.ID
				break
			}
		}
		if sourceID == "" {
			continue
		}
		for _, targetToken := range rule.Targets {
			targetID := ""
			if byStackService[rule.Node+"\x00"+rule.Stack] != nil {
				targetID = byStackService[rule.Node+"\x00"+rule.Stack][strings.ToLower(targetToken)]
			}
			if targetID == "" {
				targetID = resolve(sourceID, targetToken, false, true)
			}
			if targetID != "" {
				add(sourceID, targetID, "compose", "", 0, false)
			}
		}
	}

	// 4. Ingress path detected without labels: published services depend on the
	// reverse proxy, and the proxy depends on the tunnel (cloudflared) for
	// external availability. The catalog models a single proxy: pick the one
	// the NPM integration manages, never the last NPM container seen.
	proxyID := selectCatalogProxy(services, proxies, hint)
	proxyNode := ""
	if idx, ok := byID[proxyID]; ok {
		proxyNode = services[idx].Node
	}
	for _, proxy := range proxies {
		if !proxy.Enabled || proxy.ForwardHost == "" || proxyID == "" {
			continue
		}
		targetID := ""
		for _, service := range services {
			if proxyNode != "" && service.Node != proxyNode {
				continue
			}
			if strings.EqualFold(service.Name, proxy.ForwardHost) || strings.EqualFold(service.Service, proxy.ForwardHost) {
				targetID = service.ID
				break
			}
		}
		if targetID == "" {
			for _, service := range services {
				if strings.EqualFold(service.Name, proxy.ForwardHost) || strings.EqualFold(service.Service, proxy.ForwardHost) {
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
			idx := byID[targetID]
			services[idx].URLs = uniqueSorted(append(services[idx].URLs, scheme+"://"+domain))
			add(targetID, proxyID, "ingress", domain, 0, false)
		}
	}

	// Tunnel chain: a proxy cannot publish anything if the tunnel it uses is
	// down. Prefer a tunnel on the proxy node; fall back to all detected tunnels.
	if proxyID != "" {
		tunnels := []string{}
		for _, service := range services {
			if service.Role == catalogRoleTunnel {
				if proxyNode == "" || service.Node == proxyNode {
					tunnels = append(tunnels, service.ID)
				}
			}
		}
		if len(tunnels) == 0 {
			for _, service := range services {
				if service.Role == catalogRoleTunnel {
					tunnels = append(tunnels, service.ID)
				}
			}
		}
		for _, tunnelID := range tunnels {
			add(proxyID, tunnelID, "ingress-path", "cloudflared", 0, false)
		}
	}

	// 5. Manual dependencies (highest priority, persisted).
	for _, dependency := range manual {
		if _, ok := byID[dependency.Source]; !ok {
			warnings = append(warnings, fmt.Sprintf("dépendance manuelle %s → %s : source absente", dependency.Source, dependency.Target))
			continue
		}
		if _, ok := byID[dependency.Target]; !ok {
			warnings = append(warnings, fmt.Sprintf("dépendance manuelle %s → %s : cible absente", dependency.Source, dependency.Target))
			continue
		}
		add(dependency.Source, dependency.Target, "manual", dependency.Note, dependency.ID, false)
	}

	dependencies := make([]CatalogDependency, 0)
	for source, targets := range candidates {
		for target, candidate := range targets {
			dependencies = append(dependencies, CatalogDependency{
				ID: candidate.ID, Source: source, Target: target,
				Origin: candidate.Origin, Confidence: candidate.Confidence, Note: candidate.Note,
				Optional: candidate.Optional,
			})
		}
	}
	dependencies = collapseReciprocal(dependencies)
	applyAvailability(services, dependencies)

	sort.Slice(services, func(i, j int) bool {
		if services[i].Node != services[j].Node {
			return services[i].Node < services[j].Node
		}
		if services[i].Stack != services[j].Stack {
			return services[i].Stack < services[j].Stack
		}
		return services[i].Name < services[j].Name
	})
	sort.Slice(dependencies, func(i, j int) bool {
		if dependencies[i].Source != dependencies[j].Source {
			return dependencies[i].Source < dependencies[j].Source
		}
		return dependencies[i].Target < dependencies[j].Target
	})

	return CatalogResponse{
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Services:     services,
		Dependencies: dependencies,
		Warnings:     warnings,
	}
}

// collapseReciprocal merges an A -> B / B -> A pair into a single canonical
// edge flagged bidirectional. Reciprocal inferences (A references B while B
// names A in its settings) otherwise draw two arrows and make both services
// look like a restart cycle even when only one direction is real.
func collapseReciprocal(dependencies []CatalogDependency) []CatalogDependency {
	out := make([]CatalogDependency, 0, len(dependencies))
	index := map[string]int{}
	for _, dependency := range dependencies {
		reverseKey := dependency.Target + "\x00" + dependency.Source
		if idx, ok := index[reverseKey]; ok {
			// Mixed blocking/optional directions must stay distinct: merging
			// them would silently change the availability of one direction.
			if out[idx].Optional != dependency.Optional {
				key := dependency.Source + "\x00" + dependency.Target
				if _, exists := index[key]; !exists {
					index[key] = len(out)
					out = append(out, dependency)
				}
				continue
			}
			merged := mergeReciprocal(out[idx], dependency)
			delete(index, reverseKey)
			index[merged.Source+"\x00"+merged.Target] = idx
			out[idx] = merged
			continue
		}
		key := dependency.Source + "\x00" + dependency.Target
		if _, ok := index[key]; ok {
			continue
		}
		index[key] = len(out)
		out = append(out, dependency)
	}
	return out
}

// mergeReciprocal keeps the strongest origin and canonicalises the direction
// (lexicographic min -> max) so the rendered edge does not flip between
// snapshots.
func mergeReciprocal(a, b CatalogDependency) CatalogDependency {
	keep, other := a, b
	if originPriority(other.Origin) > originPriority(keep.Origin) {
		keep, other = other, keep
	}
	if keep.Note == "" {
		keep.Note = other.Note
	}
	if keep.Source > keep.Target {
		keep.Source, keep.Target = keep.Target, keep.Source
	}
	keep.Bidirectional = true
	return keep
}

// applyAvailability derives a per-service status from the container state and
// the dependency graph. Two kinds of edges are treated differently:
//
//   - ingress / ingress-path edges describe public exposure. If the proxy or
//     the tunnel is down, a published service is still functional internally
//     but not reachable from outside: it is "degraded".
//   - every other edge is a functional dependency. If one is down, the source
//     cannot work: it is "down", and the failure propagates to its dependents.
//
// Services stay in a cycle stable: a cycle of running services is available;
// a cycle containing a stopped service makes the whole cycle unavailable.
func applyAvailability(services []CatalogService, dependencies []CatalogDependency) {
	if len(services) == 0 {
		return
	}
	index := make(map[string]int, len(services))
	for i := range services {
		index[services[i].ID] = i
	}

	functionalDeps := map[string]map[string]bool{}
	optionalDeps := map[string]map[string]bool{}
	ingressDeps := map[string]map[string]bool{}
	add := func(bucket map[string]map[string]bool, source, target string) {
		if _, ok := index[source]; !ok {
			return
		}
		if _, ok := index[target]; !ok {
			return
		}
		if bucket[source] == nil {
			bucket[source] = map[string]bool{}
		}
		bucket[source][target] = true
	}
	for _, dependency := range dependencies {
		if dependency.Origin == "ingress" || dependency.Origin == "ingress-path" {
			add(ingressDeps, dependency.Source, dependency.Target)
			if dependency.Bidirectional {
				add(ingressDeps, dependency.Target, dependency.Source)
			}
			continue
		}
		bucket := functionalDeps
		if dependency.Optional {
			bucket = optionalDeps
		}
		add(bucket, dependency.Source, dependency.Target)
		if dependency.Bidirectional {
			add(bucket, dependency.Target, dependency.Source)
		}
	}

	functional := make(map[string]bool, len(services))
	for i := range services {
		availability, cause := serviceSelfAvailability(services[i])
		services[i].Availability = availability
		services[i].AvailabilityCause = cause
		services[i].AvailabilityBlockedBy = nil
		// An unknown state is not treated as a blocking dependency: it may be a
		// transient agent response. It only affects the service itself.
		functional[services[i].ID] = availability == catalogAvailabilityAvailable ||
			availability == catalogAvailabilityUnknown
	}

	changed := true
	for changed {
		changed = false
		for i := range services {
			id := services[i].ID
			if !functional[id] {
				continue
			}
			for target := range functionalDeps[id] {
				if !functional[target] {
					functional[id] = false
					changed = true
					break
				}
			}
		}
	}

	for i := range services {
		service := &services[i]
		if service.Availability != catalogAvailabilityAvailable {
			continue
		}
		if !functional[service.ID] {
			service.Availability = catalogAvailabilityDown
			service.AvailabilityCause = "dependency"
			service.AvailabilityBlockedBy = unavailableDependencies(service.ID, functionalDeps, functional)
			continue
		}
		if optionalBroken := unavailableDependencies(service.ID, optionalDeps, functional); len(optionalBroken) > 0 {
			service.Availability = catalogAvailabilityDegraded
			service.AvailabilityCause = "optional"
			service.AvailabilityBlockedBy = optionalBroken
			continue
		}
		if !serviceNeedsIngress(*service, ingressDeps) {
			continue
		}
		blocked := ingressChainBroken(service.ID, ingressDeps, functional)
		if len(blocked) == 0 {
			continue
		}
		service.Availability = catalogAvailabilityDegraded
		service.AvailabilityCause = "ingress"
		service.AvailabilityBlockedBy = blocked
	}
}

func serviceSelfAvailability(service CatalogService) (string, string) {
	state := strings.ToLower(strings.TrimSpace(service.State))
	status := strings.ToLower(service.Status)
	switch state {
	case "running":
		switch {
		case strings.Contains(status, "unhealthy"):
			return catalogAvailabilityDown, "unhealthy"
		case strings.Contains(status, "starting"):
			return catalogAvailabilityDegraded, "starting"
		default:
			return catalogAvailabilityAvailable, ""
		}
	case "paused", "restarting", "removing":
		return catalogAvailabilityDown, "state"
	case "exited", "dead", "created":
		return catalogAvailabilityDown, "stopped"
	case "":
		return catalogAvailabilityUnknown, ""
	default:
		return catalogAvailabilityDown, "state"
	}
}

func serviceNeedsIngress(service CatalogService, ingressDeps map[string]map[string]bool) bool {
	if service.Role == catalogRoleProxy || service.Role == catalogRoleTunnel {
		return true
	}
	if len(service.URLs) > 0 {
		return true
	}
	return len(ingressDeps[service.ID]) > 0
}

func unavailableDependencies(source string, deps map[string]map[string]bool, functional map[string]bool) []string {
	blocked := make([]string, 0)
	for target := range deps[source] {
		if !functional[target] {
			blocked = append(blocked, target)
		}
	}
	sort.Strings(blocked)
	return blocked
}

// ingressChainBroken walks the exposure chain (service -> proxy -> tunnel) and
// returns the first services that are not functional. It stops at a broken
// node: the downstream tunnel is irrelevant if the proxy itself is down.
func ingressChainBroken(start string, ingressDeps map[string]map[string]bool, functional map[string]bool) []string {
	seen := map[string]bool{start: true}
	broken := map[string]bool{}
	var walk func(string)
	walk = func(id string) {
		for target := range ingressDeps[id] {
			if seen[target] {
				continue
			}
			seen[target] = true
			if !functional[target] {
				broken[target] = true
				continue
			}
			walk(target)
		}
	}
	walk(start)
	out := make([]string, 0, len(broken))
	for id := range broken {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// splitOptionalDependency interprets the "?" suffix of a guard.depends_on token:
// "redis?" means "redis is useful but its failure must not make me unavailable".
// A bare token is a blocking dependency (the default).
func splitOptionalDependency(token string) (string, bool) {
	token = strings.TrimSpace(token)
	if strings.HasSuffix(token, "?") {
		return strings.TrimSpace(strings.TrimSuffix(token, "?")), true
	}
	return token, false
}

// serviceDependsOn returns the guard.depends_on tokens captured during collect.
// containers and services are parallel-by-ID, so the container matching the
// service ID is looked up by node/name.
func serviceDependsOn(containers []catalogContainer, service CatalogService) []string {
	for _, item := range containers {
		if item.Node == service.Node && item.Name == service.Name {
			return item.Guard.DependsOn
		}
	}
	return nil
}

func serviceEnvHosts(containers []catalogContainer, service CatalogService) []string {
	for _, item := range containers {
		if item.Node == service.Node && item.Name == service.Name {
			return item.EnvHosts
		}
	}
	return nil
}

func registerCatalogRoutes(mux *http.ServeMux, docker *client.Client, hub *agenthub.Hub, db *store.Store, critical *criticalSettings, localNode string) *catalogCollector {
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

	mux.HandleFunc("POST /api/catalog/dependencies", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Source string `json:"source"`
			Target string `json:"target"`
			Note   string `json:"note"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if len(req.Source) > 256 || len(req.Target) > 256 || len(req.Note) > 512 {
			http.Error(w, "dependency fields are too long", http.StatusBadRequest)
			return
		}
		dependency, err := db.AddServiceDependency(req.Source, req.Target, req.Note)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		collector.Invalidate()
		writeJSON(w, http.StatusCreated, dependency)
	})

	mux.HandleFunc("DELETE /api/catalog/dependencies/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid dependency id", http.StatusBadRequest)
			return
		}
		removed, err := db.DeleteServiceDependency(id)
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		if !removed {
			http.Error(w, "dependency not found", http.StatusNotFound)
			return
		}
		collector.Invalidate()
		w.WriteHeader(http.StatusNoContent)
	})
	return collector
}
