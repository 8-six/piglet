package subagent

import (
	"errors"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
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

func TestStartFailureIsRecorded(t *testing.T) {
	registry := NewRegistry(t.TempDir())
	manager := &Manager{Registry: registry, Latest: func() (sdk.Context, bool) { return sdk.Context{}, false }}
	run := &Run{ID: "failed", done: make(chan struct{})}
	cause := errParentUnavailable

	_, err := manager.failStart(run, cause)
	if !errors.Is(err, cause) {
		t.Fatal(err)
	}

	snap := run.Snapshot()
	if snap.Status != Failed || !errors.Is(snap.Err, cause) || snap.NotificationErr == nil {
		t.Fatalf("snapshot: %+v", snap)
	}
}
