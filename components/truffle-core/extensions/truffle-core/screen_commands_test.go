package trufflecore

import (
	"testing"
)

func TestScreenCommand_Builds(t *testing.T) {
	t.Parallel()

	if screenCommand(&state{}, "Cost", costRows) == nil || promptsCommand(&state{}) == nil {
		t.Fatal("no command")
	}
}
