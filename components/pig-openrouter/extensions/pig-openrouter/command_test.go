package pigopenrouter

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestSubcommands_AreThePartsOfTheScreen(t *testing.T) {
	t.Parallel()

	commands := newApp(sdk.New("test")).subcommands()

	names := make([]string, len(commands))
	for i, c := range commands {
		names[i] = c.Name
	}

	if !slices.Equal(names, []string{"account", "routing", "model"}) {
		t.Errorf("subcommands = %q", names)
	}
}
