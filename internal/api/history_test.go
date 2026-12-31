package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mini-dst/internal/config"
	"mini-dst/internal/raft"
	"mini-dst/internal/sim"
)

func writeTestTrace(t *testing.T, dir, name string, withViolation bool) string {
	t.Helper()
	tracePath := filepath.Join(dir, name+".jsonl")

	cfg := config.SimConfig{
		Cluster: raft.RaftConfig{
			Nodes: []raft.NodeID{"n1", "n2", "n3"}, ElectionTickMin: 150,
			ElectionTickMax: 300, HeartbeatTick: 50, MaxInflightMsgs: 256,
		},
		MaxEvents: 200,
	}
	cfg.Faults.Seed = 7

	rng := sim.NewRNG(cfg.Faults.Seed)
	cluster := sim.NewClusterState(cfg.Cluster)
	network := sim.NewFakeNetwork(cfg.Faults, rng.Split())
	faultInject := sim.NewFaultInjector(cfg.Faults, rng.Split())
	queue := sim.NewEventQueue()
	recorder, err := sim.NewRecorder(tracePath, true)
	if err != nil {
		t.Fatal(err)
	}
	meta := sim.BuildRunMetadata(cfg, "")
	sim.SaveRunMetadata(meta, tracePath)

	reg := newTestRegistry()
	scheduler := sim.NewScheduler(queue, network, faultInject, cluster, rng, recorder, reg, cfg)
	scheduler.Run()
	recorder.Close()

	_ = withViolation // this fixture's seed/config doesn't force a violation; status assertions below just check the field is populated, not its value
	return tracePath
}

func TestScanHistory_ComputesAndCachesSummary(t *testing.T) {
	dir := t.TempDir()
	writeTestTrace(t, dir, "trace-a", false)

	summaryPath := filepath.Join(dir, "trace-a.summary.json")
	if _, err := os.Stat(summaryPath); err == nil {
		t.Fatal("summary sidecar should not exist before the first scan")
	}

	runs, err := ScanHistory(dir)
	if err != nil {
		t.Fatalf("ScanHistory: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected 1 run, got %d", len(runs))
	}
	if runs[0].ID != "trace-a" {
		t.Errorf("ID = %q, want trace-a", runs[0].ID)
	}
	if runs[0].EventCount == 0 {
		t.Error("expected non-zero EventCount")
	}

	if _, err := os.Stat(summaryPath); err != nil {
		t.Fatalf("expected summary sidecar to be written after scan: %v", err)
	}
}

func TestScanHistory_EmptyDirReturnsNoError(t *testing.T) {
	dir := t.TempDir()
	runs, err := ScanHistory(filepath.Join(dir, "does-not-exist"))
	if err != nil {
		t.Fatalf("expected no error for missing dir, got %v", err)
	}
	if len(runs) != 0 {
		t.Errorf("expected 0 runs, got %d", len(runs))
	}
}

func TestManager_ListRuns_MergesActiveAndHistory(t *testing.T) {
	dir := t.TempDir()
	writeTestTrace(t, dir, "old-run", false)

	m := newTestManager(t, dir)
	active, err := m.StartRun(StartRunRequest{Seed: "55", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(active.ID)
		if got.Status != StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	runs, err := m.ListRuns()
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if len(runs) < 2 {
		t.Fatalf("expected at least 2 runs (1 historical + 1 active), got %d", len(runs))
	}

	var foundOld, foundActive bool
	for _, r := range runs {
		if r.ID == "old-run" {
			foundOld = true
		}
		if r.ID == active.ID {
			foundActive = true
		}
	}
	if !foundOld || !foundActive {
		t.Fatalf("expected both old-run and %s in list, got %+v", active.ID, runs)
	}
}
