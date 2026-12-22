package pigprune

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

func TestSaveQueueFlush_DoesNothingWithAnEmptyQueue(t *testing.T) {
	t.Parallel()

	// The zero Context reaches no host, so an append would panic.
	saveQueueFlush(sdk.Context{}, engine.NewState(), engine.Model{}, wallClock{}.Now())
}
