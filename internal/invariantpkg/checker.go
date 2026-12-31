package invariantpkg

type InvariantChecker interface {
	Name() string
	Check(cluster ClusterState) *InvariantViolation
}

type LivenessChecker interface {
	Name() string
	Check(cluster ClusterState, maxTicks uint64) *InvariantViolation
}

type InvariantRegistry struct {
	safetyCheckers   []InvariantChecker
	livenessCheckers []LivenessChecker
}

func NewInvariantRegistry() *InvariantRegistry {
	return &InvariantRegistry{
		safetyCheckers:   make([]InvariantChecker, 0),
		livenessCheckers: make([]LivenessChecker, 0),
	}
}

func (r *InvariantRegistry) RegisterSafety(c InvariantChecker) {
	r.safetyCheckers = append(r.safetyCheckers, c)
}

func (r *InvariantRegistry) RegisterLiveness(c LivenessChecker) {
	r.livenessCheckers = append(r.livenessCheckers, c)
}

func (r *InvariantRegistry) CheckSafety(cluster ClusterState) []InvariantViolation {
	var violations []InvariantViolation
	for _, c := range r.safetyCheckers {
		if v := c.Check(cluster); v != nil {
			violations = append(violations, *v)
		}
	}
	return violations
}

func (r *InvariantRegistry) CheckLiveness(cluster ClusterState, maxTicks uint64) []InvariantViolation {
	var violations []InvariantViolation
	for _, c := range r.livenessCheckers {
		if v := c.Check(cluster, maxTicks); v != nil {
			violations = append(violations, *v)
		}
	}
	return violations
}

type ClusterState interface {
	AllNodes() []NodeState
}

type NodeState interface {
	NodeID() string
	Role() int
	CurrentTerm() uint64
	VotedFor() string
	LastLogIndex() uint64
	LastLogTerm() uint64
	GetLogEntry(index uint64) *LogEntry
	CommitIndex() uint64
	LastApplied() uint64
	MatchIndex() map[string]uint64
}

// CommitHistory is implemented by clusters that remember every entry ever
// committed. Checkers use it when it is there; without it they can only
// compare the nodes' current states.
type CommitHistory interface {
	CommittedEntries() []CommittedEntry
}

// CommittedEntry is a log entry plus the term in which it was first seen
// committed.
type CommittedEntry struct {
	LogEntry
	CommitTerm uint64
}

// ProgressClock is implemented by clusters that track how long the system has
// gone without progress while a majority of nodes was up.
type ProgressClock interface {
	LeaderlessTicks() uint64
	CommitStalledTicks() uint64
}

type LogEntry struct {
	Index   uint64
	Term    uint64
	Command []byte
}

type InvariantViolation struct {
	InvariantName string
	Message       string
	EventIndex    uint64
	NodeStates    map[string]interface{}
}

// DefaultLivenessBound is how many logical ticks the cluster may go without
// progress before that counts as a violation: ten times the longest default
// election timeout (300).
const DefaultLivenessBound = 3000

// DefaultRegistry returns the standard invariant set: four safety checks run
// after every event, two liveness checks run at end of run.
//
// This exists because five separate entry points (CLI, batch, minimizer,
// server, WebAssembly) each built this list by hand. Adding a seventh
// invariant meant remembering all five, and forgetting one meant that entry
// point silently stopped checking it — a test framework quietly not testing
// something is the worst failure it can have.
func DefaultRegistry() *InvariantRegistry {
	r := NewInvariantRegistry()
	r.RegisterSafety(NoTwoLeadersSameTerm{})
	r.RegisterSafety(LogMatching{})
	r.RegisterSafety(LeaderCompleteness{})
	r.RegisterSafety(StateMachineSafety{})
	r.RegisterLiveness(EventualLeader{MaxTicks: DefaultLivenessBound})
	r.RegisterLiveness(EventualCommit{MaxTicks: DefaultLivenessBound})
	return r
}
