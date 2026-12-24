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
		"a":     joinNote("", "a"),
		"n · i": joinNote("n", "i"),
		// what the filter matched is underlined, as colour alone does not tell it
		"\x1b[4m\x1b[1ma\x1b[22m\x1b[24mb": Row{Title: "ab", Match: []int{0}}.title(p, false),
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestRow_HeaderShowsItsFoldAndCount(t *testing.T) {
	for fold, want := range map[Fold]string{
		FoldNone: "  Acme          3  ", FoldOpen: "  ▾ Acme        3  ", FoldClosed: "  ▸ Acme        3  ",
	} {
		row := Row{Title: "Acme", Info: "3", Header: true, Fold: fold}

		if got := ansi.Strip(row.paint(style.Palette{}, 19, blurred)); got != want {
			t.Errorf("fold %d = %q, want %q", fold, got, want)
		}

		row.Hover = true
		if got := ansi.Strip(row.paint(style.Palette{}, 19, blurred)); got != want {
			t.Errorf("hovered fold %d = %q", fold, got)
		}
	}

	closed := Row{Title: "Acme", Info: "3", Header: true, Fold: FoldClosed}
	if got := ansi.Strip(closed.paint(style.Palette{}, 19, focused)); got != icon.Cursor.Lead()+"▸ Acme        3  " {
		t.Errorf("selected = %q", got)
	}
}

func TestSplit_GivesInfoTheCellsAShortTitleLeaves(t *testing.T) {
	if _, info, _ := split("model", "switch model", 26, 0); info != "switch model" {
		t.Errorf("info = %q", info)
	}

	if _, info, _ := split("", "switch model", 26, 0); info == "switch model" {
		t.Errorf("an edit row must keep room for its input: %q", info)
	}
}
