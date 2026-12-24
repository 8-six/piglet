package page

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

func TestWindow_KeepsTheFocusInView(t *testing.T) {
	t.Parallel()

	for at := range 20 {
		if from := window(at, 20, 6); at < from || at >= from+6 || from < 0 || from > 14 {
			t.Errorf("window(%d) = %d", at, from)
		}
	}
}

func TestDrawList_ShowsTheBarOnlyWhenRowsAreHidden(t *testing.T) {
	t.Parallel()

	const width, view = 20, 4

	for total, want := range map[int]bool{4: false, 5: true, 40: true} {
		p := &Page{hits: map[int]int{}}
		items := make([]item, total)

		for i := range items {
			items[i] = item{{{rowtext.TokenText, "row"}}}
		}

		first := strings.Join(p.drawList(nil, items, 0, view, width), "\n")
		last := p.drawList(nil, items, total-1, view, width)

		if got := strings.Contains(first, rowtext.GlyphThumb); got != want {
			t.Errorf("%d rows: bar = %v, want %v", total, got, want)
		}

		if got := strings.HasSuffix(last[view-1], rowtext.GlyphThumb); got != want {
			t.Errorf("%d rows: the bar does not end at the last row", total)
		}
	}
}

func TestDrawLine_KeepsTheCursorOfAField(t *testing.T) {
	t.Parallel()

	p := &Page{
		Paint: func(_, text string) string { return text },
		Band:  func(string, string) string { return "band" },
	}

	got := p.drawLine([]piece{{tokenField, "$1"}}, true, true, testWidth)
	if !strings.HasSuffix(got, "$1\x1b[7m \x1b[27m") {
		t.Errorf("the field is %q", got)
	}

	if got := p.drawLine([]piece{{rowtext.TokenText, "x"}}, true, true, testWidth); got != "band" {
		t.Errorf("the focused row is %q", got)
	}
}
