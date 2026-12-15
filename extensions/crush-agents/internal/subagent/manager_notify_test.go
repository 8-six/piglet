package subagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestNotificationPanicRetainsReport(t *testing.T) {
	registry := NewRegistry(t.TempDir())
	run := &Run{ID: "panic", status: Done, result: "report"}
	registry.add(run)
	manager := &Manager{Registry: registry, Latest: func() (sdk.Context, bool) { panic("lost parent") }}
	manager.notify(run)

	if run.Snapshot().NotificationErr == nil || !run.needsDelivery() {
		t.Fatal("panic was not recorded")
	}
}
