package frontend

import (
	"testing"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/layout"
)

func TestOverlayClick_SendsTheSourceRow(t *testing.T) {
	s, h := testSession(t)
	s.mouse.blocks = []dialog.Block{{Node: "n", Source: []int{4, 7}}}
	p := pane{id: paneID{kind: paneModal}, text: layout.Rect{X: 2, Y: 3, W: 10, H: 2}}

	if !s.overlayClick(p, mousePoint{Row: 4, Col: 5}, 1) || len(h.clicks) != 1 {
		t.Fatalf("clicks = %+v", h.clicks)
	}

	if c := h.clicks[0]; c.Node != "n" || c.Row != 7 || c.Column != 3 {
		t.Errorf("click = %+v", c)
	}

	if !s.overlayClick(p, mousePoint{}, 1) || len(h.clicks) != 1 {
		t.Error("a click on the frame was sent")
	}

	p.id.kind = paneChat
	if s.overlayClick(p, mousePoint{}, 1) {
		t.Error("the chat is an overlay")
	}
}

func TestOwnClick_ClosesTheChooserFromOutside(t *testing.T) {
	s, _ := testSession(t)
	s.choose.open = true

	if handled, changed := s.ownClick(pane{id: paneID{kind: paneChat}}, mousePoint{}, 1); !handled || !changed {
		t.Error("the chooser stayed")
	}

	if handled, _ := s.ownClick(pane{id: paneID{kind: paneEditor}}, mousePoint{}, 1); handled {
		t.Error("a plain editor click was taken")
	}
}
