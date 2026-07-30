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
	safetyCheckers  []InvariantChecker
	livenessCheckers []LivenessChecker
}

func NewInvariantRegistry() *InvariantRegistry {
	return &InvariantRegistry{
		safetyCheckers:  make([]InvariantChecker, 0),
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