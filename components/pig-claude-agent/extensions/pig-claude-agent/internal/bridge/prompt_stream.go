package bridge

import (
	"context"
	"errors"
	"sync"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
)

var errPromptStreamClosed = errors.New("prompt stream closed")

type promptItem struct {
	msg     ccproto.UserMessage
	ack     chan error // buffered 1, settled once
	settled bool
}

// PromptStream is the long-lived input queue feeding Claude Code's stdin (prompt-stream.ts).
type PromptStream struct {
	mu       sync.Mutex
	queue    []*promptItem
	inflight *promptItem // handed out by Next, not yet acked
	wake     chan struct{}
	done     bool
	failure  error
}

func newPromptStream() *PromptStream {
	return &PromptStream{wake: make(chan struct{}, 1)}
}

// settle resolves an item's ack once; callers hold p.mu.
func (it *promptItem) settle(err error) {
	if it.settled {
		return
	}

	it.settled = true
	it.ack <- err
}

// Push enqueues msg and waits until the writer is done with it.
func (p *PromptStream) Push(ctx context.Context, msg ccproto.UserMessage) error {
	p.mu.Lock()
	if p.failure != nil {
		err := p.failure
		p.mu.Unlock()

		return err
	}

	if p.done {
		p.mu.Unlock()

		return errPromptStreamClosed
	}

	it := &promptItem{msg: msg, ack: make(chan error, 1)}
	p.queue = append(p.queue, it)
	p.mu.Unlock()
	p.kick()

	select {
	case err := <-it.ack:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Next hands the writer the next message, first acking the previous one.
func (p *PromptStream) Next(ctx context.Context) (ccproto.UserMessage, bool) {
	p.mu.Lock()
	if p.inflight != nil {
		// A cancelled ctx means the writer is abandoning, not finishing, the message.
		if ctx.Err() != nil {
			p.inflight.settle(errPromptStreamClosed)
		} else {
			p.inflight.settle(nil)
		}

		p.inflight = nil
	}

	for {
		if p.failure != nil {
			p.done = true
			p.mu.Unlock()

			return ccproto.UserMessage{}, false
		}

		if ctx.Err() != nil {
			p.closeLocked()
			p.mu.Unlock()

			return ccproto.UserMessage{}, false
		}

		if len(p.queue) > 0 {
			it := p.queue[0]
			p.queue = p.queue[1:]
			p.inflight = it
			p.mu.Unlock()

			return it.msg, true
		}

		if p.done {
			p.mu.Unlock()

			return ccproto.UserMessage{}, false
		}
		p.mu.Unlock()

		select {
		case <-p.wake:
		case <-ctx.Done():
		}

		p.mu.Lock()
	}
}

// End closes the input: queued messages still drain, then Next returns false.
func (p *PromptStream) End() {
	p.mu.Lock()
	p.done = true
	p.mu.Unlock()
	p.kick()
}

// Fail abandons the input, rejecting every queued and in-flight ack.
func (p *PromptStream) Fail(err error) {
	if err == nil {
		err = errPromptStream
	}

	p.mu.Lock()
	if p.failure != nil {
		p.mu.Unlock()

		return
	}

	p.failure = err
	for _, it := range p.queue {
		it.settle(err)
	}

	p.queue = nil
	if p.inflight != nil {
		p.inflight.settle(err)
	}
	p.mu.Unlock()
	p.kick()
}

func (p *PromptStream) kick() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// closeLocked marks the stream closed and rejects what nothing will drain.
func (p *PromptStream) closeLocked() {
	p.done = true
	for _, it := range p.queue {
		it.settle(errPromptStreamClosed)
	}

	p.queue = nil
}

// userMessage builds a user frame.
func userMessage(content any, priority string) ccproto.UserMessage {
	return ccproto.UserMessage{Content: content, Priority: priority}
}
