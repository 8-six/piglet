package pigprune

import (
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

func TestRunPrune_NamesTheMissingArgument(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]error{"set recall.enabled": errSetUsage, "hand": errHandUsage} {
		err := runPrune(sdk.Context{}, engine.NewState(), args)
		if !errors.Is(err, want) {
			t.Errorf("runPrune(%q) = %v, want %v", args, err, want)
		}
	}
}
