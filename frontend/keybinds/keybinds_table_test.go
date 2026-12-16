package keybinds

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
)

func TestBindingsCoverKeymap(t *testing.T) {
	for _, name := range dialog.BoundKeys() {
		if name == keys.PageDown || name == keys.End || name == keys.Down || name == keys.Right {
			continue // listed together with PageUp, Home, Up and Left
		}

		if !Documented(name) {
			t.Errorf("keymap key %d has no line in Bindings", name)
		}
	}

	for _, action := range []editor.Action{
		editor.DeleteWordBack, editor.DeleteWordForward, editor.DocStart, editor.DocEnd, editor.Undo, editor.Redo,
	} {
		found := false

		for _, b := range Bindings {
			found = found || b.Action == action
		}

		if !found {
			t.Errorf("editor action %d has no line in Bindings", action)
		}
	}
}

func TestBindingIDsAreUnique(t *testing.T) {
	seen := map[string]bool{}

	for _, b := range Bindings {
		if b.ID != "" && seen[b.ID] {
			t.Errorf("binding ID %q is used twice", b.ID)
		}

		seen[b.ID] = true
	}
}

func TestKeysOf(t *testing.T) {
	if got := KeysOf(BindCommands); got != "ctrl+p" {
		t.Errorf("KeysOf(commands) = %q, want ctrl+p", got)
	}

	if got := KeysOf(""); got != "" {
		t.Errorf("KeysOf(\"\") = %q: a command with no key must not borrow the first line without an id", got)
	}

	if got := KeysOf("no-such-binding"); got != "" {
		t.Errorf("KeysOf(unknown) = %q, want empty", got)
	}
}

func TestDocumented(t *testing.T) {
	if !Documented(keys.Enter) {
		t.Error("enter is a keymap key and has a line")
	}

	if Documented(keys.Name(-1)) {
		t.Error("an unknown key reported as documented")
	}
}

func TestBindingsDescribeWhatKeysDo(t *testing.T) {
	want := map[string]string{
		"ctrl+c":       "clear the editor",
		"ctrl+d":       "quit",
		"ctrl+z":       "suspend",
		"ctrl+,":       "Crush settings",
		"ctrl+shift+j": "session list",
		"ctrl+shift+s": "focus the sidebar",
		"alt+a":        "cycle the agent mode",
		"ctrl+shift+b": "background",
		"ctrl+end":     "scrolls the chat",
	}

	for keysText, desc := range want {
		found := false

		for _, b := range Bindings {
			found = found || b.Keys == keysText && strings.Contains(b.Desc, desc)
		}

		if !found {
			t.Errorf("no binding %q describes %q", keysText, desc)
		}
	}

	for _, b := range Bindings {
		if b.Keys == "ctrl+c" && strings.Contains(b.Desc, "quit") {
			t.Error("ctrl+c clears the editor; it does not quit")
		}
	}
}
