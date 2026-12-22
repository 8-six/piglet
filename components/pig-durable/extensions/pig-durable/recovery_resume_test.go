package pigdurable

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/agents"
	"github.com/8-six/truffle/extensions/pig-durable/internal/background"
	"github.com/8-six/truffle/extensions/pig-durable/internal/goal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/pigmock"
)

// cutTurn runs do on a recovery whose last turn was cut off, and returns the host that saw it.
func cutTurn(t *testing.T, do func(r *recovery, ctx sdk.Context, work cutOff)) *pigmock.Host {
	t.Helper()

	pigmock.AgentDir(t)
	t.Chdir(t.TempDir())

	h := pigmock.Start(t, t.TempDir(), func(e *sdk.Extension) {
		gate := &journal.Gate{}
		modes := agents.Register(e, gate)
		r := &recovery{gate: gate, agents: modes, jobs: background.Register(e, gate, modes.IsChild), goal: goal.Register(e)}

		e.Command("do", "", func(ctx sdk.Context, _ string) error {
			do(r, ctx, cutOff{turn: true})

			return nil
		})
	})

	if failure := h.Command("do", ""); failure != "" {
		t.Fatal(failure)
	}

	return h
}

func TestRecovery_ResumeClosesTheTurnAndStartsOne(t *testing.T) {
	h := cutTurn(t, (*recovery).resume)

	sent := h.Called("sendMessage")
	if len(sent) != 1 || len(h.Called("appendEntry")) == 0 {
		t.Fatalf("calls = %v", h.Methods())
	}
}

func TestRecovery_ResumeAutomaticallyCountsTheAttempt(t *testing.T) {
	var attempts int

	h := cutTurn(t, func(r *recovery, ctx sdk.Context, work cutOff) {
		r.resumeAutomatically(ctx, work)
		attempts = r.attempts
	})

	if attempts != 1 || !slices.Contains(h.Methods(), "ui.notify") {
		t.Errorf("attempts = %d, calls %v", attempts, h.Methods())
	}
}

func TestRecovery_ADeclinedQuestionLeavesTheWorkStopped(t *testing.T) {
	h := cutTurn(t, func(r *recovery, ctx sdk.Context, work cutOff) { r.ask(ctx, work, 0) })

	if len(h.Called("sendMessage")) != 0 || h.Notice() != "Interrupted work left stopped." {
		t.Errorf("notice = %q, calls %v", h.Notice(), h.Methods())
	}
}
