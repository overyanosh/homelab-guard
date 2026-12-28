package store

import (
	"fmt"
	"strings"
)

// ServiceDependency is an operator-declared directed dependency: Source needs
// Target. Inferred dependencies are recomputed by the catalog and are not
// persisted here; this table only keeps manual truth that must survive refreshs.
type ServiceDependency struct {
	ID        int64  `json:"id"`
	Source    string `json:"source"`
	Target    string `json:"target"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// StoredStack is a compose definition saved by Guard.
type StoredStack struct {
	Name string
	YAML string
	Env  string
}

func (s *Store) ListStacks() ([]StoredStack, error) {
	rows, err := s.db.Query(`SELECT name, yaml, env FROM stacks ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list stacks: %w", err)
	}
	defer rows.Close()
	out := []StoredStack{}
	for rows.Next() {
		var item StoredStack
		if err := rows.Scan(&item.Name, &item.YAML, &item.Env); err != nil {
			return nil, fmt.Errorf("scan stack: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) AddServiceDependency(source, target, note string) (*ServiceDependency, error) {
	source = strings.TrimSpace(source)
	target = strings.TrimSpace(target)
	note = strings.TrimSpace(note)
	if source == "" || target == "" {
		return nil, fmt.Errorf("source and target are required")
	}
	if source == target {
		return nil, fmt.Errorf("a service cannot depend on itself")
	}
	if _, err := s.db.Exec(`INSERT INTO service_dependencies (source, target, note)
		VALUES (?, ?, ?)
		ON CONFLICT(source, target) DO UPDATE SET note = excluded.note`,
		source, target, note); err != nil {
		return nil, fmt.Errorf("save dependency: %w", err)
	}
	var dependency ServiceDependency
	err := s.db.QueryRow(`SELECT id, source, target, note, created_at
		FROM service_dependencies WHERE source = ? AND target = ?`, source, target).
		Scan(&dependency.ID, &dependency.Source, &dependency.Target, &dependency.Note, &dependency.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("read dependency: %w", err)
	}
	return &dependency, nil
}

func (s *Store) DeleteServiceDependency(id int64) (bool, error) {
	result, err := s.db.Exec(`DELETE FROM service_dependencies WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("delete dependency: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return true, nil
	}
	return affected > 0, nil
}

func (s *Store) ListServiceDependencies() ([]ServiceDependency, error) {
	rows, err := s.db.Query(`SELECT id, source, target, note, created_at
		FROM service_dependencies ORDER BY source, target`)
	if err != nil {
		return nil, fmt.Errorf("list dependencies: %w", err)
	}
	defer rows.Close()
	out := []ServiceDependency{}
	for rows.Next() {
		var item ServiceDependency
		if err := rows.Scan(&item.ID, &item.Source, &item.Target, &item.Note, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan dependency: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
