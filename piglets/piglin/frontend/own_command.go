package frontend

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keys"
)

// ownCommand is what a command of PiG's opens here instead, nil for any other: /hotkeys lists keys some of which do
// something else, and /resume lists what the session list has.
func (s *session) ownCommand(name string) func() {
	switch name {
	case "hotkeys":
		return s.openKeybinds
	case "resume":
		return s.openAllSessions
	default:
		return nil
	}
}

// ownCommandKey runs an ownCommand on the enter that would run PiG's, typed or picked in the completion.
func (s *session) ownCommandKey(input string, ed fe.Editor) bool {
	key, ok := keys.Parse(input)
	if !ok || key.Name != keys.Enter || key.Release || key.Shift || key.Ctrl || key.Alt || s.env.Edit == nil {
		return false
	}

	name, isCommand := strings.CutPrefix(strings.TrimSpace(ed.Text), "/")
	if !isCommand {
		return false
	}

	open := s.ownCommand(name)
	if open == nil {
		open = s.ownCommand(s.completion())
	}

	if open == nil {
		return false
	}

	s.env.Edit(editor.ClearEdit(ed.Text))
	open()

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
