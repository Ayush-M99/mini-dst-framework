package sim

import (
	"testing"
	"time"
)

func TestRunControl_NoPauseNeverBlocks(t *testing.T) {
	c := NewRunControl()
	if c.waitIfPaused() {
		t.Fatal("expected not stopped")
	}
}

func TestRunControl_PauseThenResume(t *testing.T) {
	c := NewRunControl()
	c.Pause()

	result := make(chan bool, 1)
	go func() { result <- c.waitIfPaused() }()

	select {
	case <-result:
		t.Fatal("waitIfPaused returned while still paused")
	case <-time.After(50 * time.Millisecond):
		// still blocked, as expected
	}

	c.Resume()

	select {
	case stopped := <-result:
		if stopped {
			t.Fatal("expected stopped=false")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("waitIfPaused did not return after Resume")
	}
}

func TestRunControl_StopUnblocksPaused(t *testing.T) {
	c := NewRunControl()
	c.Pause()

	result := make(chan bool, 1)
	go func() { result <- c.waitIfPaused() }()

	c.Stop()

	select {
	case stopped := <-result:
		if !stopped {
			t.Fatal("expected stopped=true")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("waitIfPaused did not return after Stop")
	}

	if !c.IsStopped() {
		t.Fatal("expected IsStopped() true after Stop")
	}
}
