package config

import (
	"os"

	"gopkg.in/yaml.v3"

	"mini-dst/internal/raft"
)

type FaultConfig struct {
	Seed             uint64
	DropProbability  float64
	MaxDelayTicks    uint64
	ClockSkew        map[raft.NodeID]int64
	CrashSchedule    []CrashEvent
}

type CrashEvent struct {
	NodeID       raft.NodeID
	CrashTime    uint64
	RecoverTime  uint64
}

type SimConfig struct {
	Cluster         raft.RaftConfig
	Faults          FaultConfig
	MaxEvents       uint64
	StopOnViolation bool
	OutputPath      string
}

// faultConfigYAML mirrors the on-disk schema (snake_case, a bare hex/int
// seed, node names as plain strings) which doesn't match FaultConfig's Go
// field names or its raft.NodeID-keyed map directly.
type faultConfigYAML struct {
	Seed            uint64           `yaml:"seed"`
	DropProbability float64          `yaml:"drop_probability"`
	MaxDelayTicks   uint64           `yaml:"max_delay_ticks"`
	ClockSkew       map[string]int64 `yaml:"clock_skew"`
	CrashSchedule   []struct {
		Node        string `yaml:"node"`
		CrashTime   uint64 `yaml:"crash_time"`
		RecoverTime uint64 `yaml:"recover_time"`
	} `yaml:"crash_schedule"`
}

// LoadFaultConfig reads a fault-injection config YAML file (see
// configs/fault_test.yaml for the schema) into a FaultConfig.
func LoadFaultConfig(path string) (FaultConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FaultConfig{}, err
	}

	var raw faultConfigYAML
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return FaultConfig{}, err
	}

	fc := FaultConfig{
		Seed:            raw.Seed,
		DropProbability: raw.DropProbability,
		MaxDelayTicks:   raw.MaxDelayTicks,
		ClockSkew:       make(map[raft.NodeID]int64, len(raw.ClockSkew)),
		CrashSchedule:   make([]CrashEvent, len(raw.CrashSchedule)),
	}
	for node, skew := range raw.ClockSkew {
		fc.ClockSkew[raft.NodeID(node)] = skew
	}
	for i, ce := range raw.CrashSchedule {
		fc.CrashSchedule[i] = CrashEvent{
			NodeID:      raft.NodeID(ce.Node),
			CrashTime:   ce.CrashTime,
			RecoverTime: ce.RecoverTime,
		}
	}
	return fc, nil
}