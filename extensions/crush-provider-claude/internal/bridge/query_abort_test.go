package bridge

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
)

func TestDiscardRewrittenQuery(t *testing.T) {
	toolResults := []convert.McpResult{mcpResult("call_1", "file contents", false)}

	const discardReason = "Context was compacted; this query was discarded."

	t.Run("stops the parked query being a routing target for the turn's result", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)

		p := parkedQuery(t, b, "call_1", "pi-parent")
		if b.contextForToolResults(toolResults, "pi-parent") != p.q {
			t.Fatal("precondition: the result routes to the parked query")
		}

		b.discardRewrittenQuery(context.Background(), p.q, discardReason)

		if b.contextForToolResults(toolResults, "pi-parent") != nil {
			t.Fatal("a result routed here would answer over the conversation pi just discarded")
		}

		b.mu.Lock()
		_, routed := b.contexts[p.q]
		b.mu.Unlock()

		if p.q.activeQuery != nil || routed {
			t.Fatalf("activeQuery=%v routed=%t", p.q.activeQuery, routed)
		}
	})

	t.Run("settles everything awaiting the subprocess before killing it", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		p := parkedQuery(t, b, "call_1", "pi-parent")
		b.discardRewrittenQuery(context.Background(), p.q, discardReason)
		waitFor(t, "interrupt and close", func() bool {
			i, c, _ := p.client.counts()

			return i >= 1 && c >= 1
		})

		events := p.events.list()
		index := func(prefix string) int {
			for i, e := range events {
				if strings.HasPrefix(e, prefix) {
					return i
				}
			}

			return -1
		}

		released, interrupted := index("release:"), index("interrupt")
		if released == -1 || interrupted == -1 || released > interrupted || released > index("close") {
			t.Fatalf("handlers have to be released before the CLI goes: %v", events)
		}

		err := p.ps.Push(context.Background(), userMessage("x", ""))
		if err == nil || !strings.Contains(err.Error(), "conversation rewritten") {
			t.Fatalf("the parked ack has nothing left to resume it: %v", err)
		}

		if p.q.promptStream != nil || len(p.q.pendingToolCalls) != 0 {
			t.Fatalf("promptStream=%v pending=%v", p.q.promptStream, p.q.pendingToolCalls)
		}
	})

	t.Run("marks the query abandoned so its completion cannot overwrite the rebuild", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)

		p := parkedQuery(t, b, "call_1", "pi-parent")
		if p.q.isAbandoned() {
			t.Fatal("abandoned before the discard")
		}

		b.discardRewrittenQuery(context.Background(), p.q, discardReason)

		if !p.q.isAbandoned() {
			t.Fatal("its completion handler would capture the stale session id over the rebuilt one")
		}
	})

	t.Run("consumes the mark for its pi session, leaving sibling sessions armed", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		p := parkedQuery(t, b, "call_1", "pi-b")
		parkedQuery(t, b, "call_2", "pi-c")
		b.markRebuildForSession("pi-c", "session_compact:threshold")
		b.markRebuildForSession("pi-b", "session_compact:threshold")
		b.armStaleContexts()

		if !b.historyRewrittenFor("pi-b") {
			t.Fatal("precondition: armed")
		}

		b.discardRewrittenQuery(context.Background(), p.q, discardReason)

		if b.historyRewrittenFor("pi-b") || !b.historyRewrittenFor("pi-c") {
			t.Fatalf("pi-b=%t pi-c=%t", b.historyRewrittenFor("pi-b"), b.historyRewrittenFor("pi-c"))
		}
	})

	t.Run("leaves a foreign session's mirror untouched when the foreign query discards", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		b.setSessionStateFor(
			"pi-parent",
			&SessionState{CCSessionID: "parent", Cwd: "/tmp", Model: "m", PromptDigest: "p", Recording: emptyRecording()},
		)
		p := parkedQuery(t, b, "call_1", "pi-b")
		b.markRebuildForSession("pi-b", "session_compact:threshold")
		b.armStaleContexts()
		b.discardRewrittenQuery(context.Background(), p.q, discardReason)

		if s := b.sessionStateFor("pi-parent"); s.DirtyTail {
			t.Fatalf("the child's rebuild must not touch the parent's mirror: %+v", s)
		}

		if b.sessionStateFor("pi-b") != nil {
			t.Fatal("the child never had a mirror to rotate")
		}
	})

	t.Run("is safe on a context whose query already ended", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q := newQueryContext()
		b.registerContext(q)
		b.discardRewrittenQuery(context.Background(), q, discardReason)
		b.mu.Lock()
		_, routed := b.contexts[q]
		b.mu.Unlock()

		if q.activeQuery != nil || routed {
			t.Fatal("not discarded")
		}
	})

	// The set key was consumed by the first discard; a second compaction in the same turn re-adds it and must arm the
	// replacement query too.
	t.Run("arms the discarding session's replacement after a second rewrite (mid-turn double compaction)", func(
		t *testing.T,
	) {
		b, _, _ := newTestBridge(t, false)
		first := parkedQuery(t, b, "call_1", "pi-parent")
		b.markRebuildForSession("pi-parent", "session_compact:threshold")
		b.armStaleContexts()
		b.discardRewrittenQuery(context.Background(), first.q, discardReason)

		if !b.isStale(first.q) {
			t.Fatal("the discard's own query is stale by construction")
		}

		replacement := parkedQuery(t, b, "call_2", "pi-parent")
		b.markRebuildForSession("pi-parent", "session_compact:threshold")
		b.armStaleContexts()

		if !b.isStale(replacement.q) {
			t.Fatal("a history rewritten under the replacement's predecessor makes this one stale too")
		}

		b.discardRewrittenQuery(context.Background(), replacement.q, discardReason)

		if b.historyRewrittenFor("pi-parent") {
			t.Fatal("the second discard must consume the mark again")
		}
	})
}

// --- unit-continuation-abort.mjs (the run-context binding; the end-of-turn "aborted" outcome of the provider call
// itself is Task 20) ---

func TestAbortOnARunThatContinuesAParkedQuery(t *testing.T) {
	// continued parks a query at a tool call, then continues it with a second run.
	type continued struct {
		*consumeHarness

		done    <-chan struct{}
		bind    func(context.Context, *sdk.ModelEventStream)
		second  *sdk.ModelEventStream
		aborted chan struct{}
	}

	park := func(t *testing.T) *continued {
		t.Helper()

		h := newConsumeHarness(t, "read")
		c := &continued{consumeHarness: h, aborted: make(chan struct{}, 4)}

		var once sync.Once

		onAbort := func() {
			once.Do(func() {
				c.aborted <- struct{}{}

				h.cancelQ()
				h.b.drainForAbort(h.q)
				h.b.killClient(t.Context(), h.client)
			})
		}
		bind, unbind := h.b.newRunBinder(h.ctx, h.q, onAbort)
		t.Cleanup(unbind)

		c.bind = bind

		h.client.emit(toolUseFrames("toolu_1")...)
		c.done = h.start()

		waitFor(t, "the first run to end on its tool call", func() bool {
			h.q.mu.Lock()
			defer h.q.mu.Unlock()

			return h.q.currentPiStream == nil
		})
		// The second run takes over the parked query.
		c.second = sdk.CreateAssistantMessageEventStream()
		h.b.claimCurrentPiStream(c.second, "tool-result", h.q)
		h.q.resetTurnState(testModel)

		return c
	}

	t.Run("stops the query", func(t *testing.T) {
		c := park(t)
		runCtx, cancel := context.WithCancel(context.Background())
		c.bind(runCtx, c.second)
		c.client.emit(textStartFrames()...)
		waitFor(t, "the essay to start", func() bool { return c.client.sent.Load() == 10 })
		cancel()
		receive(t, c.done, "the abort to end the query")

		events := terminalEvents(drain(c.second))
		if len(events) != 1 || events[0]["reason"] != "aborted" {
			t.Fatalf("terminal events = %v", events)
		}

		if _, closes, _ := c.client.counts(); closes < 1 {
			t.Fatal("the query is not closed")
		}
	})

	t.Run("stops the query when the context is already cancelled", func(t *testing.T) {
		c := park(t)
		runCtx, cancel := context.WithCancel(context.Background())
		cancel()
		c.bind(runCtx, c.second)
		receive(t, c.done, "the abort to end the query")

		events := terminalEvents(drain(c.second))
		if len(events) != 1 || events[0]["reason"] != "aborted" {
			t.Fatalf("terminal events = %v", events)
		}
	})

	// Hosts that cancel each request's context once it ends must not kill the query that run left parked at its own
	// tool call.
	t.Run("ignores the abort once that run has ended at the next tool call", func(t *testing.T) {
		c := park(t)
		runCtx, cancel := context.WithCancel(context.Background())
		c.bind(runCtx, c.second)
		c.client.emit(toolUseFrames("toolu_2")...)
		waitFor(t, "the second run to end on its tool call", func() bool {
			c.q.mu.Lock()
			defer c.q.mu.Unlock()

			return c.q.currentPiStream == nil
		})

		events := terminalEvents(drain(c.second))
		if len(events) != 1 || events[0]["reason"] != "toolUse" {
			t.Fatalf("terminal events = %v", events)
		}

		cancel()

		select {
		case <-c.aborted:
			t.Fatal("the abort killed the parked query")
		case <-c.done:
			t.Fatal("the parked query ended")
		case <-time.After(50 * time.Millisecond):
		}

		if i, closes, _ := c.client.counts(); closes != 0 || i != 0 {
			t.Fatalf("interrupts=%d closes=%d: the parked query must survive", i, closes)
		}
	})
}

// --- unit-unserved-tool-use.mjs ---

// bind and unbind run on different goroutines in production (the provider call and the teardown); the binder's stop
// function must be safe against that.
func TestRunBinderBindAndUnbindFromDifferentGoroutines(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	q := newQueryContext()

	owner := context.Background()
	for range 300 {
		bind, unbind := b.newRunBinder(owner, q, func() {})
		ctx, cancel := context.WithCancel(context.Background())

		var wg sync.WaitGroup

		wg.Go(func() { bind(ctx, sdk.CreateAssistantMessageEventStream()) })
		wg.Go(unbind)

		wg.Wait()
		cancel()
	}
}

// A bind that loses the race to the teardown's unbind must not leave an abort registered: the query is gone, and its
// run's cancellation must not reach it.
func TestRunBinderIgnoresABindAfterUnbind(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	aborted := make(chan struct{}, 1)
	bind, unbind := b.newRunBinder(context.Background(), newQueryContext(), func() { aborted <- struct{}{} })
	unbind()

	ctx, cancel := context.WithCancel(context.Background())
	bind(ctx, sdk.CreateAssistantMessageEventStream())
	cancel()

	select {
	case <-aborted:
		t.Fatal("a bind after unbind aborted the query")
	case <-time.After(50 * time.Millisecond):
	}
}
