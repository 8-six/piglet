package crushproviderclaude

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
)

func TestForwardHandsTheEventDataToTheBridgeSide(t *testing.T) {
	var got map[string]any

	handler := forward(func(_ bridge.Host, data map[string]any) { got = data })

	result, err := handler(sdk.Context{}, map[string]any{"reason": "resume"})
	if result != nil || err != nil {
		t.Fatalf("result %v, error %v", result, err)
	}

	if got["reason"] != "resume" {
		t.Errorf("data = %v", got)
	}
}

// An event handler must never fail the session, whatever the bridge does.
func TestForwardSwallowsAPanic(t *testing.T) {
	handler := forward(func(bridge.Host, map[string]any) { panic("boom") })

	result, err := handler(sdk.Context{}, nil)
	if result != nil || err != nil {
		t.Errorf("result %v, error %v", result, err)
	}
}

func TestCallForwardsAnEventThatCarriesNothing(t *testing.T) {
	calls := 0

	result, err := call(func(bridge.Host) { calls++ })(sdk.Context{}, map[string]any{"ignored": true})
	if result != nil || err != nil || calls != 1 {
		t.Errorf("result %v, error %v, %d calls", result, err, calls)
	}
}
