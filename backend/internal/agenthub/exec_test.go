package agenthub

import (
	"testing"
	"time"
)

func TestExecStreamDispatchAndCleanup(t *testing.T) {
	hub := NewHub()
	events, done, cleanup := hub.RegisterExec(7, "exec-1")

	hub.dispatchExec("exec-1", ExecEvent{Data: []byte("hello")})
	select {
	case event := <-events:
		if string(event.Data) != "hello" {
			t.Fatalf("unexpected event: %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("exec event was not delivered")
	}

	cleanup()
	select {
	case <-done:
	default:
		t.Fatal("done channel was not closed")
	}

	// A late agent frame must not panic or block after cleanup.
	hub.dispatchExec("exec-1", ExecEvent{Data: []byte("late")})
}
