package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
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

	resp, err := e.createContainerCompat(ctx, &sandboxCfg, &hostCfg, &network.NetworkingConfig{}, sandboxName)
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
		rawOpts := ""
		if len(parts) == 3 {
			rawOpts = parts[2]
		}
		binds = append(binds, fmt.Sprintf("%s:%s:%s", parts[0], target, sandboxBindOptions(rawOpts)))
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

// sandboxBindOptions normalizes a bind mount option list for a read-only
// sandbox. Docker rejects "rw,ro": the conflicting rw flag must be removed
// before adding ro (this broke sandbox creation for containers with rw mounts).
func sandboxBindOptions(raw string) string {
	options := make([]string, 0, 3)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" || part == "rw" || part == "ro" {
			continue
		}
		options = append(options, part)
	}
	options = append(options, "ro")
	return strings.Join(options, ",")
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
// settleDuration is the post-readiness observation window. A short period for
// every service catches containers that start and immediately exit; stateful
// services keep at least five seconds.
func settleDuration(stateful bool) time.Duration {
	const defaultSettle = 5 * time.Second
	settle := defaultSettle
	if raw := strings.TrimSpace(os.Getenv("GUARD_DEPLOY_SETTLE")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
			settle = d
		}
	}
	if stateful && settle < defaultSettle {
		settle = defaultSettle
	}
	return settle
}

const (
	backupInfix    = "__guard_backup_"
	previousSuffix = "__guard_prev"
)

func previousContainerName(name string) string {
	return name + previousSuffix
}

func backupContainerName(name string, now time.Time) string {
	return fmt.Sprintf("%s%s%d", name, backupInfix, now.UnixNano())
}

func isInterruptedBackup(name string) bool {
	return strings.Contains(name, backupInfix)
}

func originalNameFromBackup(name string) string {
	idx := strings.Index(name, backupInfix)
	if idx <= 0 {
		return ""
	}
	return name[:idx]
}

// sanitizeHostConfigForRecreate removes an explicit MemorySwappiness=0, which
// Podman+crun rejects on cgroup v2 at start time. Docker accepts it, but an
// explicit zero is not portable and clearing it keeps the default kernel value.
func sanitizeHostConfigForRecreate(host *container.HostConfig) *container.HostConfig {
	if host == nil || host.MemorySwappiness == nil || *host.MemorySwappiness != 0 {
		return host
	}
	clone := *host
	clone.MemorySwappiness = nil
	return &clone
}

// createContainerCompat works around a Podman cgroup v2 incompatibility: when
// the inspected HostConfig carries an explicit MemorySwappiness (Podman tends to
// set 0), crun refuses to start the recreated container. Docker accepts it, so
// the retry only happens on that precise error and only when the field is set.
func (e *Engine) createContainerCompat(ctx context.Context, cfg *container.Config, host *container.HostConfig, netCfg *network.NetworkingConfig, name string) (container.CreateResponse, error) {
	resp, err := e.docker.ContainerCreate(ctx, cfg, host, netCfg, nil, name)
	if err == nil {
		return resp, nil
	}
	if host == nil || host.MemorySwappiness == nil || !strings.Contains(strings.ToLower(err.Error()), "memory swappiness") {
		return resp, err
	}
	clone := *host
	clone.MemorySwappiness = nil
	log.Printf("updater: retrying container %s without MemorySwappiness (Podman cgroup v2)", name)
	return e.docker.ContainerCreate(ctx, cfg, &clone, netCfg, nil, name)
}

func (e *Engine) swapWithBackup(ctx context.Context, spec swapSpec) swapOutcome {
	timeout := spec.StopTimeout
	if timeout <= 0 {
		timeout = 15
	}
	backupName := backupContainerName(spec.Name, time.Now())
	gracefulStop := container.StopOptions{Timeout: &timeout}

	if err := e.docker.ContainerRename(ctx, spec.ContainerID, backupName); err != nil {
		return swapOutcome{Err: fmt.Errorf("rename current container: %w", err)}
	}
	running := true
	if insp, err := e.docker.ContainerInspect(ctx, spec.ContainerID); err == nil && insp.State != nil {
		running = insp.State.Running
	}
	if running {
		if err := e.docker.ContainerStop(ctx, spec.ContainerID, gracefulStop); err != nil {
			restoreErr := e.restoreBackupState(spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
			if restoreErr != nil {
				return swapOutcome{Err: fmt.Errorf("stop current container: %v (restore failed: %v)", err, restoreErr)}
			}
			return swapOutcome{Err: fmt.Errorf("stop current container: %w", err)}
		}
	}

	netCfg := spec.Networking
	if netCfg == nil {
		netCfg = &network.NetworkingConfig{}
	}
	created, err := e.createContainerCompat(ctx, spec.Config, sanitizeHostConfigForRecreate(spec.HostConfig), netCfg, spec.Name)
	if err != nil {
		restoreErr := e.restoreBackupState(spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
		if restoreErr != nil {
			return swapOutcome{Err: fmt.Errorf("create new container: %v (restore failed: %v)", err, restoreErr)}
		}
		return swapOutcome{Err: fmt.Errorf("create new container (previous container restored): %w", err)}
	}
	if err := e.docker.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		logs := e.collectContainerLogs(ctx, created.ID)
		restoreErr := e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
		return swapOutcome{
			Failure: fmt.Sprintf("new container failed to start: %v%s", err, restoreSuffix(restoreErr)),
			Logs:    logs,
		}
	}

	reason, healthPending := e.waitUntilReady(ctx, created.ID)
	if reason != "" {
		logs := e.collectContainerLogs(ctx, created.ID)
		restoreErr := e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
		return swapOutcome{Failure: reason + restoreSuffix(restoreErr), Logs: logs}
	}

	if spec.Settle > 0 {
		select {
		case <-ctx.Done():
			logs := e.collectContainerLogs(ctx, created.ID)
			restoreErr := e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
			return swapOutcome{Failure: "context cancelled during the post-start observation" + restoreSuffix(restoreErr), Logs: logs}
		case <-time.After(spec.Settle):
		}
		insp, err := e.docker.ContainerInspect(ctx, created.ID)
		if err != nil || insp.State == nil || !insp.State.Running {
			reason := "container exited during the post-start observation"
			if err == nil && insp.State != nil {
				reason = fmt.Sprintf("container exited during the post-start observation (code %d)", insp.State.ExitCode)
			}
			logs := e.collectContainerLogs(ctx, created.ID)
			restoreErr := e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
			return swapOutcome{Failure: reason + restoreSuffix(restoreErr), Logs: logs}
		}
		if insp.State.Health != nil && insp.State.Health.Status == "unhealthy" {
			reason := "container became unhealthy during the post-start observation"
			logs := e.collectContainerLogs(ctx, created.ID)
			restoreErr := e.rollbackContainer(ctx, created.ID, spec.ContainerID, backupName, spec.Name, spec.RestoreStart)
			return swapOutcome{Failure: reason + restoreSuffix(restoreErr), Logs: logs}
		}
	}

	// Commit: keep the previous container stopped under a stable name so an
	// operator can roll back from the UI without recreating it.
	e.keepPrevious(backupName, spec.Name)
	return swapOutcome{NewID: created.ID, HealthPending: healthPending}
}

// keepPrevious replaces any older stopped version with the container that just
// left production. A failed rename leaves the timestamped backup in place; the
// startup recovery pass will promote or restore it.
func (e *Engine) keepPrevious(backupName, originalName string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	previous := previousContainerName(originalName)
	_ = e.docker.ContainerRemove(ctx, previous, container.RemoveOptions{Force: true})
	if err := e.docker.ContainerRename(ctx, backupName, previous); err != nil {
		log.Printf("updater: keep previous container %s: %v", backupName, err)
	}
}

func restoreSuffix(err error) string {
	if err == nil {
		return ""
	}
	return "; previous container restore failed: " + err.Error()
}

// rollbackContainer removes the failed replacement and restores the previous
// container under its original name.
func (e *Engine) rollbackContainer(ctx context.Context, failedID, backupID, backupName, originalName string, start bool) error {
	force := true
	stopTimeout := 10
	_ = e.docker.ContainerStop(ctx, failedID, container.StopOptions{Timeout: &stopTimeout})
	_ = e.docker.ContainerRemove(ctx, failedID, container.RemoveOptions{Force: force})
	return e.restoreBackupState(backupID, backupName, originalName, start)
}

// restoreBackupState renames the backup container back and optionally starts it.
func (e *Engine) restoreBackupState(backupID, backupName, originalName string, start bool) error {
	bg := context.Background()
	if err := e.docker.ContainerRename(bg, backupID, originalName); err != nil {
		log.Printf("updater: restore rename %s -> %s: %v", backupName, originalName, err)
		return err
	}
	if start {
		if err := e.docker.ContainerStart(bg, backupID, container.StartOptions{}); err != nil {
			log.Printf("updater: restore start %s: %v", originalName, err)
			return err
		}
	}
	return nil
}

// RecoverInterruptedUpdates repairs containers left behind by a crash between
// the rename and the commit/rollback of an update. It is safe to call at startup.
//   - replacement running: the timestamped backup becomes the previous version;
//   - replacement missing: the backup is restored under its original name;
//   - replacement stopped: left untouched and logged for manual review.
func (e *Engine) RecoverInterruptedUpdates(ctx context.Context) {
	list, err := e.docker.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		log.Printf("updater: recovery list: %v", err)
		return
	}
	byName := map[string]dockerTypes.Container{}
	for _, item := range list {
		if len(item.Names) == 0 {
			continue
		}
		name := strings.TrimPrefix(item.Names[0], "/")
		byName[name] = item
	}
	backups := make([]dockerTypes.Container, 0)
	for _, item := range list {
		if len(item.Names) == 0 {
			continue
		}
		name := strings.TrimPrefix(item.Names[0], "/")
		if isInterruptedBackup(name) {
			backups = append(backups, item)
		}
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].Created < backups[j].Created })
	for _, backup := range backups {
		name := strings.TrimPrefix(backup.Names[0], "/")
		original := originalNameFromBackup(name)
		if original == "" {
			continue
		}
		originalContainer, exists := byName[original]
		switch {
		case !exists:
			if err := e.docker.ContainerRename(ctx, backup.ID, original); err != nil {
				log.Printf("updater: recovery rename %s -> %s: %v", name, original, err)
				continue
			}
			if err := e.docker.ContainerStart(ctx, backup.ID, container.StartOptions{}); err != nil {
				log.Printf("updater: recovery start %s: %v", original, err)
			} else {
				log.Printf("updater: restored %s after an interrupted update", original)
			}
		case originalContainer.State == "running":
			e.keepPrevious(name, original)
			log.Printf("updater: kept %s as previous version of %s", name, original)
		default:
			log.Printf("updater: WARNING interrupted update for %s: replacement is %s, backup %s left in place",
				original, originalContainer.State, name)
		}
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

// PreviousVersion describes the stopped container kept from the last successful
// update, if any. It is what the UI offers as "roll back".
type PreviousVersion struct {
	ContainerID string `json:"container_id"`
	Name        string `json:"name"`
	Image       string `json:"image"`
	Created     string `json:"created,omitempty"`
}

func (e *Engine) PreviousVersion(ctx context.Context, ref string) (*PreviousVersion, error) {
	current, err := e.docker.ContainerInspect(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("inspect current container: %w", err)
	}
	name := strings.TrimPrefix(current.Name, "/")
	previousName := previousContainerName(name)
	previous, err := e.docker.ContainerInspect(ctx, previousName)
	if err != nil {
		return nil, fmt.Errorf("no previous version for %s", name)
	}
	image := ""
	if previous.Config != nil {
		image = previous.Config.Image
	}
	return &PreviousVersion{
		ContainerID: previous.ID,
		Name:        previousName,
		Image:       image,
		Created:     previous.Created,
	}, nil
}

// RollbackToPrevious recreates the container from the configuration and image
// kept in the stopped __guard_prev container. It uses the same transactional
// swap as an update: the current container stays available until the restored
// version is running and validated.
func (e *Engine) RollbackToPrevious(ctx context.Context, ref string) (*UpdateResult, error) {
	current, err := e.docker.ContainerInspect(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("inspect current container: %w", err)
	}
	name := strings.TrimPrefix(current.Name, "/")
	previous, err := e.docker.ContainerInspect(ctx, previousContainerName(name))
	if err != nil {
		return nil, fmt.Errorf("no previous version for %s", name)
	}
	if previous.Config == nil || previous.HostConfig == nil {
		return nil, fmt.Errorf("previous container %s has no usable configuration", name)
	}
	netCfg := &network.NetworkingConfig{}
	if previous.NetworkSettings != nil && len(previous.NetworkSettings.Networks) > 0 {
		netCfg.EndpointsConfig = previous.NetworkSettings.Networks
	}
	cfg := labels.ParseDockerLabels(previous.Config.Labels)
	outcome := e.swapWithBackup(ctx, swapSpec{
		ContainerID:  current.ID,
		Name:         name,
		Config:       previous.Config,
		HostConfig:   previous.HostConfig,
		Networking:   netCfg,
		StopTimeout:  stopTimeoutFor(previous, cfg),
		RestoreStart: true,
		Settle:       settleDuration(cfg.IsStateful(previous.Config.Image)),
	})
	if outcome.Err != nil {
		return nil, outcome.Err
	}
	if outcome.Failure != "" {
		diagnosis := e.requestAIDiagnosis(name, cfg.AIContext, outcome.Failure+"\n"+outcome.Logs)
		return &UpdateResult{
			ContainerName: name,
			Image:         previous.Config.Image,
			Status:        "rollback-failed",
			Message:       outcome.Failure,
			Logs:          outcome.Logs,
			AIDiagnosis:   diagnosis,
		}, nil
	}
	return &UpdateResult{
		ContainerName: name,
		ContainerID:   outcome.NewID,
		Image:         previous.Config.Image,
		Updated:       true,
		Status:        "rolled-back",
		Message:       "restored the previous container version",
	}, nil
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
