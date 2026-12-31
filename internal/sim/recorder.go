package sim

import (
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"

	"mini-dst/internal/invariantpkg"
)

type Recorder struct {
	trace       []TraceEvent
	violationList []invariantpkg.InvariantViolation
	file        *os.File
	encoder     *json.Encoder
	eventIndex  uint64
	writeErr    error
	discard     bool

	// Atomic mirrors of the two counters above, so a reader on another
	// goroutine (the HTTP/WebSocket layer) can report true totals without
	// racing the scheduler. The simulation itself stays single-threaded and
	// never reads these; they exist purely for observation.
	executed   atomic.Uint64
	violations atomic.Uint64
}

func NewRecorder(outputPath string, stopOnViolation bool) (*Recorder, error) {
	var f *os.File
	var err error
	var enc *json.Encoder
	if outputPath != "" {
		f, err = os.Create(outputPath)
		if err != nil {
			return nil, err
		}
		enc = json.NewEncoder(f)
	}
	return &Recorder{
		trace:      make([]TraceEvent, 0),
		violationList: make([]invariantpkg.InvariantViolation, 0),
		file:       f,
		encoder:    enc,
		eventIndex: 0,
	}, nil
}

// DiscardTrace stops the recorder from also holding every event in memory, so a
// run needs no more memory than its trace file needs disk. Trace then returns
// nothing; use ExecutedCount for the number of events.
func (r *Recorder) DiscardTrace() { r.discard = true }

func (r *Recorder) Record(ev TraceEvent) TraceEvent {
	ev.EventID = r.eventIndex
	r.eventIndex++
	r.executed.Store(r.eventIndex)
	if !r.discard {
		r.trace = append(r.trace, ev)
	}

	if r.encoder != nil {
		if err := r.encoder.Encode(ev); err != nil && r.writeErr == nil {
			r.writeErr = fmt.Errorf("writing trace event %d: %w", ev.EventID, err)
		}
	}
	return ev
}

func (r *Recorder) RecordViolation(viol invariantpkg.InvariantViolation) {
	viol.EventIndex = r.eventIndex - 1
	r.violationList = append(r.violationList, viol)
	r.violations.Store(uint64(len(r.violationList)))
}

// ExecutedCount is the number of events the scheduler has actually run.
// This is NOT the same as the number delivered to a live subscriber: the
// live sink drops events when it is full, so counting delivered events
// under-reports a fast run by a wide margin. Safe to call concurrently.
func (r *Recorder) ExecutedCount() uint64 { return r.executed.Load() }

// ViolationCount is the running number of recorded violations. Safe to call
// concurrently.
func (r *Recorder) ViolationCount() uint64 { return r.violations.Load() }

func (r *Recorder) Trace() []TraceEvent {
	return r.trace
}

func (r *Recorder) Violations() []invariantpkg.InvariantViolation {
	return r.violationList
}

// Close closes the trace file. It returns the first write error of the run, so
// a full disk is reported instead of leaving a silently truncated trace.
func (r *Recorder) Close() error {
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file, r.encoder = nil, nil
	if r.writeErr != nil {
		return r.writeErr
	}
	return err
}

func (r *Recorder) HasViolation(name string) bool {
	for _, v := range r.violationList {
		if v.InvariantName == name {
			return true
		}
	}
	return false
}