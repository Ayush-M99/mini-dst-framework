package sim

import (
	"encoding/json"
	"os"
	"mini-dst/internal/invariantpkg"
)

type Recorder struct {
	trace       []TraceEvent
	violations  []invariantpkg.InvariantViolation
	file        *os.File
	encoder     *json.Encoder
	eventIndex  uint64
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
		violations: make([]invariantpkg.InvariantViolation, 0),
		file:       f,
		encoder:    enc,
		eventIndex: 0,
	}, nil
}

func (r *Recorder) Record(ev TraceEvent) TraceEvent {
	ev.EventID = r.eventIndex
	r.eventIndex++
	r.trace = append(r.trace, ev)

	if r.encoder != nil {
		r.encoder.Encode(ev)
	}
	return ev
}

func (r *Recorder) RecordViolation(viol invariantpkg.InvariantViolation) {
	viol.EventIndex = r.eventIndex - 1
	r.violations = append(r.violations, viol)
}

func (r *Recorder) Trace() []TraceEvent {
	return r.trace
}

func (r *Recorder) Violations() []invariantpkg.InvariantViolation {
	return r.violations
}

func (r *Recorder) Close() error {
	if r.file != nil {
		return r.file.Close()
	}
	return nil
}

func (r *Recorder) HasViolation(name string) bool {
	for _, v := range r.violations {
		if v.InvariantName == name {
			return true
		}
	}
	return false
}