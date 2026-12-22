package pigprune

import (
	"testing"
)

func TestNudgeSendOptions_NextTurnWithoutTriggeringOne(t *testing.T) {
	opts := nudgeSendOptions()
	if opts.DeliverAs != "nextTurn" || opts.TriggerTurn == nil || *opts.TriggerTurn {
		t.Fatalf("nudge send options = %+v, want deliverAs nextTurn and triggerTurn false", opts)
	}
}
