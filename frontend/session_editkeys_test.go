package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestRedoPutsBackWhatTheUndoTook(t *testing.T) {
	var (
		undone bool
		edits  []fe.Edit
	)

	s := &session{}
	s.env.Undo = func() { undone = true }
	s.env.Edit = func(e fe.Edit) { edits = append(edits, e) }

	if !s.editAction("\x1b[122;5u", fe.Editor{Text: "hello world"}) || !undone || !s.redo.pending {
		t.Fatalf("ctrl+z: undone %v, redo %+v", undone, s.redo)
	}

	s.dock = nodes{{id: "ed", node: fe.Editor{Text: "hello"}}}
	s.noteUndo()

	if !s.redo.ready || s.redo.after != "hello" {
		t.Fatalf("the frame after the undo was not noted: %+v", s.redo)
	}

	if !s.editAction("\x1b[122;6u", fe.Editor{Text: "hello"}) || len(edits) != 1 {
		t.Fatalf("ctrl+shift+z made %d edits", len(edits))
	}

	if s.redo != (redoState{}) {
		t.Errorf("redo kept its state after use: %+v", s.redo)
	}
}

func TestRedoAfterTypingDoesNothing(t *testing.T) {
	var edits []fe.Edit

	s := &session{redo: redoState{before: "a b", after: "a", ready: true}}
	s.env.Edit = func(e fe.Edit) { edits = append(edits, e) }

	s.editAction("\x1b[122;6u", fe.Editor{Text: "a typed"})

	if len(edits) != 0 {
		t.Errorf("redo over new typing made %d edits", len(edits))
	}
}

func TestLegacyBytesStayWithPig(t *testing.T) {
	s := &session{dock: nodes{{id: "editor", node: fe.Editor{Text: "/pr"}}}}
	s.env.Edit = func(fe.Edit) { t.Error("kitty ctrl+u made a frontend edit") }

	if s.editAction("\x1a", fe.Editor{}) {
		t.Error("the legacy ctrl+z byte was taken from PiG")
	}

	if s.editOrScroll("\x1b[117;5u") {
		t.Error("kitty ctrl+u was taken from PiG")
	}
}

func TestLegacyEscapeThenCtrlUCutsTheComposerLine(t *testing.T) {
	var edits []fe.Edit

	s := &session{dock: nodes{{id: "editor", node: fe.Editor{Text: "/pr", Cursor: 3}}}}
	s.env.Edit = func(e fe.Edit) { edits = append(edits, e) }

	if !s.editOrScroll("\x1b\x15") {
		t.Fatal("legacy Escape then ctrl+u was left to PiG")
	}

	want := fe.Edit{From: 0, To: 3, Text: "", Cursor: 0, Len: 3}
	if len(edits) != 1 || edits[0] != want {
		t.Errorf("edits = %+v, want [%+v]", edits, want)
	}
}
