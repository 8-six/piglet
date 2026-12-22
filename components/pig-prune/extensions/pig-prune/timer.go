package pigprune

import (
	"sync"
	"time"
)

// timerHandle is one scheduled timer, abstracted so tests can fire it without sleeping.
type timerHandle interface{ Stop() }

// timerScheduler schedules timers and reports the time; production uses time.AfterFunc and time.Now.
type timerScheduler interface {
	AfterFunc(delay time.Duration, fn func()) timerHandle
	Now() time.Time
}

type wallClock struct{}

//nolint:ireturn // the clock interface lets tests fire timers
func (wallClock) AfterFunc(delay time.Duration, fn func()) timerHandle {
	return wallTimer{timer: time.AfterFunc(delay, fn)}
}

func (wallClock) Now() time.Time { return time.Now() }

type wallTimer struct{ timer *time.Timer }

func (t wallTimer) Stop() { t.timer.Stop() }

// preExpiryTimer owns the single pre-expiry compaction timer. It starts in session_start and stops in session_shutdown;
// the factory only builds it. Activity cancels any armed timer, and only a started timer arms.
type preExpiryTimer struct {
	mu     sync.Mutex // guards timer, active and gen
	clock  timerScheduler
	timer  timerHandle
	active bool
	gen    int
}

func newPreExpiryTimer(clock timerScheduler) *preExpiryTimer {
	if clock == nil {
		clock = wallClock{}
	}

	return &preExpiryTimer{clock: clock}
}

// start activates the timer for a session; repeated starts are safe.
func (t *preExpiryTimer) start() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.active = true
	t.gen++
	t.stopLocked()
}

// stop deactivates the timer for session_shutdown; repeated stops are safe.
func (t *preExpiryTimer) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.active = false
	t.gen++
	t.stopLocked()
}

func (t *preExpiryTimer) now() time.Time { return t.clock.Now() }

func (t *preExpiryTimer) set(delay time.Duration, fn func()) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.active {
		return
	}

	t.stopLocked()
	gen := t.gen

	t.timer = t.clock.AfterFunc(delay, func() {
		t.mu.Lock()
		if !t.active || t.gen != gen {
			t.mu.Unlock()

			return
		}

		t.timer = nil
		t.mu.Unlock()

		fn()
	})
}

func (t *preExpiryTimer) cancel() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.gen++
	t.stopLocked()
}

func (t *preExpiryTimer) stopLocked() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
}
