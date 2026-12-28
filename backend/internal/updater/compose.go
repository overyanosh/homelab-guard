package updater

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
	"gopkg.in/yaml.v3"
)

// ComposeService is the subset of a docker-compose service definition that the
// apply engine understands.
type ComposeService struct {
	Service       string
	Image         string
	ContainerName string
	Restart       string
	Ports         []string
	Environment   map[string]string
	Volumes       []string
	Command       []string
	Entrypoint    []string
	EntrypointSet bool
	User          string
	WorkingDir    string
	Privileged    bool
	Init          *bool
	CapAdd        []string
	CapDrop       []string
	SecurityOpt   []string
	ExtraHosts    []string
	DNS           []string
	Tmpfs         []string
	StopTimeout   *int
	Healthcheck   *container.HealthConfig
	NetworkMode   string
	Networks      []ServiceNetwork
	Labels        map[string]string
	DependsOn     []string
}

// ComposeNetworkDef is a top-level network declaration.
type ComposeNetworkDef struct {
	Key      string
	Name     string
	External bool
	Driver   string
}

// ServiceNetwork is one resolved network attachment of a service.
type ServiceNetwork struct {
	Name     string
	External bool
	Driver   string
	Aliases  []string
	IPv4     string
	IPv6     string
}

// ApplyResult reports the outcome of applying a compose definition.
type ApplyResult struct {
	ContainerName string `json:"container_name"`
	Image         string `json:"image"`
	Status        string `json:"status"` // applied | rolled-back
	Message       string `json:"message,omitempty"`
	Logs          string `json:"logs,omitempty"`
	AIDiagnosis   string `json:"ai_diagnosis,omitempty"`
}

var (
	envBracedRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)
	envPlainRe  = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// ParseDotEnv parses KEY=VALUE lines (ignoring comments and blank lines).
func ParseDotEnv(raw string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = strings.Trim(val, `"'`)
		out[key] = val
	}
	return out
}

// substituteEnv expands ${VAR}, ${VAR:-default} and $VAR using vars.
func substituteEnv(s string, vars map[string]string) string {
	s = envBracedRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := envBracedRe.FindStringSubmatch(m)
		if v, ok := vars[sub[1]]; ok {
			return v
		}
		return sub[2]
	})
	return envPlainRe.ReplaceAllStringFunc(s, func(m string) string {
		name := strings.TrimPrefix(m, "$")
		if v, ok := vars[name]; ok {
			return v
		}
		return m
	})
}

// ParseComposeService extracts a single service definition from a compose YAML
// document, expanding ${VAR} references using vars. The service is resolved by:
// exact key, then a matching container_name, then the only declared service.
func ParseComposeService(doc, service string, vars map[string]string) (*ComposeService, error) {
	return ParseComposeServiceProject(doc, service, vars, "")
}

// ParseComposeServiceProject is ParseComposeService with a compose project name.
// Non-external networks are then resolved as <project>_<key>, matching what
// docker compose does.
func ParseComposeServiceProject(doc, service string, vars map[string]string, project string) (*ComposeService, error) {
	var parsed struct {
		Services map[string]map[string]any `yaml:"services"`
		Networks map[string]any            `yaml:"networks"`
	}
	if err := yaml.Unmarshal([]byte(doc), &parsed); err != nil {
		return nil, fmt.Errorf("invalid compose YAML: %w", err)
	}
	if len(parsed.Services) == 0 {
		return nil, fmt.Errorf("compose file declares no services")
	}

	names := make([]string, 0, len(parsed.Services))
	for name := range parsed.Services {
		names = append(names, name)
	}
	sort.Strings(names)

	rawSvc, ok := parsed.Services[service]
	if !ok {
		// A service may declare container_name different from its key.
		for _, name := range names {
			if cn, _ := parsed.Services[name]["container_name"].(string); strings.TrimSpace(cn) == service {
				service, rawSvc, ok = name, parsed.Services[name], true
				break
			}
		}
	}
	if !ok {
		// Without an explicit choice, a single-service file is unambiguous.
		if len(parsed.Services) == 1 {
			service = names[0]
			rawSvc = parsed.Services[service]
		} else {
			return nil, fmt.Errorf(
				"service %q introuvable — services disponibles : %s. Indiquez le service à déployer.",
				service, strings.Join(names, ", "),
			)
		}
	}

	svc := &ComposeService{
		Service:     service,
		Environment: map[string]string{},
		Labels:      map[string]string{},
	}

	svc.Image = substituteEnv(strVal(rawSvc["image"]), vars)
	svc.ContainerName = substituteEnv(strVal(rawSvc["container_name"]), vars)
	svc.Restart = strVal(rawSvc["restart"])
	svc.NetworkMode = strVal(rawSvc["network_mode"])
	netDefs := parseNetworkDefs(parsed.Networks)
	if svc.NetworkMode == "" {
		svc.Networks = parseServiceNetworks(rawSvc["networks"], netDefs, project)
	}

	for _, p := range listVal(rawSvc["ports"]) {
		svc.Ports = append(svc.Ports, substituteEnv(p, vars))
	}
	for _, v := range listVal(rawSvc["volumes"]) {
		svc.Volumes = append(svc.Volumes, substituteEnv(v, vars))
	}
	for k, v := range mapVal(rawSvc["environment"]) {
		svc.Environment[k] = substituteEnv(v, vars)
	}
	for k, v := range mapVal(rawSvc["labels"]) {
		svc.Labels[k] = substituteEnv(v, vars)
	}
	if raw, ok := rawSvc["command"]; ok {
		command, err := parseCommandValue(raw, vars)
		if err != nil {
			return nil, fmt.Errorf("service %q command: %w", service, err)
		}
		svc.Command = command
	}

	if raw, ok := rawSvc["entrypoint"]; ok {
		svc.EntrypointSet = true
		entrypoint, err := parseCommandValue(raw, vars)
		if err != nil {
			return nil, fmt.Errorf("service %q entrypoint: %w", service, err)
		}
		svc.Entrypoint = entrypoint
	}
	svc.User = substituteEnv(strVal(rawSvc["user"]), vars)
	svc.WorkingDir = substituteEnv(strVal(rawSvc["working_dir"]), vars)
	svc.Privileged, _ = rawSvc["privileged"].(bool)
	if raw, ok := rawSvc["init"].(bool); ok {
		svc.Init = &raw
	}
	svc.CapAdd = stringOrList(rawSvc["cap_add"], vars)
	svc.CapDrop = stringOrList(rawSvc["cap_drop"], vars)
	svc.SecurityOpt = stringOrList(rawSvc["security_opt"], vars)
	svc.ExtraHosts = parseExtraHosts(rawSvc["extra_hosts"], vars)
	svc.DNS = stringOrList(rawSvc["dns"], vars)
	svc.Tmpfs = stringOrList(rawSvc["tmpfs"], vars)
	if raw := strings.TrimSpace(strVal(rawSvc["stop_grace_period"])); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			seconds := int(d.Seconds())
			svc.StopTimeout = &seconds
		}
	}
	svc.Healthcheck = parseHealthcheck(rawSvc["healthcheck"])
	svc.DependsOn = parseDependsOn(rawSvc["depends_on"])

	return svc, nil
}

// parseDependsOn accepts both the short list form and the long map form.
func parseDependsOn(v any) []string {
	switch value := v.(type) {
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			if name := strings.TrimSpace(strVal(item)); name != "" {
				out = append(out, name)
			}
		}
		return out
	case map[string]any:
		out := make([]string, 0, len(value))
		for name := range value {
			out = append(out, name)
		}
		sort.Strings(out)
		return out
	default:
		return nil
	}
}

// stringOrList normalises compose values that accept either a scalar or a list.
func stringOrList(v any, vars map[string]string) []string {
	switch value := v.(type) {
	case string:
		value = substituteEnv(value, vars)
		if strings.TrimSpace(value) == "" {
			return nil
		}
		return []string{value}
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			out = append(out, substituteEnv(strVal(item), vars))
		}
		return out
	default:
		return nil
	}
}

// parseExtraHosts accepts both ["name:ip"] and the map form.
func parseExtraHosts(v any, vars map[string]string) []string {
	switch value := v.(type) {
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			out = append(out, substituteEnv(strVal(item), vars))
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out := make([]string, 0, len(keys))
		for _, key := range keys {
			out = append(out, key+":"+substituteEnv(strVal(value[key]), vars))
		}
		return out
	default:
		return nil
	}
}

// parseHealthcheck converts the compose healthcheck block to Docker's config.
func parseHealthcheck(v any) *container.HealthConfig {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	if disabled, _ := m["disable"].(bool); disabled {
		return &container.HealthConfig{Test: []string{"NONE"}}
	}
	test := listVal(m["test"])
	if len(test) == 0 {
		return nil
	}
	hc := &container.HealthConfig{Test: test}
	if d, err := time.ParseDuration(strVal(m["interval"])); err == nil {
		hc.Interval = d
	}
	if d, err := time.ParseDuration(strVal(m["timeout"])); err == nil {
		hc.Timeout = d
	}
	if d, err := time.ParseDuration(strVal(m["start_period"])); err == nil {
		hc.StartPeriod = d
	}
	if retries, err := strconv.Atoi(strVal(m["retries"])); err == nil {
		hc.Retries = retries
	}
	return hc
}

// parseNetworkDefs normalises the top-level networks block.
func parseNetworkDefs(raw map[string]any) map[string]ComposeNetworkDef {
	out := make(map[string]ComposeNetworkDef, len(raw))
	for key, value := range raw {
		def := ComposeNetworkDef{Key: key}
		switch v := value.(type) {
		case string:
			def.Name = strings.TrimSpace(v)
		case map[string]any:
			def.Name = strings.TrimSpace(strVal(v["name"]))
			def.Driver = strings.TrimSpace(strVal(v["driver"]))
			def.External, _ = v["external"].(bool)
		}
		out[key] = def
	}
	return out
}

// resolveNetworkDef computes the runtime network name. External networks keep
// their key (unless an explicit name is set); internal ones are prefixed with
// the compose project name.
func resolveNetworkDef(key string, defs map[string]ComposeNetworkDef, project string) ComposeNetworkDef {
	def, ok := defs[key]
	if !ok {
		def = ComposeNetworkDef{Key: key}
	}
	if def.Name != "" {
		return def
	}
	switch {
	case def.External:
		def.Name = key
	case project != "":
		def.Name = project + "_" + key
	default:
		def.Name = key
	}
	return def
}

// parseServiceNetworks accepts both the short list form and the long map form.
func parseServiceNetworks(raw any, defs map[string]ComposeNetworkDef, project string) []ServiceNetwork {
	var out []ServiceNetwork
	switch value := raw.(type) {
	case []any:
		for _, item := range value {
			key := strings.TrimSpace(strVal(item))
			if key == "" {
				continue
			}
			def := resolveNetworkDef(key, defs, project)
			out = append(out, ServiceNetwork{
				Name:     def.Name,
				External: def.External,
				Driver:   def.Driver,
			})
		}
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			def := resolveNetworkDef(key, defs, project)
			sn := ServiceNetwork{
				Name:     def.Name,
				External: def.External,
				Driver:   def.Driver,
			}
			if m, ok := value[key].(map[string]any); ok {
				sn.Aliases = listVal(m["aliases"])
				sn.IPv4 = strings.TrimSpace(strVal(m["ipv4_address"]))
				sn.IPv6 = strings.TrimSpace(strVal(m["ipv6_address"]))
			}
			out = append(out, sn)
		}
	}
	return out
}

func strVal(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

// listVal flattens a compose list that may mix scalars and maps.
func listVal(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			// Long syntax (e.g. ports/volumes): keep a simple textual form.
			switch {
			case m["target"] != nil && m["published"] != nil:
				proto := strVal(m["protocol"])
				if proto == "" {
					proto = "tcp"
				}
				s := strVal(m["published"]) + ":" + strVal(m["target"]) + "/" + proto
				if ip := strVal(m["host_ip"]); ip != "" {
					s = ip + ":" + s
				}
				out = append(out, s)
			case m["source"] != nil && m["target"] != nil:
				s := strVal(m["source"]) + ":" + strVal(m["target"])
				if r, ok := m["read_only"].(bool); ok && r {
					s += ":ro"
				}
				out = append(out, s)
			}
			continue
		}
		out = append(out, strVal(item))
	}
	return out
}

// mapVal normalises both map and "K=V" list forms of environment/labels.
func mapVal(v any) map[string]string {
	out := map[string]string{}
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			out[k] = strVal(val)
		}
	case []any:
		for _, item := range t {
			s := strVal(item)
			if i := strings.IndexByte(s, '='); i > 0 {
				out[s[:i]] = s[i+1:]
			} else if s != "" {
				out[s] = ""
			}
		}
	}
	return out
}

// parsePort parses "80", "8080:80", "127.0.0.1:8080:80/udp".
func parsePort(spec string) (nat.Port, nat.PortBinding, error) {
	proto := "tcp"
	if i := strings.LastIndexByte(spec, '/'); i > 0 {
		proto = strings.ToLower(spec[i+1:])
		spec = spec[:i]
	}
	parts := strings.Split(spec, ":")
	var containerPort, hostPort, hostIP string
	switch len(parts) {
	case 1:
		containerPort = parts[0]
	case 2:
		hostPort, containerPort = parts[0], parts[1]
	case 3:
		hostIP, hostPort, containerPort = parts[0], parts[1], parts[2]
	default:
		return "", nat.PortBinding{}, fmt.Errorf("invalid port mapping %q", spec)
	}
	if _, err := strconv.Atoi(containerPort); err != nil {
		return "", nat.PortBinding{}, fmt.Errorf("invalid container port in %q", spec)
	}
	port, err := nat.NewPort(proto, containerPort)
	if err != nil {
		return "", nat.PortBinding{}, err
	}
	return port, nat.PortBinding{HostIP: hostIP, HostPort: hostPort}, nil
}

// ApplyCompose recreates containerID using the edited compose definition. The
// original container is kept under a backup name until the new one is running
// (and healthy, when a healthcheck exists); otherwise it is restored.
func (e *Engine) ApplyCompose(ctx context.Context, containerID, service, composeDoc, dotEnv string) (*ApplyResult, error) {
	vars := ParseDotEnv(dotEnv)
	insp, err := e.docker.ContainerInspect(ctx, containerID)
	if err != nil {
		return nil, fmt.Errorf("inspect failed: %w", err)
	}
	name := strings.TrimPrefix(insp.Name, "/")

	// Resolve non-external networks against the container's compose project.
	project := ""
	if insp.Config != nil {
		project = strings.TrimSpace(insp.Config.Labels["com.docker.compose.project"])
	}
	svc, err := ParseComposeServiceProject(composeDoc, service, vars, project)
	if err != nil {
		return nil, err
	}

	// Never recreate the container that is serving this very request.
	if self, err := os.Hostname(); err == nil && self != "" && strings.HasPrefix(insp.ID, self) {
		return nil, fmt.Errorf("refusing to recreate the Homelab Guard container itself (%s); apply from a remote agent instead", name)
	}

	imageRef := svc.Image
	if imageRef == "" && insp.Config != nil {
		imageRef = insp.Config.Image
	}
	if imageRef == "" {
		return nil, fmt.Errorf("compose definition has no image")
	}

	// Best-effort pull so "apply" picks up the latest tag; ignore failures
	// (offline hosts must still be able to recreate from the local image).
	pullCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	if rc, err := e.docker.ImagePull(pullCtx, imageRef, image.PullOptions{}); err == nil {
		_, _ = io.Copy(io.Discard, rc)
		_ = rc.Close()
	}
	cancel()

	if err := e.ensureServiceNetworks(ctx, svc.Networks, project); err != nil {
		return nil, err
	}

	newCfg, newHC, netCfg, err := buildConfig(insp, svc, imageRef)
	if err != nil {
		return nil, err
	}

	backupName := fmt.Sprintf("%s__guard_backup_%d", name, time.Now().Unix())
	if err := e.docker.ContainerRename(ctx, insp.ID, backupName); err != nil {
		return nil, fmt.Errorf("failed to rename current container: %w", err)
	}

	stopTimeout := 15
	_ = e.docker.ContainerStop(ctx, insp.ID, container.StopOptions{Timeout: &stopTimeout})

	created, err := e.docker.ContainerCreate(ctx, newCfg, newHC, netCfg, nil, name)
	if err != nil {
		e.restoreBackup(insp.ID, backupName, name)
		return nil, fmt.Errorf("failed to create new container (previous container restored): %w", err)
	}

	if err := e.docker.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		e.rollback(ctx, created.ID, insp.ID, backupName, name)
		result := &ApplyResult{
			ContainerName: name,
			Image:         imageRef,
			Status:        "rolled-back",
			Message:       fmt.Sprintf("new container failed to start: %v", err),
		}
		result.Logs = e.collectContainerLogs(ctx, created.ID)
		result.AIDiagnosis = e.requestAIDiagnosis(name, "compose apply failed to start", result.Logs)
		return result, nil
	}

	reason, healthPending := e.waitUntilReady(ctx, created.ID)
	if reason != "" {
		logs := e.collectContainerLogs(ctx, created.ID)
		e.rollback(ctx, created.ID, insp.ID, backupName, name)
		return &ApplyResult{
			ContainerName: name,
			Image:         imageRef,
			Status:        "rolled-back",
			Message:       reason,
			Logs:          logs,
			AIDiagnosis:   e.requestAIDiagnosis(name, "compose apply failed health check", logs),
		}, nil
	}

	// Success: drop the backup.
	force := true
	_ = e.docker.ContainerRemove(context.Background(), insp.ID, container.RemoveOptions{Force: force})

	message := "container recreated from compose definition"
	if healthPending {
		message += "; health check still starting"
	}
	return &ApplyResult{
		ContainerName: name,
		Image:         imageRef,
		Status:        "applied",
		Message:       message,
	}, nil
}

// CreateFromCompose creates and starts a brand-new container from a compose
// service definition. On failure the half-created container is removed.
func (e *Engine) CreateFromCompose(ctx context.Context, name, service, composeDoc, dotEnv string) (*ApplyResult, error) {
	vars := ParseDotEnv(dotEnv)
	if strings.TrimSpace(service) == "" {
		service = name
	}
	svc, err := ParseComposeService(composeDoc, service, vars)
	if err != nil {
		return nil, err
	}

	containerName := strings.TrimPrefix(strings.TrimSpace(name), "/")
	if containerName == "" {
		containerName = strings.TrimPrefix(svc.ContainerName, "/")
	}
	if !validContainerName(containerName) {
		return nil, fmt.Errorf("invalid container name %q (allowed: letters, digits, '_', '.', '-')", containerName)
	}
	if strings.TrimSpace(svc.Image) == "" {
		return nil, fmt.Errorf("compose definition has no image")
	}

	log.Printf("compose create: name=%q service=%q image=%q", containerName, service, svc.Image)

	// Fail early with an actionable message when the name is already taken.
	if existing, err := e.docker.ContainerList(ctx, container.ListOptions{All: true}); err == nil {
		for _, c := range existing {
			for _, n := range c.Names {
				if strings.TrimPrefix(n, "/") == containerName {
					return nil, fmt.Errorf(
						"un conteneur nommé %q existe déjà (id %s) : choisissez un autre nom ou supprimez-le d'abord",
						containerName, c.ID[:12],
					)
				}
			}
		}
	}

	// Best-effort pull so a missing image can still be created.
	pullCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	if rc, err := e.docker.ImagePull(pullCtx, svc.Image, image.PullOptions{}); err == nil {
		_, _ = io.Copy(io.Discard, rc)
		_ = rc.Close()
	}
	cancel()

	cfg, hc, netCfg, err := buildConfig(dockerTypes.ContainerJSON{}, svc, svc.Image)
	if err != nil {
		return nil, err
	}
	cfg.Hostname = ""

	created, err := e.docker.ContainerCreate(ctx, cfg, hc, netCfg, nil, containerName)
	if err != nil {
		return nil, fmt.Errorf("failed to create container: %w", err)
	}

	force := true
	if err := e.docker.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		logs := e.collectContainerLogs(ctx, created.ID)
		_ = e.docker.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: force})
		return &ApplyResult{
			ContainerName: containerName,
			Image:         svc.Image,
			Status:        "failed",
			Message:       fmt.Sprintf("container failed to start: %v", err),
			Logs:          logs,
			AIDiagnosis:   e.requestAIDiagnosis(containerName, "compose create failed to start", logs),
		}, nil
	}

	reason, healthPending := e.waitUntilReady(ctx, created.ID)
	if reason != "" {
		logs := e.collectContainerLogs(ctx, created.ID)
		_ = e.docker.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: force})
		return &ApplyResult{
			ContainerName: containerName,
			Image:         svc.Image,
			Status:        "failed",
			Message:       reason,
			Logs:          logs,
			AIDiagnosis:   e.requestAIDiagnosis(containerName, "compose create failed health check", logs),
		}, nil
	}

	message := "container created and started"
	if healthPending {
		message += "; health check still starting"
	}
	return &ApplyResult{
		ContainerName: containerName,
		Image:         svc.Image,
		Status:        "created",
		Message:       message,
	}, nil
}

var containerNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func validContainerName(name string) bool {
	return containerNameRe.MatchString(name)
}

// StackServiceResult reports the outcome for one service of a stack.
type StackServiceResult struct {
	Service       string `json:"service"`
	ContainerName string `json:"container_name"`
	Status        string `json:"status"` // created | updated | failed
	Message       string `json:"message,omitempty"`
	Logs          string `json:"logs,omitempty"`
}

// ParseComposeServices parses every service of a compose document.
func ParseComposeServices(doc string, vars map[string]string) ([]*ComposeService, error) {
	return ParseComposeServicesProject(doc, vars, "")
}

// ParseComposeServicesProject parses every service and resolves non-external
// networks against the compose project name.
func ParseComposeServicesProject(doc string, vars map[string]string, project string) ([]*ComposeService, error) {
	var parsed struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(doc), &parsed); err != nil {
		return nil, fmt.Errorf("invalid compose YAML: %w", err)
	}
	if len(parsed.Services) == 0 {
		return nil, fmt.Errorf("compose file declares no services")
	}
	names := make([]string, 0, len(parsed.Services))
	for n := range parsed.Services {
		names = append(names, n)
	}
	sort.Strings(names)

	out := make([]*ComposeService, 0, len(names))
	for _, name := range names {
		svc, err := ParseComposeServiceProject(doc, name, vars, project)
		if err != nil {
			return nil, err
		}
		out = append(out, svc)
	}
	return orderComposeServices(out), nil
}

// orderComposeServices sorts services so that a dependency is deployed before
// the services that declare it in depends_on. A database is therefore updated
// before its application, which keeps a failed database upgrade from being
// followed by an application that expects the new schema. Ties are broken
// alphabetically and a dependency cycle falls back to the alphabetical order.
func orderComposeServices(services []*ComposeService) []*ComposeService {
	byName := make(map[string]*ComposeService, len(services))
	for _, svc := range services {
		byName[svc.Service] = svc
	}
	indegree := make(map[string]int, len(services))
	dependents := make(map[string][]string, len(services))
	for _, svc := range services {
		indegree[svc.Service] += 0
		for _, dep := range svc.DependsOn {
			if dep == svc.Service {
				continue
			}
			if _, ok := byName[dep]; !ok {
				continue
			}
			indegree[svc.Service]++
			dependents[dep] = append(dependents[dep], svc.Service)
		}
	}

	ready := make([]string, 0, len(services))
	for _, svc := range services {
		if indegree[svc.Service] == 0 {
			ready = append(ready, svc.Service)
		}
	}
	sort.Strings(ready)

	out := make([]*ComposeService, 0, len(services))
	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]
		out = append(out, byName[name])
		for _, next := range dependents[name] {
			indegree[next]--
			if indegree[next] == 0 {
				ready = append(ready, next)
				sort.Strings(ready)
			}
		}
	}
	if len(out) != len(services) {
		// Dependency cycle: keep a deterministic order rather than blocking the
		// deployment.
		sort.Slice(services, func(i, j int) bool { return services[i].Service < services[j].Service })
		return services
	}
	return out
}

// ensureServiceNetworks creates the non-external networks declared by a service
// and verifies that external ones exist. Without this, containers created from a
// compose document silently fall back to the default bridge network.
func (e *Engine) ensureServiceNetworks(ctx context.Context, networks []ServiceNetwork, project string) error {
	for _, n := range networks {
		if _, err := e.docker.NetworkInspect(ctx, n.Name, network.InspectOptions{}); err == nil {
			continue
		}
		if n.External {
			return fmt.Errorf("external network %q not found", n.Name)
		}
		opts := network.CreateOptions{
			Driver: n.Driver,
			Labels: map[string]string{
				"com.docker.compose.project": project,
				"com.docker.compose.network": n.Name,
			},
		}
		if _, err := e.docker.NetworkCreate(ctx, n.Name, opts); err != nil {
			// A concurrent creation may have won the race.
			if _, inspectErr := e.docker.NetworkInspect(ctx, n.Name, network.InspectOptions{}); inspectErr == nil {
				continue
			}
			return fmt.Errorf("create network %q: %w", n.Name, err)
		}
	}
	return nil
}

// DeployStack creates (or recreates) one container per service of a compose
// document. Containers are labelled with guard.stack=<name> so the stack can be
// listed and torn down later.
//
// A redeployment never deletes a running container before the replacement has
// been created and started: the previous container is renamed, kept as a
// backup, and restored automatically if the new one fails to start or becomes
// unhealthy. Services are processed in depends_on order, and a failure stops
// the remaining services so an application is not updated after its database
// rolled back.
func (e *Engine) DeployStack(ctx context.Context, stackName, composeDoc, dotEnv string) ([]StackServiceResult, error) {
	stackName = strings.TrimSpace(stackName)
	if !validContainerName(stackName) {
		return nil, fmt.Errorf("invalid stack name %q (allowed: letters, digits, '_', '.', '-')", stackName)
	}
	vars := ParseDotEnv(dotEnv)
	services, err := ParseComposeServicesProject(composeDoc, vars, stackName)
	if err != nil {
		return nil, err
	}

	existing := map[string]dockerTypes.Container{}
	if list, err := e.docker.ContainerList(ctx, container.ListOptions{All: true}); err == nil {
		for _, c := range list {
			for _, n := range c.Names {
				existing[strings.TrimPrefix(n, "/")] = c
			}
		}
	}

	results := make([]StackServiceResult, 0, len(services))
	aborted := false
	for _, svc := range services {
		res := StackServiceResult{Service: svc.Service}
		containerName := strings.TrimSpace(svc.ContainerName)
		if containerName == "" {
			containerName = fmt.Sprintf("%s-%s", stackName, svc.Service)
		}
		res.ContainerName = containerName

		if aborted {
			res.Status = "skipped"
			res.Message = "non déployé : un service précédent a échoué et a été restauré"
			results = append(results, res)
			continue
		}
		if !validContainerName(containerName) {
			res.Status = "failed"
			res.Message = "nom de conteneur invalide"
			aborted = true
			results = append(results, res)
			continue
		}
		if strings.TrimSpace(svc.Image) == "" {
			res.Status = "failed"
			res.Message = "image requise"
			aborted = true
			results = append(results, res)
			continue
		}

		// Prepare the replacement before touching the running container: a pull
		// or a missing external network must not leave the stack half-removed.
		pullCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		if rc, err := e.docker.ImagePull(pullCtx, svc.Image, image.PullOptions{}); err == nil {
			_, _ = io.Copy(io.Discard, rc)
			_ = rc.Close()
		}
		cancel()

		if err := e.ensureServiceNetworks(ctx, svc.Networks, stackName); err != nil {
			res.Status = "failed"
			res.Message = err.Error()
			aborted = true
			results = append(results, res)
			continue
		}

		// Recreate only containers owned by this stack. Stacks deployed outside
		// Homelab Guard only carry the native compose project label, accepted here
		// through stackOf.
		current, exists := existing[containerName]
		if exists && !strings.EqualFold(stackOf(current), stackName) {
			res.Status = "failed"
			res.Message = fmt.Sprintf("le nom %q est déjà utilisé par un conteneur hors stack", containerName)
			aborted = true
			results = append(results, res)
			continue
		}

		if svc.Labels == nil {
			svc.Labels = map[string]string{}
		}
		svc.Labels["guard.stack"] = stackName
		svc.Labels["guard.service"] = svc.Service
		svc.Labels["com.docker.compose.project"] = stackName
		svc.Labels["com.docker.compose.service"] = svc.Service
		svc.ContainerName = containerName

		cfg, hc, netCfg, err := buildConfig(dockerTypes.ContainerJSON{}, svc, svc.Image)
		if err != nil {
			res.Status = "failed"
			res.Message = err.Error()
			aborted = true
			results = append(results, res)
			continue
		}
		cfg.Hostname = ""

		stateful := labels.IsStatefulImage(svc.Image)
		stopTimeout := 15
		if svc.StopTimeout != nil && *svc.StopTimeout > 0 {
			stopTimeout = *svc.StopTimeout
		} else if stateful {
			stopTimeout = 60
		}

		if exists {
			outcome := e.swapWithBackup(ctx, swapSpec{
				ContainerID:  current.ID,
				Name:         containerName,
				Config:       cfg,
				HostConfig:   hc,
				Networking:   netCfg,
				StopTimeout:  stopTimeout,
				RestoreStart: strings.EqualFold(current.State, "running"),
				Settle:       settleDuration(stateful),
			})
			if outcome.Err != nil {
				res.Status = "failed"
				res.Message = outcome.Err.Error()
				aborted = true
				results = append(results, res)
				continue
			}
			if outcome.Failure != "" {
				res.Status = "rolled-back"
				res.Message = fmt.Sprintf("conteneur précédent restauré : %s", outcome.Failure)
				res.Logs = outcome.Logs
				aborted = true
				results = append(results, res)
				continue
			}
			res.Status = "updated"
			if outcome.HealthPending {
				res.Message = "conteneur démarré ; health check encore en cours"
			}
			results = append(results, res)
			continue
		}

		created, err := e.docker.ContainerCreate(ctx, cfg, hc, netCfg, nil, containerName)
		if err != nil {
			res.Status = "failed"
			res.Message = err.Error()
			aborted = true
			results = append(results, res)
			continue
		}
		if err := e.docker.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
			logs := e.collectContainerLogs(ctx, created.ID)
			force := true
			_ = e.docker.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: force})
			res.Status = "failed"
			res.Message = err.Error()
			res.Logs = logs
			aborted = true
			results = append(results, res)
			continue
		}
		reason, healthPending := e.waitUntilReady(ctx, created.ID)
		if reason != "" {
			logs := e.collectContainerLogs(ctx, created.ID)
			force := true
			_ = e.docker.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: force})
			res.Status = "failed"
			res.Message = reason
			res.Logs = logs
			aborted = true
			results = append(results, res)
			continue
		}
		res.Status = "created"
		if healthPending {
			res.Message = "container running; health check still starting"
		}
		results = append(results, res)
	}

	return results, nil
}

// stackOf returns the stack a container belongs to, if any.
func stackOf(c dockerTypes.Container) string {
	if v := strings.TrimSpace(c.Labels["guard.stack"]); v != "" {
		return v
	}
	if v := strings.TrimSpace(c.Labels["com.docker.compose.project"]); v != "" {
		return v
	}
	return ""
}

// RemoveStack stops and removes every container belonging to a stack. Failures
// are reported per container instead of aborting the whole teardown.
func (e *Engine) RemoveStack(ctx context.Context, stackName string) (removed []string, failed []string) {
	removed = []string{}
	failed = []string{}

	list, err := e.docker.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return removed, []string{"list containers: " + err.Error()}
	}

	force := true
	timeout := 10
	matched := 0
	for _, c := range list {
		if !strings.EqualFold(stackOf(c), stackName) {
			continue
		}
		matched++
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		if name == "" {
			name = c.ID[:12]
		}
		_ = e.docker.ContainerStop(ctx, c.ID, container.StopOptions{Timeout: &timeout})
		if err := e.docker.ContainerRemove(context.Background(), c.ID, container.RemoveOptions{Force: force}); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		removed = append(removed, name)
	}
	log.Printf("stack down: name=%q matched=%d removed=%d failed=%d", stackName, matched, len(removed), len(failed))
	return removed, failed
}

// buildConfig derives Config/HostConfig from the inspected container, overridden
// by the compose service fields.
func buildConfig(insp dockerTypes.ContainerJSON, svc *ComposeService, imageRef string) (*container.Config, *container.HostConfig, *network.NetworkingConfig, error) {
	// ContainerJSON embeds *ContainerJSONBase: when building from scratch (new
	// container) it is nil, so make sure the embedded struct exists.
	if insp.ContainerJSONBase == nil {
		insp.ContainerJSONBase = &dockerTypes.ContainerJSONBase{}
	}

	cfg := container.Config{Image: imageRef}
	if insp.Config != nil {
		cfg = *insp.Config
		cfg.Image = imageRef
	}

	hc := container.HostConfig{}
	if insp.HostConfig != nil {
		hc = *insp.HostConfig
	}
	// Podman reports these cgroup-v1-only knobs (often as explicit zero values).
	// Re-sending them makes crun fail on cgroup v2 ("cannot set memory
	// swappiness with cgroupv2"), so drop them when recreating the container.
	hc.Resources.MemorySwappiness = nil
	hc.Resources.OomKillDisable = nil

	if svc.ContainerName != "" {
		// Kept for parity with compose semantics; the engine uses the existing name.
		cfg.Hostname = ""
	}
	if svc.Restart != "" {
		hc.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyMode(svc.Restart)}
	} else {
		hc.RestartPolicy = container.RestartPolicy{}
	}
	if svc.NetworkMode != "" {
		hc.NetworkMode = container.NetworkMode(svc.NetworkMode)
	}
	if svc.Command != nil {
		cfg.Cmd = svc.Command
	}
	if svc.EntrypointSet {
		cfg.Entrypoint = svc.Entrypoint
	}
	if svc.User != "" {
		cfg.User = svc.User
	}
	if svc.WorkingDir != "" {
		cfg.WorkingDir = svc.WorkingDir
	}
	if svc.Healthcheck != nil {
		cfg.Healthcheck = svc.Healthcheck
	}
	if svc.Privileged {
		hc.Privileged = true
	}
	if svc.Init != nil {
		hc.Init = svc.Init
	}
	if len(svc.CapAdd) > 0 {
		hc.CapAdd = svc.CapAdd
	}
	if len(svc.CapDrop) > 0 {
		hc.CapDrop = svc.CapDrop
	}
	if len(svc.SecurityOpt) > 0 {
		hc.SecurityOpt = svc.SecurityOpt
	}
	if len(svc.ExtraHosts) > 0 {
		hc.ExtraHosts = svc.ExtraHosts
	}
	if len(svc.DNS) > 0 {
		hc.DNS = svc.DNS
	}
	if len(svc.Tmpfs) > 0 {
		tm := make(map[string]string, len(svc.Tmpfs))
		for _, item := range svc.Tmpfs {
			path, opts, _ := strings.Cut(item, ":")
			tm[path] = opts
		}
		hc.Tmpfs = tm
	}
	if svc.StopTimeout != nil {
		cfg.StopTimeout = svc.StopTimeout
	}

	// Ports
	exposed := nat.PortSet{}
	bindings := nat.PortMap{}
	for _, spec := range svc.Ports {
		port, binding, err := parsePort(spec)
		if err != nil {
			return nil, nil, nil, err
		}
		exposed[port] = struct{}{}
		if binding.HostPort != "" || binding.HostIP != "" {
			bindings[port] = append(bindings[port], binding)
		}
	}
	if len(exposed) > 0 {
		cfg.ExposedPorts = exposed
		hc.PortBindings = bindings
	}

	// Volumes / binds
	if len(svc.Volumes) > 0 {
		binds := make([]string, 0, len(svc.Volumes))
		for _, v := range svc.Volumes {
			binds = append(binds, v)
		}
		hc.Binds = binds
		hc.Mounts = nil
	}

	// Environment
	env := map[string]string{}
	if insp.Config != nil {
		for _, e := range insp.Config.Env {
			if i := strings.IndexByte(e, '='); i > 0 {
				env[e[:i]] = e[i+1:]
			}
		}
	}
	for k, v := range svc.Environment {
		env[k] = v
	}
	if len(env) > 0 {
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cfg.Env = make([]string, 0, len(keys))
		for _, k := range keys {
			cfg.Env = append(cfg.Env, k+"="+env[k])
		}
	}

	// Labels
	if len(svc.Labels) > 0 {
		if cfg.Labels == nil {
			cfg.Labels = map[string]string{}
		}
		for k, v := range svc.Labels {
			cfg.Labels[k] = v
		}
	}

	netCfg := &network.NetworkingConfig{}
	switch {
	case svc.NetworkMode != "":
		// host / none / container:<id> / bridge: Docker resolves it directly.
	case len(svc.Networks) > 0:
		endpoints := make(map[string]*network.EndpointSettings, len(svc.Networks))
		for _, sn := range svc.Networks {
			// Compose publishes the service name as a network alias, which is
			// how services reach each other (`db`, `backend`, ...). Without it
			// only the container name resolves and depends_on-style hostnames
			// break.
			aliases := append([]string{}, sn.Aliases...)
			if svc.Service != "" {
				aliases = append(aliases, svc.Service)
			}
			ep := &network.EndpointSettings{Aliases: aliases}
			if sn.IPv4 != "" || sn.IPv6 != "" {
				ep.IPAMConfig = &network.EndpointIPAMConfig{
					IPv4Address: sn.IPv4,
					IPv6Address: sn.IPv6,
				}
			}
			endpoints[sn.Name] = ep
		}
		hc.NetworkMode = container.NetworkMode(svc.Networks[0].Name)
		netCfg.EndpointsConfig = endpoints
	case insp.NetworkSettings != nil && len(insp.NetworkSettings.Networks) > 0:
		// Recreating an existing container without an explicit networks block:
		// keep every attachment it already had.
		netCfg.EndpointsConfig = insp.NetworkSettings.Networks
	}
	return &cfg, &hc, netCfg, nil
}

// waitUntilReady polls the new container until it is running. Docker
// healthchecks commonly use `start_period: 60s` plus a 30s interval, so
// blocking a deploy on the first healthy status can take minutes even when the
// container is already serving traffic. We therefore only fail on a container
// that exited or was explicitly reported unhealthy; a healthcheck still in its
// "starting" window is reported as pending after a short grace period.
//
// The grace period defaults to 10s and can be tuned with
// GUARD_DEPLOY_HEALTH_GRACE (e.g. "0s" to return immediately, "30s" to wait
// longer for slow starters).
func (e *Engine) waitUntilReady(ctx context.Context, id string) (failure string, healthPending bool) {
	grace := deployHealthGrace()
	started := time.Now()
	for {
		select {
		case <-ctx.Done():
			return "context cancelled while waiting for the container", false
		case <-time.After(500 * time.Millisecond):
		}
		insp, err := e.docker.ContainerInspect(ctx, id)
		if err != nil {
			return fmt.Sprintf("inspect failed: %v", err), false
		}
		if insp.State == nil {
			return "container state unavailable", false
		}
		if !insp.State.Running {
			if insp.State.ExitCode != 0 {
				return fmt.Sprintf("container exited with code %d", insp.State.ExitCode), false
			}
			return "container is not running", false
		}
		if insp.State.Health == nil {
			// No healthcheck: running is the only readiness signal available.
			return "", false
		}
		switch insp.State.Health.Status {
		case "healthy":
			return "", false
		case "unhealthy":
			return "container reported unhealthy", false
		}
		// "starting": stop blocking once the grace period has elapsed. The
		// container stays up and its health keeps being reported by Docker.
		if time.Since(started) >= grace {
			return "", true
		}
	}
}

// deployHealthGrace bounds how long a replacement with a healthcheck may stay
// in the "starting" state before Guard accepts it with a warning. The previous
// container is kept for manual rollback, so a slow healthcheck no longer costs
// the rollback path.
func deployHealthGrace() time.Duration {
	const defaultGrace = 60 * time.Second
	raw := strings.TrimSpace(os.Getenv("GUARD_DEPLOY_VALIDATE_GRACE"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("GUARD_DEPLOY_HEALTH_GRACE"))
	}
	if raw == "" {
		return defaultGrace
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		return defaultGrace
	}
	return d
}

// rollback removes the failed replacement and restores the backup container.
func (e *Engine) rollback(ctx context.Context, failedID, backupID, backupName, originalName string) {
	force := true
	stopTimeout := 10
	_ = e.docker.ContainerStop(ctx, failedID, container.StopOptions{Timeout: &stopTimeout})
	_ = e.docker.ContainerRemove(ctx, failedID, container.RemoveOptions{Force: force})
	e.restoreBackup(backupID, backupName, originalName)
}

// restoreBackup renames the backup container back and starts it again.
func (e *Engine) restoreBackup(backupID, backupName, originalName string) {
	bg := context.Background()
	_ = e.docker.ContainerRename(bg, backupID, originalName)
	_ = e.docker.ContainerStart(bg, backupID, container.StartOptions{})
}
