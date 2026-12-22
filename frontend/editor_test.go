package frontend

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/editor"
)

func TestEditorState_FromTheDock(t *testing.T) {
	for _, tt := range []struct {
		text string
		busy bool
		want editor.State
	}{
		{"", false, editor.Ready},
		{"a", false, editor.Drafting},
		{"", true, editor.Working},
		{"a", true, editor.WorkingDrafting},
	} {
		s := &session{}
		withEditor(s, tt.text)

		if tt.busy {
			s.dock.apply(fe.Op{Kind: fe.Insert, ID: "w", Node: fe.Working{}})
		}

		if got := s.editorState(); got != tt.want {
			t.Errorf("%q busy=%v: %v", tt.text, tt.busy, got)
		}
	}
}

func TestEditAction_UndoThenRedo(t *testing.T) {
	s, h := testSession(t)

	if !s.editAction("\x1b[122;5u", fe.Editor{Text: "before"}) || h.undos != 1 {
		t.Fatalf("undo: %d", h.undos)
	}

	withEditor(s, "after")
	s.noteUndo()

	if !s.redo.ready || s.redo.after != "after" {
		t.Errorf("redo = %+v", s.redo)
	}

	if s.editAction("a", fe.Editor{}) {
		t.Error("a letter is an edit action")
	}
}

func TestDockHelpers(t *testing.T) {
	if got := quietRows([]string{"a", "Tool output: collapsed"}); !slices.Equal(got, []string{"a"}) {
		t.Errorf("rows = %q", got)
	}

	if !isDocked(fe.Overlay{Anchor: dockedAnchor}) || isDocked(fe.Overlay{Anchor: dockedAnchor, Fullscreen: true}) {
		t.Error("docking is wrong")
	}

	for level, want := range map[string]string{"": "", thinkingOff: "Thinking Off", "low": "Low"} {
		if got := helpThinkingLabel(level); got != want {
			t.Errorf("label of %q = %q", level, got)
		}
	}

	tree := nodes{{id: "f", node: fe.Footer{Model: "m"}}}
	if f, ok := footer(nil, tree); !ok || f.Model != "m" {
		t.Errorf("footer = %+v", f)
	}
}
