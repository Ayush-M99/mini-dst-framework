package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
