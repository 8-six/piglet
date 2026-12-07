package frontend

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/layout"
)

func TestPressOutsideEveryPaneClosesTheViewer(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openQuota()

	if !s.press(mousePoint{Row: 30, Col: 100}) || s.viewer != viewerNone {
		t.Fatalf("press outside left viewer %v", s.viewer)
	}
}

func TestLineAroundTakesTheWholeRow(t *testing.T) {
	from, to, ok := lineAround("  some text  ", 0)
	if !ok || from >= to {
		t.Errorf("lineAround = %d..%d, %v", from, to, ok)
	}
}

func TestOnlyTheFirstPressOfADoubleClickTogglesACard(t *testing.T) {
	var s session

	if !s.clickCard("call-1", 1) || s.mouse.focusedCard != "call-1" {
		t.Fatal("a single click did not toggle and focus the card")
	}

	for _, count := range []int{2, 3} {
		if s.clickCard("call-1", count) {
			t.Errorf("press %d toggled the card again", count)
		}
	}
}

func TestDraggingPastAnEdgeScrollsTheChatOneRow(t *testing.T) {
	text := layout.Rect{Y: 2, W: 10, H: 5}

	tests := []struct {
		name string
		row  int
		want int
	}{
		{"above", 1, -1},
		{"first row", 2, 0},
		{"last row", 6, 0},
		{"below", 7, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := edgeScroll(text, mousePoint{Row: tt.row}); got != tt.want {
				t.Errorf("edgeScroll at row %d = %d, want %d", tt.row, got, tt.want)
			}
		})
	}
}
