package layout

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// TestComposerCentresTheColumn checks that a wide terminal centres the composer layout's column at its widest.
func TestComposerCentresTheColumn(t *testing.T) {
	geo := ComputeComposer(160, 40, EditorRows)

	if geo.Composer.W != ComposerMaxWidth {
		t.Fatalf("composer width = %d, want %d", geo.Composer.W, ComposerMaxWidth)
	}

	left := geo.Composer.X - 1
	right := 160 - 1 - geo.Composer.Right()

	if left-right > 1 || right-left > 1 {
		t.Fatalf("column not centred: %d cells left, %d right", left, right)
	}

	if geo.Sidebar.W != 0 || geo.Header.H != 0 {
		t.Fatalf("composer layout draws a sidebar %+v or a header %+v", geo.Sidebar, geo.Header)
	}
}

// TestComposerFramesTheEditor checks that the editor sits inside the frame, one blank cell in from each border, and
// that one blank row parts the chat from the frame.
func TestComposerFramesTheEditor(t *testing.T) {
	geo := ComputeComposer(120, 40, EditorRows)

	if geo.Editor.X != geo.Composer.X+ComposerInset || geo.Editor.Right() != geo.Composer.Right()-ComposerInset {
		t.Fatalf("editor %+v not inset in composer %+v", geo.Editor, geo.Composer)
	}

	if geo.Editor.Y != geo.Composer.Y+1 || geo.Editor.H != EditorRows {
		t.Fatalf("editor %+v not between the borders of %+v", geo.Editor, geo.Composer)
	}

	if geo.Chat.Bottom()+1 != geo.Composer.Y {
		t.Fatalf("chat ends at %d, composer starts at %d: want one blank row", geo.Chat.Bottom(), geo.Composer.Y)
	}

	if geo.Composer.Bottom() != geo.Status.Y {
		t.Fatalf("composer ends at %d, status starts at %d", geo.Composer.Bottom(), geo.Status.Y)
	}
}

// TestComposerFrameRows checks that every row of the frame is exactly as wide as its rectangle.
func TestComposerFrameRows(t *testing.T) {
	r := Rect{X: 1, Y: 30, W: 60, H: EditorRows + 2}
	rows := Composer(style.Palette{}, r, []string{"~/work", "1%"})

	if len(rows) != r.H {
		t.Fatalf("got %d rows, want %d", len(rows), r.H)
	}

	for i, row := range rows {
		if w := ansi.StringWidth(row); w != r.W {
			t.Fatalf("row %d is %d cells, want %d: %q", i, w, r.W, ansi.Strip(row))
		}
	}

	if top := ansi.Strip(rows[0]); !strings.HasPrefix(top, style.FrameTopLeft) || !strings.Contains(top, "~/work") {
		t.Fatalf("top border = %q", top)
	}
}

// TestPopupStaysAboveTheComposer checks that the autocomplete list never covers the composer's top border.
func TestPopupStaysAboveTheComposer(t *testing.T) {
	geo := ComputeComposer(120, 40, EditorRows)

	if p := Popup(geo, PopupRows); p.Bottom() != geo.Composer.Y {
		t.Fatalf("popup ends at %d, composer border at %d", p.Bottom(), geo.Composer.Y)
	}
}
