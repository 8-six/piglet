package hosttest

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestHostRegistersAndDispatchesToEveryHandler(t *testing.T) {
	ext := sdk.New("probe")
	calls := 0

	for range 2 {
		ext.OnEvent(sdk.EventTurnEnd, func(sdk.Context, map[string]any) (any, error) {
			calls++

			return nil, nil //nolint:nilnil // PiG handler
		})
	}

	h := Serve(t, ext)
	if h.Reg.Name != "probe" || len(h.Reg.HandlerIDs(sdk.EventTurnEnd)) != 2 {
		t.Fatalf("registration = %+v", h.Reg)
	}

	if res := h.Event(sdk.EventTurnEnd, map[string]any{}); res.Error != nil {
		t.Fatalf("event failed: %s", res.Error.Message)
	}

	if calls != 2 {
		t.Errorf("handlers run = %d, want 2", calls)
	}
}
