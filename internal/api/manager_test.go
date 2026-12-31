package api

import (
	"os"
	"testing"
	"time"
)

func TestManager_StartRunReachesTerminalState(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)

	summary, err := m.StartRun(StartRunRequest{
		Seed: "12345", Nodes: 3, MaxEvents: 300, StopOnViolation: false,
	})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if summary.Status != StatusRunning {
		t.Fatalf("expected initial status running, got %s", summary.Status)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := m.GetSummary(summary.ID)
		if !ok {
			t.Fatal("run disappeared from manager")
		}
		if got.Status == StatusPassed || got.Status == StatusFailed {
			if got.EventCount == 0 {
				t.Fatal("expected a non-zero event count on completion")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not reach a terminal state within 5s")
}

func TestManager_PauseThenResume(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "999", Nodes: 3, MaxEvents: 5000})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	if err := m.Pause(summary.ID); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	paused, _ := m.GetSummary(summary.ID)
	if paused.Status != StatusPaused {
		t.Fatalf("expected paused status, got %s", paused.Status)
	}

	if err := m.Resume(summary.ID); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(summary.ID)
		if got.Status == StatusPassed || got.Status == StatusFailed {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not complete after resume within 5s")
}

func TestManager_StopMarksRunStopped(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "1", Nodes: 3, MaxEvents: 1_000_000})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := m.Stop(summary.ID); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.GetSummary(summary.ID)
		if got.Status == StatusStopped {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("run did not reach stopped status within 5s")
}

func TestManager_StartRunWritesTraceFile(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)

	summary, err := m.StartRun(StartRunRequest{Seed: "77", Nodes: 3, MaxEvents: 300})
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

	if _, err := os.Stat(summary.TracePath); err != nil {
		t.Fatalf("expected trace file at %s: %v", summary.TracePath, err)
	}
}
