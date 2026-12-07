package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// page is a pane fitted to total lines in an overlay that shows rows of them.
func page(total, rows int) *Pane {
	var p Pane

	p.Fit(total, rows+viewerChrome)

	return &p
}

func TestPaneScrollStaysWithinThePage(t *testing.T) {
	p := page(20, 5)

	p.Scroll(-3)

	if p.Offset() != 0 {
		t.Errorf("above the top: offset %d", p.Offset())
	}

	p.Page(1)

	if p.Offset() != 4 {
		t.Errorf("a page is the view less one row: offset %d", p.Offset())
	}

	p.Bottom()

	if p.Offset() != 15 {
		t.Errorf("bottom shows the last page: offset %d", p.Offset())
	}

	p.Top()

	if p.Offset() != 0 {
		t.Errorf("top: offset %d", p.Offset())
	}
}

func TestPaneRevealsTheFocusedItemOnlyAfterACursorMove(t *testing.T) {
	itemLine := []int{2, 9, 17}
	p := page(20, 5)
	p.Reveal(itemLine, 2)

	if p.Offset() != 0 {
		t.Errorf("without a cursor move the page stayed put, offset %d", p.Offset())
	}

	p.Follow()
	p.Reveal(itemLine, 2)

	if p.Offset() != 13 {
		t.Errorf("the last item is the last row in view: offset %d", p.Offset())
	}

	p.Follow()
	p.Reveal(itemLine, 0)

	if p.Offset() != 2 {
		t.Errorf("the first item is the first row in view: offset %d", p.Offset())
	}

	p.Follow()
	p.Scroll(3)
	p.Reveal(itemLine, 0)

	if p.Offset() != 5 {
		t.Errorf("a wheel scroll after the move keeps the page where it was: offset %d", p.Offset())
	}
}

func TestPaneVisibleIsTheWindowWithItsScrollbar(t *testing.T) {
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "line " + string(rune('a'+i))
	}

	p := page(len(lines), 4)
	p.Scroll(2)

	got := p.Visible(style.Palette{}, lines, 12, 1)
	if len(got) != 4 {
		t.Fatalf("rows = %d, want 4", len(got))
	}

	if !strings.HasPrefix(ansi.Strip(got[0]), " line c") {
		t.Errorf("first row %q, want the third line one cell in", ansi.Strip(got[0]))
	}

	if !strings.Contains(ansi.Strip(strings.Join(got, "\n")), style.ScrollbarThumb) {
		t.Errorf("an overflowing page shows the scrollbar thumb:\n%s", ansi.Strip(strings.Join(got, "\n")))
	}
}

func TestPaneHitsNameTheItemRowsInView(t *testing.T) {
	rowAt := []string{"", ItemID(0), ItemID(1), "", ItemID(2), ItemID(3)}
	p := page(len(rowAt), 3)
	p.Scroll(2)

	hit := p.Hits(rowAt)
	if hit == nil || hit.Top != FrameTop || strings.Join(hit.Rows, ",") != "1,,2" {
		t.Errorf("hits = %+v, want rows 1,,2 from the frame top", hit)
	}

	if p.Hits(nil) != nil {
		t.Error("a page without items has no hits")
	}
}

func TestItemIDIsEmptyForLinesWithoutAnItem(t *testing.T) {
	if ItemID(-1) != "" || ItemID(3) != "3" {
		t.Errorf("ItemID: %q %q", ItemID(-1), ItemID(3))
	}
}
