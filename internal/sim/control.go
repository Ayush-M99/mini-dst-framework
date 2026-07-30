package sim

import "sync"

type runState int

const (
	runStateRunning runState = iota
	runStatePaused
	runStateStopped
)

// RunControl lets a caller outside the scheduler's own goroutine pause,
// resume, or stop an in-progress Scheduler.Run(). A Scheduler with no
// RunControl attached (the default) behaves exactly as before this type
// existed — see Scheduler.SetControl in scheduler.go.
type RunControl struct {
	mu    sync.Mutex
	cond  *sync.Cond
	state runState
}

func NewRunControl() *RunControl {
	rc := &RunControl{state: runStateRunning}
	rc.cond = sync.NewCond(&rc.mu)
	return rc
}

func (c *RunControl) Pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == runStateRunning {
		c.state = runStatePaused
	}
}

func (c *RunControl) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == runStatePaused {
		c.state = runStateRunning
		c.cond.Broadcast()
	}
}

func (c *RunControl) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = runStateStopped
	c.cond.Broadcast()
}

func (c *RunControl) IsStopped() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state == runStateStopped
}

// waitIfPaused blocks while paused. Returns true if Stop was called (before
// or during the wait) — the caller (Scheduler.Run's loop) should abort.
func (c *RunControl) waitIfPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.state == runStatePaused {
		c.cond.Wait()
	}
	return c.state == runStateStopped
}
