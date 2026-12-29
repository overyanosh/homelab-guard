package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/events"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/agenthub"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

// Event kinds stored in the journal. Sources keep their own namespace so the UI
// and future alert rules can filter without guessing.
const (
	eventAPIMutation       = "api.mutation"
	eventContainerCreate   = "container.create"
	eventContainerStart    = "container.start"
	eventContainerStop     = "container.stop"
	eventContainerDie      = "container.die"
	eventContainerGone     = "container.destroy"
	eventContainerPause    = "container.pause"
	eventContainerResume   = "container.unpause"
	eventContainerOOM      = "container.oom"
	eventContainerUpdate   = "container.update"
	eventContainerRollback = "container.rollback"
	eventContainerHealth   = "container.health"
	eventContainerRename   = "container.rename"
	eventComposeApply      = "compose.apply"
	eventStackDeploy       = "stack.deploy"
)

const defaultEventRetentionDays = 30

func eventRetentionDays() int {
	raw := strings.TrimSpace(os.Getenv("GUARD_EVENT_RETENTION_DAYS"))
	if raw == "" {
		return defaultEventRetentionDays
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 0 {
		return defaultEventRetentionDays
	}
	return days
}

// dockerEventToStore maps a Docker engine event to the journal model. Unknown
// actions are ignored so the journal stays focused on lifecycle changes.
func dockerEventToStore(msg events.Message, node string) (store.Event, bool) {
	if msg.Type != events.ContainerEventType {
		return store.Event{}, false
	}
	action := string(msg.Action)
	kind := ""
	status := ""
	message := ""
	switch {
	case action == "create":
		kind = eventContainerCreate
	case action == "start":
		kind = eventContainerStart
	case action == "die":
		kind = eventContainerDie
		status = msg.Actor.Attributes["exitCode"]
		message = "exit code " + status
	case action == "stop", action == "kill":
		kind = eventContainerStop
		message = action
	case action == "destroy":
		kind = eventContainerGone
	case action == "pause":
		kind = eventContainerPause
	case action == "unpause":
		kind = eventContainerResume
	case action == "oom":
		kind = eventContainerOOM
		status = "oom"
	case action == "update":
		kind = eventContainerUpdate
	case action == "rename":
		kind = eventContainerRename
	case strings.HasPrefix(action, "health_status"):
		kind = eventContainerHealth
		status = strings.TrimSpace(strings.TrimPrefix(action, "health_status:"))
		if status == "" {
			status = strings.TrimSpace(strings.TrimPrefix(action, "health_status"))
			status = strings.TrimPrefix(status, ":")
			status = strings.TrimSpace(status)
		}
	default:
		return store.Event{}, false
	}

	at := time.Now().UTC()
	if msg.TimeNano > 0 {
		at = time.Unix(0, msg.TimeNano).UTC()
	} else if msg.Time > 0 {
		at = time.Unix(msg.Time, 0).UTC()
	}
	return store.Event{
		Node:      node,
		Kind:      kind,
		Container: strings.TrimPrefix(msg.Actor.Attributes["name"], "/"),
		Image:     msg.Actor.Attributes["image"],
		Status:    status,
		Actor:     "",
		Source:    "docker",
		Message:   message,
		At:        at,
	}, true
}

// startDockerEventWatcher follows the local engine event stream and appends
// lifecycle changes to the journal. It reconnects with a short backoff when the
// daemon restarts or the stream is interrupted.
func startDockerEventWatcher(ctx context.Context, cli *client.Client, db *store.Store, node string, onChange func()) {
	if cli == nil || db == nil {
		return
	}
	if strings.TrimSpace(node) == "" {
		node = "local"
	}
	go func() {
		for ctx.Err() == nil {
			msgs, errs := cli.Events(ctx, events.ListOptions{})
		streamLoop:
			for {
				select {
				case <-ctx.Done():
					return
				case err, ok := <-errs:
					if ok && err != nil {
						log.Printf("events: docker stream: %v", err)
					}
					break streamLoop
				case msg, ok := <-msgs:
					if !ok {
						break streamLoop
					}
					event, keep := dockerEventToStore(msg, node)
					if !keep {
						continue
					}
					if onChange != nil {
						onChange()
					}
					writeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					if err := db.AddEvent(writeCtx, event); err != nil {
						log.Printf("events: store docker event: %v", err)
					}
					cancel()
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
}

type agentEventFrame struct {
	nodeID  int64
	node    string
	payload json.RawMessage
}

// startAgentEventIngest turns unsolicited agent event frames into journal rows.
// The local node is skipped: its Docker engine is already covered by the local
// watcher, and the NAS agent shares that engine.
func startAgentEventIngest(hub *agenthub.Hub, db *store.Store, localNodeID int64, onChange func()) {
	if hub == nil || db == nil {
		return
	}
	queue := make(chan agentEventFrame, 256)
	hub.SetEventSink(func(nodeID int64, nodeName string, payload json.RawMessage) {
		if nodeID == localNodeID {
			return
		}
		select {
		case queue <- agentEventFrame{nodeID: nodeID, node: nodeName, payload: payload}:
		default:
			log.Printf("events: agent event queue full, dropping frame from node %d", nodeID)
		}
	})
	go func() {
		for frame := range queue {
			var msg events.Message
			if err := json.Unmarshal(frame.payload, &msg); err != nil {
				continue
			}
			event, keep := dockerEventToStore(msg, frame.node)
			if !keep {
				continue
			}
			if onChange != nil {
				onChange()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if err := db.AddEvent(ctx, event); err != nil {
				log.Printf("events: store agent event from %s: %v", frame.node, err)
			}
			cancel()
		}
	}()
}

// runEventRetention prunes old journal rows at startup and every six hours.
// A retention of 0 disables pruning entirely.
func runEventRetention(ctx context.Context, db *store.Store) {
	if db == nil {
		return
	}
	days := eventRetentionDays()
	if days == 0 {
		log.Printf("events: retention disabled (GUARD_EVENT_RETENTION_DAYS=0)")
		return
	}
	prune := func() {
		cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
		pruneCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		removed, err := db.PruneEvents(pruneCtx, cutoff)
		cancel()
		if err != nil {
			log.Printf("events: prune: %v", err)
			return
		}
		if removed > 0 {
			log.Printf("events: pruned %d row(s) older than %d day(s)", removed, days)
		}
	}
	prune()
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				prune()
			}
		}
	}()
}

func registerEventRoutes(mux *http.ServeMux, db *store.Store) {
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		filter := store.EventFilter{
			Node:      strings.TrimSpace(query.Get("node")),
			Kind:      strings.TrimSpace(query.Get("kind")),
			Container: strings.TrimSpace(query.Get("container")),
			Query:     strings.TrimSpace(query.Get("q")),
			BeforeID:  parsePositiveInt64(query.Get("before")),
			Limit:     parseEventLimit(query.Get("limit")),
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		eventsList, err := db.ListEvents(ctx, filter)
		if err != nil {
			writeServerError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"events":         eventsList,
			"retention_days": eventRetentionDays(),
		})
	})
}

func parseEventLimit(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func parsePositiveInt64(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0
	}
	return value
}
