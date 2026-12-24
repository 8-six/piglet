package frontend

import (
	"slices"
	"testing"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/style"
)

func TestFit_ClipsToTheArea(t *testing.T) {
	area := layout.Rect{W: 2, H: 2}

	if got := fit(area, []string{"abc", "d", "e"}); !slices.Equal(got, []string{"ab", "d"}) {
		t.Errorf("head = %q", got)
	}

	if got := fitTail(area, []string{"abc", "d", "e"}); !slices.Equal(got, []string{"d", "e"}) {
		t.Errorf("tail = %q", got)
	}
}

func TestPaneAt_ADialogCoversTheChat(t *testing.T) {
	s := &session{}
	chat := pane{id: paneID{kind: paneChat}, area: layout.Rect{W: 10, H: 10}}
	s.register(chat)

	if p, ok := s.paneAt(mousePoint{}); !ok || p.id != chat.id {
		t.Fatal("the chat was not found")
	}

	lines := []string{style.FrameTopLeft + "--", "|a|", style.FrameBottomLeft + "--"}
	block := blockPane(0, dialog.Block{X: 2, Y: 2, Lines: lines}, 80)
	s.register(block)

	if _, ok := s.paneAt(mousePoint{}); ok {
		t.Error("the chat was hit through a dialog")
	}

	if block.text != (layout.Rect{X: 3, Y: 3, W: 1, H: 1}) {
		t.Errorf("text = %+v", block.text)
	}

	if p, ok := s.modalPane(); !ok || p.id.kind != paneModal {
		t.Error("no modal pane")
	}
}
