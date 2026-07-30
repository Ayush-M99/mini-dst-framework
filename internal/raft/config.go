package raft

type RaftConfig struct {
	Nodes           []NodeID
	ElectionTickMin uint64
	ElectionTickMax uint64
	HeartbeatTick   uint64
	MaxInflightMsgs int
}

func DefaultConfig(nodes []NodeID) RaftConfig {
	return RaftConfig{
		Nodes:           nodes,
		ElectionTickMin: 150,
		ElectionTickMax: 300,
		HeartbeatTick:   50,
		MaxInflightMsgs: 256,
	}
}