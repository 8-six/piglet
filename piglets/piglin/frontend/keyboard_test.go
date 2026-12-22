package frontend

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestNoteKeyboard_LearnsTheProtocol(t *testing.T) {
	for input, want := range map[string]bool{
		"\x1b[63;1:3u": true, "\x1b[99;6u": true, "\x1b[27;6;67~": true,
		"\x1b[?62;4c": false, "\x1b[A": false, "u": false, "\x03": false,
	} {
		s, _ := testSession(t)
		s.HandleInput(input)

		if s.kitty != want {
			t.Errorf("%q: kitty = %v", input, s.kitty)
		}
	}
}

func TestKeybinds_ShowTheCommandUntilTheTerminalAnswers(t *testing.T) {
	s, _ := testSession(t)

	shown := func() string {
		s.openKeybinds()

		return ansi.Strip(strings.Join(s.painted, "\n"))
	}

	if text := shown(); strings.Contains(text, "ctrl+shift+c") || !strings.Contains(text, "/context") {
		t.Errorf("legacy:\n%s", text)
	}

	s.noteKeyboard("\x1b[63;1:3u")

	text := ansi.Strip(strings.Join(s.painted, "\n"))
	if !strings.Contains(text, "ctrl+shift+c") || strings.Contains(text, "/context") {
		t.Errorf("kitty:\n%s", text)
	}
}
