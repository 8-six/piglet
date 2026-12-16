package agents

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestScrollClampsToTheContent(t *testing.T) {
	v := opened()
	for i := range 30 {
		v.Data.Runs = append(v.Data.Runs, Run{ID: fmt.Sprintf("run-%d", i)})
	}

	v.Render(style.Palette{}, area(120, 12), -1)

	v.Scroll(-5)

	if v.Offset() != 0 {
		t.Errorf("scrolling above the top stays at 0, got %d", v.Offset())
	}

	v.Page(1)

	if v.Offset() != v.Rows()-1 {
		t.Errorf("a page is the view less one row: offset %d, view %d", v.Offset(), v.Rows())
	}

	v.Bottom()
	v.Scroll(10)

	if v.Offset() != v.Total()-v.Rows() {
		t.Errorf("scrolling past the end stops at the last page: %d of %d", v.Offset(), v.Total())
	}

	v.Top()

	if v.Offset() != 0 {
		t.Errorf("top = %d", v.Offset())
	}
}

func TestMovingTheFocusScrollsItIntoView(t *testing.T) {
	v := opened()
	for i := range 30 {
		v.Data.Runs = append(v.Data.Runs, Run{ID: fmt.Sprintf("run-%d", i)})
	}

	v.Render(style.Palette{}, area(120, 12), -1)
	v.Key("\x1b[F")

	block := v.Render(style.Palette{}, area(120, 12), -1)

	if got := plain(block); !strings.Contains(got, "explore") || v.Offset() == 0 {
		t.Errorf("end focuses the last item and scrolls to it, offset %d\n%s", v.Offset(), got)
	}
}

func TestDetailPageHasNoMouseTargets(t *testing.T) {
	v := opened()
	v.Key("\r")

	if block := v.Render(style.Palette{}, area(120, 40), -1); block.List != nil {
		t.Errorf("a page is not a list: %+v", block.List)
	}
}

func TestFrameFitsWindowAndScrolls(t *testing.T) {
	for _, height := range []int{8, 12, 16, 20} {
		v := opened()
		for i := range 30 {
			v.Data.Runs = append(v.Data.Runs, Run{ID: fmt.Sprintf("run-%d", i)})
		}

		_, want := dialog.Size(area(120, height))
		block := v.Render(style.Palette{}, area(120, height), -1)

		if len(block.Lines) != want {
			t.Errorf("height %d: got %d rows", height, len(block.Lines))
		}

		v.Bottom()
		bottom := v.Render(style.Palette{}, area(120, height), -1)

		if len(bottom.Lines) != want || v.Offset() != v.Total()-v.Rows() {
			t.Errorf("height %d: bottom has %d rows, offset %d of %d (view %d)",
				height, len(bottom.Lines), v.Offset(), v.Total(), v.Rows())
		}
	}
}

func TestScrolledRowTargetAndHover(t *testing.T) {
	palette := style.Palette{style.FgBase: "#ffffff", style.Primary: "#ff0000"}

	v := opened()
	for i := range 40 {
		v.Data.Runs = append(v.Data.Runs, Run{ID: fmt.Sprintf("bulk-%d", i)})
	}

	v.Render(palette, area(140, 30), -1)
	v.Bottom()

	block := v.Render(palette, area(140, 30), -1)
	for i, id := range block.List.Rows {
		if id == "" {
			continue
		}

		index, err := strconv.Atoi(id)
		if err != nil {
			t.Fatal(err)
		}

		row := block.List.Top + i
		hovered := v.Render(palette, area(140, 30), index)

		if index != v.Cursor && hovered.Lines[row] == block.Lines[row] {
			t.Errorf("target %s row %d did not change on hover", id, row)
		}
	}
}
