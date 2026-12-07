package crushcacheawareprune

import (
	"errors"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

func TestPruneCommandRejectsUnknown(t *testing.T) {
	err := pruneCommand(engine.NewState())(sdk.Context{}, "unknown")
	if !errors.Is(err, engine.ErrSubcommand) {
		t.Fatalf("got %v", err)
	}
}

func TestPruneRestoreOfACallNotPrunedSavesNothing(t *testing.T) {
	err := pruneCommand(engine.NewState())(sdk.Context{}, "restore call-1")
	if !errors.Is(err, engine.ErrNotPruned) {
		t.Fatalf("got %v, want ErrNotPruned", err)
	}
}
