package api

import (
	"testing"
	"time"
)

func TestManager_SubscribeReceivesBatchThenDone(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "321", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	ch, _, unsubscribe, ok := m.Subscribe(summary.ID)
	if !ok {
		t.Fatal("expected Subscribe to find the run")
	}
	defer unsubscribe()

	sawBatch, sawDone := false, false
	deadline := time.After(5 * time.Second)
	for !sawDone {
		select {
		case msg, open := <-ch:
			if !open {
				t.Fatal("channel closed before a done message was observed")
			}
			if msg.Type == "batch" {
				sawBatch = true
				if msg.Metrics == nil {
					t.Error("expected Metrics on a batch message")
				}
			}
			if msg.Type == "done" {
				sawDone = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for done message")
		}
	}
	if !sawBatch {
		t.Error("expected at least one batch message before done")
	}
}

func TestManager_SubscribeUnknownRun(t *testing.T) {
	m := newTestManager(t, t.TempDir())
	_, _, _, ok := m.Subscribe("does-not-exist")
	if ok {
		t.Fatal("expected Subscribe to report not-found for an unknown id")
	}
}

func TestManager_ExportActiveRun(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)
	summary, err := m.StartRun(StartRunRequest{Seed: "654", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(summary.ID)
		if got.Status == StatusPassed || got.Status == StatusFailed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	out, err := m.Export(summary.ID)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(out.Events) == 0 {
		t.Fatal("expected non-empty exported events")
	}
	if out.Meta == nil || out.Meta.Seed != 654 {
		t.Errorf("expected Meta.Seed=654, got %+v", out.Meta)
	}
}

func TestManager_ExportUnknownRunReadsFromDisk(t *testing.T) {
	dir := t.TempDir()
	tracePath := writeTestTrace(t, dir, "on-disk-run", false)
	_ = tracePath

	m := newTestManager(t, dir)
	out, err := m.Export("on-disk-run")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(out.Events) == 0 {
		t.Fatal("expected non-empty exported events read from disk")
	}
}
