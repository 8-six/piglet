package bridge

import (
	"context"
	"errors"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
)

func TestPromptStream_AcksOnTheNextRead(t *testing.T) {
	p := newPromptStream()
	pushed := make(chan error, 1)

	go func() { pushed <- p.Push(t.Context(), userMessage("a", "next")) }()

	msg, ok := p.Next(t.Context())
	if !ok || msg.Content != "a" || msg.Priority != "next" {
		t.Fatalf("msg = %+v, %v", msg, ok)
	}

	p.End()

	if _, ok = p.Next(t.Context()); ok {
		t.Error("an ended stream gave a message")
	}

	err := <-pushed
	if err != nil {
		t.Errorf("push = %v", err)
	}

	err = p.Push(t.Context(), ccproto.UserMessage{})
	if !errors.Is(err, errPromptStreamClosed) {
		t.Errorf("push after end = %v", err)
	}
}

func TestPromptStream_FailSettlesWaiters(t *testing.T) {
	p := newPromptStream()
	pushed := make(chan error, 1)

	go func() { pushed <- p.Push(t.Context(), ccproto.UserMessage{}) }()

	p.Next(t.Context())
	p.Fail(nil)
	p.Fail(errQueryEnded)

	err := <-pushed
	if !errors.Is(err, errPromptStream) {
		t.Errorf("waiter = %v", err)
	}

	err = p.Push(t.Context(), ccproto.UserMessage{})
	if !errors.Is(err, errPromptStream) {
		t.Errorf("later push = %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, ok := newPromptStream().Next(ctx); ok {
		t.Error("a cancelled read gave a message")
	}
}
