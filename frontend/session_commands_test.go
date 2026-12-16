package frontend

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/modelpicker"
)

func TestEveryCommandRuns(t *testing.T) {
	for _, c := range paletteList() {
		_, acts := commandActions()[c.ID]
		if acts == (c.Send != "") {
			t.Errorf("command %q needs exactly one of a frontend action or a slash command", c.ID)
		}
	}

	for id := range commandActions() {
		if _, ok := paletteFind(id); !ok {
			t.Errorf("action %q has no command in the list", id)
		}
	}
}

func TestCommandChooserRendersShortcut(t *testing.T) {
	s := &session{columns: 100, rows: 30}
	s.choose = chooser{open: true, kind: palettePick, filter: editor.NewField("keyb")}
	block := s.chooserBlock()

	text := ansi.Strip(strings.Join(block.Lines, "\n"))
	if !strings.Contains(text, "Keybinds") || !strings.Contains(text, "?") {
		t.Fatalf("command shortcut missing:\n%s", text)
	}
}

func TestRunCommandOpensTheModelChooser(t *testing.T) {
	s := &session{columns: 100, rows: 30}
	s.live.state.Models = &modelpicker.List{
		Current:   "p/a",
		Available: []modelpicker.Model{{Provider: "p", ID: "a", Name: "A"}},
	}
	s.runCommand(paletteModel)

	if !s.choose.open || s.choose.kind != modelpicker.PickModel {
		t.Errorf("Switch Model opened %+v", s.choose)
	}
}

func TestRunCommandOpensTheSessionList(t *testing.T) {
	s := &session{columns: 100, rows: 30}
	s.runCommand(paletteSessions)

	if s.viewer != viewerSessions {
		t.Errorf("Sessions command opened viewer %v", s.viewer)
	}
}

func TestSlashCommandWithoutEditorWarns(t *testing.T) {
	s := &session{columns: 100, rows: 30}
	s.runCommand("undo")

	if s.choose.open {
		t.Error("a slash command opened an overlay")
	}
}

func TestCtrlLOpensTheModelChooser(t *testing.T) {
	for _, input := range []string{"\x0c", "\x1b[108;5u"} {
		s := &session{columns: 100, rows: 30}
		s.live.state.Models = &modelpicker.List{
			Current:   "p/a",
			Available: []modelpicker.Model{{Provider: "p", ID: "a", Name: "A"}},
		}

		if !s.shortcut(input) {
			t.Fatalf("shortcut(%q) did not take ctrl+l", input)
		}

		if !s.choose.open || s.choose.kind != modelpicker.PickModel {
			t.Errorf("ctrl+l %q opened %+v, want the model chooser", input, s.choose)
		}
	}
}
