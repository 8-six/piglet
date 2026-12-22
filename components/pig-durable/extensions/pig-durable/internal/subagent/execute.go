package subagent

import (
	"context"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
)

// execute runs one prompt of a run to completion.
func (m *Manager) execute(run *Run, prompt string) {
	m.slots <- struct{}{}

	defer func() { <-m.slots }()

	session, start := run.begin()
	if !start {
		m.finish(run, nil)

		return
	}

	m.Registry.changed()

	err := session.Prompt(context.Background(), prompt)

	run.mu.Lock()
	run.prompting = false
	run.mu.Unlock()

	m.finish(run, err)
}

func closeDone(done chan struct{}) {
	select {
	case <-done:
	default:
		close(done)
	}
}

// Moved returns a channel closed when Promote moves the run to the background.
func (r *Run) Moved() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.moved
}

// RunContext is ctx's run context, or context.Background when ctx has none (outside a run Signal is nil, and a nil
// context panics in exec.CommandContext).
func RunContext(ctx sdk.Context) context.Context {
	c := ctx.Signal()
	if c != nil {
		return c
	}

	return context.Background()
}

// finish records the outcome of the run's latest turn and reports it.
func (m *Manager) finish(run *Run, err error) {
	result := ""

	run.mu.Lock()
	session := run.session
	run.mu.Unlock()

	// A reload or shutdown removed the run while its prompt returned. Nothing is recorded or sent: the next session
	// reads it as cut off and offers to resume it.
	if session == nil {
		run.mu.Lock()
		run.status, run.ended = Stopped, time.Now()
		closeDone(run.done)
		run.mu.Unlock()

		return
	}

	state, stateErr := session.State()
	if stateErr == nil && state.LastAssistantText != nil {
		result = *state.LastAssistantText
	}

	if run.Worktree != nil {
		changes, inspectErr := worktree.Inspect(context.Background(), run.Worktree)
		if inspectErr == nil {
			result = strings.TrimSpace(result + "\n\n" + changes.Summary(run.Worktree))
		}
	}

	run.mu.Lock()
	run.ended, run.result, run.currentTool = time.Now(), result, ""

	switch {
	case run.stopRequest:
		run.status = Stopped
	case err != nil:
		run.status, run.err = Failed, err
	default:
		run.status = Done
	}

	background, done := run.Background || run.woken, run.done
	if background {
		run.undelivered = true
	}

	closeDone(done)

	run.mu.Unlock()

	m.record(run)

	m.Registry.changed()

	if background {
		m.notify(run)
	}

	m.Registry.prune(max(m.Settings().Subagents.KeepFinished, 1))
}

// messageEnd counts a reply of the child on the run and returns its usage entry for the parent session, nil for none.
func messageEnd(run *Run, event map[string]any) *sdk.UsageRecord {
	run.tokens, run.output = usageOf(event, run.tokens, run.output)

	record, ok := usageRecord(event, run.ID)
	if !ok {
		return nil
	}

	return &record
}
