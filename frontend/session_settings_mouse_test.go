package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestSettingsClickWithoutASettingsDialogDoesNothing(t *testing.T) {
	var acts []fe.Action

	s, _ := settingsSession(&acts)

	if s.settingsClick(0, "", 1) {
		t.Fatal("settingsClick took a click with no settings dialog open")
	}

	s.settingsWheel(3)
}
