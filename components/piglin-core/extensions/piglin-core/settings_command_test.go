package piglincore

import (
	"strings"
	"testing"
)

func TestSettingsCommand_HasATitle(t *testing.T) {
	t.Parallel()

	if !strings.Contains(settingsTitle, "Piglin") {
		t.Errorf("title = %q", settingsTitle)
	}
}
