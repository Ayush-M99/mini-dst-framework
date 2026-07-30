package config

import (
	"path/filepath"
	"testing"

	"mini-dst/internal/raft"
)

func TestLoadFaultConfig_ParsesRealFixture(t *testing.T) {
	fc, err := LoadFaultConfig(filepath.Join("..", "..", "configs", "fault_test.yaml"))
	if err != nil {
		t.Fatalf("LoadFaultConfig: %v", err)
	}

	if fc.Seed != 0xDEADBEEF {
		t.Fatalf("expected seed 0xDEADBEEF, got %#x", fc.Seed)
	}
	if fc.DropProbability != 0.3 {
		t.Fatalf("expected drop_probability 0.3, got %v", fc.DropProbability)
	}
	if fc.MaxDelayTicks != 50 {
		t.Fatalf("expected max_delay_ticks 50, got %d", fc.MaxDelayTicks)
	}

	wantSkew := map[raft.NodeID]int64{"n1": 0, "n2": 10, "n3": -5}
	if len(fc.ClockSkew) != len(wantSkew) {
		t.Fatalf("expected %d clock skew entries, got %d", len(wantSkew), len(fc.ClockSkew))
	}
	for node, want := range wantSkew {
		if got := fc.ClockSkew[node]; got != want {
			t.Fatalf("clock skew[%s] = %d, want %d", node, got, want)
		}
	}

	if len(fc.CrashSchedule) != 2 {
		t.Fatalf("expected 2 crash events, got %d", len(fc.CrashSchedule))
	}
	if fc.CrashSchedule[0].NodeID != "n2" || fc.CrashSchedule[0].CrashTime != 500 || fc.CrashSchedule[0].RecoverTime != 1500 {
		t.Fatalf("unexpected first crash event: %+v", fc.CrashSchedule[0])
	}
	if fc.CrashSchedule[1].NodeID != "n3" || fc.CrashSchedule[1].CrashTime != 1000 || fc.CrashSchedule[1].RecoverTime != 2000 {
		t.Fatalf("unexpected second crash event: %+v", fc.CrashSchedule[1])
	}
}

func TestLoadFaultConfig_MissingFile(t *testing.T) {
	if _, err := LoadFaultConfig("does-not-exist.yaml"); err == nil {
		t.Fatalf("expected an error for a missing file")
	}
}
