package dialog

import (
	"slices"
	"testing"

	"github.com/8-six/piglin/frontend/style"
)

func TestPane_ScrollsWithinTheContent(t *testing.T) {
	var p Pane

	if p.Fit(100, 15) != 10 || p.Total() != 100 || p.Rows() != 10 {
		t.Fatalf("rows = %d", p.Rows())
	}

	p.Page(1)

	if p.Offset() != 9 {
		t.Errorf("page = %d", p.Offset())
	}

	p.Bottom()

	if p.Offset() != 90 {
		t.Errorf("bottom = %d", p.Offset())
	}

	p.Top()
	p.Scroll(-5)

	if p.Offset() != 0 {
		t.Errorf("top = %d", p.Offset())
	}
}

func TestPane_MoveScrollsForMoveCommands(t *testing.T) {
	var p Pane

	p.Fit(100, 15)

	for _, step := range []struct {
		cmd  Command
		want int
	}{
		{CmdDown, 1}, {CmdPageDown, 10}, {CmdUp, 9}, {CmdPageUp, 0}, {CmdBottom, 90}, {CmdSelect, 90}, {CmdTop, 0},
	} {
		p.Move(step.cmd)

		if p.Offset() != step.want {
			t.Errorf("command %v = %d, want %d", step.cmd, p.Offset(), step.want)
		}
	}
}

func TestPane_RevealFollowsOnce(t *testing.T) {
	var p Pane

	p.Fit(100, 15)
	p.Follow()
	p.Reveal([]int{50}, 0)

	if p.Offset() != 41 {
		t.Errorf("below = %d", p.Offset())
	}

	p.Reveal([]int{0}, 0)

	if p.Offset() != 41 {
		t.Errorf("moved without following: %d", p.Offset())
	}

	p.Restart()
	p.Jump(200)
	p.Reveal(nil, 0)

	if p.Offset() != 90 {
		t.Errorf("jump = %d", p.Offset())
	}
}

func TestPane_RevealShowsTheRowsAboveTheFirstItem(t *testing.T) {
	var p Pane

	p.Fit(100, 15)
	p.Scroll(5)
	p.Follow()
	p.Reveal([]int{7, 8}, 0)

	if p.Offset() != 0 {
		t.Errorf("offset = %d", p.Offset())
	}
}

func TestPane_VisibleAndHits(t *testing.T) {
	var p Pane

	p.Fit(2, 14)

	if got := p.Visible(style.Palette{}, []string{"a", "b"}, 3, 1); len(got) != 2 || got[0] != " a   \x1b[0m " {
		t.Errorf("visible = %q", got)
	}

	if hit := p.Hits([]string{"0", "1", "2"}); hit == nil || !slices.Equal(hit.Rows, []string{"0", "1"}) {
		t.Errorf("hits = %+v", hit)
	}

	if p.Hits(nil) != nil {
		t.Error("no rows have hits")
	}

	var s Scroll
	if s.Follow(10, 7, 3) != 5 || s.Follow(10, 2, 3) != 2 || s.Follow(1, -1, 3) != 0 {
		t.Errorf("scroll = %d", s.Offset)
	}
}
