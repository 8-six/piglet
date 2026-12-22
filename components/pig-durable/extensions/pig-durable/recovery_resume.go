package pigdurable

import (
	"errors"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

// resumeAutomatically resumes without asking and counts the attempt.
func (r *recovery) resumeAutomatically(ctx sdk.Context, work cutOff) {
	defer func() { _ = recover() }() // the session was replaced or reloaded meanwhile

	r.mu.Lock()
	r.attempts++
	attempts := r.attempts
	r.mu.Unlock()

	ctx.Notify("Resuming "+work.summary()+".", "info")
	report(ctx, ctx.AppendEntry(journal.EntryType, journal.Record{Kind: journal.KindRecovery, Attempts: attempts}))
	r.resume(ctx, work)
}

// ask asks what to do with the interrupted work, after wait.
func (r *recovery) ask(ctx sdk.Context, work cutOff, wait time.Duration) {
	defer func() { _ = recover() }() // the session was replaced or reloaded while the question was open

	time.Sleep(wait)

	answer, ok, err := ctx.Select("Resume "+work.summary()+"?", []string{choiceResume, choiceAlways, choiceNo})
	if err != nil {
		report(ctx, err)

		return // the work stays recorded and is offered next time
	}

	choice, _ := answer.(string)

	switch {
	case ok && choice == choiceAlways:
		dir, err := sdk.AgentDir()
		if err == nil {
			err = saveAutoResume(settingsPath(dir))
		}

		report(ctx, err)
		r.resume(ctx, work)
	case ok && choice == choiceResume:
		r.resume(ctx, work)
	default:
		r.dismiss(ctx, work)
	}
}

// resume continues the subagents, tells the model what was lost and continues the goal. An active goal starts the next
// turn itself; otherwise the notice does, for a cut turn or lost jobs.
func (r *recovery) resume(ctx sdk.Context, work cutOff) {
	lost, err := r.jobs.Lose(ctx, work.jobs)
	report(ctx, err)

	if work.turn {
		report(ctx, ctx.AppendEntry(journal.EntryType, journal.Record{Kind: journal.KindTurn, Status: journal.StatusDone}))
	}

	ids := make([]string, len(work.agents))
	for i, record := range work.agents {
		ids[i] = record.ID
	}

	report(ctx, r.agents.Resume(ctx, ids))

	turn := work.goal == "" && (work.turn || len(lost) > 0)
	report(ctx, ctx.SendMessage(messageType, work.notice(lost), true, sdk.SendMessageOptions{
		TriggerTurn: sdk.Bool(turn), DeliverAs: "followUp", Details: work.details(),
	}))

	if work.goal != "" {
		r.goal.Continue(ctx)
	}
}

// dismiss records the interrupted work as stopped and pauses the goal, so nothing continues until the user says so.
func (r *recovery) dismiss(ctx sdk.Context, work cutOff) {
	_, lose := r.jobs.Lose(ctx, work.jobs)
	err := errors.Join(lose, r.agents.Dismiss(ctx, work.agents))

	if work.turn {
		record := journal.Record{Kind: journal.KindTurn, Status: journal.StatusDone}
		err = errors.Join(err, ctx.AppendEntry(journal.EntryType, record))
	}

	text := "Interrupted work left stopped."

	if work.goal != "" {
		err = errors.Join(err, r.goal.Pause(ctx))
		text = "Interrupted work left stopped. /goal resume continues the goal."
	}

	report(ctx, err)
	ctx.Notify(text, "info")
}
