package goal

import (
	"testing"
	"time"
)

//nolint:cyclop // covers restore, reopen, fork and compaction
func TestStateFromEntries_RestoreReopenForkAndCompaction(t *testing.T) {
	h := newFakeHost()
	a := &app{}

	mustRun(t, h, a, "first objective")

	h.advance(time.Second)
	a.messageEnd(h, map[string]any{testMessage: map[string]any{
		testRole: testAssistant, testUsage: map[string]any{testInput: 10, testOutput: 20},
	}})

	mustRun(t, h, a, "pause")

	// A reopened session rebuilds the latest entry and publishes it without injecting a turn.
	reopened := newFakeHost()

	reopened.entries = append([]map[string]any{
		{keyType: testCustom, testCustomType: "other", "data": map[string]any{"x": 1}},
	}, h.entries...)
	reopened.clock = time.Unix(2000, 0)

	b := &app{}
	b.restore(reopened)

	state := b.current()
	if state.Text != "first objective" || state.Status != statusPaused || state.Tokens != 30 ||
		state.StopReason != stopPaused {
		t.Fatalf("restored state = %+v", state)
	}

	if len(reopened.sent) != 0 || reopened.lastReport().Tokens != 30 {
		t.Fatalf("restore sent=%+v report=%+v", reopened.sent, reopened.lastReport())
	}

	// A newer entry on another branch wins over older entries.
	reopened.entries = append(reopened.entries, map[string]any{
		keyType: testCustom, testCustomType: EntryType,
		testData: State{
			Text: "forked", Status: statusActive, Turns: 2, MaxTurns: MaxTurns, MaxTokens: MaxTokens, UpdatedAt: 3000,
		},
	})
	b.restore(reopened)

	if got := b.current(); got.Text != "forked" || got.Turns != 2 || got.UpdatedAt != 3000 {
		t.Fatalf("fork restore = %+v", got)
	}

	// Compaction drops the custom entry: the in-memory state is appended again and published.
	reopened.entries = nil

	b.mu.Lock()
	b.state = State{Text: "after compact", Status: statusActive, MaxTurns: MaxTurns, MaxTokens: MaxTokens, UpdatedAt: 4000}
	b.mu.Unlock()
	b.compact(reopened)

	if len(reopened.entries) != 1 || reopened.lastReport().Text != "after compact" || len(reopened.sent) != 0 {
		t.Fatalf("compact entries=%+v report=%+v sent=%+v", reopened.entries, reopened.lastReport(), reopened.sent)
	}

	// A newer state on the branch wins over the older in-memory state.
	reopened.entries = []map[string]any{{
		keyType: testCustom, testCustomType: EntryType,
		testData: State{
			Text: "newer branch", Status: statusActive, MaxTurns: MaxTurns, MaxTokens: MaxTokens, UpdatedAt: 5000,
		},
	}}
	b.compact(reopened)

	if got := b.current(); got.Text != "newer branch" || got.UpdatedAt != 5000 {
		t.Fatalf("compact branch state = %+v", got)
	}
}
