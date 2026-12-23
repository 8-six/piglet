package goal

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParse_Commands(t *testing.T) {
	cases := []struct {
		raw  string
		kind string
		text string
	}{
		{"", commandOpen, ""},
		{"  ", commandOpen, ""},
		{"ship the feature", commandSet, "ship the feature"},
		{"  ship it  ", commandSet, "ship it"},
		{"pause", commandPause, ""},
		{"resume", commandResume, ""},
		{"clear", commandClear, ""},
		{"done", commandDone, ""},
		{"edit new objective", commandEdit, "new objective"},
		{"pause the world", commandSet, "pause the world"},
	}

	for _, tc := range cases {
		kind, text, err := parse(tc.raw, MaxText)
		if err != nil {
			t.Fatalf("parse(%q) error: %v", tc.raw, err)
		}

		if kind != tc.kind || text != tc.text {
			t.Fatalf("parse(%q) = %q, %q; want %q, %q", tc.raw, kind, text, tc.kind, tc.text)
		}
	}

	_, _, err := parse("edit", MaxText)
	if !errors.Is(err, errNoObjective) {
		t.Fatalf("parse(edit) = %v; want usage error", err)
	}

	_, _, err = parse("edit   ", MaxText)
	if !errors.Is(err, errNoObjective) {
		t.Fatalf("parse(edit spaces) = %v; want usage error", err)
	}

	_, _, err = parse(strings.Repeat("x", MaxText), MaxText)
	if err != nil {
		t.Fatalf("parse(MaxText) = %v", err)
	}

	_, _, err = parse(strings.Repeat("x", MaxText+1), MaxText)
	if !errors.Is(err, errTooLong) {
		t.Fatalf("parse(MaxText+1) = %v; want too long", err)
	}

	_, _, err = parse(strings.Repeat("x", 101), 100)
	if !errors.Is(err, errTooLong) {
		t.Fatalf("parse(over configured maxText) = %v; want too long", err)
	}
}

//nolint:cyclop,gocyclo,gocognit // walks through every command and the persisted report
func TestApply_SetViewEditPauseResumeClearDone(t *testing.T) {
	h := newFakeHost()
	a := &app{}

	a.restore(h)

	if got := a.current(); got.Status != "" || summary(got) != "No goal set." {
		t.Fatalf("empty state = %+v", got)
	}

	if len(h.widgets) != 1 || h.widgets[0].Status != "" || len(h.sent) != 0 {
		t.Fatalf("empty restore: widgets=%+v sent=%+v", h.widgets, h.sent)
	}

	mustRun(t, h, a, "ship it")

	state := a.current()
	if state.Status != statusActive || state.Text != "ship it" || state.Turns != 0 || state.Tokens != 0 ||
		state.MaxTurns != MaxTurns || state.MaxTokens != MaxTokens || state.CreatedAt != 1000 ||
		state.UpdatedAt != 1000 {
		t.Fatalf("started state = %+v", state)
	}

	if len(h.sent) != 1 || h.sent[0].deliverAs != "" || !strings.Contains(h.sent[0].content, "Goal: ship it") {
		t.Fatalf("initial message = %+v", h.sent)
	}

	if len(h.widgets) != 2 || h.lastReport().Status != statusActive {
		t.Fatalf("widgets = %+v", h.widgets)
	}

	a.messageEnd(h, map[string]any{testMessage: map[string]any{
		testRole: testAssistant, testUsage: map[string]any{testTotalTokens: 500},
	}})
	a.messageEnd(h, map[string]any{testMessage: map[string]any{
		testRole: testAssistant, testUsage: map[string]any{testInput: 100, testOutput: 50},
	}})
	a.messageEnd(h, map[string]any{testMessage: map[string]any{
		testRole: "user", testUsage: map[string]any{testTotalTokens: 9},
	}})

	if got := a.current(); got.Tokens != 650 {
		t.Fatalf("tokens = %d; want 650", got.Tokens)
	}

	h.advance(time.Second)
	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})

	if got := a.current(); got.Turns != 1 || got.Tokens != 650 || got.UpdatedAt != 1001 {
		t.Fatalf("after settle = %+v", got)
	}

	if len(h.sent) != 2 || h.sent[1].deliverAs != "followUp" || !strings.Contains(h.sent[1].content, "Turns: 1/20") {
		t.Fatalf("continuation = %+v", h.sent)
	}

	mustRun(t, h, a, "edit new objective")

	state = a.current()
	if state.Text != "new objective" || state.Turns != 1 || state.Tokens != 650 || state.Status != statusActive ||
		state.CreatedAt != 1000 {
		t.Fatalf("edited state = %+v", state)
	}

	sent := len(h.sent)

	mustRun(t, h, a, "pause")

	if got := a.current(); got.Status != statusPaused || got.StopReason != stopPaused || len(h.sent) != sent {
		t.Fatalf("paused = %+v, sent=%d", got, len(h.sent))
	}

	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})

	if len(h.sent) != sent {
		t.Fatalf("paused goal continued: %+v", h.sent)
	}

	mustRun(t, h, a, "resume")

	if got := a.current(); got.Status != statusActive || got.StopReason != "" || len(h.sent) != sent+1 ||
		h.sent[sent].deliverAs != "" {
		t.Fatalf("resumed = %+v, sent=%+v", got, h.sent)
	}

	mustRun(t, h, a, "clear")

	got := a.current()
	if got.Status != statusCleared || got.Text != "" || got.Turns != 0 || got.Tokens != 0 ||
		got.StopReason != stopCleared || summary(got) != "Goal cleared." {
		t.Fatalf("cleared = %+v", got)
	}

	err := run(t, h, a, "resume")
	if !errors.Is(err, errNoGoal) {
		t.Fatalf("resume after clear = %v; want errNoGoal", err)
	}

	err = run(t, h, a, "edit again")
	if !errors.Is(err, errNoGoal) {
		t.Fatalf("edit after clear = %v; want errNoGoal", err)
	}

	mustRun(t, h, a, "ship again")

	mustRun(t, h, a, "done")

	if got := a.current(); got.Status != statusDone || got.StopReason != stopCompleted {
		t.Fatalf("done = %+v", got)
	}

	err = run(t, h, a, "pause")
	if !errors.Is(err, errCompleted) {
		t.Fatalf("pause after done = %v; want errCompleted", err)
	}

	err = run(t, h, a, "done")
	if !errors.Is(err, errCompleted) {
		t.Fatalf("done twice = %v; want errCompleted", err)
	}
}
