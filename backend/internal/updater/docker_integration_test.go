//go:build integration

package updater

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
)

// These tests exercise the update engine against a real Docker/Podman daemon.
// They are gated twice: the "integration" build tag keeps the default test run
// fast, and GUARD_INTEGRATION_DOCKER=1 confirms that touching a local engine is
// intentional.
//
//	GUARD_INTEGRATION_DOCKER=1 DOCKER_HOST=unix:///run/user/$UID/podman/podman.sock \
//	  go test -tags integration -count=1 -v ./internal/updater

func integrationDocker(t *testing.T) *client.Client {
	t.Helper()
	if os.Getenv("GUARD_INTEGRATION_DOCKER") != "1" {
		t.Skip("set GUARD_INTEGRATION_DOCKER=1 to run Docker integration tests")
	}
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skipf("Docker client unavailable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := cli.Ping(ctx); err != nil {
		t.Skipf("Docker daemon unavailable: %v", err)
	}
	return cli
}

func integrationStackDoc(containerName, command string) string {
	return fmt.Sprintf(`services:
  app:
    image: alpine:3.20
    container_name: %s
    restart: "no"
    command: %s
`, containerName, command)
}

func integrationContainerByName(t *testing.T, ctx context.Context, cli *client.Client, name string) string {
	t.Helper()
	list, err := cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		t.Fatalf("list containers: %v", err)
	}
	for _, c := range list {
		for _, candidate := range c.Names {
			if strings.TrimPrefix(candidate, "/") == name {
				return c.ID
			}
		}
	}
	t.Fatalf("container %q not found", name)
	return ""
}

func integrationAssertRunning(t *testing.T, ctx context.Context, cli *client.Client, id string, wantCmd ...string) {
	t.Helper()
	insp, err := cli.ContainerInspect(ctx, id)
	if err != nil {
		t.Fatalf("inspect %s: %v", id, err)
	}
	if insp.State == nil || !insp.State.Running {
		t.Fatalf("container %s is not running: %+v", id, insp.State)
	}
	if len(wantCmd) > 0 {
		if strings.Join(insp.Config.Cmd, " ") != strings.Join(wantCmd, " ") {
			t.Fatalf("container %s command = %v, want %v", id, insp.Config.Cmd, wantCmd)
		}
	}
}

func TestIntegrationDeployStackRollback(t *testing.T) {
	cli := integrationDocker(t)
	engine := NewEngine(cli, "http://127.0.0.1:9")
	stack := fmt.Sprintf("guardit%d", time.Now().UnixNano())
	containerName := stack + "-app"

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	t.Cleanup(func() {
		engine.RemoveStack(context.Background(), stack)
	})

	// 1. Initial deployment: the service runs.
	started := time.Now()
	results, err := engine.DeployStack(ctx, stack, integrationStackDoc(containerName, `["sleep","300"]`), "")
	if err != nil {
		t.Fatalf("initial deploy: %v", err)
	}
	t.Logf("initial deploy: %s", time.Since(started))
	if len(results) != 1 || results[0].Status != "created" {
		t.Fatalf("initial deploy results = %+v", results)
	}
	originalID := integrationContainerByName(t, ctx, cli, containerName)
	integrationAssertRunning(t, ctx, cli, originalID, "sleep", "300")

	// 2. Redeploy with a command that exits immediately. The engine must keep
	// and restore the previous container instead of leaving the service down.
	started = time.Now()
	results, err = engine.DeployStack(ctx, stack, integrationStackDoc(containerName, `["sh","-c","exit 1"]`), "")
	if err != nil {
		t.Fatalf("broken deploy: %v", err)
	}
	t.Logf("broken deploy: %s", time.Since(started))
	if len(results) != 1 {
		t.Fatalf("broken deploy results = %+v", results)
	}
	if results[0].Status != "rolled-back" {
		t.Fatalf("broken deploy status = %q (message=%q logs=%q)", results[0].Status, results[0].Message, results[0].Logs)
	}
	restoredID := integrationContainerByName(t, ctx, cli, containerName)
	if restoredID != originalID {
		t.Fatalf("rollback created a new container (%s != %s); the previous one should be restored", restoredID, originalID)
	}
	integrationAssertRunning(t, ctx, cli, restoredID, "sleep", "300")

	// 3. A healthy change is applied for real.
	started = time.Now()
	results, err = engine.DeployStack(ctx, stack, integrationStackDoc(containerName, `["sleep","600"]`), "")
	if err != nil {
		t.Fatalf("healthy redeploy: %v", err)
	}
	t.Logf("healthy redeploy: %s", time.Since(started))
	if len(results) != 1 || results[0].Status != "updated" {
		t.Fatalf("healthy redeploy results = %+v", results)
	}
	updatedID := integrationContainerByName(t, ctx, cli, containerName)
	integrationAssertRunning(t, ctx, cli, updatedID, "sleep", "600")
}
