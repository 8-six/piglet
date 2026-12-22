package subagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
)

// ContinuePrompt is what a subagent cut off by a restart is told when it is resumed.
const ContinuePrompt = "A restart interrupted you. Check what you had already done before you repeat anything, " +
	"then finish the task and report."

var (
	errInterrupted  = errors.New("interrupted by a restart")
	errNoTranscript = errors.New("the transcript is gone")
)

// Restore adds the run a journal record describes, without opening its session, and reports whether it was added: a run
// the registry already holds stays as it is. A run that had not finished shows as stopped by the restart. Every
// restored run reports by message, as no tool call waits for it any more.
func (m *Manager) Restore(record journal.Record) bool {
	a := record.Agent
	if a == nil {
		return false
	}

	_, known := m.Registry.Get(record.ID)
	if known {
		return false
	}

	run := &Run{
		ID: record.ID, Mode: a.Mode, Description: a.Description, Prompt: a.Prompt, Model: a.Model, Thinking: a.Thinking,
		Depth: a.Depth, Background: true, sessionFile: a.SessionFile, result: a.Result, turns: a.Turns,
		done: make(chan struct{}), moved: make(chan struct{}),
	}

	switch {
	case record.Unfinished():
		run.status, run.err = Stopped, errInterrupted
	default:
		run.status = Status(record.Status)
		if a.Error != "" {
			run.err = errors.New(a.Error) //nolint:err113 // the recorded text of an earlier process's error
		}
	}

	// A policy or worktree that does not decode must not open the run up: it is then left without a session.
	if json.Unmarshal(a.Policy, &run.Policy) != nil {
		run.sessionFile = ""
	}

	if len(a.Worktree) > 0 {
		var wt worktree.Worktree
		if json.Unmarshal(a.Worktree, &wt) != nil {
			run.sessionFile = ""
		} else {
			run.Worktree = &wt
		}
	}

	close(run.done)
	m.Registry.add(run)

	return true
}

// reopen gives a restored run a session again, on its transcript, under the recorded policy tightened by the mode's
// current rules and the parent's.
func (m *Manager) reopen(ctx sdk.Context, run *Run, parent permission.Policy) error {
	_, err := os.Stat(run.sessionFile)
	if err != nil {
		return fmt.Errorf("%w: %w", errNoTranscript, err)
	}

	md, err := m.subagentMode(run.Mode)
	if err != nil {
		return err
	}

	model, _, err := resolveModel(ctx, run.Model)
	if err != nil {
		return err
	}

	cwd := ctx.Cwd()

	if run.Worktree != nil {
		_, err = os.Stat(run.Worktree.Dir)
		if err != nil {
			return fmt.Errorf("worktree: %w", err)
		}

		cwd = run.Worktree.Dir
	}

	transcript, err := sdk.SessionManagerOpen(ctx, run.sessionFile, nil, nil)
	if err != nil {
		return fmt.Errorf("open transcript: %w", err)
	}

	cfg := m.Settings()
	run.Policy = run.Policy.Intersect(parent).Intersect(md.Permission).Intersect(md.ToolPolicy)

	run.mu.Lock()
	run.maxTurns = first0(md.MaxTurns, cfg.Subagents.DefaultMaxTurns)
	run.mu.Unlock()

	options := m.sessionOptions(ctx, md, run, cwd, model, run.Thinking)
	options.SessionManager = &transcript

	session, err := ctx.CreateAgentSession(options)
	if err != nil {
		return fmt.Errorf("start subagent: %w", err)
	}

	err = m.bind(session, run)
	if err != nil {
		session.Dispose()

		return fmt.Errorf("start subagent: %w", err)
	}

	session.Subscribe(m.listener(run))

	return nil
}

// record saves the run's state through [Manager.Record].
func (m *Manager) record(run *Run) {
	if m.Record == nil || run.Depth != 1 {
		return
	}

	s := run.Snapshot()

	agent := journal.Agent{
		Mode: s.Mode, Description: s.Description, Prompt: s.Prompt, Model: s.Model, Thinking: s.Thinking,
		SessionFile: s.SessionFile, Result: cutRunes(s.Result, notificationLimit), Depth: run.Depth, Turns: s.Turns,
		Background: s.Background || s.Woken,
	}

	if s.Err != nil {
		agent.Error = s.Err.Error()
	}

	policy, err := json.Marshal(run.Policy)
	if err == nil {
		agent.Policy = policy // without it a restored run has no session, which fails closed
	}

	if s.Worktree != nil {
		tree, err := json.Marshal(s.Worktree)
		if err == nil {
			agent.Worktree = tree
		}
	}

	m.Record(journal.Record{Kind: journal.KindAgent, ID: s.ID, Status: string(s.Status), Agent: &agent})
}

// Delivery is how a finished run's report starts, which tells whether it reached the parent session.
func Delivery(id string) string { return "Subagent " + id + " (" }

// Deliver sends the report of a finished restored run to the parent session without starting a turn.
func (m *Manager) Deliver(ctx sdk.Context, id string) error {
	run, ok := m.Registry.Get(id)
	if !ok {
		return fmt.Errorf("%w %q", errNoSubagent, id)
	}

	s := run.Snapshot()
	s.Started, s.Ended = time.Time{}, time.Time{}

	return ctx.SendMessage(MessageType, Report(s, notificationLimit), true,
		sdk.SendMessageOptions{TriggerTurn: sdk.Bool(false), Details: reportDetails(s)})
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}

	return s
}
