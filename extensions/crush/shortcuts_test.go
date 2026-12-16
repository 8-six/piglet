package crush

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
)

func TestEveryOverlayShortcutIsRegistered(t *testing.T) {
	agentDir(t)

	registered := map[string]bool{}
	for _, s := range hosttest.Serve(t, Extension()).Reg.Shortcuts {
		registered[s.Key] = true
	}

	for key := range overlayShortcuts {
		if !registered[key] {
			t.Errorf("shortcut %q is in the table but not registered with PiG", key)
		}
	}

	if len(registered) != len(overlayShortcuts) {
		t.Errorf("registered shortcuts = %v, want exactly the table's %d", registered, len(overlayShortcuts))
	}
}
