package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/layout"
)

func TestSpaceExpands_OnlyOnAnEmptyEditor(t *testing.T) {
	s, _ := testSession(t)
	s.mouse.focusedCard = "a"

	if s.spaceExpands(" ") {
		t.Error("no editor")
	}

	withEditor(s, "")

	if !s.spaceExpands(" ") || s.spaceExpands("x") {
		t.Error("space is wrong")
	}
}

func TestClickCard_OnlyASingleClickToggles(t *testing.T) {
	s, _ := testSession(t)
	s.chat.Apply(fe.Op{Kind: fe.Insert, ID: "a", Node: fe.ToolCard{Name: "x"}})

	if s.clickCard("a", 2) || !s.clickCard("a", 1) || s.mouse.focusedCard != "a" {
		t.Error("card click is wrong")
	}
}

func TestEdgeScroll_OutsideTheText(t *testing.T) {
	rect := layout.Rect{Y: 2, H: 3}

	for row, want := range map[int]int{1: -1, 2: 0, 4: 0, 5: 1} {
		if got := edgeScroll(rect, mousePoint{Row: row}); got != want {
			t.Errorf("row %d = %d", row, got)
		}
	}
}
