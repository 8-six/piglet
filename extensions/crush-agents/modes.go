package crushagents

import (
	"fmt"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/primary"
)

// switchTo selects a primary mode by name, or the session's own configuration for "default".
func (a *agents) switchTo(ctx sdk.Context, name string) error {
	if mode.Key(name) == primary.Default {
		a.primary.Reset(ctx)
		a.publish()

		return nil
	}

	m, ok := a.catalogNow().Get(name)
	if !ok || !m.Primary() {
		return fmt.Errorf("no primary mode %q; primary modes: %s", //nolint:err113 // shown to the user
			name, modeNames(a.catalogNow().Primaries()))
	}

	err := a.primary.Switch(ctx, m)
	a.publish()

	return err
}

// cycle switches to the primary mode after the current one.
func (a *agents) cycle(ctx sdk.Context) error {
	next := primary.Cycle(a.catalogNow().Primaries(), a.primary.CurrentName())

	return a.switchTo(ctx, next)
}

func modeNames(modes []mode.Mode) string {
	names := make([]string, len(modes))

	for i, m := range modes {
		names[i] = m.Name
	}

	return strings.Join(names, ", ")
}
