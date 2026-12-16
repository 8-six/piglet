package checkpoints

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestScrollClampsToTheContent(t *testing.T) {
	v := opened(sample())
	for i := range 30 {
		v.Data.Checkpoints = append(v.Data.Checkpoints, Checkpoint{ID: 10 + i, Label: "entry"})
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
	v := opened(sample())
	for i := range 30 {
		v.Data.Checkpoints = append(v.Data.Checkpoints, Checkpoint{ID: 10 + i, Label: "entry"})
	}

	v.Render(style.Palette{}, area(120, 12), -1)
	v.Key("\x1b[F")
	v.Render(style.Palette{}, area(120, 12), -1)

	if v.Offset() == 0 || v.Cursor != len(v.items())-1 {
		t.Errorf("end focuses the last item and scrolls to it: cursor %d, offset %d", v.Cursor, v.Offset())
	}
}

func TestOnlyFileRowsTakeClicksOnTheDetailPage(t *testing.T) {
	v := opened(sample())
	v.Key("\r")

	block := v.Render(style.Palette{}, area(120, 40), -1)
	if block.List == nil {
		t.Fatal("the file rows take no clicks")
	}

	var files []string

	for _, id := range block.List.Rows {
		if id != "" {
			files = append(files, id)
		}
	}

	if len(files) != 2 || files[0] != "0" || files[1] != "1" {
		t.Errorf("targets = %q, want the two files", block.List.Rows)
	}

	v.ShowDiff("parser.go", []string{"+x"})

	if block := v.Render(style.Palette{}, area(120, 40), -1); block.List != nil {
		t.Errorf("the diff page is not a list: %+v", block.List)
	}
}

func TestFrameFitsWindowAndScrolls(t *testing.T) {
	for _, height := range []int{8, 12, 16, 20} {
		v := opened(sample())
		for i := range 30 {
			v.Data.Checkpoints = append(v.Data.Checkpoints, Checkpoint{ID: 10 + i, Label: "entry"})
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
