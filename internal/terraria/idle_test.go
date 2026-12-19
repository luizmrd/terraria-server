package terraria

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestIdleTimerExpires(t *testing.T) {
	var timer IdleTimer
	fired := make(chan struct{}, 1)

	if rem := timer.RemainingSeconds(); rem != nil {
		t.Fatalf("expected nil remaining before start, got %v", *rem)
	}

	timer.Start(80*time.Millisecond, func() {
		fired <- struct{}{}
	})

	if rem := timer.RemainingSeconds(); rem == nil {
		t.Fatal("expected non-nil remaining after start")
	}

	select {
	case <-fired:
	case <-time.After(1 * time.Second):
		t.Fatal("idle timer did not expire in time")
	}

	if rem := timer.RemainingSeconds(); rem != nil {
		t.Fatalf("expected nil remaining after expire, got %v", *rem)
	}
}

func TestIdleTimerCancelPreventsExpiry(t *testing.T) {
	var timer IdleTimer
	var fired atomic.Bool

	timer.Start(80*time.Millisecond, func() {
		fired.Store(true)
	})

	time.Sleep(20 * time.Millisecond)
	timer.Cancel()

	if rem := timer.RemainingSeconds(); rem != nil {
		t.Fatalf("expected nil remaining after cancel, got %v", *rem)
	}

	time.Sleep(120 * time.Millisecond)
	if fired.Load() {
		t.Fatal("expected cancelled timer not to fire")
	}
}

func TestIdleTimerRestartCancelsPrevious(t *testing.T) {
	var timer IdleTimer
	var count atomic.Int32
	done := make(chan struct{}, 1)

	timer.Start(60*time.Millisecond, func() {
		count.Add(1)
	})
	time.Sleep(20 * time.Millisecond)
	timer.Start(90*time.Millisecond, func() {
		count.Add(1)
		done <- struct{}{}
	})

	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("restarted idle timer did not expire")
	}

	time.Sleep(40 * time.Millisecond)
	if got := count.Load(); got != 1 {
		t.Fatalf("expected callback to run once, got %d", got)
	}
}
