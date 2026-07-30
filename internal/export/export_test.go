package export

import (
	"encoding/json"
	"testing"

	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func TestConvert_BasicShape(t *testing.T) {
	before, _ := json.Marshal(map[string]int{"x": 1})
	after, _ := json.Marshal(map[string]int{"x": 2})

	trace := []sim.TraceEvent{
		{
			EventID:     0,
			LogicalTime: 10,
			NodeID:      raft.NodeID("n1"),
			EventKind:   sim.EventTimerFire,
			EventDetail: json.RawMessage(`1`),
			StateBefore: before,
			StateAfter:  after,
			OutMessages: nil,
			Violations: []invariantpkg.InvariantViolation{
				{InvariantName: "NoTwoLeadersSameTerm", Message: "boom", EventIndex: 0},
			},
		},
	}
	meta := &sim.RunMetadata{Seed: 42, Nodes: []string{"n1"}}

	out := Convert(trace, meta)

	if len(out.Events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(out.Events))
	}
	ev := out.Events[0]
	if ev.NodeID != "n1" {
		t.Errorf("NodeID = %q, want n1", ev.NodeID)
	}
	if ev.EventKind != "1" { // EventTimerFire == 1
		t.Errorf("EventKind = %q, want %q", ev.EventKind, "1")
	}
	if ev.StateAfter["x"] != float64(2) {
		t.Errorf("StateAfter[x] = %v, want 2", ev.StateAfter["x"])
	}
	if len(ev.Violations) != 1 {
		t.Errorf("expected 1 violation, got %d", len(ev.Violations))
	}
	if out.Meta == nil || out.Meta.Seed != 42 {
		t.Errorf("expected Meta.Seed=42, got %+v", out.Meta)
	}
}

func TestConvert_NilMetaIsOmitted(t *testing.T) {
	out := Convert(nil, nil)
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	json.Unmarshal(data, &raw)
	if _, hasMeta := raw["meta"]; hasMeta {
		t.Errorf("expected no \"meta\" key when meta is nil, got %s", data)
	}
}
