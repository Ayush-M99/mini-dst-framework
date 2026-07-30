package sim

import "mini-dst/internal/raft"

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