package api

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"fmt"
	"log"
	"os"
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

// Replay lets a late subscriber see recent history. It is deliberately
// small: every replayed batch carries the event count as of when it was
// produced, so a large replay makes a freshly-connected client walk through
// thousands of stale counters before catching up to the truth.
const replayBufferSize = 120

// Upper bounds on one run. The event limit matches the console's; without
// them a single bad request can exhaust memory.
const (
	maxNodes        = 99
	maxEventsPerRun = 1_000_000
	maxActiveRuns   = 4
)

// ErrTooManyRuns means that starting one more run has to wait for another to end.
var ErrTooManyRuns = fmt.Errorf("%d runs are already active; stop one or wait for it to finish", maxActiveRuns)

type managedRun struct {
	mu         sync.Mutex
	summary    RunSummary
	control    *sim.RunControl
	nodeStatus map[string]NodeStatus
	// Set while the run is executing. Read for authoritative live counters:
	// the delivered-event tally under-reports because the live sink drops
	// events under load.
	recorder *sim.Recorder

	finished bool // guarded by mu

	subsMu sync.Mutex
	closed bool // no more messages will come; guarded by subsMu
	subs   map[chan Message]struct{}
	replay []Message
}

func (r *managedRun) subscribe() (chan Message, []Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	// Shallow on purpose. broadcast() drops for a full subscriber, and for
	// live telemetry dropping a superseded batch is strictly better than
	// queueing it — a deep buffer just converts backlog into displayed lag.
	ch := make(chan Message, 16)
	if r.closed {
		close(ch) // the replay already ends with "done"
	} else {
		r.subs[ch] = struct{}{}
	}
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

// broadcastFinal delivers a message that must not be dropped. Ordinary
// batches are superseded by the next one, so dropping them under load is
// correct; a terminal message is not superseded by anything. Dropping it
// left the UI frozen on whatever partial count arrived last — the "progress
// stops at 95%" bug — and made violation totals disagree with History.
//
// Bounded wait, so one wedged subscriber still cannot stall shutdown.
func (r *managedRun) broadcastFinal(msg Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	r.broadcastFinalLocked(msg)
}

// broadcastFinalLocked is broadcastFinal for a caller that holds r.subsMu.
func (r *managedRun) broadcastFinalLocked(msg Message) {
	r.replay = append(r.replay, msg)
	if len(r.replay) > replayBufferSize {
		r.replay = r.replay[len(r.replay)-replayBufferSize:]
	}
	for ch := range r.subs {
		select {
		case ch <- msg:
		case <-time.After(2 * time.Second):
		}
	}
}

type Manager struct {
	mu        sync.Mutex
	runs      map[string]*managedRun
	tracesDir string
	nextID    uint64
	running   sync.WaitGroup
}

func NewManager(tracesDir string) *Manager {
	return &Manager{runs: make(map[string]*managedRun), tracesDir: tracesDir}
}

// StopAll stops every run and waits until each has finished writing its files.
func (m *Manager) StopAll() {
	m.mu.Lock()
	for _, run := range m.runs {
		run.control.Stop()
	}
	m.mu.Unlock()
	m.running.Wait()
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

	if nodes > maxNodes {
		return nil, fmt.Errorf("nodes must be at most %d, got %d", maxNodes, nodes)
	}
	if maxEvents > maxEventsPerRun {
		return nil, fmt.Errorf("maxEvents must be at most %d, got %d", uint64(maxEventsPerRun), maxEvents)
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
		InjectedBug:     req.InjectBug,
	}
	if _, err := sim.BugStep(req.InjectBug); err != nil {
		return nil, err
	}
	if err := cfg.Faults.Validate(); err != nil {
		return nil, err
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
			ID: id, Seed: seed, Nodes: nodes, Status: StatusRunning, MetaKnown: true,
			StartedAt: &startedAt, TracePath: tracePath,
		},
		control: control,
		subs:    make(map[chan Message]struct{}),
	}

	m.mu.Lock()
	active := 0
	for _, other := range m.runs {
		other.mu.Lock()
		if !other.finished {
			active++
		}
		other.mu.Unlock()
	}
	if active >= maxActiveRuns {
		m.mu.Unlock()
		return nil, ErrTooManyRuns
	}
	m.runs[id] = run
	m.running.Add(1)
	m.mu.Unlock()

	summaryCopy := run.summary // before the run starts changing it
	go func() {
		defer m.running.Done()
		m.runScheduler(run, cfg, tracePath)
	}()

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
		log.Printf("run %s: cannot create trace: %v", run.summary.ID, err)
		finishedAt := time.Now()
		run.mu.Lock()
		run.finished = true
		run.summary.Status = StatusFailed
		run.summary.FinishedAt = &finishedAt
		run.mu.Unlock()
		run.finishStream(Message{Type: "done", Status: StatusFailed})
		return
	}
	defer recorder.Close()

	meta := sim.BuildRunMetadata(cfg, "")
	sim.SaveRunMetadata(meta, tracePath)
	recorder.DiscardTrace()

	reg := invariantpkg.DefaultRegistry()

	sink := make(chan sim.TraceEvent, 1024)
	scheduler := sim.NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	scheduler.SetControl(run.control)
	scheduler.SetLiveSink(sink)

	run.mu.Lock()
	run.recorder = recorder
	run.mu.Unlock()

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
				// Only the ticker flushes. Publishing by size sent a fast run's
				// browser hundreds of updates a second, each redrawing the page,
				// until its Pause button could hardly be clicked.
				batch = append(batch, ev)
			case <-ticker.C:
				flush()
			}
		}
	}()

	scheduler.Run()
	close(sink)
	<-consumerDone

	if err := recorder.Close(); err != nil {
		log.Printf("run %s: trace is incomplete: %v", run.summary.ID, err)
	}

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
	run.finished = true
	run.recorder = nil
	run.summary.EventCount = int(recorder.ExecutedCount())
	run.summary.ViolationCount = len(violations)
	eventCount, violationCount := run.summary.EventCount, run.summary.ViolationCount
	run.mu.Unlock()

	writeSummary(tracePath, RunSummaryFile{
		Seed: cfg.Faults.Seed, Status: status,
		EventCount: eventCount, ViolationCount: violationCount, FinishedAt: finishedAt,
	})

	// The authoritative totals ride on this message; the client trusts them
	// over its own running tally, which can have missed dropped batches.
	run.finishStream(Message{Type: "done", Status: status, EventCount: eventCount, ViolationCount: violationCount})
}

// finishStream sends the run's last message and ends every subscription. Both
// happen under one lock: a client subscribing in between would otherwise wait
// for messages that never come.
func (r *managedRun) finishStream(done Message) {
	r.subsMu.Lock()
	defer r.subsMu.Unlock()
	r.broadcastFinalLocked(done)
	for ch := range r.subs {
		close(ch)
	}
	r.subs = make(map[chan Message]struct{})
	r.closed = true
}

// setStatus applies a pause or resume and reports whether it took effect. A run
// that is over, or on its way there, keeps its final status: a late click used
// to turn a finished run into a "paused" one for good.
func (r *managedRun) setStatus(status RunStatus, apply func()) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.finished || r.control.IsStopped() {
		return false
	}
	apply()
	r.summary.Status = status
	return true
}

func (m *Manager) Pause(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	if !run.setStatus(StatusPaused, run.control.Pause) {
		return nil
	}
	run.publishSnapshot(StatusPaused)
	return nil
}

func (m *Manager) Resume(id string) error {
	run, ok := m.get(id)
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	if !run.setStatus(StatusRunning, run.control.Resume) {
		return nil
	}
	run.publishSnapshot(StatusRunning)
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

// liveCountsLocked returns the true executed-event and violation totals.
// Caller must hold r.mu.
//
// They come from the recorder: the live stream deliberately drops events when it
// is full, so counting what arrived there under-reports a fast run by tens of
// percent.
func (r *managedRun) liveCountsLocked() (int, int) {
	if r.recorder == nil {
		return r.summary.EventCount, r.summary.ViolationCount
	}
	return int(r.recorder.ExecutedCount()), int(r.recorder.ViolationCount())
}

// publishSnapshot pushes the authoritative counters at a moment the run
// changes state. Live batches can be dropped under load, so without this a
// paused run could sit showing a stale event count with no further batches
// coming to correct it.
func (r *managedRun) publishSnapshot(status RunStatus) {
	r.mu.Lock()
	eventCount, violationCount := r.liveCountsLocked()
	statuses := make(map[string]NodeStatus, len(r.nodeStatus))
	for k, v := range r.nodeStatus {
		statuses[k] = v
	}
	r.mu.Unlock()

	health := 100.0
	if eventCount > 0 {
		health = 100.0 * (1 - float64(violationCount)/float64(eventCount))
		if health < 0 {
			health = 0
		}
	}

	r.broadcastFinal(Message{
		Type:           "snapshot",
		Status:         status,
		NodeStatuses:   statuses,
		Metrics:        &Metrics{Step: eventCount, Health: health},
		EventCount:     eventCount,
		ViolationCount: violationCount,
	})
}

func (m *Manager) GetSummary(id string) (RunSummary, bool) {
	run, ok := m.get(id)
	if !ok {
		return m.summaryFromDisk(id)
	}
	run.mu.Lock()
	defer run.mu.Unlock()
	return run.currentSummaryLocked(), true
}

// summaryFromDisk finds a run of an earlier session, which ListRuns also shows.
func (m *Manager) summaryFromDisk(id string) (RunSummary, bool) {
	if !validRunID(id) {
		return RunSummary{}, false
	}
	if _, err := os.Stat(filepath.Join(m.tracesDir, id+".jsonl")); err != nil {
		return RunSummary{}, false
	}
	return summarize(m.tracesDir, id)
}

// currentSummaryLocked fills in live counts while the run is executing. Caller
// must hold r.mu.
func (r *managedRun) currentSummaryLocked() RunSummary {
	s := r.summary
	if !r.finished {
		s.EventCount, s.ViolationCount = r.liveCountsLocked()
	}
	return s
}

func (m *Manager) ListRuns() ([]RunSummary, error) {
	m.mu.Lock()
	active := make(map[string]RunSummary, len(m.runs))
	for id, run := range m.runs {
		run.mu.Lock()
		active[id] = run.currentSummaryLocked()
		run.mu.Unlock()
	}
	m.mu.Unlock()

	// Runs of this session are left out of the scan. Their summary in memory is
	// the right one, and scanning a run in progress would read its whole growing
	// trace and store a summary of an unfinished run.
	history, err := scanHistory(m.tracesDir, func(id string) bool { _, ok := active[id]; return ok })
	if err != nil {
		return nil, err
	}

	out := make([]RunSummary, 0, len(history)+len(active))
	out = append(out, history...)
	for _, a := range active {
		out = append(out, a)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].FinishedAt == nil || out[j].FinishedAt == nil {
			if out[i].FinishedAt == nil && out[j].FinishedAt == nil {
				return out[i].ID > out[j].ID
			}
			return out[i].FinishedAt == nil
		}
		return out[i].FinishedAt.After(*out[j].FinishedAt)
	})
	return out, nil
}
