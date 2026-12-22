package trufflecore

import (
	"strings"
	"testing"
)

func TestSettingsCommand_HasATitle(t *testing.T) {
	t.Parallel()

	if !strings.Contains(settingsTitle, "Truffle") {
		t.Errorf("title = %q", settingsTitle)
	}
}
