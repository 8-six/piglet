package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/dialog"
)

func TestPutBlocks_MasksWhatLiesUnder(t *testing.T) {
	s, _ := testSession(t)
	s.vgeo.area.Y = 10
	s.hot.Add(hotTarget{ID: "card:a", From: 0, To: 5})

	grid := make([][]segment, 12)
	list := &dialog.ListHit{Rows: []string{"0"}}
	s.putBlocks(grid, []dialog.Block{{Lines: []string{"abc"}, Y: 30, List: list, Tabs: [][2]int{{0, 0}, {1, 3}}}})

	if s.hot.At(0, 1) != "" || s.mouse.blocks[0].Y != 9 {
		t.Errorf("block at %d", s.mouse.blocks[0].Y)
	}

	if s.hot.At(9, 0) != hotID(kindRow, "0") || s.hot.At(9, 1) != hotID(kindRow, "0") || len(grid[9]) != 1 {
		t.Errorf("targets = %+v", s.hot.targets)
	}
}

func TestDialogArea_StaysAboveTheBox(t *testing.T) {
	s, _ := testSession(t)
	s.vgeo.composer.Y = 20

	if got := s.dialogArea().Rows; got != 20 {
		t.Errorf("rows = %d", got)
	}

	s.vgeo.composer.Y = 5

	if got := s.dialogArea().Rows; got != s.rows {
		t.Errorf("small screen rows = %d", got)
	}

	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "o", Node: fe.Overlay{Lines: []string{"x"}}})

	if got := s.overlayBlocks(); len(got) != 1 || got[0].Node != "o" || s.pruneAging() {
		t.Errorf("blocks = %+v", got)
	}
}
