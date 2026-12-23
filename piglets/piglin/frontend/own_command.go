package frontend

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keys"
)

// ownCommand is what a command of PiG's opens here instead, nil for any other: /hotkeys lists keys some of which do
// something else, /resume lists what the session list has, and /provider has a page here.
func (s *session) ownCommand(name string) func() {
	switch name {
	case "hotkeys":
		return s.openKeybinds
	case "resume":
		return s.openAllSessions
	case "provider":
		return func() { s.openChooser(providerPick) }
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

	if _, listed := s.completion(); listed {
		name = s.pickedCommand() // "" for an argument, which PiG completes
	}

	if s.asksToQuit(name) { // the text stays, for the second enter
		return true
	}

	open := s.ownCommand(name)

	if open == nil {
		return false
	}

	s.env.Edit(editor.ClearEdit(ed.Text))
	open()

	return true
}
