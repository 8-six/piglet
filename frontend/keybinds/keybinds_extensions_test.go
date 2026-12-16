package keybinds

import (
	"slices"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush"
	crushagents "github.com/8-six/pig-crush/extensions/crush-agents"
	crushbash "github.com/8-six/pig-crush/extensions/crush-bg-tasks"
	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestEveryExtensionShortcutHasALine(t *testing.T) {
	factories := map[string]func() *sdk.Extension{
		"crush":          crush.Extension,
		"crush-agents":   crushagents.Extension,
		"crush-bg-tasks": crushbash.Extension,
	}
	names := []string{"crush", "crush-agents", "crush-bg-tasks"}

	// Build every extension before any host runs: crush-bg-tasks asks the host for bash's definition while it builds.
	built := make(map[string]*sdk.Extension, len(factories))
	for _, name := range names {
		built[name] = factories[name]()
	}

	checked := 0

	for _, name := range names {
		reg := hosttest.Serve(t, built[name]).Reg

		for _, shortcut := range reg.Shortcuts {
			checked++

			if !hasKeyLine(Bindings, shortcut.Key) {
				t.Errorf("%s registers %q, which has no line in Bindings", name, shortcut.Key)
			}
		}
	}

	if checked == 0 {
		t.Fatal("no extension shortcut was checked")
	}
}

// hasKeyLine reports whether a binding has key as one of its alternatives.
func hasKeyLine(bindings []Binding, key string) bool {
	for _, b := range bindings {
		if slices.Contains(strings.Split(b.Keys, " or "), key) {
			return true
		}
	}

	return false
}
