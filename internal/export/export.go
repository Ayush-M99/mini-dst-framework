package export

import (
	"encoding/json"
	"fmt"

	"mini-dst/internal/sim"
)

type VizTraceEvent struct {
	EventID     uint64                 `json:"event_id"`
	LogicalTime uint64                 `json:"logical_time"`
	NodeID      string                 `json:"node_id"`
	EventKind   string                 `json:"event_kind"`
	EventDetail interface{}            `json:"event_detail"`
	StateBefore map[string]interface{} `json:"state_before"`
	StateAfter  map[string]interface{} `json:"state_after"`
	OutMessages []interface{}          `json:"out_messages"`
	Violations  []interface{}          `json:"violations"`
}

type VizOutput struct {
	Meta   *sim.RunMetadata `json:"meta,omitempty"`
	Events []VizTraceEvent  `json:"events"`
}

// Convert turns raw recorded trace events (+ optional run metadata) into
// the JSON shape pkg/visualization's Logs page expects. Used by both the
// `export` CLI command and internal/api's /api/runs/:id/export endpoint.
func Convert(trace []sim.TraceEvent, meta *sim.RunMetadata) VizOutput {
	vizTrace := make([]VizTraceEvent, len(trace))
	for i, e := range trace {
		vizTrace[i] = ConvertEvent(e)
	}
	return VizOutput{Meta: meta, Events: vizTrace}
}

// ConvertEvent converts a single event; see Convert.
func ConvertEvent(e sim.TraceEvent) VizTraceEvent {
	var before, after map[string]interface{}
	json.Unmarshal(e.StateBefore, &before)
	json.Unmarshal(e.StateAfter, &after)

	outMsgs := make([]interface{}, len(e.OutMessages))
	for j, msg := range e.OutMessages {
		outMsgs[j] = msg
	}

	violations := make([]interface{}, len(e.Violations))
	for j, v := range e.Violations {
		violations[j] = v
	}

	return VizTraceEvent{
		EventID:     e.EventID,
		LogicalTime: e.LogicalTime,
		NodeID:      string(e.NodeID),
		EventKind:   fmt.Sprintf("%d", e.EventKind),
		EventDetail: e.EventDetail,
		StateBefore: before,
		StateAfter:  after,
		OutMessages: outMsgs,
		Violations:  violations,
	}
}
