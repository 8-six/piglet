package dialog

import (
	"slices"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestPicker_LoadingAndNoMatches(t *testing.T) {
	var m Modal

	area := Area{W: 60, Rows: 20}

	for want, p := range map[string]picker{"Loading": {loading: true}, "No matches": {searchable: true}} {
		if got := screen(m.picker(style.Palette{}, want, p, area)); !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestList_DrawsAScrollbarOnlyWhenItOverflows(t *testing.T) {
	rows := []Row{{Title: "a"}, {Title: "b"}, {Title: "c"}}

	got := List(style.Palette{}, rows, 0, 0, 2, 20)
	if len(got) != 2 || !strings.Contains(got[0], style.ScrollbarThumb) || ansi.StringWidth(got[0]) != 20 {
		t.Errorf("list = %q", got)
	}

	if got = List(style.Palette{}, rows, 0, 0, 3, 20); strings.Contains(got[0], style.ScrollbarThumb) {
		t.Errorf("list = %q", got)
	}
}

func TestPicker_HeadingsAndHits(t *testing.T) {
	hit := picker{ids: []string{"h", "a"}, rows: []Row{{Header: true}, {}}, title: "t"}.hit(3, 0, 5)
	if !slices.Equal(hit.Rows, []string{"", "a"}) || hit.Top != 4 {
		t.Errorf("hit = %+v", hit)
	}

	if (picker{}).hit(-1, 0, 1) != nil {
		t.Error("a list that is not drawn has hits")
	}

	got := notes(style.Palette{}, fe.Selector{Description: "d", Status: "s", Confirm: "c"}, 20)
	if !slices.Equal(got, []string{"  d", "  s", "  c (y/n)"}) {
		t.Errorf("notes = %q", got)
	}

	tabs := []fe.SelectorTab{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}}

	single, both := scopes(style.Palette{}, tabs[:1], "a"), scopes(style.Palette{}, tabs, "b")
	if single != "" || both != "A  "+style.Underline(style.Strong("B")) {
		t.Error("scopes are wrong")
	}

	if providerLast("p"+detailSep+"m") != "m"+detailSep+"p" || providerLast("m") != "m" {
		t.Error("the provider does not move last")
	}
}

func TestNotes_WrapWithAMargin(t *testing.T) {
	got := notes(style.Palette{}, fe.Selector{Description: "one two three\nfour"}, 11)
	if !slices.Equal(got, []string{"  one two", "  three", "  four"}) {
		t.Errorf("notes = %q", got)
	}
}

func TestPicker_SaysWhatEscDoes(t *testing.T) {
	var m Modal

	area := Area{W: 60, Rows: 20}

	for query, want := range map[string]string{"": "esc close", "x": "esc clear filter"} {
		p := picker{searchable: true, query: query, hints: []Hint{HintChoose, HintClose}}
		if got := screen(m.picker(style.Palette{}, "p", p, area)); !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}
