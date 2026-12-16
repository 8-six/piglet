package crushgoal

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	testCustom      = "custom"
	testCustomType  = "customType"
	testData        = "data"
	testMessage     = "message"
	testUsage       = "usage"
	testRole        = "role"
	testTotalTokens = "totalTokens"
	testAssistant   = "assistant"
	testInput       = "input"
	testOutput      = "output"
	testAborted     = "aborted"
	testCredentials = "need credentials"
	testGoalDone    = "tests pass"
)

var errSessionClosed = errors.New("session closed")

type sentMessage struct {
	content, deliverAs string
}

// fakeHost is the session PiG side of the goal state machine: entries, sent messages, idle state and published reports.
type fakeHost struct {
	clock     time.Time
	entries   []map[string]any
	sent      []sentMessage
	idleOn    bool
	reports   []State
	widgets   []State
	notices   []string
	sendErr   error
	appendErr error
	cfg       settings
}

func newFakeHost() *fakeHost {
	return &fakeHost{clock: time.Unix(1000, 0), idleOn: true, cfg: defaultSettings()}
}

func (h *fakeHost) settings() settings { return h.cfg }

func (h *fakeHost) now() time.Time { return h.clock }

func (h *fakeHost) branch() ([]map[string]any, error) { return h.entries, nil }

func (h *fakeHost) appendEntry(state State) error {
	if h.appendErr != nil {
		return h.appendErr
	}

	h.entries = append(h.entries, map[string]any{keyType: testCustom, testCustomType: EntryType, testData: state})

	return nil
}

func (h *fakeHost) sendUser(content, deliverAs string) error {
	if h.sendErr != nil {
		return h.sendErr
	}

	h.sent = append(h.sent, sentMessage{content: content, deliverAs: deliverAs})

	return nil
}

func (h *fakeHost) idle() bool { return h.idleOn }

func (h *fakeHost) publish(state State) { h.reports = append(h.reports, state) }

func (h *fakeHost) widget(state State) { h.widgets = append(h.widgets, state) }

func (h *fakeHost) notify(message string) { h.notices = append(h.notices, message) }

func (h *fakeHost) advance(d time.Duration) { h.clock = h.clock.Add(d) }

func (h *fakeHost) lastReport() State { return h.reports[len(h.reports)-1] }

func run(t *testing.T, h *fakeHost, a *app, args string) error {
	t.Helper()

	kind, text, err := parse(args, h.settings().MaxText)
	if err != nil {
		return err
	}

	if kind == commandOpen {
		t.Fatal("open has no apply")

		return nil
	}

	return a.apply(h, kind, text)
}

func mustRun(t *testing.T, h *fakeHost, a *app, args string) {
	t.Helper()

	err := run(t, h, a, args)
	if err != nil {
		t.Fatal(err)
	}
}

func TestParseCommands(t *testing.T) {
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
	if !errors.Is(err, errUsage) {
		t.Fatalf("parse(edit) = %v; want usage error", err)
	}

	_, _, err = parse("edit   ", MaxText)
	if !errors.Is(err, errUsage) {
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

//nolint:cyclop,gocyclo,gocognit,funlen // walks through every command and the persisted report
func TestSetViewEditPauseResumeClearDone(t *testing.T) {
	h := newFakeHost()
	a := &app{}

	a.restore(h)

	if got := a.current(); got.Status != "" || summary(got) != "No goal set." {
		t.Fatalf("empty state = %+v", got)
	}

	if len(h.reports) != 1 || h.reports[0].Status != "" || len(h.sent) != 0 {
		t.Fatalf("empty restore: reports=%+v sent=%+v", h.reports, h.sent)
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

	if len(h.reports) != 2 || h.lastReport().Status != statusActive || len(h.widgets) != 2 {
		t.Fatalf("published = %+v, widgets=%+v", h.reports, h.widgets)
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

//nolint:cyclop,gocognit,funlen // covers every tool action
func TestToolActionsAndTransitions(t *testing.T) {
	h := newFakeHost()
	a := &app{}

	_, err := a.toolAction(h, actionComplete, "done")
	if !errors.Is(err, errNoGoal) {
		t.Fatalf("complete without goal = %v", err)
	}

	_, err = a.toolAction(h, actionBlocked, "stuck")
	if !errors.Is(err, errNoGoal) {
		t.Fatalf("blocked without goal = %v", err)
	}

	got, err := a.toolAction(h, actionStatus, "")
	if err != nil || got != "No goal set." {
		t.Fatalf("status without goal = %q, %v", got, err)
	}

	_, err = a.toolAction(h, "wat", "")
	if !errors.Is(err, errAction) {
		t.Fatalf("unknown action = %v; want errAction", err)
	}

	mustRun(t, h, a, "ship it")

	got, err = a.toolAction(h, actionStatus, "")
	if err != nil || !strings.Contains(got, "Goal: ship it") || !strings.Contains(got, "Status: active") {
		t.Fatalf("status = %q, %v", got, err)
	}

	sent := len(h.sent)

	got, err = a.toolAction(h, actionComplete, testGoalDone)
	if err != nil || got != "Goal marked completed." {
		t.Fatalf("complete = %q, %v", got, err)
	}

	if state := a.current(); state.Status != statusDone || state.StopReason != stopCompleted ||
		state.Reason != testGoalDone {
		t.Fatalf("completed state = %+v", state)
	}

	if len(h.sent) != sent {
		t.Fatal("complete injected a message")
	}

	a.agentStart()
	a.settled(h, map[string]any{testAborted: false})

	if len(h.sent) != sent || a.current().Status != statusDone {
		t.Fatalf("complete continued: %+v sent=%+v", a.current(), h.sent)
	}

	mustRun(t, h, a, "another goal")

	got, err = a.toolAction(h, actionBlocked, testCredentials)
	if err != nil || got != "Goal paused as blocked: "+testCredentials {
		t.Fatalf("blocked = %q, %v", got, err)
	}

	if state := a.current(); state.Status != statusPaused || state.StopReason != stopBlocked ||
		state.Reason != testCredentials {
		t.Fatalf("blocked state = %+v", state)
	}

	if h.lastReport().StopReason != stopBlocked {
		t.Fatalf("last report = %+v", h.lastReport())
	}
}

//nolint:cyclop,funlen // covers restore, reopen, fork and compaction
func TestSessionRestoreReopenForkAndCompaction(t *testing.T) {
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

//nolint:cyclop // covers the turn and token budgets
func TestContinuationTurnAndTokenBudgets(t *testing.T) {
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

//nolint:cyclop,gocognit,funlen // walks the abort, error, pause and double-injection paths
func TestAbortErrorPauseMidRunAndDoubleInjection(t *testing.T) {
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

func TestTokenAccountingWhileActiveOnly(t *testing.T) {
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
func TestConfiguredBudgetsAndRestoredLimits(t *testing.T) {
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
