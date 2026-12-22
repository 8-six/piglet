package trufflecore

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestCommandNames_KeepsExtensionCommands(t *testing.T) {
	t.Parallel()

	got := commandNames([]sdk.CommandInfo{{Name: "cost", Source: "extension"}, {Name: "x", Source: "skill"}})
	if !slices.Equal(got, []string{"cost"}) {
		t.Errorf("names = %v", got)
	}
}
