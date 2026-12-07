package frontend

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/settings"
)

func settingsSession(acts *[]fe.Action) (*session, *[]string) {
	sent := []string{}
	s := &session{columns: 120, rows: 40}
	s.env.Act = func(a fe.Action) { *acts = append(*acts, a) }
	s.env.Getenv = func(string) string { return "" }
	s.env.Send = func(text string) { sent = append(sent, text) }
	s.dock = nodes{{id: "ed", node: fe.Editor{Sendable: true}}}

	return s, &sent
}

func TestCtrlCommaOpensTheTabbedSettingsOnCrush(t *testing.T) {
	var acts []fe.Action

	s, sent := settingsSession(&acts)

	if !s.HandleInput("\x1b[44;5u") {
		t.Fatal("ctrl+, was left to PiG, whose shortcut opens the old picker")
	}

	if _, _, open := s.pickerNode(); !open || s.picker.set.tab != settings.TabCrush {
		t.Fatalf("open = %v, tab = %q", s.localSettings, s.picker.set.tab)
	}

	screen := ansi.Strip(strings.Join(s.compose(), "\n"))
	if !strings.Contains(screen, tabsTitle) || !strings.Contains(screen, settings.TabCrush) {
		t.Errorf("the tabbed dialog is not drawn:\n%s", screen)
	}

	if len(*sent) != 0 {
		t.Errorf("sent %q through Env.Send, which wedges an overlay-opening command", *sent)
	}
}

func TestCommandsEntrySettingsOpensTheSameDialog(t *testing.T) {
	var acts []fe.Action

	s, sent := settingsSession(&acts)
	s.runCommand("settings")

	if !s.localSettings || len(*sent) != 0 {
		t.Errorf("localSettings = %v, sent = %q", s.localSettings, *sent)
	}
}

func TestLocalSettingsEscapeClosesWithoutAskingPig(t *testing.T) {
	var acts []fe.Action

	s, _ := settingsSession(&acts)
	s.openSettings()

	if !s.HandleInput("\x1b") {
		t.Fatal("escape was not taken")
	}

	if s.localSettings || len(acts) != 0 {
		t.Errorf("localSettings = %v, acts = %+v", s.localSettings, acts)
	}
}

func TestPigSettingsNodeWinsOverTheLocalOne(t *testing.T) {
	var acts []fe.Action

	s, _ := settingsSession(&acts)
	s.openSettings()
	s.dock = nodes{{id: "selector.settings", node: fe.Settings{}}}

	if id, _, _ := s.pickerNode(); id != "selector.settings" {
		t.Errorf("pickerNode = %q", id)
	}
}
