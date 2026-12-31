package api

import "time"

type RunStatus string

const (
	StatusRunning RunStatus = "running"
	StatusPaused  RunStatus = "paused"
	StatusPassed  RunStatus = "passed"
	StatusFailed  RunStatus = "failed"
	StatusStopped RunStatus = "stopped"
)

// StartRunRequest is the POST /api/runs body. Seed is a decimal/hex string
// (not a JSON number) for the same reason sim.RunMetadata.Seed is one —
// seeds routinely exceed 2^53, where JS numbers start losing precision.
// Zero-value fields fall back to defaults in Manager.StartRun.
type StartRunRequest struct {
	Seed            string  `json:"seed,omitempty"`
	Nodes           int     `json:"nodes,omitempty"`
	MaxEvents       uint64  `json:"maxEvents,omitempty"`
	DropProbability float64 `json:"dropProbability,omitempty"`
	MaxDelayTicks   uint64  `json:"maxDelayTicks,omitempty"`
	StopOnViolation bool    `json:"stopOnViolation"`
	InjectBug       string  `json:"injectBug,omitempty"`
}

type RunSummary struct {
	ID             string     `json:"id"`
	Seed           uint64     `json:"seed,string"`
	Nodes          int        `json:"nodes"`
	Status         RunStatus  `json:"status"`
	EventCount     int        `json:"eventCount"`
	ViolationCount int        `json:"violationCount"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	FinishedAt     *time.Time `json:"finishedAt,omitempty"`
	TracePath      string     `json:"tracePath"`
	// False when the run's .meta.json sidecar is missing (an interrupted run,
	// or a trace copied in by hand). Seed and Nodes are then unknown rather
	// than zero, and the UI must not render them as 0.
	MetaKnown      bool       `json:"metaKnown"`
}

// NodeStatus is the live role/term snapshot for one node, folded from each
// batch of streamed events.
type NodeStatus struct {
	Role string `json:"role"`
	Term uint64 `json:"term"`
}

type Metrics struct {
	Step   int     `json:"step"`
	Health float64 `json:"health"`
}

// Message is one WebSocket frame sent on /api/runs/:id/stream.
type Message struct {
	Type           string                `json:"type"` // "batch" | "violation" | "done"
	NodeStatuses   map[string]NodeStatus `json:"nodeStatuses,omitempty"`
	Metrics        *Metrics              `json:"metrics,omitempty"`
	LogLines       []string              `json:"logLines,omitempty"`
	Messages       []WireMessage         `json:"messages,omitempty"`
	Violation      *ViolationMsg         `json:"violation,omitempty"`
	Status         RunStatus             `json:"status,omitempty"`
	EventCount     int                   `json:"eventCount,omitempty"`
	ViolationCount int                   `json:"violationCount,omitempty"`
}

type ViolationMsg struct {
	InvariantName string `json:"invariantName"`
	Message       string `json:"message"`
	EventIndex    uint64 `json:"eventIndex"`
}

// WireMessage is one Raft message in flight, sent to the browser so the
// topology view can animate real traffic instead of decorative motion.
// Deliberately minimal: enough to draw an arrow and colour it, nothing more.
type WireMessage struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
	Term uint64 `json:"term"`
}
