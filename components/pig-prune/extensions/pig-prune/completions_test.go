package pigprune

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

func TestSubcommands_AreAllKnown(t *testing.T) {
	t.Parallel()

	complete := subcommand.Completions(subcommands(engine.NewState()))

	items, err := complete("re")
	if err != nil || len(items) != 3 {
		t.Errorf("completions = %+v, %v", items, err)
	}

	items, err = complete("restore ")
	if err != nil || len(items) != 0 {
		t.Errorf("nothing pruned = %+v, %v", items, err)
	}
}
