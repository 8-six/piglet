package frontend

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestFitCutsRowsAndWidth(t *testing.T) {
	area := layout.Rect{W: 3, H: 2}
	lines := []string{"abcdef", "gh", "ij"}

	if got := fit(area, lines); len(got) != 2 || got[0] != "abc" || got[1] != "gh" {
		t.Errorf("fit = %q", got)
	}

	if got := fitTail(area, lines); len(got) != 2 || got[0] != "gh" || got[1] != "ij" {
		t.Errorf("fitTail = %q", got)
	}
}

func TestBlockPaneSelectsInsideAFrame(t *testing.T) {
	framed := dialog.Block{X: 2, Y: 1, Lines: []string{style.FrameTopLeft + "──" + style.FrameTopRight, "│ab│", "└──┘"}}

	p := blockPane(0, framed, 80)
	if p.area.W != 4 || p.area.H != 3 || p.text.X != 3 || p.text.Y != 2 || p.text.W != 2 || p.text.H != 1 {
		t.Errorf("framed pane = %+v, text %+v", p.area, p.text)
	}

	plain := blockPane(1, dialog.Block{X: 78, Lines: []string{"wide line"}}, 80)
	if plain.area.W != 2 || plain.text != plain.area {
		t.Errorf("plain pane = %+v, text %+v; want cut at the screen edge", plain.area, plain.text)
	}
}

func TestPaneAtPrefersTheModal(t *testing.T) {
	s := &session{}
	s.mouse.panes = []pane{
		{id: paneID{kind: paneChat}, area: layout.Rect{W: 10, H: 10}},
		{id: paneID{kind: paneModal}, area: layout.Rect{X: 2, Y: 2, W: 3, H: 3}},
	}

	if p, ok := s.paneAt(mousePoint{Row: 3, Col: 3}); !ok || p.id.kind != paneModal {
		t.Errorf("paneAt inside the modal = %+v, %v", p.id, ok)
	}

	if p, ok := s.paneAt(mousePoint{Row: 8, Col: 8}); ok {
		t.Errorf("a modal is open, so the chat under it takes no press: got %+v", p.id)
	}
}

func TestChatSelectionMovesWithItsTextWhenTheChatScrolls(t *testing.T) {
	chatPane := pane{id: paneID{kind: paneChat}, area: layout.Rect{W: 10, H: 5}, text: layout.Rect{W: 10, H: 5}}

	tests := []struct {
		name         string
		top          int
		wantA, wantB mousePoint
	}{
		{"not scrolled", 0, mousePoint{Row: 1, Col: 2}, mousePoint{Row: 2, Col: 4}},
		{"scrolled up two rows", 2, mousePoint{Row: 3, Col: 2}, mousePoint{Row: 4, Col: 4}},
		{"end scrolled out below", 3, mousePoint{Row: 4, Col: 2}, mousePoint{Row: 4, Col: 9}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &session{}
			s.mouse.sel = selection{
				active: true, pane: chatPane.id, top: tt.top,
				anchor: mousePoint{Row: 1, Col: 2}, cursor: mousePoint{Row: 2, Col: 4},
			}

			if a, b := s.cells(chatPane); a != tt.wantA || b != tt.wantB {
				t.Errorf("cells = %+v %+v, want %+v %+v", a, b, tt.wantA, tt.wantB)
			}
		})
	}
}

func TestChatSelectionScrolledOutOfViewIsNotDrawn(t *testing.T) {
	rect := layout.Rect{W: 10, H: 2}
	chatPane := pane{id: paneID{kind: paneChat}, area: rect, text: rect, raw: []string{"ab", "cd"}}

	s := &session{}
	s.mouse.sel = selection{active: true, pane: chatPane.id, top: 9, cursor: mousePoint{Col: 1}}

	if got := s.register(chatPane); got[0] != "ab" || got[1] != "cd" {
		t.Errorf("rows = %q, want them unpainted", got)
	}
}
