package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToolResultMessageDropsLegacyName(t *testing.T) {
	message := toolResultMessage("call-1", "list_nodes", map[string]string{"ok": "yes"})
	raw, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), `"name"`) {
		t.Fatalf("tool message must not carry the legacy name field: %s", raw)
	}
	if !strings.Contains(string(raw), `"tool_call_id":"call-1"`) {
		t.Fatalf("tool_call_id missing: %s", raw)
	}
}

func TestAssistantToolCallSendsNullContent(t *testing.T) {
	message := aiChatMessage{
		Role: "assistant",
		ToolCalls: []aiChatToolCall{{
			ID:   "call-1",
			Type: "function",
			Function: struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			}{Name: "list_nodes", Arguments: "{}"},
		}},
	}
	raw, err := json.Marshal(message)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"content":null`) {
		t.Fatalf("assistant tool call must send content:null: %s", raw)
	}
}

func TestAIWorkerErrorNeverReturnsHTML(t *testing.T) {
	err := aiWorkerError(500, []byte("<html><body>Internal Server Error</body></html>"))
	if strings.Contains(err.Error(), "<html") {
		t.Fatalf("HTML leaked into error: %v", err)
	}
	err = aiWorkerError(502, []byte(`{"detail":{"error":"provider_error","provider_response":"bad request"}}`))
	if !strings.Contains(err.Error(), "provider_error") || !strings.Contains(err.Error(), "bad request") {
		t.Fatalf("provider detail lost: %v", err)
	}
}

func TestAIObjectRequiredIsAlwaysArray(t *testing.T) {
	raw, err := json.Marshal(aiObject(map[string]any{}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"required":[]`) {
		t.Fatalf("required must be an empty array, not null: %s", raw)
	}
}

func TestPendingActionKeepsToolCallIDInternally(t *testing.T) {
	action := aiPendingAction{ID: "action-1", Tool: "upgrade_container", ToolCallID: "call-42"}
	if action.ToolCallID != "call-42" {
		t.Fatalf("tool call id lost: %+v", action)
	}
	raw, err := json.Marshal(action)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "call-42") {
		t.Fatalf("tool call id must not leak to the client: %s", raw)
	}
}
