package keybinds

import (
	"slices"
	"testing"
)

func TestKeysOf_FindsTheLineByID(t *testing.T) {
	if KeysOf(BindModel, false) != "ctrl+l" || KeysOf("", true) != "" || KeysOf("nope", true) != "" {
		t.Error("KeysOf is wrong")
	}

	if KeysOf(BindContext, true) != "ctrl+shift+c" || KeysOf(BindContext, false) != "/context" {
		t.Errorf("context = %q, %q", KeysOf(BindContext, true), KeysOf(BindContext, false))
	}
}

func TestShown_HidesTheKeysTheTerminalCannotSend(t *testing.T) {
	has := func(list []Binding, keys, desc string) bool {
		return slices.ContainsFunc(list, func(b Binding) bool { return b.Keys == keys && b.Desc == desc })
	}

	legacy, kitty := Shown(false), Shown(true)

	if has(legacy, "ctrl+shift+z", "redo") || has(legacy, "ctrl+z", "undo") || !has(legacy, "ctrl+z", "suspend") {
		t.Errorf("legacy = %v", legacy)
	}

	if !has(kitty, "ctrl+z", "undo") || has(kitty, "ctrl+z", "suspend") {
		t.Errorf("kitty = %v", kitty)
	}
}
