package pigprune

import (
	"sync"
	"testing"
	"time"
)

type fakeTimer struct {
	clock   *fakeClock
	delay   time.Duration
	fn      func()
	stopped bool
}

func (t *fakeTimer) Stop() { t.stopped = true }

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

//nolint:ireturn // it implements the clock interface
func (c *fakeClock) AfterFunc(delay time.Duration, fn func()) timerHandle {
	c.mu.Lock()
	defer c.mu.Unlock()

	t := &fakeTimer{clock: c, delay: delay, fn: fn}
	c.timers = append(c.timers, t)

	return t
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

// fire runs every timer that is still armed, oldest first, without sleeping.
func (c *fakeClock) fire() int {
	c.mu.Lock()
	pending := c.timers
	c.timers = nil
	c.mu.Unlock()

	ran := 0

	for _, t := range pending {
		if t.stopped {
			continue
		}

		t.stopped = true
		t.fn()

		ran++
	}

	return ran
}

func (c *fakeClock) armed() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	count := 0

	for _, t := range c.timers {
		if !t.stopped {
			count++
		}
	}

	return count
}

//nolint:cyclop // checks the lifecycle, cancellation, idempotent stop and replacement
func TestPreExpiryTimer_FollowsTheClockWithoutSleeping(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1_700_000_000, 0)}
	timer := newPreExpiryTimer(clock)

	fired := 0

	timer.set(time.Second, func() { fired++ })

	if clock.armed() != 0 || clock.fire() != 0 {
		t.Fatal("timer must not arm before session_start")
	}

	timer.start()
	timer.start()
	timer.set(5*time.Second, func() { fired++ })

	if clock.armed() != 1 || clock.fire() != 1 || fired != 1 {
		t.Fatalf("armed=%d fired=%d", clock.armed(), fired)
	}

	timer.set(time.Second, func() { fired += 10 })
	timer.cancel()

	if clock.fire() != 0 || fired != 1 {
		t.Fatal("cancel must drop the armed timer")
	}

	timer.set(time.Second, func() { fired += 10 })
	timer.stop()
	timer.stop()

	if clock.fire() != 0 || fired != 1 {
		t.Fatal("stop must drop the armed timer and be idempotent")
	}

	timer.set(time.Second, func() { fired += 10 })

	if clock.armed() != 0 {
		t.Fatal("timer must stay inactive after session_shutdown")
	}

	timer.start()

	first := 0

	timer.set(time.Second, func() { first++ })
	timer.set(2*time.Second, func() { first += 100 })

	if clock.fire() != 1 || first != 100 {
		t.Fatalf("replacement fired = %d, want 100", first)
	}
}
