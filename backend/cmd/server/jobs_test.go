package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func waitJob(t *testing.T, jobs *jobStore, id string) *jobRecord {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rec, ok := jobs.get(id)
		if ok && rec.Status != "running" {
			return rec
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish", id)
	return nil
}

func TestJobStoreResult(t *testing.T) {
	jobs := newJobStore()
	rec := jobs.start(func(ctx context.Context) (any, error) {
		return map[string]string{"ok": "yes"}, nil
	})
	if rec.Status != "running" {
		t.Fatalf("new job status = %q", rec.Status)
	}
	done := waitJob(t, jobs, rec.ID)
	if done.Status != "done" {
		t.Fatalf("status = %q, error = %q", done.Status, done.Error)
	}
	if string(done.Result) != `{"ok":"yes"}` {
		t.Fatalf("unexpected result %s", done.Result)
	}
	if done.FinishedAt == nil {
		t.Fatal("FinishedAt should be set")
	}
}

func TestJobStoreError(t *testing.T) {
	jobs := newJobStore()
	rec := jobs.start(func(ctx context.Context) (any, error) {
		return nil, errors.New("boom")
	})
	done := waitJob(t, jobs, rec.ID)
	if done.Status != "error" || done.Error != "boom" {
		t.Fatalf("status = %q, error = %q", done.Status, done.Error)
	}
}

func TestJobStoreUnknown(t *testing.T) {
	if _, ok := newJobStore().get("missing"); ok {
		t.Fatal("unknown job should not be found")
	}
}
