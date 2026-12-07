package crush

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
)

func TestSessionsShortcutOpensTheSessionList(t *testing.T) {
	h, _ := session(t, hosttest.Options{})
	h.Answers["sessionGraph.async"] = sessionList(t)
	h.Answers["ui.select"] = `{"result":{"ok":false}}`

	if res := h.Shortcut("ctrl+shift+j"); res.Error != nil {
		t.Fatalf("shortcut failed: %s", res.Error.Message)
	}

	selects := h.Called("ui.select")
	if len(selects) != 1 || !strings.Contains(string(selects[0].Args), "fix the bug") {
		t.Fatalf("select calls = %+v, want the session picker", selects)
	}
}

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
