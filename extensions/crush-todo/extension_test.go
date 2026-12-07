package crushtodo

import (
	"slices"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestExtensionRegistersItsSurface(t *testing.T) {
	reg := hosttest.Serve(t, Extension()).Reg

	if len(reg.Tools) != 1 || reg.Tools[0].Name != toolName {
		t.Errorf("tools = %+v, want only %s", reg.Tools, toolName)
	}

	if len(reg.Commands) != 0 {
		t.Errorf("commands = %+v, want none: the frontend draws the list", reg.Commands)
	}

	for _, event := range []string{
		sdk.EventSessionStart, sdk.EventSessionTree, sdk.EventSessionCompact, sdk.EventTurnEnd,
	} {
		if !slices.ContainsFunc(reg.Handlers, func(h hosttest.Handler) bool { return h.Event == event }) {
			t.Errorf("no handler for %s", event)
		}
	}
}
