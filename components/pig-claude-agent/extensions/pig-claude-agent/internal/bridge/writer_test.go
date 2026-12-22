package bridge

import (
	"context"
	"testing"
)

func TestBridge_WaitForSessionWriter(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	exited, other := make(chan struct{}), make(chan struct{})

	if b.waitForSessionWriter(t.Context(), "") != nil || b.waitForSessionWriter(t.Context(), "none") != nil {
		t.Error("waited with no writer")
	}

	b.setWriter("cc", exited)
	b.releaseWriter("cc", other)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if b.waitForSessionWriter(ctx, "cc") == nil {
		t.Error("a live writer did not block")
	}

	close(exited)

	if b.waitForSessionWriter(t.Context(), "cc") != nil {
		t.Error("an exited writer blocked")
	}

	b.releaseWriter("cc", exited)

	if len(b.writers) != 0 {
		t.Error("the writer stayed")
	}

	unlock := b.lockSync("pi")
	unlock()
	b.lockSync("pi")()
}
