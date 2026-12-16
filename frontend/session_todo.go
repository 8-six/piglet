package frontend

import "github.com/8-six/pig-crush/frontend/keybinds"

// openTodo shows the To-Do overlay.
func (s *session) openTodo() {
	s.todos.Open()
	s.viewer = viewerTodo
	s.clearHover()
	s.mouse.clearSelection()
}

// todoInput handles a key while the To-Do overlay is open and reports whether it took it; its own key closes it again.
func (s *session) todoInput(input string) bool {
	closes, taken := keybinds.OpensTodo(input), true
	if !closes {
		closes, taken = s.todos.Key(input)
	}

	if !taken {
		return false
	}

	if closes {
		s.closeViewerAndOverlay()
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}
