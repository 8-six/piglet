package goal

import (
	"errors"
	"strings"
	"testing"
)

//nolint:cyclop // covers the turn and token budgets
func TestSettled_TurnAndTokenBudgets(t *testing.T) {
	h := newFakeHost()
	a := &app{}

	mustRun(t, h, a, "finish the task")

	for turn := 1; turn <= MaxTurns; turn++ {
		a.agentStart()
		a.settled(h, map[string]any{testAborted: false})

		state := a.current()
		if state.Turns != turn || state.Status != statusActive {
			t.Fatalf("turn %d state = %+v", turn, state)
		}

		last := h.sent[len(h.sent)-1]
		if last.deliverAs != "followUp" || !strings.Contains(last.content, "Goal: finish the task") ||
			!strings.Contains(last.content, actionComplete) ||
			!strings.Contains(last.content, "Never change or request new permissions") {
			t.Fatalf("continuation %d = %+v", turn, last)
		}
	}

	sent := len(h.sent)

	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})

	if got := a.current(); got.Status != statusBudget || got.StopReason != stopBudget || got.Turns != MaxTurns ||
		len(h.sent) != sent {
		t.Fatalf("turn budget state = %+v sent=%d", got, len(h.sent))
	}

	if h.lastReport().StopReason != stopBudget {
		t.Fatalf("report stop reason = %+v", h.lastReport())
	}

	h2 := newFakeHost()
	a2 := &app{}

	mustRun(t, h2, a2, "token budget")

	a2.agentStart()
	a2.messageEnd(h2, map[string]any{testMessage: map[string]any{
		testRole: testAssistant, testUsage: map[string]any{testTotalTokens: MaxTokens},
	}})
	a2.settled(h2, map[string]any{testAborted: false})

	if got := a2.current(); got.Status != statusBudget || got.StopReason != stopBudget || len(h2.sent) != 1 {
		t.Fatalf("token budget state = %+v sent=%+v", got, h2.sent)
	}
}

//nolint:cyclop,gocognit // walks the abort, error, pause and double-injection paths
func TestSettled_AbortErrorPauseAndDoubleInjection(t *testing.T) {
	h := newFakeHost()
	a := &app{}

	mustRun(t, h, a, "keep going")

	// A queued goal message marked pending; settling before its run starts must not inject another continuation.
	a.settled(h, map[string]any{testAborted: false})

	if len(h.sent) != 1 {
		t.Fatalf("pending double injection: %+v", h.sent)
	}

	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})
	a.settled(h, map[string]any{testAborted: false})

	if got := a.current(); got.Turns != 1 || len(h.sent) != 2 {
		t.Fatalf("double settle = %+v sent=%+v", got, h.sent)
	}

	a.agentStart()

	mustRun(t, h, a, "pause")

	a.settled(h, map[string]any{testAborted: false})

	if got := a.current(); got.Turns != 1 || len(h.sent) != 2 {
		t.Fatalf("pause mid-run = %+v sent=%+v", got, h.sent)
	}

	mustRun(t, h, a, "resume")

	if len(h.sent) != 3 {
		t.Fatalf("resume sent=%+v", h.sent)
	}

	a.agentStart()
	a.settled(h, map[string]any{testAborted: true})

	if got := a.current(); got.Status != statusPaused || got.StopReason != stopAborted {
		t.Fatalf("aborted state = %+v", got)
	}

	if h.lastReport().StopReason != stopAborted {
		t.Fatalf("aborted report = %+v", h.lastReport())
	}

	mustRun(t, h, a, "resume")

	a.agentStart()
	a.agentEnd(map[string]any{"messages": []any{
		map[string]any{testRole: testAssistant, "stopReason": "error"},
	}})
	a.settled(h, map[string]any{testAborted: false})

	if got := a.current(); got.Status != statusPaused || got.StopReason != stopError {
		t.Fatalf("error state = %+v", got)
	}

	if h.lastReport().StopReason != stopError {
		t.Fatalf("error report = %+v", h.lastReport())
	}

	mustRun(t, h, a, "resume")

	// A send failure is reported and does not leave the continuation pending.
	h.sendErr = errSessionClosed

	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})

	if len(h.notices) == 0 || !strings.Contains(h.notices[len(h.notices)-1], "goal: session closed") {
		t.Fatalf("notices = %+v", h.notices)
	}

	h.sendErr = nil

	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})

	if len(h.sent) == 0 || !strings.Contains(h.sent[len(h.sent)-1].deliverAs, "followUp") {
		t.Fatalf("continuation after failure = %+v", h.sent)
	}
}

func TestMessageEnd_CountsTokensWhileActiveOnly(t *testing.T) {
	h := newFakeHost()
	a := &app{}

	mustRun(t, h, a, "count tokens")

	entries := len(h.entries)
	a.messageEnd(h, map[string]any{testMessage: map[string]any{testRole: testAssistant}})

	if a.current().Tokens != 0 || len(h.entries) != entries {
		t.Fatal("usage-less message changed tokens")
	}

	a.messageEnd(h, map[string]any{testMessage: map[string]any{
		testRole: testAssistant, testUsage: map[string]any{testTotalTokens: 120, "input": 1, "output": 1},
	}})

	if got := a.current().Tokens; got != 120 {
		t.Fatalf("totalTokens precedence = %d", got)
	}

	mustRun(t, h, a, "pause")

	a.messageEnd(h, map[string]any{testMessage: map[string]any{
		testRole: testAssistant, testUsage: map[string]any{testInput: 10, testOutput: 20},
	}})

	if got := a.current().Tokens; got != 120 {
		t.Fatalf("paused token accounting = %d", got)
	}
}

//nolint:cyclop // covers configured limits, edit and restored stored limits
func TestRestore_ConfiguredBudgetsAndRestoredLimits(t *testing.T) {
	h := newFakeHost()
	h.cfg = settings{MaxText: 100, MaxTurns: 3, MaxTokens: 1500}
	a := &app{}

	err := run(t, h, a, strings.Repeat("x", 101))
	if !errors.Is(err, errTooLong) {
		t.Fatalf("over maxText = %v; want errTooLong", err)
	}

	mustRun(t, h, a, strings.Repeat("x", 100))

	state := a.current()
	if state.MaxTurns != 3 || state.MaxTokens != 1500 {
		t.Fatalf("configured state = %+v", state)
	}

	for range 3 {
		a.agentStart()
		a.settled(h, map[string]any{testAborted: false})
	}

	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})

	if got := a.current(); got.Status != statusBudget || got.Turns != 3 {
		t.Fatalf("configured budget stop = %+v", got)
	}

	h.cfg = settings{MaxText: MaxText, MaxTurns: 4, MaxTokens: 2500}
	mustRun(t, h, a, "edit custom objective")

	if got := a.current(); got.MaxTurns != 4 || got.MaxTokens != 2500 || got.Text != "custom objective" {
		t.Fatalf("edited limits = %+v", got)
	}

	restored := newFakeHost()
	restored.entries = []map[string]any{{
		keyType: testCustom, testCustomType: EntryType,
		testData: State{
			Text: "stored limits", Status: statusActive, Turns: 1, MaxTurns: 7, MaxTokens: 9000, UpdatedAt: 1000,
		},
	}}

	b := &app{}
	b.restore(restored)

	got := b.current()
	if got.Text != "stored limits" || got.MaxTurns != 7 || got.MaxTokens != 9000 {
		t.Fatalf("restored limits = %+v", got)
	}
}

// A quit aborts the run as Escape does, but the user did not stop the goal.
func TestApp_AGoalStaysActiveWhenAQuitCutsItsRun(t *testing.T) {
	h, a := newFakeHost(), &app{}
	mustRun(t, h, a, "ship it")

	a.agentStart()
	a.settled(h, map[string]any{testAborted: true, "quit": true})

	if got := a.current(); got.Status != statusActive || got.StopReason != "" || len(h.sent) != 1 {
		t.Fatalf("goal = %+v, sent %d", got, len(h.sent))
	}
}
