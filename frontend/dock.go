package frontend

import (
	"slices"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/layout"
)

func editorNode(dock nodes) (fe.Editor, bool) {
	for _, e := range dock {
		if ed, ok := e.node.(fe.Editor); ok {
			return ed, true
		}
	}

	return fe.Editor{}, false
}

func isWorking(dock nodes) bool {
	return slices.ContainsFunc(dock, func(e entry) bool {
		_, ok := e.node.(fe.Working)

		return ok
	})
}

func (s *session) editorState() editor.State {
	if isWorking(s.dock) {
		return editor.Working
	}

	return editor.Ready
}

// dockView lays the dock's nodes out top to bottom in width cells. Lines after the editor are PiG's autocomplete list:
// they come back apart as popup, to be drawn over the chat above the editor.
func (s *session) dockView(width int) (rows, popup []string) {
	state := s.editorState()
	seenEditor := false

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Editor:
			rows = append(rows, editor.View(s.palette, n, width, s.pick, state)...)
			seenEditor = true
		case fe.Lines:
			if seenEditor {
				popup = append(popup, n.Lines...)
			} else {
				rows = append(rows, n.Lines...)
			}
		case fe.Working:
			rows = append(rows, n.Message)
		default:
		}
	}

	return rows, layout.ClipPopup(popup)
}
