package agentproto

import (
	"encoding/json"
	"testing"
)

func TestCompatible(t *testing.T) {
	cases := []struct {
		peer string
		want bool
	}{
		{"", true}, // legacy peer, always v1
		{"1", true},
		{"1.0", true},
		{"1.7", true},
		{"1.0-beta", true},
		{"2", false},
		{"2.0", false},
		{"0.9", false},
		{"garbage", false},
	}
	for _, tc := range cases {
		if got := Compatible(tc.peer); got != tc.want {
			t.Fatalf("Compatible(%q) = %v, want %v", tc.peer, got, tc.want)
		}
	}
}

func TestMajor(t *testing.T) {
	cases := map[string]string{
		"":          "",
		"1":         "1",
		"1.0":       "1",
		"1.12.3":    "1",
		"2.0-beta":  "2",
		"  v1.0   ": "v1",
	}
	for input, want := range cases {
		if got := Major(input); got != want {
			t.Fatalf("Major(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDisplayMarksLegacy(t *testing.T) {
	if got := Display(""); got != Version+" (legacy)" {
		t.Fatalf("Display(\"\") = %q", got)
	}
	if got := Display("1.2"); got != "1.2" {
		t.Fatalf("Display(\"1.2\") = %q", got)
	}
}

func TestEnvelopeRoundTrip(t *testing.T) {
	original := Envelope{
		Type:      TypeCommand,
		RequestID: "req-1-42",
		Action:    "list_containers",
		Payload:   json.RawMessage(`{"force":true}`),
	}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded Envelope
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Type != original.Type || decoded.RequestID != original.RequestID ||
		decoded.Action != original.Action || string(decoded.Payload) != string(original.Payload) {
		t.Fatalf("round trip mismatch: %+v", decoded)
	}
}

func TestLegacyFramesStillDecode(t *testing.T) {
	// A 0.9.7x agent sends "registered" without protocol_version, and a
	// heartbeat without protocol. Both must remain valid.
	var registered Registered
	if err := json.Unmarshal([]byte(`{"node_id":4,"capabilities":["docker"]}`), &registered); err != nil {
		t.Fatalf("registered: %v", err)
	}
	if registered.NodeID != 4 || Compatible(registered.ProtocolVersion) != true {
		t.Fatalf("legacy registered = %+v", registered)
	}
	var hb Heartbeat
	if err := json.Unmarshal([]byte(`{"hostname":"node","version":"0.9.73","timestamp":1}`), &hb); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	if Compatible(hb.Protocol) != true {
		t.Fatalf("legacy heartbeat protocol %q should be compatible", hb.Protocol)
	}
}

func TestHelloRoundTrip(t *testing.T) {
	hello := Hello{
		ProtocolVersion: Version,
		AgentVersion:    "0.9.75",
		Runtime:         "docker",
		Hostname:        "node-1",
		Capabilities:    []string{"docker", "exec", "ssh"},
	}
	raw, err := json.Marshal(hello)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded Hello
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.ProtocolVersion != Version || decoded.AgentVersion != "0.9.75" ||
		len(decoded.Capabilities) != 3 {
		t.Fatalf("hello round trip = %+v", decoded)
	}
}

func TestFailureShape(t *testing.T) {
	raw, err := json.Marshal(Failure{Code: CodeCapabilityDenied, Error: "accès refusé"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]string
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded["error"] != "accès refusé" || decoded["code"] != CodeCapabilityDenied {
		t.Fatalf("failure = %v", decoded)
	}
}
