package agents

import (
	"errors"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

// Module is the registered agents, as recovery after a restart uses them.
type Module struct{ agents *agents }

// IsChild reports whether ctx belongs to a subagent's session rather than the main one.
func (m *Module) IsChild(ctx sdk.Context) bool { return m.agents.childOf(ctx) != nil }

// Restore shows the recorded runs again and sends the parent session, without starting a turn, the reports of those
// that finished but never reached it.
func (m *Module) Restore(ctx sdk.Context, state journal.State) error {
	a := m.agents
	a.touch(ctx)

	var errs []error

	for _, record := range state.Agents {
		if !a.manager.Restore(record) {
			continue
		}

		// A stopped run was stopped or dismissed by the user: it owes no report.
		ended := record.Status == journal.StatusDone || record.Status == journal.StatusFailed
		if ended && record.Agent.Background && !state.Delivered(subagent.Delivery(record.ID)) {
			errs = append(errs, a.manager.Deliver(ctx, record.ID))
		}
	}

	a.publish()

	return errors.Join(errs...)
}

// Resume continues the cut-off runs in the background, each on its own transcript.
func (m *Module) Resume(ctx sdk.Context, ids []string) error {
	a := m.agents
	a.touch(ctx)

	base, _, _ := a.baseConfig() // a broken file is reported at the first tool call, and then adds no rules

	current := mainPolicy(base, nil)
	if active, ok := a.primary.Current(); ok {
		current = mainPolicy(base, &active)
	}

	background := true

	errs := make([]error, 0, len(ids))

	for _, id := range ids {
		_, err := a.manager.Start(ctx, subagent.Request{
			Resume: id, Prompt: subagent.ContinuePrompt, Background: &background, ParentPolicy: current,
		}, 0)
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

// Dismiss records the cut-off runs as stopped, so they are not offered again.
func (m *Module) Dismiss(ctx sdk.Context, records []journal.Record) error {
	errs := make([]error, 0, len(records))

	for _, record := range records {
		agent := *record.Agent
		agent.Error = "interrupted by a restart"
		record.Status, record.Agent = journal.StatusStopped, &agent
		errs = append(errs, ctx.AppendEntry(journal.EntryType, record))
	}

	return errors.Join(errs...)
}

// record saves a run's state in the main session.
func (a *agents) record(r journal.Record) {
	defer func() { _ = recover() }() // the session was replaced or reloaded: nothing to write to

	ctx, ok := a.context()
	if !ok || a.gate.Closed() {
		return
	}

	_ = ctx.AppendEntry(journal.EntryType, r) // a run that cannot be saved still runs; only a restart loses it
}
