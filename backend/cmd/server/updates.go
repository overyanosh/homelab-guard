package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
	"github.com/overyanosh/homelab-guard/backend/internal/updater"
)

const (
	maxEventMessage = 8 << 10  // 8 KiB
	maxEventDetails = 64 << 10 // 64 KiB
)

// requestActor is the journal identity for an API request: the OIDC email when
// available, otherwise the effective role (viewer in no-OIDC mode).
func requestActor(provider *oidc.Provider, r *http.Request) string {
	if email := identityEmail(provider, r); email != "" {
		return email
	}
	return string(roleForRequest(provider, r))
}

func nodeNameFor(db *store.Store, nodeID int64, fallback string) string {
	if nodeID == 0 {
		return fallback
	}
	if db != nil {
		if node, err := db.GetAgentNode(nodeID); err == nil && strings.TrimSpace(node.Name) != "" {
			return node.Name
		}
	}
	return fmt.Sprintf("node-%d", nodeID)
}

func truncateEventText(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) <= max {
		return value
	}
	return value[:max] + "\n… (tronqué)"
}

// diagnosticDetails keeps the material the AI console needs to understand and
// fix a failed operation. Logs are already visible through the container logs
// endpoint, so this adds no new class of data.
func diagnosticDetails(logs, diagnosis string) string {
	parts := make([]string, 0, 2)
	if strings.TrimSpace(logs) != "" {
		parts = append(parts, "logs:\n"+truncateEventText(logs, maxEventDetails/2))
	}
	if strings.TrimSpace(diagnosis) != "" {
		parts = append(parts, "diagnostic IA:\n"+truncateEventText(diagnosis, maxEventDetails/2))
	}
	return strings.Join(parts, "\n\n")
}

func updateEventDetails(result *updater.UpdateResult) string {
	if result == nil {
		return ""
	}
	return diagnosticDetails(result.Logs, result.AIDiagnosis)
}

func addEvent(db *store.Store, event store.Event) {
	if db == nil {
		return
	}
	if event.Status == "" {
		event.Status = "error"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.AddEvent(ctx, event); err != nil {
		log.Printf("events: store %s event: %v", event.Kind, err)
	}
}

// recordComposeOutcome journals the result of applying a container Compose
// definition (local or remote). Validation failures before the call are not
// recorded: the request never reached the engine.
func recordComposeOutcome(db *store.Store, node, actor, source, containerRef string, result *updater.ApplyResult, err error) {
	event := store.Event{
		Node: node, Kind: eventComposeApply, Actor: actor, Source: source,
		Container: containerRef,
	}
	if result != nil {
		if strings.TrimSpace(result.ContainerName) != "" {
			event.Container = result.ContainerName
		}
		event.Image = result.Image
		event.Status = result.Status
		event.Message = truncateEventText(result.Message, maxEventMessage)
		event.Details = diagnosticDetails(result.Logs, result.AIDiagnosis)
	}
	if err != nil {
		event.Status = "error"
		event.Message = truncateEventText(err.Error(), maxEventMessage)
	}
	addEvent(db, event)
}

// recordStackOutcome journals one event per service of a stack deployment, plus
// a stack-level error when the deployment itself failed.
func recordStackOutcome(db *store.Store, node, actor, source, stack string, results []updater.StackServiceResult, err error) {
	if err != nil {
		addEvent(db, store.Event{
			Node: node, Kind: eventStackDeploy, Actor: actor, Source: source,
			Container: stack, Status: "error", Message: truncateEventText(err.Error(), maxEventMessage),
		})
	}
	for _, result := range results {
		container := strings.TrimSpace(result.ContainerName)
		if container == "" {
			container = strings.TrimSpace(result.Service)
		}
		addEvent(db, store.Event{
			Node: node, Kind: eventStackDeploy, Actor: actor, Source: source,
			Container: container, Status: result.Status,
			Message: truncateEventText(result.Message, maxEventMessage),
			Details: diagnosticDetails(result.Logs, ""),
		})
	}
}

// recordUpdateOutcome writes one container.update event for a manual, fleet or
// AI-triggered upgrade.
func recordUpdateOutcome(db *store.Store, node, actor, source, containerRef, targetImage string, result *updater.UpdateResult, err error) {
	recordContainerOutcome(db, eventContainerUpdate, node, actor, source, containerRef, targetImage, result, err)
}

// recordRollbackOutcome journals a manual rollback to the previous container.
func recordRollbackOutcome(db *store.Store, node, actor, source, containerRef string, result *updater.UpdateResult, err error) {
	recordContainerOutcome(db, eventContainerRollback, node, actor, source, containerRef, "", result, err)
}

func recordContainerOutcome(db *store.Store, kind, node, actor, source, containerRef, targetImage string, result *updater.UpdateResult, err error) {
	if db == nil {
		return
	}
	event := store.Event{
		Node:    node,
		Kind:    kind,
		Actor:   actor,
		Source:  source,
		Image:   strings.TrimSpace(targetImage),
		Details: updateEventDetails(result),
	}
	if result != nil {
		if strings.TrimSpace(result.ContainerName) != "" {
			event.Container = result.ContainerName
		} else {
			event.Container = containerRef
		}
		if strings.TrimSpace(result.Image) != "" {
			event.Image = result.Image
		}
		event.Status = result.Status
		event.Message = truncateEventText(result.Message, maxEventMessage)
	} else {
		event.Container = containerRef
	}
	if err != nil {
		event.Status = "error"
		event.Message = truncateEventText(err.Error(), maxEventMessage)
	}
	if event.Status == "" {
		event.Status = "error"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if addErr := db.AddEvent(ctx, event); addErr != nil {
		log.Printf("events: store update outcome: %v", addErr)
	}
}

// remoteContainerName resolves a remote container ID to its display name, so
// journal events can be searched by the name the UI and the AI use.
func remoteContainerName(hub *agenthub.Hub, nodeID int64, containerID string) string {
	if hub == nil || nodeID == 0 {
		return ""
	}
	raw, err := hub.SendCommand(nodeID, "list_containers", nil, 10*time.Second)
	if err != nil {
		return ""
	}
	var list []struct {
		ID    string   `json:"id"`
		Names []string `json:"names"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return ""
	}
	for _, item := range list {
		if len(item.Names) == 0 {
			continue
		}
		if item.ID == containerID || strings.HasPrefix(item.ID, containerID) || strings.HasPrefix(containerID, item.ID) {
			return strings.TrimPrefix(item.Names[0], "/")
		}
	}
	return ""
}

// runContainerUpgrade performs the actual upgrade on the local engine or through
// a remote agent. Callers are responsible for critical-service confirmation.
func runContainerUpgrade(ctx context.Context, engine *updater.Engine, hub *agenthub.Hub, nodeID int64, containerID, targetImage string, force, confirmCritical bool) (*updater.UpdateResult, error) {
	if nodeID == 0 {
		if engine == nil {
			return nil, fmt.Errorf("local update engine unavailable")
		}
		return engine.EvaluateAndUpgradeTo(ctx, containerID, targetImage, force)
	}
	if hub == nil {
		return nil, fmt.Errorf("agent hub unavailable")
	}
	payload := map[string]any{
		"container_id":     containerID,
		"target_image":     strings.TrimSpace(targetImage),
		"force":            force,
		"confirm_critical": confirmCritical,
	}
	raw, err := hub.SendCommand(nodeID, "upgrade_container", payload, 2*time.Minute)
	if err != nil {
		return nil, err
	}
	if msg := commandError(raw); msg != "" {
		return nil, fmt.Errorf("%s", msg)
	}
	var result updater.UpdateResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("invalid agent upgrade response: %w", err)
	}
	return &result, nil
}

// recordRemoteComposeResult parses an agent Compose response and journals it.
func recordRemoteComposeResult(db *store.Store, node, actor, source, containerRef string, raw []byte, err error) {
	if err != nil {
		recordComposeOutcome(db, node, actor, source, containerRef, nil, err)
		return
	}
	var result updater.ApplyResult
	if unmarshalErr := json.Unmarshal(raw, &result); unmarshalErr != nil {
		recordComposeOutcome(db, node, actor, source, containerRef, nil,
			fmt.Errorf("invalid agent compose response: %w", unmarshalErr))
		return
	}
	recordComposeOutcome(db, node, actor, source, containerRef, &result, nil)
}

// recordRemoteStackResult parses an agent stack deployment response and journals
// one event per service, or a stack-level error.
func recordRemoteStackResult(db *store.Store, node, actor, source, stack string, raw []byte, err error) {
	if err != nil {
		recordStackOutcome(db, node, actor, source, stack, nil, err)
		return
	}
	var payload struct {
		Stack    string                       `json:"stack"`
		Services []updater.StackServiceResult `json:"services"`
	}
	if unmarshalErr := json.Unmarshal(raw, &payload); unmarshalErr != nil {
		recordStackOutcome(db, node, actor, source, stack, nil,
			fmt.Errorf("invalid agent stack response: %w", unmarshalErr))
		return
	}
	recordStackOutcome(db, node, actor, source, stack, payload.Services, nil)
}
