package goal

import (
	"errors"
	"strings"
	"testing"
)

//nolint:cyclop,gocognit // covers every tool action
func TestToolAction_Transitions(t *testing.T) {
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
