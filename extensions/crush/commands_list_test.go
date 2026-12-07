package crush

import (
	"slices"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestCommandNamesKeepOnlyExtensionCommands(t *testing.T) {
	got := commandNames([]sdk.CommandInfo{
		{Name: "prune", Source: "extension"},
		{Name: "review", Source: "prompt"},
		{Name: "skill:commit", Source: "skill"},
		{Name: "undo", Source: "extension"},
	})

	if !slices.Equal(got, []string{"prune", "undo"}) {
		t.Errorf("names = %v, want [prune undo]", got)
	}
}

func TestCommandNamesOfNoCommandsIsEmptyNotUnknown(t *testing.T) {
	if got := commandNames(nil); got == nil || len(got) != 0 {
		t.Errorf("names = %#v, want an empty list", got)
	}
}
