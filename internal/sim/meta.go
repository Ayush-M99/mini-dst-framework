package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"mini-dst/internal/config"
)

// RunMetadata captures the seed and configuration a run was produced with.
// TraceEvent records are per-node deltas with no run-level context, so
// without this a trace file alone can't say what seed or fault config
// generated it — Save/LoadRunMetadata persist it as a JSON sidecar next to
// the trace file (trace.jsonl -> trace.meta.json).
type RunMetadata struct {
	// Seed is quoted (`,string`) because seeds in this project routinely
	// exceed 2^53 (e.g. the default 0x123456789ABCDEF), which is where
	// JavaScript's f64 numbers start silently losing integer precision —
	// a bare JSON number would show the visualizer a corrupted seed.
	Seed            uint64           `json:"seed,string"`
	Nodes           []string         `json:"nodes"`
	ElectionTickMin uint64           `json:"election_tick_min"`
	ElectionTickMax uint64           `json:"election_tick_max"`
	HeartbeatTick   uint64           `json:"heartbeat_tick"`
	MaxEvents       uint64           `json:"max_events"`
	FaultConfigPath string           `json:"fault_config_path,omitempty"`
	DropProbability float64          `json:"drop_probability"`
	MaxDelayTicks   uint64           `json:"max_delay_ticks"`
	ClockSkew       map[string]int64 `json:"clock_skew,omitempty"`
	CrashSchedule   []CrashEventMeta `json:"crash_schedule,omitempty"`
	// InjectedBug names the deliberate Raft bug the run used, if any. A replay
	// has to run the same broken state machine to reproduce the trace.
	InjectedBug string `json:"injected_bug,omitempty"`
	// Violations names what the run violated, once it is over. Liveness
	// violations belong to no single event, so the trace alone lacks them.
	Violations []string `json:"violations,omitempty"`
}

type CrashEventMeta struct {
	Node        string `json:"node"`
	CrashTime   uint64 `json:"crash_time"`
	RecoverTime uint64 `json:"recover_time"`
}

func metaPathFor(tracePath string) string {
	ext := filepath.Ext(tracePath)
	return strings.TrimSuffix(tracePath, ext) + ".meta.json"
}

func SaveRunMetadata(meta RunMetadata, tracePath string) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(metaPathFor(tracePath), data, 0644)
}

// LoadRunMetadata returns (nil, nil) if no sidecar exists — most traces,
// including any hand-crafted or pre-this-feature ones, won't have one.
func LoadRunMetadata(tracePath string) (*RunMetadata, error) {
	data, err := os.ReadFile(metaPathFor(tracePath))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var meta RunMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// BuildRunMetadata maps a SimConfig into the RunMetadata sidecar shape.
// Shared by cmd/simulator's `simulate` command and internal/api's live
// Runner, so both write the exact same sidecar format.
func BuildRunMetadata(cfg config.SimConfig, faultConfigPath string) RunMetadata {
	nodes := make([]string, len(cfg.Cluster.Nodes))
	for i, n := range cfg.Cluster.Nodes {
		nodes[i] = string(n)
	}
	clockSkew := make(map[string]int64, len(cfg.Faults.ClockSkew))
	for node, skew := range cfg.Faults.ClockSkew {
		clockSkew[string(node)] = skew
	}
	crashSchedule := make([]CrashEventMeta, len(cfg.Faults.CrashSchedule))
	for i, ce := range cfg.Faults.CrashSchedule {
		crashSchedule[i] = CrashEventMeta{
			Node:        string(ce.NodeID),
			CrashTime:   ce.CrashTime,
			RecoverTime: ce.RecoverTime,
		}
	}
	return RunMetadata{
		Seed:            cfg.Faults.Seed,
		Nodes:           nodes,
		ElectionTickMin: cfg.Cluster.ElectionTickMin,
		ElectionTickMax: cfg.Cluster.ElectionTickMax,
		HeartbeatTick:   cfg.Cluster.HeartbeatTick,
		MaxEvents:       cfg.MaxEvents,
		FaultConfigPath: faultConfigPath,
		DropProbability: cfg.Faults.DropProbability,
		MaxDelayTicks:   cfg.Faults.MaxDelayTicks,
		ClockSkew:       clockSkew,
		CrashSchedule:   crashSchedule,
		InjectedBug:     cfg.InjectedBug,
	}
}
