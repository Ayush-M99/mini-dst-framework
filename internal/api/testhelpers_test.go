package api

import "mini-dst/internal/invariantpkg"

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
