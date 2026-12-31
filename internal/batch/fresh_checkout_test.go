package batch

import (
	"path/filepath"
	"testing"
)

func TestBatchRunner_CreatesTraceDirectory(t *testing.T) {
	seeds := []uint64{5, 4, 3, 2, 1}
	results := NewBatchRunner(seeds, 50, filepath.Join(t.TempDir(), "new", "traces"), testConfig()).Run()
	for i, r := range results {
		if r.Seed != seeds[i] || r.Error != "" || r.EventsRun == 0 {
			t.Errorf("result %d: %+v", i, r)
		}
	}
}
