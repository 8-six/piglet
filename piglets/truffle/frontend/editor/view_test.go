package editor

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func view(ed fe.Editor, opt Options) []string {
	return ViewWith(style.Palette{}, ed, 40, 0, Ready, opt)
}

func TestViewWith_PadsTheEmptyEditor(t *testing.T) {
	for _, tt := range []struct {
		ed   fe.Editor
		opt  Options
		want string
	}{
		{fe.Editor{}, Options{}, readyPlaceholders[0]},
		{fe.Editor{Placeholder: "Say"}, Options{}, "Say"},
		{fe.Editor{Placeholder: "Say"}, Options{Starting: true}, startingPlaceholder},
	} {
		rows := view(tt.ed, tt.opt)
		if len(rows) != MinTextRows+1 || ansi.Strip(rows[0]) != tt.want {
			t.Errorf("rows = %q", rows)
		}
	}
}

func TestViewWith_DrawsChipsAndTheCursor(t *testing.T) {
	rows := view(fe.Editor{Text: "[paste #1] hi", Cursor: 0}, Options{})

	if !strings.Contains(ansi.Strip(rows[0]), "paste #1") || !strings.HasPrefix(rows[1], style.Reverse("[")) {
		t.Errorf("rows = %q", rows)
	}

	if got := ansi.Strip(withCursor("ab", 2)); got != "ab " {
		t.Errorf("cursor after the text = %q", got)
	}
}

func TestPaintSpan_MarksOnlyTheSelection(t *testing.T) {
	got := paintSpan(style.Palette{}, "abcd", 0, 1, 3)

	if got != "a\x1b[7mbc\x1b[27md" {
		t.Errorf("painted = %q", got)
	}
}
