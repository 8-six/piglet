package frontend

import "testing"

func TestTodoOverlayOpensAndClosesWithQ(t *testing.T) {
	s := &session{columns: 120, rows: 40}

	s.openTodo()

	if s.viewer != viewerTodo {
		t.Fatalf("viewer = %v, want the To-Do overlay", s.viewer)
	}

	if !s.todoInput("q") || s.viewerOpen() {
		t.Error("q must be taken and close the To-Do overlay")
	}
}

func TestTodoOverlayLetsCtrlCReachPiG(t *testing.T) {
	s := &session{columns: 120, rows: 40}

	s.openTodo()

	if s.todoInput("\x03") {
		t.Error("ctrl+c must reach PiG")
	}

	if s.viewer != viewerTodo {
		t.Error("ctrl+c must leave the overlay open")
	}
}
