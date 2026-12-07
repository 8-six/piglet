package frontend

import (
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/layout"
)

func TestImageBlocksOnlyInTheEditorPane(t *testing.T) {
	s := &session{dock: nodes{{id: "ed", node: fe.Editor{Text: "see /tmp/a.png"}}}}
	chat := pane{id: paneID{kind: paneChat}, area: layout.Rect{W: 80, H: 5}}

	if _, ok := s.blockAt(chat, mousePoint{Row: 0, Col: 6}); ok {
		t.Error("found an image block outside the editor pane")
	}

	if s.clickBlock(chat, mousePoint{}) {
		t.Error("a chat click selected an image block")
	}

	if s.hoverBlockAt(mousePoint{Row: 3, Col: 3}) {
		t.Error("hover off any pane changed the hovered block")
	}
}
