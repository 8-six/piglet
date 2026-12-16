package quota

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestFrameFitsWindowAndScrolls(t *testing.T) {
	for _, height := range []int{8, 12, 16, 20} {
		v := viewOf(sample())

		_, want := dialog.Size(area(height))
		block := v.Render(style.Palette{}, area(height), -1)

		if len(block.Lines) != want {
			t.Errorf("height %d: got %d rows", height, len(block.Lines))
		}

		v.Bottom()
		bottom := v.Render(style.Palette{}, area(height), -1)

		if len(bottom.Lines) != want || v.Offset() != v.Total()-v.Rows() {
			t.Errorf("height %d: bottom has %d rows, offset %d of %d (view %d)",
				height, len(bottom.Lines), v.Offset(), v.Total(), v.Rows())
		}
	}
}
