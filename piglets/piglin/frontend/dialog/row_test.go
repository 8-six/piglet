package dialog

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestRow_PaintKeepsTheWidth(t *testing.T) {
	const width = 40

	for _, row := range []Row{
		{},
		{Header: true},
		{Header: true, Title: "Section"},
		{Title: "title", Info: "info", Note: "note", Tag: "tag", InfoTag: "it", Current: true},
		{Title: strings.Repeat("long ", 20), Info: strings.Repeat("i", 60), Modified: true, Slide: 3},
		{Title: "pinned", Pin: PinOn, Hover: true, Match: []int{0}},
		{Title: "unpinned", Pin: PinOff, Info: "x"},
		{Title: "edit", Edit: &Input{Text: "v", Cursor: 1}},
	} {
		for _, state := range []rowState{blurred, focused} {
			got := row.paint(style.Palette{}, width, state)
			if ansi.StringWidth(got) > width {
				t.Errorf("%+v is %d cells: %q", row, ansi.StringWidth(got), ansi.Strip(got))
			}
		}
	}
}

func TestRow_StarAndNotes(t *testing.T) {
	p := style.Palette{}

	if (Row{}).star(p, focused) != "" || (Row{Pin: PinOff}).star(p, blurred) != "  " {
		t.Error("star is wrong")
	}

	if (Row{Pin: PinOff}).star(p, focused) != icon.Unpinned.Lead() {
		t.Error("the focused row has no hollow star")
	}

	for want, got := range map[string]string{
		"a":        joinNote("", "a"),
		"n · i":    joinNote("n", "i"),
		"✓ i":      joinNote(icon.Done.String(), "i"),
		"\x1b[4ma": underline("a", []int{0})[:5],
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestRow_HeaderShowsItsFoldAndCount(t *testing.T) {
	for fold, want := range map[Fold]string{
		FoldNone: " Acme " + strings.Repeat("─", 10) + " 3  ", FoldOpen: " ▾ Acme " + strings.Repeat("─", 8) + " 3  ",
		FoldClosed: " ▸ Acme " + strings.Repeat("─", 8) + " 3  ",
	} {
		row := Row{Title: "Acme", Info: "3", Header: true, Fold: fold}

		if got := ansi.Strip(row.paint(style.Palette{}, 20, blurred)); got != want {
			t.Errorf("fold %d = %q, want %q", fold, got, want)
		}

		row.Hover = true
		if got := ansi.Strip(row.paint(style.Palette{}, 20, blurred)); got != want {
			t.Errorf("hovered fold %d = %q", fold, got)
		}
	}

	closed := Row{Title: "Acme", Info: "3", Header: true, Fold: FoldClosed}
	if got := ansi.Strip(closed.paint(style.Palette{}, 20, focused)); got != " ▸ Acme"+strings.Repeat(" ", 9)+" 3  " {
		t.Errorf("selected = %q", got)
	}
}
