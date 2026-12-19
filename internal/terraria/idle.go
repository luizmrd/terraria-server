package terraria

import (
	"sync"
	"time"
)

// IdleTimer schedules a callback after a configured idle duration and supports safe cancellation.
type IdleTimer struct {
	mu       sync.Mutex
	timer    *time.Timer
	deadline time.Time
	active   bool
	gen      uint64
}

func (t *IdleTimer) Start(d time.Duration, onExpire func()) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.timer != nil {
		t.timer.Stop()
	}

	t.gen++
	currentGen := t.gen
	t.deadline = time.Now().Add(d)
	t.active = true

	t.timer = time.AfterFunc(d, func() {
		t.mu.Lock()
		if !t.active || t.gen != currentGen {
			t.mu.Unlock()
			return
		}
		t.active = false
		t.deadline = time.Time{}
		t.timer = nil
		t.mu.Unlock()

		onExpire()
	})
}

func (t *IdleTimer) Cancel() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.gen++
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.active = false
	t.deadline = time.Time{}
}

// RemainingSeconds returns seconds until shutdown, or nil if the timer is not active.
func (t *IdleTimer) RemainingSeconds() *int {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.active {
		return nil
	}
	rem := int(time.Until(t.deadline).Seconds())
	if rem < 0 {
		rem = 0
	}
	return &rem
}
