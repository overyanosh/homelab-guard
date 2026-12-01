package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// jobTimeout bounds a background deployment/upgrade. It is deliberately larger
// than any reverse-proxy timeout: the operation runs detached from the HTTP
// connection, so NPM (504 after 60s) or Cloudflare (524 after 100s) can no
// longer cancel it halfway through.
const jobTimeout = 20 * time.Minute

type jobRecord struct {
	ID         string          `json:"id"`
	Status     string          `json:"status"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      string          `json:"error,omitempty"`
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
}

type jobStore struct {
	mu   sync.Mutex
	jobs map[string]*jobRecord
}

func newJobStore() *jobStore {
	return &jobStore{jobs: map[string]*jobRecord{}}
}

func newJobID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return time.Now().UTC().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(buf)
}

func (s *jobStore) start(fn func(context.Context) (any, error)) *jobRecord {
	rec := &jobRecord{ID: newJobID(), Status: "running", StartedAt: time.Now().UTC()}
	s.mu.Lock()
	s.pruneLocked()
	s.jobs[rec.ID] = rec
	s.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
		defer cancel()
		result, err := fn(ctx)

		finished := time.Now().UTC()
		s.mu.Lock()
		defer s.mu.Unlock()
		rec.FinishedAt = &finished
		if err != nil {
			rec.Status = "error"
			rec.Error = err.Error()
			return
		}
		raw, marshalErr := json.Marshal(result)
		if marshalErr != nil {
			rec.Status = "error"
			rec.Error = marshalErr.Error()
			return
		}
		rec.Status = "done"
		rec.Result = raw
	}()
	return rec
}

func (s *jobStore) get(id string) (*jobRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.jobs[id]
	if !ok {
		return nil, false
	}
	copy := *rec
	return &copy, true
}

func (s *jobStore) pruneLocked() {
	cutoff := time.Now().Add(-time.Hour)
	for id, rec := range s.jobs {
		if rec.FinishedAt != nil && rec.FinishedAt.Before(cutoff) {
			delete(s.jobs, id)
		}
	}
}

func registerJobRoutes(mux *http.ServeMux, jobs *jobStore) {
	mux.HandleFunc("GET /api/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		rec, ok := jobs.get(r.PathValue("id"))
		if !ok {
			http.Error(w, "job not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, rec)
	})
}

// runLongOperation starts a background job when the caller asks for it with
// ?async=true, and otherwise waits inline. Both paths run with a detached
// context so a proxy timeout cannot abort a deployment in progress.
func runLongOperation(w http.ResponseWriter, r *http.Request, jobs *jobStore, errStatus int, fn func(context.Context) (any, error)) {
	if r.URL.Query().Get("async") == "true" {
		rec := jobs.start(fn)
		writeJSON(w, http.StatusAccepted, map[string]any{"job_id": rec.ID, "status": rec.Status})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), jobTimeout)
	defer cancel()
	result, err := fn(ctx)
	if err != nil {
		http.Error(w, err.Error(), errStatus)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// rawJSON lets a background job embed an agent response without re-encoding it.
func rawJSON(raw []byte) any {
	return json.RawMessage(raw)
}
