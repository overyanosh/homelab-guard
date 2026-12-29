package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Event is one infrastructure event kept in the append-only journal. Kinds are
// namespaced strings (container.start, api.mutation, container.update, ...);
// the store keeps them generic so new sources do not require a migration.
type Event struct {
	ID        int64     `json:"id"`
	CreatedAt string    `json:"created_at"`
	Node      string    `json:"node,omitempty"`
	Kind      string    `json:"kind"`
	Container string    `json:"container,omitempty"`
	Image     string    `json:"image,omitempty"`
	ImageTo   string    `json:"image_to,omitempty"`
	Status    string    `json:"status,omitempty"`
	Actor     string    `json:"actor,omitempty"`
	Source    string    `json:"source,omitempty"`
	Message   string    `json:"message,omitempty"`
	RequestID string    `json:"request_id,omitempty"`
	Details   string    `json:"details,omitempty"`
	At        time.Time `json:"-"`
}

// EventFilter narrows a journal query. BeforeID implements keyset pagination:
// the UI asks for events older than the last id it already displays.
type EventFilter struct {
	Node      string
	Kind      string
	Kinds     []string
	Container string
	Query     string
	BeforeID  int64
	Limit     int
}

func eventTime(e Event) time.Time {
	if e.At.IsZero() {
		return time.Now().UTC()
	}
	return e.At.UTC()
}

// AddEvent appends one event. It is safe to call from HTTP handlers and
// background watchers; callers should use a short timeout so a busy database
// never blocks the request path.
func (s *Store) AddEvent(ctx context.Context, e Event) error {
	if strings.TrimSpace(e.Kind) == "" {
		return fmt.Errorf("event kind is required")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO events
		(created_at, node, kind, container, image, image_to, status, actor, source, message, request_id, details)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		eventTime(e).UnixMilli(),
		e.Node, e.Kind, e.Container, e.Image, e.ImageTo,
		e.Status, e.Actor, e.Source, e.Message, e.RequestID, e.Details,
	)
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}
	return nil
}

const (
	defaultEventLimit = 100
	maxEventLimit     = 500
)

// ListEvents returns the newest events first, at most filter.Limit rows
// (default 100, hard cap 500).
func (s *Store) ListEvents(ctx context.Context, filter EventFilter) ([]Event, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultEventLimit
	}
	if limit > maxEventLimit {
		limit = maxEventLimit
	}

	var where []string
	var args []any
	if filter.Node != "" {
		where = append(where, "node = ?")
		args = append(args, filter.Node)
	}
	if filter.Kind != "" {
		where = append(where, "kind = ?")
		args = append(args, filter.Kind)
	}
	if len(filter.Kinds) > 0 {
		placeholders := make([]string, len(filter.Kinds))
		for i, kind := range filter.Kinds {
			placeholders[i] = "?"
			args = append(args, kind)
		}
		where = append(where, "kind IN ("+strings.Join(placeholders, ",")+")")
	}
	if filter.Container != "" {
		where = append(where, "container = ?")
		args = append(args, filter.Container)
	}
	if filter.Query != "" {
		like := "%" + filter.Query + "%"
		where = append(where, "(container LIKE ? OR image LIKE ? OR message LIKE ? OR actor LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if filter.BeforeID > 0 {
		where = append(where, "id < ?")
		args = append(args, filter.BeforeID)
	}

	query := `SELECT id, created_at, node, kind, container, image, image_to, status, actor, source, message, request_id, details
		FROM events`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	out := make([]Event, 0, maxEventLimit)
	for rows.Next() {
		var e Event
		var createdMs int64
		if err := rows.Scan(&e.ID, &createdMs, &e.Node, &e.Kind, &e.Container,
			&e.Image, &e.ImageTo, &e.Status, &e.Actor, &e.Source, &e.Message, &e.RequestID, &e.Details); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		e.CreatedAt = time.UnixMilli(createdMs).UTC().Format(time.RFC3339)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	return out, nil
}

// PruneEvents deletes events older than before and returns how many rows were
// removed. The server runs it at startup and periodically.
func (s *Store) PruneEvents(ctx context.Context, before time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM events WHERE created_at < ?`, before.UTC().UnixMilli())
	if err != nil {
		return 0, fmt.Errorf("prune events: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return removed, nil
}
