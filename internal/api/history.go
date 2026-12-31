package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mini-dst/internal/sim"
)

type RunSummaryFile struct {
	Seed           uint64    `json:"seed,string"`
	Status         RunStatus `json:"status"`
	EventCount     int       `json:"eventCount"`
	ViolationCount int       `json:"violationCount"`
	FinishedAt     time.Time `json:"finishedAt"`
}

func summaryPathFor(tracePath string) string {
	ext := filepath.Ext(tracePath)
	return strings.TrimSuffix(tracePath, ext) + ".summary.json"
}

func writeSummary(tracePath string, s RunSummaryFile) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(summaryPathFor(tracePath), data, 0644)
}

func readSummary(tracePath string) (RunSummaryFile, bool) {
	data, err := os.ReadFile(summaryPathFor(tracePath))
	if err != nil {
		return RunSummaryFile{}, false
	}
	var s RunSummaryFile
	if json.Unmarshal(data, &s) != nil {
		return RunSummaryFile{}, false
	}
	return s, true
}

// ScanHistory finds every .jsonl in dir and returns one RunSummary per
// file. Files with a .summary.json sidecar are a free read; files with
// only a .meta.json (or nothing — batch runs, pre-existing traces) get a
// one-time parse, and the computed summary is cached to disk so the next
// scan is free too.
func ScanHistory(dir string) ([]RunSummary, error) {
	return scanHistory(dir, func(string) bool { return false })
}

func scanHistory(dir string, skip func(id string) bool) ([]RunSummary, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var out []RunSummary
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".jsonl")
		if skip(id) {
			continue
		}
		if s, ok := summarize(dir, id); ok {
			out = append(out, s)
		}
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

func summarize(dir, id string) (RunSummary, bool) {
	tracePath := filepath.Join(dir, id+".jsonl")
	sf, ok := readSummary(tracePath)
	if !ok {
		computed, err := computeSummary(tracePath)
		if err != nil {
			return RunSummary{}, false
		}
		sf = computed
		writeSummary(tracePath, sf) // best-effort cache; ignore write errors
	}

	meta, _ := sim.LoadRunMetadata(tracePath)
	nodes := 0
	if meta != nil {
		nodes = len(meta.Nodes)
	}
	finishedAt := sf.FinishedAt
	return RunSummary{
		ID: id, Seed: sf.Seed, Nodes: nodes, Status: sf.Status,
		EventCount: sf.EventCount, ViolationCount: sf.ViolationCount,
		FinishedAt: &finishedAt, TracePath: tracePath,
		MetaKnown: meta != nil,
	}, true
}

func computeSummary(tracePath string) (RunSummaryFile, error) {
	f, err := os.Open(tracePath)
	if err != nil {
		return RunSummaryFile{}, err
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	var count, violCount int
	for dec.More() {
		var ev sim.TraceEvent
		if err := dec.Decode(&ev); err != nil {
			break
		}
		count++
		violCount += len(ev.Violations)
	}

	meta, _ := sim.LoadRunMetadata(tracePath)
	var seed uint64
	if meta != nil {
		seed = meta.Seed
	}

	status := StatusPassed
	if meta != nil && len(meta.Violations) > violCount {
		violCount = len(meta.Violations)
	}
	if violCount > 0 {
		status = StatusFailed
	} else if meta != nil && uint64(count) < meta.MaxEvents {
		// Nothing but an interruption ends a run early without a violation.
		status = StatusStopped
	}

	finishedAt := time.Now()
	if info, err := os.Stat(tracePath); err == nil {
		finishedAt = info.ModTime()
	}

	return RunSummaryFile{
		Seed: seed, Status: status, EventCount: count,
		ViolationCount: violCount, FinishedAt: finishedAt,
	}, nil
}
