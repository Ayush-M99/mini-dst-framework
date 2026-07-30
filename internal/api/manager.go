package api

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"mini-dst/internal/config"
	"mini-dst/internal/invariantpkg"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

const replayBufferSize = 500

type managedRun struct {
	mu         sync.Mutex
	summary    RunSummary
	control    *sim.RunControl
	trace      []sim.TraceEvent
	meta       *sim.RunMetadata
	nodeStatus map[string]NodeStatus

	subsMu sync.Mutex
	subs   map[chan Message]struct{}
	replay []Message
}

func (r *managedRun) subscribe() (chan Message, []Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	ch := make(chan Message, 64)
	r.subs[ch] = struct{}{}
	replay := make([]Message, len(r.replay))
	copy(replay, r.replay)
	return ch, replay
}

func (r *managedRun) unsubscribe(ch chan Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	delete(r.subs, ch)
}

func (r *managedRun) broadcast(msg Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	r.replay = append(r.replay, msg)
	if len(r.replay) > replayBufferSize {
		r.replay = r.replay[len(r.replay)-replayBufferSize:]
	}
	for ch := range r.subs {
		select {
		case ch <- msg:
		default: // slow subscriber — drop rather than block the broadcaster
		}
	}
}

type Manager struct {
	mu        sync.Mutex
	runs      map[string]*managedRun
	tracesDir string
	nextID    uint64
}

func NewManager(tracesDir string) *Manager {
	return &Manager{runs: make(map[string]*managedRun), tracesDir: tracesDir}
}

func (m *Manager) get(id string) (*managedRun, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	run, ok := m.runs[id]
	return run, ok
}

func (m *Manager) StartRun(req StartRunRequest) (*RunSummary, error) {
	nodes := req.Nodes
	if nodes <= 0 {
		nodes = 5
	}
	maxEvents := req.MaxEvents
	if maxEvents == 0 {
		maxEvents = 10000
	}

	seed, err := resolveSeed(req.Seed)
	if err != nil {
		return nil, err
	}

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes:           make([]raft.NodeID, nodes),
			ElectionTickMin: 150,
			ElectionTickMax: 300,
			HeartbeatTick:   50,
			MaxInflightMsgs: 256,
		},
		Faults: config.FaultConfig{
			Seed:            seed,
			DropProbability: req.DropProbability,
			MaxDelayTicks:   req.MaxDelayTicks,
		},
		MaxEvents:       maxEvents,
		StopOnViolation: req.StopOnViolation,
	}
	for i := 0; i < nodes; i++ {
		cfg.Cluster.Nodes[i] = raft.NodeID(fmt.Sprintf("n%d", i+1))
	}

	m.mu.Lock()
	m.nextID++
	id := fmt.Sprintf("run-%d-%d", time.Now().UnixNano(), m.nextID)
	m.mu.Unlock()

	tracePath := filepath.Join(m.tracesDir, id+".jsonl")
	control := sim.NewRunControl()
	startedAt := time.Now()

	run := &managedRun{
		summary: RunSummary{
			ID: id, Seed: seed, Nodes: nodes, Status: StatusRunning,
			StartedAt: &startedAt, TracePath: tracePath,
		},
		control: control,
		subs:    make(map[chan Message]struct{}),
	}

	m.mu.Lock()
	m.runs[id] = run
	m.mu.Unlock()

	go m.runScheduler(run, cfg, tracePath)

	summaryCopy := run.summary
	return &summaryCopy, nil
}

func resolveSeed(raw string) (uint64, error) {
	if raw == "" {
		var b [8]byte
		if _, err := cryptorand.Read(b[:]); err != nil {
			return 0, fmt.Errorf("generating random seed: %w", err)
		}
		return binary.BigEndian.Uint64(b[:]), nil
	}
	seed, err := strconv.ParseUint(raw, 0, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid seed %q: %w", raw, err)
	}
	return seed, nil
}

func (m *Manager) runScheduler(run *managedRun, cfg config.SimConfig, tracePath string) {
	rng := sim.NewRNG(cfg.Faults.Seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()

	recorder, err := sim.NewRecorder(tracePath, true)
	if err != nil {
		run.mu.Lock()
		run.summary.Status = StatusFailed
		run.mu.Unlock()
		return
	}
	defer recorder.Close()

	meta := sim.BuildRunMetadata(cfg, "")
	sim.SaveRunMetadata(meta, tracePath)
	run.mu.Lock()
	run.meta = &meta
	run.mu.Unlock()

	reg := invariantpkg.NewInvariantRegistry()
	reg.RegisterSafety(invariantpkg.NoTwoLeadersSameTerm{})
	reg.RegisterSafety(invariantpkg.LogMatching{})
	reg.RegisterSafety(invariantpkg.LeaderCompleteness{})
	reg.RegisterSafety(invariantpkg.StateMachineSafety{})
	reg.RegisterLiveness(invariantpkg.EventualLeader{MaxTicks: 10000})
	reg.RegisterLiveness(invariantpkg.EventualCommit{MaxTicks: 10000})

	sink := make(chan sim.TraceEvent, 1024)
	scheduler := sim.NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	scheduler.SetControl(run.control)
	scheduler.SetLiveSink(sink)

	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		batch := make([]sim.TraceEvent, 0, 25)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		flush := func() {
			if len(batch) == 0 {
				return
			}
			run.publishBatch(batch)
			batch = make([]sim.TraceEvent, 0, 25)
		}
		for {
			select {
			case ev, ok := <-sink:
				if !ok {
					flush()
					return
				}
				batch = append(batch, ev)
				if len(batch) >= 25 {
					flush()
				}
			case <-ticker.C:
				flush()
			}
		}
	}()

	scheduler.Run()
	close(sink)
	<-consumerDone

	violations := recorder.Violations()
	stopped := run.control.IsStopped()

	status := StatusPassed
	if stopped {
		status = StatusStopped
	} else if len(violations) > 0 {
		status = StatusFailed
	}

	run.mu.Lock()
	run.summary.Status = status
	finishedAt := time.Now()
	run.summary.FinishedAt = &finishedAt
	run.summary.EventCount = len(run.trace)
	run.summary.ViolationCount = len(violations)
	eventCount, violationCount := run.summary.EventCount, run.summary.ViolationCount
	run.mu.Unlock()

	writeSummary(tracePath, RunSummaryFile{
		Seed: cfg.Faults.Seed, Status: status,
		EventCount: eventCount, ViolationCount: violationCount, FinishedAt: finishedAt,
	})

	run.broadcast(Message{Type: "done", Status: status, EventCount: eventCount, ViolationCount: violationCount})
	run.subsMu.Lock()
	for ch := range run.subs {
		close(ch)
	}
	run.subs = make(map[chan Message]struct{})
	run.subsMu.Unlock()
}

func (m *Manager) Pause(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	run.control.Pause()
	run.mu.Lock()
	run.summary.Status = StatusPaused
	run.mu.Unlock()
	return nil
}

func (m *Manager) Resume(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	run.control.Resume()
	run.mu.Lock()
	run.summary.Status = StatusRunning
	run.mu.Unlock()
	return nil
}

// Stop only signals the scheduler; the terminal "stopped" status is set by
// runScheduler once Run() actually returns, avoiding a race where the REST
// response claims "stopped" before the scheduler has unwound.
func (m *Manager) Stop(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	run.control.Stop()
	return nil
}

func (m *Manager) GetSummary(id string) (RunSummary, bool) {
	run, ok := m.get(id)
	if !ok {
		return RunSummary{}, false
	}
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.summary, true
}

func (m *Manager) ListRuns() ([]RunSummary, error) {
	history, err := ScanHistory(m.tracesDir)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	active := make(map[string]RunSummary, len(m.runs))
	for id, run := range m.runs {
		run.mu.Lock()
		active[id] = run.summary
		run.mu.Unlock()
	}
	m.mu.Unlock()

	out := make([]RunSummary, 0, len(history)+len(active))
	for _, h := range history {
		if _, isActive := active[h.ID]; isActive {
			continue // in-memory summary is authoritative while the run is alive
		}
		out = append(out, h)
	}
	for _, a := range active {
		out = append(out, a)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].FinishedAt == nil {
			return true
		}
		if out[j].FinishedAt == nil {
			return false
		}
		return out[i].FinishedAt.After(*out[j].FinishedAt)
	})
	return out, nil
}
