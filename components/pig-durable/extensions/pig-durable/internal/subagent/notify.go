package subagent

import (
	"fmt"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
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

	s := run.Snapshot()
	options.Details = reportDetails(s)

	err := ctx.SendMessage(MessageType, Report(s, notificationLimit), true, options)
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
