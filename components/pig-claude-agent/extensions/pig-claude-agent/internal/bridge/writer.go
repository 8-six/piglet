package bridge

import (
	"runtime/debug"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// lockSync serialises syncs on one pi session and returns the unlock func: the file I/O of two syncs for one session
// must not interleave.
func (b *Bridge) lockSync(piSessionID string) (unlock func()) {
	b.mu.Lock()

	m, ok := b.syncLocks[piSessionID]
	if !ok {
		m = &sync.Mutex{}
		b.syncLocks[piSessionID] = m
	}
	b.mu.Unlock()
	m.Lock()

	return m.Unlock
}

// Children that are stopping or finishing, registered before their state is committed: readers of their file wait for
// the real child exit, never just the end of its frames.

func (b *Bridge) setWriter(ccSessionID string, exited <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.writers[ccSessionID] = exited
}

// releaseWriter forgets the writer only while it is still exited's: a later query may already have claimed the slot.
func (b *Bridge) releaseWriter(ccSessionID string, exited <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.writers[ccSessionID] == exited {
		delete(b.writers, ccSessionID)
	}
}

// waitForSessionWriter blocks until the child last writing ccSessionID has exited, or ctx ends. "" waits for nothing.
func (b *Bridge) waitForSessionWriter(ctx contextDone, ccSessionID string) error {
	if ccSessionID == "" {
		return nil
	}

	b.mu.Lock()
	exited := b.writers[ccSessionID]
	b.mu.Unlock()

	if exited == nil {
		return nil
	}

	select {
	case <-exited:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// contextDone is the part of context.Context waitForSessionWriter needs.
type contextDone interface {
	Done() <-chan struct{}
	Err() error
}

// recoverFrame keeps a panic from malformed input out of a long-lived process.
func (b *Bridge) recoverFrame(what string) {
	//nolint:revive // the shape follows the reference
	if r := recover(); r != nil {
		b.debugf("%s: recovered from panic: %v\n%s", what, r, debug.Stack())
	}
}

// claimCurrentPiStream makes stream the one events go to, warning when it replaces a stream that never got its terminal
// event.
func (b *Bridge) claimCurrentPiStream(stream *sdk.ModelEventStream, label string, q *QueryContext) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream != nil {
		if _, done := q.completedStreams[q.currentPiStream]; !done {
			b.debugf(
				"WARNING: currentPiStream overwritten before terminal event (%s); activeQuery=%t pendingHandlers=%d",
				label,
				q.activeQuery != nil,
				len(q.pendingToolCalls),
			)
		}
	}

	q.currentPiStream = stream
}
