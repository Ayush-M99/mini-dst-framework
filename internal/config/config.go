package config

import (
	"bytes"
	"fmt"
	"io"
	"math"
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

	// InjectedBug names a deliberate Raft bug to run with (see sim.BugNames).
	// Empty means the real implementation.
	InjectedBug string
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
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // a misspelled setting must not quietly mean "no fault"
	if err := dec.Decode(&raw); err != nil && err != io.EOF {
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
	return fc, fc.Validate()
}

// MaxTicks bounds every configurable duration, far beyond any useful value, so
// that adding one to the logical clock can never overflow.
const MaxTicks = 1_000_000_000

// Validate rejects settings that would silently do something other than what
// was asked for.
func (fc FaultConfig) Validate() error {
	if !(fc.DropProbability >= 0 && fc.DropProbability <= 1) {
		return fmt.Errorf("drop probability must be between 0 and 1, got %v", fc.DropProbability)
	}
	if fc.MaxDelayTicks > MaxTicks {
		return fmt.Errorf("max delay must be at most %d ticks, got %d", uint64(MaxTicks), fc.MaxDelayTicks)
	}
	for node, skew := range fc.ClockSkew {
		if skew > MaxTicks || skew < -MaxTicks {
			return fmt.Errorf("clock skew of node %s must be within %d ticks, got %d", node, int64(MaxTicks), skew)
		}
	}
	type outage struct{ from, to uint64 }
	outages := make(map[raft.NodeID][]outage)
	for _, ce := range fc.CrashSchedule {
		if ce.RecoverTime != 0 && ce.RecoverTime <= ce.CrashTime {
			return fmt.Errorf("node %s: recover_time %d must be after crash_time %d (or 0 to stay down)", ce.NodeID, ce.RecoverTime, ce.CrashTime)
		}
		// Overlapping outages would silently cut each other short: the first
		// recovery brings the node back while another entry says it is down.
		now := outage{ce.CrashTime, ce.RecoverTime}
		if now.to == 0 {
			now.to = math.MaxUint64
		}
		for _, o := range outages[ce.NodeID] {
			if now.from < o.to && o.from < now.to {
				return fmt.Errorf("node %s: the outages starting at %d and %d overlap", ce.NodeID, o.from, now.from)
			}
		}
		outages[ce.NodeID] = append(outages[ce.NodeID], now)
	}
	return nil
}

// ValidateNodes checks that every node a fault refers to is in the cluster.
func (fc FaultConfig) ValidateNodes(nodes []raft.NodeID) error {
	known := make(map[raft.NodeID]bool, len(nodes))
	for _, n := range nodes {
		known[n] = true
	}
	for n := range fc.ClockSkew {
		if !known[n] {
			return fmt.Errorf("clock_skew names node %q, which is not in the cluster", n)
		}
	}
	for _, ce := range fc.CrashSchedule {
		if !known[ce.NodeID] {
			return fmt.Errorf("crash_schedule names node %q, which is not in the cluster", ce.NodeID)
		}
	}
	return nil
}