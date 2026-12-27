package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	dockerTypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/overyanosh/homelab-guard/backend/internal/labels"
)

type UpdateResult struct {
	ContainerName string `json:"container_name"`
	ContainerID   string `json:"container_id,omitempty"`
	Image         string `json:"image"`
	Updated       bool   `json:"updated"`
	Status        string `json:"status"`
	Message       string `json:"message,omitempty"`
	Logs          string `json:"logs,omitempty"`
	AIDiagnosis   string `json:"ai_diagnosis,omitempty"`
}

type Engine struct {
	docker      *client.Client
	aiWorkerURL string
	aiConfig    AIConfigProvider
	httpClient  *http.Client
}

// AIRequestConfig is the optional endpoint/model used for AI diagnosis.
type AIRequestConfig struct {
	BaseURL string
	APIKey  string
	Model   string
}

// AIConfigProvider returns the current AI endpoint configuration.
type AIConfigProvider func() AIRequestConfig

func NewEngine(dockerCli *client.Client, aiWorkerURL string) *Engine {
	return &Engine{
		docker:      dockerCli,
		aiWorkerURL: strings.TrimRight(aiWorkerURL, "/"),
		httpClient:  &http.Client{Timeout: 45 * time.Second},
	}
}

func (e *Engine) SetAIConfigProvider(provider AIConfigProvider) {
	e.aiConfig = provider
}

func (e *Engine) EvaluateAndUpgrade(ctx context.Context, containerID string, force bool) (*UpdateResult, error) {
	return e.EvaluateAndUpgradeTo(ctx, containerID, "", force)
}

// EvaluateAndUpgradeTo can switch the container to a newer image tag before
// running the sandbox test and promotion. An empty targetImage keeps the
// container's current image reference.
func (e *Engine) EvaluateAndUpgradeTo(ctx context.Context, containerID, targetImage string, force bool) (*UpdateResult, error) {
	inspect, err := e.docker.ContainerInspect(ctx, containerID)
	if err != nil {
		return nil, fmt.Errorf("inspect failed: %w", err)
	}

	cfg := labels.ParseDockerLabels(inspect.Config.Labels)
	name := strings.TrimPrefix(inspect.Name, "/")
	currentImage := inspect.Config.Image
	imgRef := currentImage
	if strings.TrimSpace(targetImage) != "" {
		imgRef = strings.TrimSpace(targetImage)
	}

	if !cfg.Enabled && !force {
		return &UpdateResult{ContainerName: name, Image: imgRef, Status: "ignored"}, nil
	}

	// Critical services are never updated automatically (fleet reconcile, cron,
	// auto mode): they require an explicit, confirmed operator action.
	if cfg.Critical && !force {
		return &UpdateResult{ContainerName: name, Image: imgRef, Updated: false, Status: "critical-hold"}, nil
	}

	pullReader, err := e.docker.ImagePull(ctx, imgRef, image.PullOptions{})
	if err != nil {
		return nil, fmt.Errorf("image pull failed: %w", err)
	}
	_, _ = io.Copy(io.Discard, pullReader)
	_ = pullReader.Close()

	newImg, _, err := e.docker.ImageInspectWithRaw(ctx, imgRef)
	if err != nil {
		return nil, fmt.Errorf("new image inspect failed: %w", err)
	}

	if newImg.ID == inspect.Image && imgRef == currentImage {
		return &UpdateResult{ContainerName: name, Image: imgRef, Updated: false, Status: "up-to-date"}, nil
	}

	if cfg.UpdateMode == "notify" && !force {
		return &UpdateResult{ContainerName: name, Image: imgRef, Updated: false, Status: "notify-only"}, nil
	}

	// The sandbox and the promoted container must use the requested image tag.
	inspect.Config.Image = imgRef

	stateful := cfg.IsStateful(imgRef)
	sandboxName := fmt.Sprintf("%s-guard-sandbox-%d", name, time.Now().Unix())
	sandboxID, err := e.startSandbox(ctx, inspect, sandboxName, stateful)
	if err != nil {
		return nil, fmt.Errorf("sandbox creation failed: %w", err)
	}
	defer func() {
		_ = e.docker.ContainerRemove(context.Background(), sandboxID, container.RemoveOptions{Force: true, RemoveVolumes: true})
	}()

	testErr := e.runRegressionTest(ctx, sandboxID, sandboxName, cfg)
	if testErr != nil {
		logs := e.collectContainerLogs(ctx, sandboxID)
		diagnosis := e.requestAIDiagnosis(name, cfg.AIContext, fmt.Sprintf("Test error: %v\n%s", testErr, logs))
		return &UpdateResult{
			ContainerName: name,
			Image:         imgRef,
			Updated:       false,
			// The running container was never touched: this is a validation
			// failure, not a rollback.
			Status:      "test-failed",
			Message:     testErr.Error(),
			Logs:        logs,
			AIDiagnosis: diagnosis,
		}, nil
	}

	// Swap in the new image. The previous container is renamed and stopped but
	// kept until the replacement is running (and healthy when a healthcheck
	// exists). A failure restores it automatically.
	outcome := e.swapContainer(ctx, inspect, name, cfg)
	if outcome.Err != nil {
		return nil, outcome.Err
	}
	if outcome.Failure != "" {
		diagnosis := e.requestAIDiagnosis(name, cfg.AIContext, fmt.Sprintf("%s\n%s", outcome.Failure, outcome.Logs))
		return &UpdateResult{
			ContainerName: name,
			Image:         imgRef,
			Updated:       false,
			Status:        "rolled-back",
			Message:       outcome.Failure,
			Logs:          outcome.Logs,
			AIDiagnosis:   diagnosis,
		}, nil
	}

	return &UpdateResult{
		ContainerName: name,
		ContainerID:   outcome.NewID,
		Image:         imgRef,
		Updated:       true,
		Status:        "promoted",
		Message:       statefulMessage(stateful, outcome.HealthPending),
	}, nil
}

// statefulMessage documents the limit of a rollback for a database: a schema
// migration already applied by the new image is not undone by restoring the old
// container.
func statefulMessage(stateful, healthPending bool) string {
	message := ""
	if stateful {
		message = "service avec état : sauvegarde préalable recommandée, une migration de schéma n'est pas annulée par un rollback"
	}
	if healthPending {
		if message != "" {
			message += " ; "
		}
		message += "health check encore en cours"
	}
	return message
}

func (e *Engine) startSandbox(ctx context.Context, inspect dockerTypes.ContainerJSON, sandboxName string, stateful bool) (string, error) {
	if inspect.Config == nil {
		return "", fmt.Errorf("inspect config is nil")
	}
	if inspect.HostConfig == nil {
		return "", fmt.Errorf("inspect host config is nil")
	}
	sandboxCfg := *inspect.Config
	sandboxCfg.Hostname = sandboxName
	sandboxCfg.Labels = map[string]string{"guard.sandbox": "true"}

	// Keep the runtime options that influence startup (user, capabilities,
	// security options, resources) but never publish ports, restart or reuse
	// the live data. The sandbox is a smoke test of the new image, not a second
	// production instance.
	hostCfg := *inspect.HostConfig
	hostCfg.RestartPolicy = container.RestartPolicy{}
	hostCfg.PortBindings = nil
	hostCfg.AutoRemove = false
	hostCfg.Resources.MemorySwappiness = nil
	hostCfg.Resources.OomKillDisable = nil
	hostCfg.Binds, hostCfg.Mounts = sandboxMounts(inspect, stateful)
	if hostCfg.NetworkMode == "" && inspect.NetworkSettings != nil && len(inspect.NetworkSettings.Networks) > 0 {
		names := make([]string, 0, len(inspect.NetworkSettings.Networks))
		for name := range inspect.NetworkSettings.Networks {
			names = append(names, name)
		}
		sort.Strings(names)
		hostCfg.NetworkMode = container.NetworkMode(names[0])
	}

	resp, err := e.docker.ContainerCreate(ctx, &sandboxCfg, &hostCfg, &network.NetworkingConfig{}, nil, sandboxName)
	if err != nil {
		return "", err
	}
	if err := e.docker.ContainerStart(ctx, resp.ID, container.StartOptions{}); err != nil {
		return resp.ID, err
	}
	return resp.ID, nil
}

// sandboxMounts derives the volumes of the sandbox. Configuration binds stay
// read-only. For a stateful service, everything that holds live data (named
// volumes and bind mounts under a known data directory) is replaced by an
// anonymous, empty volume: the new image can boot and initialise a fresh store
// without ever touching the production data or blocking on its lock files.
func sandboxMounts(inspect dockerTypes.ContainerJSON, stateful bool) ([]string, []mount.Mount) {
	binds := make([]string, 0, len(inspect.HostConfig.Binds))
	mounts := make([]mount.Mount, 0, len(inspect.Mounts))
	seenTargets := map[string]bool{}

	addVolume := func(target string) {
		target = strings.TrimSpace(target)
		if target == "" || seenTargets[target] {
			return
		}
		seenTargets[target] = true
		mounts = append(mounts, mount.Mount{Type: mount.TypeVolume, Target: target})
	}

	for _, b := range inspect.HostConfig.Binds {
		parts := strings.SplitN(b, ":", 3)
		if len(parts) < 2 {
			continue
		}
		target := parts[1]
		if stateful && isDataMountPath(target) {
			addVolume(target)
			continue
		}
		seenTargets[target] = true
		opts := "ro"
		if len(parts) == 3 && strings.TrimSpace(parts[2]) != "" {
			opts = strings.TrimSpace(parts[2])
			if !strings.Contains(opts, "ro") {
				opts += ",ro"
			}
		}
		binds = append(binds, fmt.Sprintf("%s:%s:%s", parts[0], target, opts))
	}

	if stateful {
		for _, m := range inspect.Mounts {
			if m.Type == mount.TypeVolume {
				addVolume(m.Destination)
			}
		}
	}
	return binds, mounts
}

// dataMountPrefixes lists the usual state directories of databases and brokers.
// A bind mount under one of them is treated as live data, not as configuration.
var dataMountPrefixes = []string{
	"/var/lib/postgresql",
	"/var/lib/mysql",
	"/var/lib/mariadb",
	"/var/lib/mongodb",
	"/var/lib/redis",
	"/var/lib/influxdb",
	"/var/lib/clickhouse",
	"/var/lib/cassandra",
	"/var/lib/neo4j",
	"/var/lib/rabbitmq",
	"/var/lib/elasticsearch",
	"/usr/share/elasticsearch/data",
	"/bitnami",
	"/data",
}

func isDataMountPath(target string) bool {
	target = strings.TrimSpace(target)
	for _, prefix := range dataMountPrefixes {
		if target == prefix || strings.HasPrefix(target, prefix+"/") {
			return true
		}
	}
	return false
}

func (e *Engine) runRegressionTest(ctx context.Context, sandboxID, sandboxName string, cfg labels.GuardConfig) error {
	deadline := time.Now().Add(cfg.TestTimeout)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			insp, err := e.docker.ContainerInspect(ctx, sandboxID)
			if err != nil {
				return err
			}
			if !insp.State.Running {
				return fmt.Errorf("sandbox exited prematurely with code %d", insp.State.ExitCode)
			}

			switch cfg.TestStrategy {
			case "healthcheck":
				if insp.State.Health == nil {
					if time.Since(parseDockerTime(insp.State.StartedAt)) > 5*time.Second {
						return nil
					}
				} else if insp.State.Health.Status == "healthy" {
					return nil
				} else if insp.State.Health.Status == "unhealthy" {
					return fmt.Errorf("docker healthcheck reported unhealthy")
				}

			case "http":
				target := strings.Replace(cfg.TestEndpoint, "localhost", sandboxName, 1)
				target = strings.Replace(target, "127.0.0.1", sandboxName, 1)
				resp, err := e.httpClient.Get(target)
				if err == nil {
					_ = resp.Body.Close()
					if resp.StatusCode >= 200 && resp.StatusCode < 300 {
						return nil
					}
				}

			case "tcp":
				target := strings.Replace(cfg.TestEndpoint, "localhost", sandboxName, 1)
				conn, err := net.DialTimeout("tcp", target, 2*time.Second)
				if err == nil {
					_ = conn.Close()
					return nil
				}

			case "exec":
				execCfg := container.ExecOptions{Cmd: []string{"sh", "-c", cfg.TestCmd}}
				execID, err := e.docker.ContainerExecCreate(ctx, sandboxID, execCfg)
				if err == nil {
					if err := e.docker.ContainerExecStart(ctx, execID.ID, container.ExecStartOptions{}); err == nil {
						execInsp, err := e.docker.ContainerExecInspect(ctx, execID.ID)
						if err == nil && !execInsp.Running && execInsp.ExitCode == 0 {
							return nil
						}
					}
				}
			}
		}
	}
	return fmt.Errorf("regression test (%s) timed out after %s", cfg.TestStrategy, cfg.TestTimeout)
}

type swapOutcome struct {
	NewID         string
	HealthPending bool
	Failure       string
	Logs          string
	Err           error
}

type swapSpec struct {
	ContainerID  string
	Name         string
	Config       *container.Config
	HostConfig   *container.HostConfig
	Networking   *network.NetworkingConfig
	StopTimeout  int
	RestoreStart bool
	// Settle is an extra observation period after the container reports ready.
	// It catches services (typically databases) that exit just after startup.
	Settle time.Duration
}

// swapContainer replaces the running container with a new one built from the
// same configuration and image. The previous container is renamed and kept
// until the replacement is running, so a failed create, start or health check
// restores the previous version instead of leaving the service down.
func (e *Engine) swapContainer(ctx context.Context, inspect dockerTypes.ContainerJSON, name string, cfg labels.GuardConfig) swapOutcome {
	netCfg := &network.NetworkingConfig{}
	if inspect.NetworkSettings != nil && len(inspect.NetworkSettings.Networks) > 0 {
		netCfg.EndpointsConfig = inspect.NetworkSettings.Networks
	}
	return e.swapWithBackup(ctx, swapSpec{
		ContainerID:  inspect.ID,
		Name:         name,
		Config:       inspect.Config,
		HostConfig:   inspect.HostConfig,
		Networking:   netCfg,
		StopTimeout:  stopTimeoutFor(inspect, cfg),
		RestoreStart: true,
		Settle:       settleDuration(cfg.IsStateful(inspect.Config.Image)),
	})
}

// settleDuration is the short observation period applied after a stateful
// service reports ready. It gives the process time to finish its startup
// sequence (journal replay, migrations) and exit if it is going to.
func settleDuration(stateful bool) time.Duration {
	if stateful {
		return 5 * time.Second
	}
	return 0
}

func (e *Engine) swapWithBackup(ctx context.Context, spec swapSpec) swapOutcome {
	timeout := spec.StopTimeout
	if timeout <= 0 {
		timeout = 15
	}
	backupName := fmt.Sprintf("%s__guard_backup_%d", spec.Name, time.Now().UnixNano())
	gracefulStop := container.StopOptions{Timeout: &timeout}

	if err := e.docker.ContainerRename(ctx, spec.ContainerID, backupName); err != nil {
		return swapOutcome{Err: fmt.Errorf("rename current container: %w", err)}
	}
	_ = e.docker.ContainerStop(ctx, spec.ContainerID, gracefulStop)

	netCfg := spec.Networking
	if netCfg == nil {
		netCfg = &network.NetworkingConfig{}
	}
	created, err := e.docker.ContainerCreate(ctx, spec.Config, spec.HostConfig, netCfg, nil, spec.Name)
	if err != nil {
		e.restoreBackupState(spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
		return swapOutcome{Err: fmt.Errorf("create new container (previous container restored): %w", err)}
	}
	if err := e.docker.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		logs := e.collectContainerLogs(ctx, created.ID)
		e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
		return swapOutcome{
			Failure: fmt.Sprintf("new container failed to start: %v", err),
			Logs:    logs,
		}
	}

	reason, healthPending := e.waitUntilReady(ctx, created.ID)
	if reason != "" {
		logs := e.collectContainerLogs(ctx, created.ID)
		e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
		return swapOutcome{Failure: reason, Logs: logs}
	}

	if spec.Settle > 0 {
		select {
		case <-ctx.Done():
			logs := e.collectContainerLogs(ctx, created.ID)
			e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
			return swapOutcome{Failure: "context cancelled during the post-start observation", Logs: logs}
		case <-time.After(spec.Settle):
		}
		insp, err := e.docker.ContainerInspect(ctx, created.ID)
		if err != nil || insp.State == nil || !insp.State.Running {
			reason := "container exited during the post-start observation"
			if err == nil && insp.State != nil {
				reason = fmt.Sprintf("container exited during the post-start observation (code %d)", insp.State.ExitCode)
			}
			logs := e.collectContainerLogs(ctx, created.ID)
			e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
			return swapOutcome{Failure: reason, Logs: logs}
		}
	}

	// The replacement is running: the previous container can be discarded.
	force := true
	_ = e.docker.ContainerRemove(context.Background(), spec.ContainerID, container.RemoveOptions{Force: force})
	return swapOutcome{NewID: created.ID, HealthPending: healthPending}
}

// rollbackContainer removes the failed replacement and restores the previous
// container under its original name.
func (e *Engine) rollbackContainer(ctx context.Context, failedID, backupID, backupName, originalName string, start bool) {
	force := true
	stopTimeout := 10
	_ = e.docker.ContainerStop(ctx, failedID, container.StopOptions{Timeout: &stopTimeout})
	_ = e.docker.ContainerRemove(ctx, failedID, container.RemoveOptions{Force: force})
	e.restoreBackupState(backupID, backupName, originalName, start)
}

// restoreBackupState renames the backup container back and optionally starts it.
func (e *Engine) restoreBackupState(backupID, backupName, originalName string, start bool) {
	bg := context.Background()
	_ = e.docker.ContainerRename(bg, backupID, originalName)
	if start {
		_ = e.docker.ContainerStart(bg, backupID, container.StartOptions{})
	}
}

func stopTimeoutFor(inspect dockerTypes.ContainerJSON, cfg labels.GuardConfig) int {
	if inspect.Config != nil && inspect.Config.StopTimeout != nil && *inspect.Config.StopTimeout > 0 {
		return *inspect.Config.StopTimeout
	}
	// Databases flush their journal on SIGTERM: give them more room than the
	// Docker default of 10 seconds.
	if inspect.Config != nil && cfg.IsStateful(inspect.Config.Image) {
		return 60
	}
	return 15
}

func (e *Engine) collectContainerLogs(ctx context.Context, containerID string) string {
	reader, err := e.docker.ContainerLogs(ctx, containerID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       "80",
	})
	if err != nil {
		return ""
	}
	defer reader.Close()

	var buf bytes.Buffer
	_, _ = stdcopy.StdCopy(&buf, &buf, reader)
	return buf.String()
}

func (e *Engine) requestAIDiagnosis(serviceName, aiContext, logs string) string {
	payload := map[string]string{
		"service_name":   serviceName,
		"ai_context":     aiContext,
		"container_logs": logs,
	}
	if e.aiConfig != nil {
		cfg := e.aiConfig()
		if strings.TrimSpace(cfg.BaseURL) != "" {
			payload["base_url"] = cfg.BaseURL
		}
		if strings.TrimSpace(cfg.APIKey) != "" {
			payload["api_key"] = cfg.APIKey
		}
		if strings.TrimSpace(cfg.Model) != "" {
			payload["model"] = cfg.Model
		}
	}
	raw, _ := json.Marshal(payload)
	resp, err := e.httpClient.Post(e.aiWorkerURL+"/ai/diagnose-regression", "application/json", bytes.NewReader(raw))
	if err != nil {
		return fmt.Sprintf("AI Worker unreachable: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 240 {
			snippet = snippet[:240] + "…"
		}
		return fmt.Sprintf("AI Worker returned HTTP %d: %s", resp.StatusCode, snippet)
	}

	var parsed struct {
		Analysis string `json:"analysis"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "AI Worker returned an unexpected response"
	}
	if strings.TrimSpace(parsed.Analysis) == "" {
		return "AI Worker returned an empty diagnosis"
	}
	return parsed.Analysis
}

func parseDockerTime(ts string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Now()
	}
	return t
}
