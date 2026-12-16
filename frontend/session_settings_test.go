package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/settings"
)

func TestResetKeyEncodings(t *testing.T) {
	for _, input := range []string{"\x12", "\x1b[114;5u"} {
		key, ok := keys.Parse(input)
		if !ok || !key.Char("r") {
			t.Errorf("Parse(%q) = %+v, %v", input, key, ok)
		}
	}

	key, ok := keys.Parse("r")
	if !ok || !key.Plain() || key.Char("r") {
		t.Errorf("plain r = %+v, %v", key, ok)
	}
}

func TestSettingsTabHintShowsOnEveryPage(t *testing.T) {
	var acts []fe.Action

	s, _ := settingsSession(&acts)
	s.openSettings()
	s.live.state.SettingsTabs = []settings.Page{{
		ID: "crush-permissions", Title: "Permissions", Order: 45, File: "/tmp/permissions.json",
		Groups: []settings.Group{{Title: "Permissions", Fields: []settings.Field{{
			Key: "enabled", Label: "Permission rules", Type: settings.TypeBool, Default: false,
			Help: "Check each tool call against the rules.",
		}}}},
	}}

	tabs := s.settingsTabs(s.localSettingsNode())

	for _, tab := range tabs {
		s.picker.set.tab = tab.name
		block := s.settingsBlock(localSettingsID, s.localSettingsNode())
		text := ansi.Strip(strings.Join(block.Lines, "\n"))

		if !strings.Contains(text, "tab/shift+tab tabs") {
			t.Errorf("tab %q footer lacks the tab hint:\n%s", tab.name, text)
		}
	}
}
