package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/layout"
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

func TestPressOutside_ClosesEveryOverlayWithoutTypedText(t *testing.T) {
	s, h := testSession(t)
	s.choose.open = true
	s.choose.filter = editor.NewField("mod")

	if s.pressOutside() || !s.choose.open {
		t.Error("typed text was lost")
	}

	s.choose.filter = editor.NewField("")

	if !s.pressOutside() || s.choose.open {
		t.Error("the chooser stayed")
	}

	s.viewer = viewerContext

	if !s.pressOutside() || s.viewerOpen() {
		t.Error("the viewer stayed")
	}

	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "n", Node: selector()})

	if !s.pressOutside() || len(h.acts) != 1 || h.acts[0].Kind != fe.Dismiss {
		t.Errorf("acts = %+v", h.acts)
	}
}

func TestPressOutside_TellsAnExtensionsOverlay(t *testing.T) {
	s, h := testSession(t)
	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "o", Node: fe.Overlay{Anchor: "center"}})

	if !s.pressOutside() || len(h.clicks) != 1 || h.clicks[0].Node != "o" || h.clicks[0].Row != 0 {
		t.Errorf("clicks = %+v", h.clicks)
	}
}

func TestOwnClick_LeavesAPlainEditorClick(t *testing.T) {
	s, _ := testSession(t)

	if handled, _ := s.ownClick(pane{id: paneID{kind: paneEditor}}, mousePoint{}, 1); handled {
		t.Error("a plain editor click was taken")
	}
}
