package frontend

import (
	"slices"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/editor"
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

// dockView lays the dock's nodes out top to bottom in width cells.
func (s *session) dockView(width int) []string {
	state := s.editorState()

	var out []string

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Editor:
			out = append(out, editor.View(s.palette, n, width, s.pick, state)...)
		case fe.Lines:
			out = append(out, n.Lines...)
		case fe.Working:
			out = append(out, n.Message)
		default:
		}
	}

	return out
}
