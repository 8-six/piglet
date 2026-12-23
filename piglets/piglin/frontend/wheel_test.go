package frontend

import (
	"testing"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/modelpicker"
)

// turn coalesces one wheel turn and flushes it at once.
func turn(s *session, delta int, at mousePoint) {
	s.mouse.wheelAt = at
	s.mouse.wheel.Add(delta)
	s.flushWheel()
}

func TestWheel_MovesTheChooserAndStopsAtTheEnds(t *testing.T) {
	s, _ := testSession(t)
	withModels(s)
	s.openChooser(modelpicker.PickModel)
	s.compose()

	turn(s, 1, mousePoint{})
	bottom := s.choose.selected
	turn(s, 1, mousePoint{})

	if s.choose.selected != bottom || s.entries()[bottom].Value != providerPick {
		t.Errorf("selected = %d", s.choose.selected)
	}

	turn(s, -1, mousePoint{})

	if s.entries()[s.choose.selected].Value != "p/a" {
		t.Errorf("selected = %d", s.choose.selected)
	}

	s.wheelTurn(0, mousePoint{})

	if s.mouse.wheel.armed {
		t.Error("a sideways turn was scheduled")
	}
}

func TestOverlayWheel_SendsTheCell(t *testing.T) {
	s, h := testSession(t)
	s.mouse.blocks = []dialog.Block{{Node: "n"}}
	s.mouse.wheelAt = mousePoint{Row: 99, Col: 3}
	p := pane{id: paneID{kind: paneModal}, text: layout.Rect{X: 1, Y: 2, W: 10, H: 4}}

	s.modalWheel(p, -1)

	if len(h.wheels) != 1 || h.wheels[0].Row != 3 || h.wheels[0].Column != 2 || h.wheels[0].Delta != -1 {
		t.Errorf("wheels = %+v", h.wheels)
	}
}
