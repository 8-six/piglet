package subagent

import (
	"context"
	"fmt"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/worktree"
)

// notify tells the parent session a background run finished, with its report.
func (m *Manager) notify(run *Run) {
	defer func() {
		if recovered := recover(); recovered != nil {
			m.notificationFailed(run, fmt.Errorf("%w: %v", errNotificationPanic, recovered))
		}
	}()

	ctx, ok := m.Latest()
	if !ok {
		m.notificationFailed(run, errParentUnavailable)

		return
	}

	options := sdk.SendMessageOptions{DeliverAs: "followUp", TriggerTurn: sdk.Bool(true)}

	err := ctx.SendMessage("crush-agents", Report(run.Snapshot(), notificationLimit), true, options)
	if err != nil {
		m.notificationFailed(run, err)

		return
	}

	run.mu.Lock()
	run.undelivered = false
	run.notificationErr = nil
	run.mu.Unlock()
}

func (m *Manager) notificationFailed(run *Run, err error) {
	run.mu.Lock()
	run.notificationErr = err
	run.undelivered = true
	run.mu.Unlock()
	m.Registry.changed()
}

// discardWorktree removes the run's worktree, if it has one.
func (m *Manager) discardWorktree(run *Run) error {
	if run.Worktree != nil {
		return worktree.Remove(context.Background(), run.Worktree, true)
	}

	return nil
}
