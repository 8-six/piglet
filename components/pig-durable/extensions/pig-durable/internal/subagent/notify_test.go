package subagent

import (
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestManager_NotifyRecordsWhyItFailed(t *testing.T) {
	m := testManager(t)
	run := newRun("a", Done)
	m.notify(run)

	if !errors.Is(run.Snapshot().NotificationErr, errParentUnavailable) || !run.needsDelivery() {
		t.Errorf("err = %v", run.Snapshot().NotificationErr)
	}

	// A zero context panics when it sends: the panic must not escape the run's goroutine.
	m.Latest = func() (sdk.Context, bool) { return sdk.Context{}, true }
	m.notify(run)

	if !errors.Is(run.Snapshot().NotificationErr, errNotificationPanic) {
		t.Errorf("err = %v", run.Snapshot().NotificationErr)
	}
}
