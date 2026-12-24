package keybinds

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

func TestChords_MatchOnlyTheirOwnKey(t *testing.T) {
	for name, tt := range map[string]struct {
		match func(string) bool
		input string
	}{
		"commands":    {OpensCommands, "\x10"},
		"settings":    {OpensSettings, "\x1b[44;5u"},
		"model":       {OpensModel, "\x0c"},
		"sessions":    {OpensSessions, "\x1b[106;6u"},
		"context":     {OpensContext, "\x1b[99;6u"},
		"agents":      {OpensAgents, "\x1b[97;6u"},
		"quota":       {OpensQuota, "\x1b[117;6u"},
		"pruned":      {OpensPruned, "\x1b[114;6u"},
		"todo":        {OpensTodo, "\x1b[116;6u"},
		"mode":        {CyclesMode, "\x1b[Z"},
		"backgrounds": {Backgrounds, "\x02"},
	} {
		if !tt.match(tt.input) || tt.match("x") || tt.match("") {
			t.Errorf("%s does not match only %q", name, tt.input)
		}
	}
}

func TestOpens_QuestionMarkNeedsAnEmptyComposer(t *testing.T) {
	if !Opens("?", true) || Opens("?", false) || !Opens("\x1b[47;5u", false) || Opens("\x1b[47;5:3u", true) {
		t.Error("keybinds open on the wrong keys")
	}
}

func TestLines_GroupByCategoryAtTheGivenWidth(t *testing.T) {
	const width = 40

	lines := Lines(style.Palette{}, Bindings, width)

	for _, line := range lines {
		if ansi.StringWidth(line) != width {
			t.Fatalf("%q is %d cells", ansi.Strip(line), ansi.StringWidth(line))
		}
	}

	if got := len(groupByCategory(Bindings)); got != 6 || !strings.Contains(ansi.Strip(lines[0]), CategoryOverlays) {
		t.Errorf("%d groups, first line %q", got, lines[0])
	}
}

func TestView_RendersTheTitleAndScrollsBack(t *testing.T) {
	v := &View{}
	v.Open()

	block := v.Render(style.Palette{}, dialog.Area{W: 80, Rows: 20}, Bindings)
	if !strings.Contains(ansi.Strip(strings.Join(block.Lines, "\n")), "Keybinds") || len(block.Lines) > 20 {
		t.Errorf("block has %d lines", len(block.Lines))
	}
}

func TestView_EveryDescriptionFitsAWideScreen(t *testing.T) {
	for _, kitty := range []bool{false, true} {
		v := &View{}
		v.Open()

		block := v.Render(style.Palette{}, dialog.Area{W: 206, Rows: 200}, Shown(kitty))
		for _, line := range block.Lines {
			if strings.Contains(line, style.Ellipsis) {
				t.Errorf("kitty %v, cut: %q", kitty, ansi.Strip(line))
			}
		}
	}
}

func TestLines_ANarrowScreenCutsNothing(t *testing.T) {
	for _, width := range []int{32, 52} {
		lines := Lines(style.Palette{}, Shown(false), width)
		for _, line := range lines {
			if strings.Contains(line, style.Ellipsis) || ansi.StringWidth(line) > width {
				t.Errorf("width %d: %q", width, ansi.Strip(line))
			}
		}
	}
}
