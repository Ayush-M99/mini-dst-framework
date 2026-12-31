package api

import (
	"testing"

	"mini-dst/internal/invariantpkg"
)

func newTestRegistry() *invariantpkg.InvariantRegistry {
	reg := invariantpkg.NewInvariantRegistry()
	reg.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	reg.RegisterSafety(invariantpkg.LogMatching{})
	reg.RegisterSafety(invariantpkg.LeaderCompleteness{})
	reg.RegisterSafety(invariantpkg.StateMachineSafety{})
	reg.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	reg.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})
	return reg
}

// newTestManager returns a Manager whose runs are finished before t.TempDir is
// removed; a run still writing there makes the removal fail now and then.
func newTestManager(t *testing.T, dir string) *Manager {
	t.Helper()
	m := NewManager(dir)
	t.Cleanup(m.StopAll)
	return m
}
