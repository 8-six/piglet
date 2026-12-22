package frontend

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keys"
)

// hotkeysCommand is PiG's list of its own keys, some of which do something else here.
const hotkeysCommand = "/hotkeys"

// hotkeysKey opens the keybinds overlay on the enter that would run /hotkeys, typed or picked in the completion.
func (s *session) hotkeysKey(input string, ed fe.Editor) bool {
	key, ok := keys.Parse(input)
	if !ok || key.Name != keys.Enter || key.Release || key.Shift || key.Ctrl || key.Alt || s.env.Edit == nil {
		return false
	}

	text := strings.TrimSpace(ed.Text)
	if text != hotkeysCommand && (!strings.HasPrefix(text, "/") || s.completion() != hotkeysCommand[1:]) {
		return false
	}

	s.env.Edit(editor.ClearEdit(ed.Text))
	s.openKeybinds()

	return true
}

// completion is the first word of the row picked in the completion list, "" while none shows.
func (s *session) completion() string {
	_, popup := s.dockView(s.columns)

	for _, line := range popup {
		if _, row, picked := strings.Cut(ansi.Strip(line), "→"); picked {
			if words := strings.Fields(row); len(words) > 0 {
				return words[0]
			}
		}
	}

	return ""
}
